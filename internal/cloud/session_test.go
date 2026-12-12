package cloud

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
)

type memoryCredentialsStore struct {
	mu          sync.Mutex
	credentials Credentials
	saves       int
	clears      int
	loadErr     error
	saveErr     error
	clearErr    error
}

func (s *memoryCredentialsStore) Load(context.Context) (Credentials, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.credentials, s.loadErr
}

func (s *memoryCredentialsStore) Save(_ context.Context, credentials Credentials) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.saves++
	if s.saveErr != nil {
		return s.saveErr
	}
	s.credentials = credentials
	return nil
}

func (s *memoryCredentialsStore) Clear(context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.clears++
	s.credentials = Credentials{}
	return s.clearErr
}

func (s *memoryCredentialsStore) Snapshot() Credentials {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.credentials
}

func TestClientRefreshesOnceAndReplaysBusinessUnauthorized(t *testing.T) {
	var currentRequests atomic.Int32
	var refreshRequests atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/admin/passport/getInfo":
			currentRequests.Add(1)
			if r.Header.Get("Authorization") == "Bearer access-old" {
				writeJSON(w, `{"code":401,"message":"expired","data":null}`)
				return
			}
			if r.Header.Get("Authorization") != "Bearer access-new" {
				t.Errorf("replayed request did not use rotated access token")
			}
			writeJSON(w, `{"code":200,"data":{"username":"employee-1","nickname":"Clip Editor"}}`)
		case "/admin/passport/refresh":
			refreshRequests.Add(1)
			if r.Method != http.MethodPost || r.Header.Get("Authorization") != "Bearer refresh-old" {
				t.Errorf("refresh request did not use the refresh token")
			}
			writeJSON(w, `{"code":200,"data":{"access_token":"access-new","refresh_token":"refresh-new"}}`)
		default:
			t.Errorf("unexpected endpoint")
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	store := &memoryCredentialsStore{credentials: Credentials{AccessToken: "access-old", RefreshToken: "refresh-old"}}
	tokens := NewSessionCredentials()
	if err := tokens.Update(store.Snapshot()); err != nil {
		t.Fatal("could not seed in-memory session")
	}
	client := newFixtureClient(t, server, tokens)
	if _, err := NewAuthService(client, tokens, store); err != nil {
		t.Fatal(err)
	}

	session, err := client.CurrentUser(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if session.SubjectID != "employee-1" || session.Name != "Clip Editor" {
		t.Fatal("replayed current-user response was not parsed")
	}
	if refreshRequests.Load() != 1 || currentRequests.Load() != 2 {
		t.Fatalf("unexpected refresh or replay count")
	}
	if tokens.AccessToken() != "access-new" || tokens.RefreshToken() != "refresh-new" || store.Snapshot().RefreshToken != "refresh-new" {
		t.Fatal("rotated credentials were not saved")
	}
}

func TestConcurrentUnauthorizedRequestsShareOneRefresh(t *testing.T) {
	const requestCount = 12
	var initialRequests atomic.Int32
	var currentRequests atomic.Int32
	var refreshRequests atomic.Int32
	allInitial := make(chan struct{})
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/admin/passport/getInfo":
			currentRequests.Add(1)
			if r.Header.Get("Authorization") == "Bearer access-old" {
				if initialRequests.Add(1) == requestCount {
					close(allInitial)
				}
				<-allInitial
				writeJSON(w, `{"code":401,"data":null}`)
				return
			}
			writeJSON(w, `{"code":200,"data":{"username":"employee-1"}}`)
		case "/admin/passport/refresh":
			refreshRequests.Add(1)
			writeJSON(w, `{"code":200,"data":{"access_token":"access-new","refresh_token":"refresh-new"}}`)
		default:
			t.Errorf("unexpected endpoint")
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	tokens := NewSessionCredentials()
	if err := tokens.Update(Credentials{AccessToken: "access-old", RefreshToken: "refresh-old"}); err != nil {
		t.Fatal("could not seed in-memory session")
	}
	store := &memoryCredentialsStore{credentials: tokens.Snapshot()}
	client := newFixtureClient(t, server, tokens)
	if _, err := NewAuthService(client, tokens, store); err != nil {
		t.Fatal(err)
	}

	var wait sync.WaitGroup
	errorsFound := make(chan error, requestCount)
	for i := 0; i < requestCount; i++ {
		wait.Add(1)
		go func() {
			defer wait.Done()
			if _, err := client.CurrentUser(context.Background()); err != nil {
				errorsFound <- err
			}
		}()
	}
	wait.Wait()
	close(errorsFound)
	for err := range errorsFound {
		t.Errorf("concurrent request failed: %v", err)
	}
	if refreshRequests.Load() != 1 {
		t.Fatalf("concurrent unauthorized requests did not share one refresh")
	}
	if currentRequests.Load() != 2*requestCount {
		t.Fatalf("unexpected original request and replay count")
	}
}

func TestRefreshFailureClearsSessionAndRejectsLaterRequests(t *testing.T) {
	var currentRequests atomic.Int32
	var refreshRequests atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/admin/passport/getInfo":
			currentRequests.Add(1)
			writeJSON(w, `{"code":401,"data":null}`)
		case "/admin/passport/refresh":
			refreshRequests.Add(1)
			writeJSON(w, `{"code":401,"message":"expired","data":null}`)
		default:
			t.Errorf("unexpected endpoint")
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	tokens := NewSessionCredentials()
	if err := tokens.Update(Credentials{AccessToken: "access-old", RefreshToken: "refresh-old"}); err != nil {
		t.Fatal("could not seed in-memory session")
	}
	store := &memoryCredentialsStore{credentials: tokens.Snapshot()}
	client := newFixtureClient(t, server, tokens)
	if _, err := NewAuthService(client, tokens, store); err != nil {
		t.Fatal(err)
	}

	_, err := client.CurrentUser(context.Background())
	var cloudErr *Error
	if !errors.As(err, &cloudErr) || cloudErr.Code != ErrorUnauthorized {
		t.Fatalf("refresh failure was not returned as unauthorized")
	}
	if tokens.AccessToken() != "" || tokens.RefreshToken() != "" || store.Snapshot() != (Credentials{}) {
		t.Fatal("failed refresh left saved credentials active")
	}
	_, err = client.CurrentUser(context.Background())
	if !errors.As(err, &cloudErr) || cloudErr.Code != ErrorUnauthorized {
		t.Fatalf("cleared session did not reject a later request")
	}
	if currentRequests.Load() != 1 || refreshRequests.Load() != 1 {
		t.Fatalf("request was sent after session clearing")
	}
}

func TestTransientRefreshFailureRetainsSessionCredentials(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/admin/passport/getInfo":
			writeJSON(w, `{"code":401,"data":null}`)
		case "/admin/passport/refresh":
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"code":503,"message":"temporarily unavailable","data":null}`))
		default:
			t.Errorf("unexpected endpoint")
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	credentials := Credentials{AccessToken: "access-kept", RefreshToken: "refresh-kept"}
	tokens := NewSessionCredentials()
	if err := tokens.Update(credentials); err != nil {
		t.Fatal("could not seed in-memory session")
	}
	store := &memoryCredentialsStore{credentials: credentials}
	client := newFixtureClient(t, server, tokens)
	if _, err := NewAuthService(client, tokens, store); err != nil {
		t.Fatal(err)
	}

	_, err := client.CurrentUser(context.Background())
	var cloudErr *Error
	if !errors.As(err, &cloudErr) || cloudErr.Code != ErrorServer {
		t.Fatalf("transient refresh failure was not preserved as a server error: %v", err)
	}
	if tokens.Snapshot() != credentials || store.Snapshot() != credentials {
		t.Fatal("transient refresh failure cleared session credentials")
	}
}

func TestFinalUnauthorizedAfterReplayClearsCredentials(t *testing.T) {
	var currentRequests atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/admin/passport/getInfo":
			currentRequests.Add(1)
			writeJSON(w, `{"code":401,"data":null}`)
		case "/admin/passport/refresh":
			writeJSON(w, `{"code":200,"data":{"access_token":"access-new","refresh_token":"refresh-new"}}`)
		default:
			t.Errorf("unexpected endpoint")
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	tokens := NewSessionCredentials()
	if err := tokens.Update(Credentials{AccessToken: "access-old", RefreshToken: "refresh-old"}); err != nil {
		t.Fatal("could not seed in-memory session")
	}
	store := &memoryCredentialsStore{credentials: tokens.Snapshot()}
	client := newFixtureClient(t, server, tokens)
	if _, err := NewAuthService(client, tokens, store); err != nil {
		t.Fatal(err)
	}

	_, err := client.CurrentUser(context.Background())
	var cloudErr *Error
	if !errors.As(err, &cloudErr) || cloudErr.Code != ErrorUnauthorized {
		t.Fatalf("final unauthorized response was not returned")
	}
	if tokens.AccessToken() != "" || store.Snapshot() != (Credentials{}) || currentRequests.Load() != 2 {
		t.Fatal("final unauthorized response did not clear the session")
	}
}

func TestAuthServiceLoginRestoreAndSignOut(t *testing.T) {
	var currentRequests atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/admin/passport/login":
			writeJSON(w, `{"code":200,"data":{"access_token":"access-login","refresh_token":"refresh-login"}}`)
		case "/admin/passport/getInfo":
			currentRequests.Add(1)
			if r.Header.Get("Authorization") != "Bearer access-login" {
				t.Errorf("restored session did not use persisted access credential")
			}
			writeJSON(w, `{"code":200,"data":{"id":7,"username":"employee-1","nickname":"Clip Editor"}}`)
		case "/admin/passport/logout":
			writeJSON(w, `{"code":200,"data":null}`)
		default:
			t.Errorf("unexpected endpoint")
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	tokens := NewSessionCredentials()
	store := &memoryCredentialsStore{}
	client := newFixtureClient(t, server, tokens)
	auth, err := NewAuthService(client, tokens, store)
	if err != nil {
		t.Fatal(err)
	}
	session, err := auth.Login(context.Background(), LoginRequest{Username: "employee-1", Secret: "fixture-secret"})
	if err != nil {
		t.Fatal(err)
	}
	if session.SubjectID != "employee-1" || session.Name != "Clip Editor" {
		t.Fatal("login did not parse the current-user response")
	}
	if store.saves != 1 || store.Snapshot().AccessToken != "access-login" {
		t.Fatal("login credentials were not persisted")
	}
	if _, err := auth.Restore(context.Background()); err != nil {
		t.Fatal(err)
	}
	if currentRequests.Load() != 2 {
		t.Fatal("restore did not validate the current user")
	}
	if err := auth.SignOut(context.Background()); err != nil {
		t.Fatal(err)
	}
	if store.Snapshot() != (Credentials{}) || tokens.AccessToken() != "" {
		t.Fatal("sign out did not clear credentials")
	}
}

func TestAuthServiceRestoreRetainsCredentialsOnTransientCloudFailure(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/admin/passport/getInfo" {
			http.Error(w, "temporarily unavailable", http.StatusServiceUnavailable)
			return
		}
		http.NotFound(w, r)
	}))
	defer server.Close()
	credentials := Credentials{AccessToken: "access-kept", RefreshToken: "refresh-kept"}
	store := &memoryCredentialsStore{credentials: credentials}
	tokens := NewSessionCredentials()
	client := newFixtureClient(t, server, tokens)
	auth, err := NewAuthService(client, tokens, store)
	if err != nil {
		t.Fatal(err)
	}
	_, err = auth.Restore(context.Background())
	if err == nil {
		t.Fatal("restore unexpectedly succeeded")
	}
	if tokens.Snapshot() != credentials || store.Snapshot() != credentials {
		t.Fatal("transient restore failure cleared credentials")
	}
}

func TestAuthServiceRestoreReportsMissingSession(t *testing.T) {
	server := httptest.NewTLSServer(http.NotFoundHandler())
	defer server.Close()
	tokens := NewSessionCredentials()
	store := &memoryCredentialsStore{}
	client := newFixtureClient(t, server, tokens)
	auth, err := NewAuthService(client, tokens, store)
	if err != nil {
		t.Fatal(err)
	}

	_, err = auth.Restore(context.Background())
	if !errors.Is(err, ErrNoSavedSession) {
		t.Fatalf("missing credentials were not reported as an empty session: %v", err)
	}
}

func TestSessionCredentialFormattingRedactsValues(t *testing.T) {
	credentials := Credentials{AccessToken: "access-fixture", RefreshToken: "refresh-fixture"}
	tokens := NewSessionCredentials()
	if err := tokens.Update(credentials); err != nil {
		t.Fatal("could not seed in-memory session")
	}
	if got := tokens.String(); got != "[session credentials redacted]" {
		t.Fatal("session credential formatter is not redacted")
	}
	if got := credentials.String(); got != "[credentials redacted]" {
		t.Fatal("credential formatter is not redacted")
	}
}

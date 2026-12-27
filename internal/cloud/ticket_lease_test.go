package cloud

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/westng/StudioX-Desktop/internal/catalog"
	"github.com/westng/StudioX-Desktop/internal/domain"
)

func authorizedTestFile(t *testing.T) (domain.AuthorizedFile, *catalog.Store) {
	t.Helper()
	store := catalog.NewStore()
	snapshot := catalog.Build("employee-1", 7, []catalog.Candidate{{
		SubjectID: "employee-1", MaterialID: "301", VersionID: "31", RelativePath: "clips/clip.mov",
		SizeBytes: 4096, HasSizeBytes: true, ContentDigest: "sha256:asset",
	}})
	if !store.Publish(snapshot) {
		t.Fatal("could not publish authorized fixture")
	}
	return snapshot.Files[0], store
}

func TestLeaseAuthorizationFollowsLiveSession(t *testing.T) {
	file, store := authorizedTestFile(t)
	credentials := NewSessionCredentials()
	provider, err := NewTicketLeaseProvider(&Client{tokens: credentials}, store)
	if err != nil {
		t.Fatal(err)
	}
	if err := provider.Authorize(file); !errors.Is(err, domain.ErrCatalogAuthorization) {
		t.Fatal("unverified session accepted")
	}
	credentials.subjectID = file.SubjectID
	if err := provider.Authorize(file); err != nil {
		t.Fatal(err)
	}
	if err := credentials.Clear(); err != nil {
		t.Fatal(err)
	}
	if err := provider.Authorize(file); !errors.Is(err, domain.ErrCatalogAuthorization) {
		t.Fatal("cleared session retained read access")
	}
	credentials.subjectID = "other-user"
	if _, err := provider.Acquire(t.Context(), file); !errors.Is(err, domain.ErrCatalogAuthorization) {
		t.Fatal("old mount reached new session")
	}
}

func TestTicketLeaseProviderMapsCloudTicketToAuthorizedLease(t *testing.T) {
	file, store := authorizedTestFile(t)
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if respondOfficeProbeDisabled(w, r) {
			return
		}
		if r.Method != http.MethodPost || r.URL.Path != "/admin/video-collab/network/media-ticket" {
			t.Errorf("unexpected ticket request")
		}
		writeJSON(w, `{"code":200,"data":{"url":"https://media.example.test/object?ticket=fixture","expires_at":4102444800,"status":"ready"}}`)
	}))
	defer server.Close()
	client := newFixtureClient(t, server, StaticTokenSource("access-fixture"))
	client.now = func() time.Time { return time.Unix(1700000000, 0) }
	provider, err := NewTicketLeaseProvider(client, store)
	if err != nil {
		t.Fatal(err)
	}
	lease, err := provider.Acquire(context.Background(), file)
	if err != nil {
		t.Fatal(err)
	}
	if err := lease.ValidateFor(file, time.Unix(1700000000, 0)); err != nil {
		t.Fatalf("lease does not match catalog file: %v", err)
	}
	if lease.ReadBinding != file.ReadBinding || lease.CatalogGeneration != file.CatalogGeneration {
		t.Fatal("lease dropped binding or catalog generation")
	}
}

func TestTicketLeaseProviderRejectsStaleCatalogBeforeIssuingTicket(t *testing.T) {
	file, store := authorizedTestFile(t)
	var requests int
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		writeJSON(w, `{"code":200,"data":{"url":"https://media.example.test/object","expires_at":4102444800,"status":"ready"}}`)
	}))
	defer server.Close()
	client := newFixtureClient(t, server, StaticTokenSource("access-fixture"))
	provider, _ := NewTicketLeaseProvider(client, store)
	file.ReadBinding, _ = domain.ParseOpaqueReadBinding("other-binding")
	if _, err := provider.Acquire(context.Background(), file); !errors.Is(err, domain.ErrCatalogAuthorization) {
		t.Fatalf("error = %v, want catalog authorization rejection", err)
	}
	if requests != 0 {
		t.Fatal("stale binding caused a Cloud ticket request")
	}
}

func TestTicketLeaseProviderMapsExpiryAndAuthorizationDenial(t *testing.T) {
	for _, testCase := range []struct {
		name       string
		statusCode int
		body       string
		want       error
	}{
		{name: "ticket expired", body: `{"code":200,"data":{"url":"https://media.example.test/object","expires_at":1,"status":"ready"}}`, want: domain.ErrLeaseExpired},
		{name: "forbidden", statusCode: http.StatusForbidden, body: `{"code":403,"data":null}`, want: domain.ErrReadRevoked},
		{name: "unauthorized", statusCode: http.StatusUnauthorized, body: `{"code":401,"data":null}`, want: domain.ErrReadRevoked},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			file, store := authorizedTestFile(t)
			server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if respondOfficeProbeDisabled(w, r) {
					return
				}
				status := testCase.statusCode
				if status == 0 {
					status = http.StatusOK
				}
				w.WriteHeader(status)
				_, _ = w.Write([]byte(testCase.body))
			}))
			defer server.Close()
			client := newFixtureClient(t, server, StaticTokenSource("access-fixture"))
			client.now = func() time.Time { return time.Unix(1700000000, 0) }
			provider, _ := NewTicketLeaseProvider(client, store)
			if _, err := provider.Acquire(context.Background(), file); !errors.Is(err, testCase.want) {
				t.Fatalf("error = %v, want %v", err, testCase.want)
			}
		})
	}
}

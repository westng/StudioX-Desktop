package cloud

import (
	"context"
	"errors"
	"strings"
	"sync"
)

var ErrNoSavedSession = errors.New("no saved cloud session")

// SessionTokenSource extends the read-only token interface with rotation and
// clearing operations. Implementations keep credentials in memory and should
// provide their own synchronization.
type SessionTokenSource interface {
	TokenSource
	RefreshToken() string
	Update(Credentials) error
	Clear() error
}

// SessionCredentials is the in-memory, concurrency-safe token holder used by
// the Cloud client and AuthService. Its formatting methods never expose tokens.
type SessionCredentials struct {
	mu           sync.RWMutex
	accessToken  string
	refreshToken string
	subjectID    string
}

func NewSessionCredentials() *SessionCredentials { return &SessionCredentials{} }

func (s *SessionCredentials) AccessToken() string {
	if s == nil {
		return ""
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.accessToken
}

func (s *SessionCredentials) RefreshToken() string {
	if s == nil {
		return ""
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.refreshToken
}

func (s *SessionCredentials) Snapshot() Credentials {
	if s == nil {
		return Credentials{}
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return Credentials{AccessToken: s.accessToken, RefreshToken: s.refreshToken}
}

func (s *SessionCredentials) Update(credentials Credentials) error {
	if s == nil || strings.TrimSpace(credentials.AccessToken) == "" || strings.TrimSpace(credentials.RefreshToken) == "" {
		return errors.New("incomplete credentials")
	}
	s.mu.Lock()
	s.accessToken = credentials.AccessToken
	s.refreshToken = credentials.RefreshToken
	s.mu.Unlock()
	return nil
}

func (s *SessionCredentials) Clear() error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	s.subjectID = ""
	s.accessToken = ""
	s.refreshToken = ""
	s.mu.Unlock()
	return nil
}

func (*SessionCredentials) String() string   { return "[session credentials redacted]" }
func (*SessionCredentials) GoString() string { return "[session credentials redacted]" }

// CredentialsStore must use an operating-system credential vault such as
// Windows DPAPI or macOS Keychain. The Cloud package intentionally supplies no
// plaintext file implementation.
type CredentialsStore interface {
	Load(context.Context) (Credentials, error)
	Save(context.Context, Credentials) error
	Clear(context.Context) error
}

type AuthService struct {
	client      *Client
	credentials *SessionCredentials
	store       CredentialsStore
}

func NewAuthService(client *Client, credentials *SessionCredentials, store CredentialsStore) (*AuthService, error) {
	if client == nil || credentials == nil || store == nil {
		return nil, &Error{Code: ErrorInvalidConfig, Message: "auth service dependencies are incomplete"}
	}
	client.ConfigureSession(credentials, store)
	return &AuthService{client: client, credentials: credentials, store: store}, nil
}

func (s *AuthService) Login(ctx context.Context, request LoginRequest) (Session, error) {
	result, err := s.client.Login(ctx, request)
	if err != nil {
		return Session{}, err
	}
	return s.LoginWithCredentials(ctx, result.Credentials)
}

// SubjectID survives token rotation but is cleared on sign-out or final 401.
func (s *SessionCredentials) SubjectID() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.subjectID
}

func (s *AuthService) SubjectID() string { return s.credentials.SubjectID() }

func (s *AuthService) setSubject(id string) {
	s.credentials.mu.Lock()
	defer s.credentials.mu.Unlock()
	if s.credentials.accessToken != "" {
		s.credentials.subjectID = id
	}
}

func (s *AuthService) LoginWithCredentials(ctx context.Context, credentials Credentials) (Session, error) {
	s.setSubject("")
	s.client.previews.reset()
	if err := s.persist(ctx, credentials); err != nil {
		s.clear(context.Background())
		return Session{}, &Error{Code: ErrorInvalidConfig, Message: "could not save session credentials"}
	}
	session, err := s.client.CurrentUser(ctx)
	if err != nil {
		s.clear(context.Background())
		return Session{}, err
	}
	s.setSubject(session.SubjectID)
	return session, nil
}

func (s *AuthService) Restore(ctx context.Context) (Session, error) {
	s.setSubject("")
	s.client.previews.reset()
	credentials, err := s.store.Load(ctx)
	if err != nil {
		return Session{}, &Error{Code: ErrorInvalidConfig, Message: "could not restore saved session"}
	}
	if strings.TrimSpace(credentials.AccessToken) == "" || strings.TrimSpace(credentials.RefreshToken) == "" {
		if credentials.AccessToken == "" && credentials.RefreshToken == "" {
			return Session{}, ErrNoSavedSession
		}
		s.clear(context.Background())
		return Session{}, unauthorizedError("saved session is unavailable")
	}
	if err := s.credentials.Update(credentials); err != nil {
		s.clear(context.Background())
		return Session{}, unauthorizedError("saved session is invalid")
	}
	session, err := s.client.CurrentUser(ctx)
	if err != nil {
		// A transient network, timeout, or server failure does not prove that
		// the saved identity is invalid. Keep credentials for the next launch.
		// Clear only after Cloud explicitly rejects the identity.
		if isUnauthorizedError(err) {
			s.clear(context.Background())
		}
		return Session{}, err
	}
	s.setSubject(session.SubjectID)
	return session, nil
}

func (s *AuthService) SignOut(ctx context.Context) error {
	var logoutErr error
	if s.credentials.AccessToken() != "" {
		logoutErr = s.client.Logout(ctx)
	}
	clearErr := s.clear(context.Background())
	if logoutErr != nil {
		return logoutErr
	}
	if clearErr != nil {
		return &Error{Code: ErrorInvalidConfig, Message: "could not clear saved session"}
	}
	return nil
}

func (s *AuthService) CurrentCredentials() Credentials { return s.credentials.Snapshot() }

func (s *AuthService) persist(ctx context.Context, credentials Credentials) error {
	if err := s.credentials.Update(credentials); err != nil {
		return err
	}
	return s.store.Save(ctx, credentials)
}

func (s *AuthService) clear(ctx context.Context) error {
	s.setSubject("")
	s.client.previews.reset()
	_ = s.credentials.Clear()
	return s.store.Clear(ctx)
}

func isUnauthorizedError(err error) bool {
	var cloudErr *Error
	return errors.As(err, &cloudErr) && cloudErr.Code == ErrorUnauthorized
}

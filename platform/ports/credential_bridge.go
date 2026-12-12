package ports

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"strings"
	"sync"

	"github.com/westng/StudioX-Desktop/internal/cache"
	"github.com/westng/StudioX-Desktop/internal/cloud"
)

const (
	sessionCredentialKey = "studiox-desktop/" + "session-v1"
	cacheEncryptionKey   = "studiox-desktop/cache-key-v1"
	cacheKeySize         = 32
	maxCredentialPayload = 64 << 10
)

var (
	ErrCredentialNotFound = errors.New("credential was not found")
	ErrVaultOperation     = errors.New("secure credential operation failed")
	ErrInvalidCredentials = errors.New("stored session credentials are invalid")
	ErrInvalidCacheKey    = errors.New("stored cache encryption key is invalid")
)

// CloudCredentialsStore adapts an OS credential vault to cloud.CredentialsStore.
// Its fixed key represents this application's single signed-in session.
type CloudCredentialsStore struct {
	vault CredentialStore
}

var _ cloud.CredentialsStore = (*CloudCredentialsStore)(nil)

func NewCloudCredentialsStore(vault CredentialStore) (*CloudCredentialsStore, error) {
	if vault == nil {
		return nil, errors.New("secure credential vault is required")
	}
	return &CloudCredentialsStore{vault: vault}, nil
}

func (s *CloudCredentialsStore) Load(ctx context.Context) (cloud.Credentials, error) {
	ctx = nonNilContext(ctx)
	encoded, err := s.vault.Load(ctx, sessionCredentialKey)
	if errors.Is(err, ErrCredentialNotFound) {
		return cloud.Credentials{}, nil
	}
	if err != nil {
		return cloud.Credentials{}, vaultError(ctx, err)
	}
	defer wipe(encoded)
	if len(encoded) > maxCredentialPayload {
		return cloud.Credentials{}, ErrInvalidCredentials
	}

	var credentials cloud.Credentials
	if err := json.Unmarshal(encoded, &credentials); err != nil || !validCredentials(credentials) {
		return cloud.Credentials{}, ErrInvalidCredentials
	}
	return credentials, nil
}

func (s *CloudCredentialsStore) Save(ctx context.Context, credentials cloud.Credentials) error {
	ctx = nonNilContext(ctx)
	if !validCredentials(credentials) || len(credentials.AccessToken)+len(credentials.RefreshToken) > maxCredentialPayload {
		return ErrInvalidCredentials
	}
	encoded, err := json.Marshal(credentials)
	if err != nil {
		return ErrInvalidCredentials
	}
	defer wipe(encoded)
	if err := s.vault.Save(ctx, sessionCredentialKey, encoded); err != nil {
		return vaultError(ctx, err)
	}
	return nil
}

func (s *CloudCredentialsStore) Clear(ctx context.Context) error {
	ctx = nonNilContext(ctx)
	if err := s.vault.Delete(ctx, sessionCredentialKey); err != nil && !errors.Is(err, ErrCredentialNotFound) {
		return vaultError(ctx, err)
	}
	return nil
}

// CacheKeyProvider stores the disk cache's random AES key in the OS vault.
// CacheKey returns a caller-owned copy so cache.Disk can clear it on Close.
type CacheKeyProvider struct {
	vault CredentialStore
	mu    sync.Mutex
}

var _ cache.KeyProvider = (*CacheKeyProvider)(nil)

func NewCacheKeyProvider(vault CredentialStore) (*CacheKeyProvider, error) {
	if vault == nil {
		return nil, errors.New("secure credential vault is required")
	}
	return &CacheKeyProvider{vault: vault}, nil
}

func (p *CacheKeyProvider) CacheKey() ([]byte, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	stored, err := p.vault.Load(context.Background(), cacheEncryptionKey)
	if err == nil {
		defer wipe(stored)
		if len(stored) != cacheKeySize {
			return nil, ErrInvalidCacheKey
		}
		return append([]byte(nil), stored...), nil
	}
	if !errors.Is(err, ErrCredentialNotFound) {
		return nil, vaultError(context.Background(), err)
	}

	created := make([]byte, cacheKeySize)
	if _, err := rand.Read(created); err != nil {
		wipe(created)
		return nil, errors.New("could not generate cache encryption key")
	}
	defer wipe(created)
	if err := p.vault.Save(context.Background(), cacheEncryptionKey, created); err != nil {
		return nil, vaultError(context.Background(), err)
	}
	return append([]byte(nil), created...), nil
}

func validCredentials(credentials cloud.Credentials) bool {
	return strings.TrimSpace(credentials.AccessToken) != "" && strings.TrimSpace(credentials.RefreshToken) != ""
}

func nonNilContext(ctx context.Context) context.Context {
	if ctx == nil {
		return context.Background()
	}
	return ctx
}

func vaultError(ctx context.Context, err error) error {
	if ctx != nil && ctx.Err() != nil {
		return ctx.Err()
	}
	if errors.Is(err, context.Canceled) {
		return context.Canceled
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return context.DeadlineExceeded
	}
	return ErrVaultOperation
}

func wipe(secret []byte) {
	for index := range secret {
		secret[index] = 0
	}
}

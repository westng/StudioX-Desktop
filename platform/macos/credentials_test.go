package macos

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/westng/StudioX-Desktop/platform/ports"
)

type testCredentialBackend struct {
	mu      sync.Mutex
	values  map[string][]byte
	loadErr error
	saveErr error
	delErr  error
	calls   int
}

func newTestCredentialBackend() *testCredentialBackend {
	return &testCredentialBackend{values: make(map[string][]byte)}
}

func (backend *testCredentialBackend) Load(ctx context.Context, accountID string) ([]byte, error) {
	backend.mu.Lock()
	defer backend.mu.Unlock()
	backend.calls++
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if backend.loadErr != nil {
		return nil, backend.loadErr
	}
	value, ok := backend.values[accountID]
	if !ok {
		return nil, ports.ErrCredentialNotFound
	}
	return append([]byte(nil), value...), nil
}

func (backend *testCredentialBackend) Save(ctx context.Context, accountID string, secret []byte) error {
	backend.mu.Lock()
	defer backend.mu.Unlock()
	backend.calls++
	if err := ctx.Err(); err != nil {
		return err
	}
	if backend.saveErr != nil {
		return backend.saveErr
	}
	backend.values[accountID] = append([]byte(nil), secret...)
	return nil
}

func (backend *testCredentialBackend) Delete(ctx context.Context, accountID string) error {
	backend.mu.Lock()
	defer backend.mu.Unlock()
	backend.calls++
	if err := ctx.Err(); err != nil {
		return err
	}
	if backend.delErr != nil {
		return backend.delErr
	}
	if _, ok := backend.values[accountID]; !ok {
		return ports.ErrCredentialNotFound
	}
	delete(backend.values, accountID)
	return nil
}

func TestCredentialStoreUsesInjectedBackendAndCopiesValues(t *testing.T) {
	backend := newTestCredentialBackend()
	store := CredentialStore{backend: backend}
	if !store.Ready() {
		t.Fatal("injected credential backend should be ready")
	}

	secret := []byte("token for account one")
	if err := store.Save(context.Background(), "account-one", secret); err != nil {
		t.Fatalf("Save returned an error: %v", err)
	}
	secret[0] = 'X'

	loaded, err := store.Load(context.Background(), "account-one")
	if err != nil {
		t.Fatalf("Load returned an error: %v", err)
	}
	if string(loaded) != "token for account one" {
		t.Fatalf("Load returned %q", loaded)
	}
	loaded[0] = 'Y'
	loadedAgain, err := store.Load(context.Background(), "account-one")
	if err != nil {
		t.Fatalf("second Load returned an error: %v", err)
	}
	if string(loadedAgain) != "token for account one" {
		t.Fatalf("Load result was not caller-owned, got %q", loadedAgain)
	}

	if err := store.Save(context.Background(), "account-two", []byte("another token")); err != nil {
		t.Fatalf("Save for second account returned an error: %v", err)
	}
	loaded, err = store.Load(context.Background(), "account-two")
	if err != nil || string(loaded) != "another token" {
		t.Fatalf("second account Load returned %q, %v", loaded, err)
	}

	if err := store.Delete(context.Background(), "account-one"); err != nil {
		t.Fatalf("Delete returned an error: %v", err)
	}
	if _, err := store.Load(context.Background(), "account-one"); !errors.Is(err, ports.ErrCredentialNotFound) {
		t.Fatalf("Load after Delete returned %v", err)
	}
}

func TestCredentialStoreRejectsInvalidAccountsAndOversizedSecrets(t *testing.T) {
	backend := newTestCredentialBackend()
	store := CredentialStore{backend: backend}
	invalidAccounts := []string{"", "account\x00suffix", string([]byte{0xff}), strings.Repeat("a", maxCredentialAccountID+1)}
	for _, accountID := range invalidAccounts {
		if _, err := store.Load(context.Background(), accountID); !errors.Is(err, errInvalidCredential) {
			t.Fatalf("Load with invalid account %q returned %v", accountID, err)
		}
		if err := store.Save(context.Background(), accountID, []byte("secret")); !errors.Is(err, errInvalidCredential) {
			t.Fatalf("Save with invalid account %q returned %v", accountID, err)
		}
		if err := store.Delete(context.Background(), accountID); !errors.Is(err, errInvalidCredential) {
			t.Fatalf("Delete with invalid account %q returned %v", accountID, err)
		}
	}
	if err := store.Save(context.Background(), "valid-account", make([]byte, maxCredentialSecret+1)); !errors.Is(err, errInvalidCredential) {
		t.Fatalf("Save with oversized secret returned %v", err)
	}
	if backend.calls != 0 {
		t.Fatalf("invalid requests reached the backend %d times", backend.calls)
	}
}

func TestCredentialStoreHonorsCanceledContexts(t *testing.T) {
	backend := newTestCredentialBackend()
	store := CredentialStore{backend: backend}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := store.Load(ctx, "account"); !errors.Is(err, context.Canceled) {
		t.Fatalf("Load with canceled context returned %v", err)
	}
	if err := store.Save(ctx, "account", []byte("secret")); !errors.Is(err, context.Canceled) {
		t.Fatalf("Save with canceled context returned %v", err)
	}
	if err := store.Delete(ctx, "account"); !errors.Is(err, context.Canceled) {
		t.Fatalf("Delete with canceled context returned %v", err)
	}
	if backend.calls != 0 {
		t.Fatalf("canceled requests reached the backend %d times", backend.calls)
	}
}

func TestCredentialStoreBackendErrorsAreReturned(t *testing.T) {
	backend := newTestCredentialBackend()
	backend.loadErr = errors.New("backend unavailable")
	store := CredentialStore{backend: backend}
	if _, err := store.Load(context.Background(), "account"); err == nil || err.Error() != "backend unavailable" {
		t.Fatalf("Load returned %v", err)
	}
}

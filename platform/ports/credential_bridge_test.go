package ports

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/westng/StudioX-Desktop/internal/cloud"
)

type memoryCredentialVault struct {
	mu          sync.Mutex
	values      map[string][]byte
	loadErr     error
	saveErr     error
	deleteErr   error
	lastLoaded  []byte
	lastSaved   []byte
	saveCount   int
	deleteCount int
}

func newMemoryCredentialVault() *memoryCredentialVault {
	return &memoryCredentialVault{values: make(map[string][]byte)}
}

func (v *memoryCredentialVault) Load(_ context.Context, accountID string) ([]byte, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.loadErr != nil {
		return nil, v.loadErr
	}
	value, ok := v.values[accountID]
	if !ok {
		return nil, ErrCredentialNotFound
	}
	loaded := append([]byte(nil), value...)
	v.lastLoaded = loaded
	return loaded, nil
}

func (v *memoryCredentialVault) Save(_ context.Context, accountID string, secret []byte) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.saveCount++
	v.lastSaved = secret
	if v.saveErr != nil {
		return v.saveErr
	}
	v.values[accountID] = append([]byte(nil), secret...)
	return nil
}

func (v *memoryCredentialVault) Delete(_ context.Context, accountID string) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.deleteCount++
	if v.deleteErr != nil {
		return v.deleteErr
	}
	if _, ok := v.values[accountID]; !ok {
		return ErrCredentialNotFound
	}
	delete(v.values, accountID)
	return nil
}

func (v *memoryCredentialVault) stored(accountID string) []byte {
	v.mu.Lock()
	defer v.mu.Unlock()
	return append([]byte(nil), v.values[accountID]...)
}

func (v *memoryCredentialVault) counts() (saves, deletes int) {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.saveCount, v.deleteCount
}

func TestCloudCredentialsStoreRoundTripsAndClearsTemporaryBuffers(t *testing.T) {
	vault := newMemoryCredentialVault()
	store, err := NewCloudCredentialsStore(vault)
	if err != nil {
		t.Fatal(err)
	}
	want := cloud.Credentials{AccessToken: "access-" + "fixture", RefreshToken: "refresh-" + "fixture"}
	if err := store.Save(context.Background(), want); err != nil {
		t.Fatal(err)
	}
	if !allZero(vault.lastSaved) {
		t.Fatal("serialized credential buffer was not cleared after save")
	}

	got, err := store.Load(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatal("stored credentials did not round-trip")
	}
	if !allZero(vault.lastLoaded) {
		t.Fatal("loaded serialized credential buffer was not cleared")
	}
	if string(vault.stored(sessionCredentialKey)) == "" {
		t.Fatal("credentials were not stored under the application session key")
	}

	if err := store.Clear(context.Background()); err != nil {
		t.Fatal(err)
	}
	got, err = store.Load(context.Background())
	if err != nil || got != (cloud.Credentials{}) {
		t.Fatalf("missing credentials should load as empty, got %v, err %v", got, err)
	}
}

func TestCloudCredentialsStoreRejectsCorruptDataAndRedactsVaultErrors(t *testing.T) {
	vault := newMemoryCredentialVault()
	vault.values[sessionCredentialKey] = []byte(`{"access_token":"","refresh_token":"bad"}`)
	store, err := NewCloudCredentialsStore(vault)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Load(context.Background()); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("expected invalid credentials, got %v", err)
	}
	if !allZero(vault.lastLoaded) {
		t.Fatal("corrupt credential buffer was not cleared")
	}

	vault.saveErr = errors.New("platform failure containing secret material")
	err = store.Save(context.Background(), cloud.Credentials{AccessToken: "access", RefreshToken: "refresh"})
	if !errors.Is(err, ErrVaultOperation) || err.Error() != ErrVaultOperation.Error() {
		t.Fatalf("vault error was not reduced to a stable message: %v", err)
	}
	if !allZero(vault.lastSaved) {
		t.Fatal("failed save left serialized credential bytes in memory")
	}
}

func TestCloudCredentialsStoreRejectsOversizedCredentialPayload(t *testing.T) {
	vault := newMemoryCredentialVault()
	store, err := NewCloudCredentialsStore(vault)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Save(context.Background(), cloud.Credentials{AccessToken: string(bytes.Repeat([]byte{'a'}, maxCredentialPayload)), RefreshToken: "refresh"}); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("expected oversized credentials to be rejected, got %v", err)
	}
	if saves, _ := vault.counts(); saves != 0 {
		t.Fatal("oversized credentials reached the secure vault")
	}
}

func TestCacheKeyProviderCreatesPersistsAndReturnsIndependentKey(t *testing.T) {
	vault := newMemoryCredentialVault()
	provider, err := NewCacheKeyProvider(vault)
	if err != nil {
		t.Fatal(err)
	}
	first, err := provider.CacheKey()
	if err != nil {
		t.Fatal(err)
	}
	if len(first) != cacheKeySize {
		t.Fatalf("expected %d-byte cache key, got %d", cacheKeySize, len(first))
	}
	if !allZero(vault.lastSaved) {
		t.Fatal("new cache key buffer was not cleared after vault save")
	}
	if !bytes.Equal(vault.stored(cacheEncryptionKey), first) {
		t.Fatal("cache key was not persisted")
	}

	second, err := provider.CacheKey()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(first, second) {
		t.Fatal("cache key changed across provider calls")
	}
	if &first[0] == &second[0] {
		t.Fatal("provider returned a shared mutable key slice")
	}
	if !allZero(vault.lastLoaded) {
		t.Fatal("loaded cache key buffer was not cleared after copy")
	}
}

func TestCacheKeyProviderRejectsWrongLengthAndRedactsVaultErrors(t *testing.T) {
	vault := newMemoryCredentialVault()
	vault.values[cacheEncryptionKey] = []byte("wrong-size")
	provider, err := NewCacheKeyProvider(vault)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.CacheKey(); !errors.Is(err, ErrInvalidCacheKey) {
		t.Fatalf("expected invalid stored key to be rejected, got %v", err)
	}
	if !allZero(vault.lastLoaded) {
		t.Fatal("invalid stored cache key was not cleared")
	}

	vault.loadErr = errors.New("platform error carrying key bytes")
	if _, err := provider.CacheKey(); !errors.Is(err, ErrVaultOperation) || err.Error() != ErrVaultOperation.Error() {
		t.Fatalf("vault details were not redacted: %v", err)
	}
}

func TestCacheKeyProviderSerializesConcurrentCreation(t *testing.T) {
	vault := newMemoryCredentialVault()
	provider, err := NewCacheKeyProvider(vault)
	if err != nil {
		t.Fatal(err)
	}
	const callers = 16
	keys := make([][]byte, callers)
	errs := make([]error, callers)
	var wait sync.WaitGroup
	for index := range callers {
		wait.Add(1)
		go func(index int) {
			defer wait.Done()
			keys[index], errs[index] = provider.CacheKey()
		}(index)
	}
	wait.Wait()
	for _, err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, key := range keys[1:] {
		if !bytes.Equal(key, keys[0]) {
			t.Fatal("concurrent cache key requests returned different values")
		}
	}
	if saves, _ := vault.counts(); saves != 1 {
		t.Fatalf("expected one key creation save, got %d", saves)
	}
}

func allZero(value []byte) bool {
	for _, entry := range value {
		if entry != 0 {
			return false
		}
	}
	return true
}

func TestVaultErrorsPreserveCancellationOnly(t *testing.T) {
	vault := newMemoryCredentialVault()
	vault.loadErr = fmt.Errorf("wrapped: %w", context.Canceled)
	store, err := NewCloudCredentialsStore(vault)
	if err != nil {
		t.Fatal(err)
	}
	_, err = store.Load(context.Background())
	if !errors.Is(err, context.Canceled) || err.Error() != context.Canceled.Error() {
		t.Fatalf("expected only the cancellation status to propagate, got %v", err)
	}
}

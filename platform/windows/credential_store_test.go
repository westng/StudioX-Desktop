package windows

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/westng/StudioX-Desktop/platform/ports"
)

func TestCredentialVaultRoundTripSeparatesIDsAndCopiesBuffers(t *testing.T) {
	blobs := &memoryProtectedBlobStore{values: make(map[string][]byte)}
	vault, err := newCredentialVault(testProtector{key: []byte("test-key")}, blobs)
	if err != nil {
		t.Fatal(err)
	}

	secret := []byte("session-secret")
	if err := vault.Save(context.Background(), "account-one", secret); err != nil {
		t.Fatal(err)
	}
	for index := range secret {
		secret[index] = 0
	}

	stored := blobs.values["account-one"]
	if len(stored) == 0 || string(stored) == string(secret) {
		t.Fatal("expected the backing store to contain protected bytes")
	}

	loaded, err := vault.Load(context.Background(), "account-one")
	if err != nil {
		t.Fatal(err)
	}
	if string(loaded) != "session-secret" {
		t.Fatalf("unexpected loaded secret %q", loaded)
	}
	for index := range loaded {
		loaded[index] = 0
	}

	if _, err := vault.Load(context.Background(), "account-two"); !errors.Is(err, ports.ErrCredentialNotFound) {
		t.Fatalf("expected an isolated account lookup, got %v", err)
	}
}

func TestCredentialVaultBindsCiphertextToAccountAndRejectsInvalidRequests(t *testing.T) {
	blobs := &memoryProtectedBlobStore{values: make(map[string][]byte)}
	vault, err := newCredentialVault(testProtector{key: []byte("test-key")}, blobs)
	if err != nil {
		t.Fatal(err)
	}

	if err := vault.Save(context.Background(), "account-one", []byte("secret")); err != nil {
		t.Fatal(err)
	}
	ciphertext := append([]byte(nil), blobs.values["account-one"]...)
	blobs.values["account-one"] = nil
	blobs.values["account-two"] = ciphertext
	if _, err := vault.Load(context.Background(), "account-two"); !errors.Is(err, ports.ErrVaultOperation) {
		t.Fatalf("expected wrong-account decryption to fail, got %v", err)
	}

	if err := vault.Save(context.Background(), "", []byte("secret")); !errors.Is(err, ports.ErrVaultOperation) {
		t.Fatalf("expected an empty account ID to fail, got %v", err)
	}
	if err := vault.Save(context.Background(), "account-one", make([]byte, maxCredentialBytes+1)); !errors.Is(err, ports.ErrVaultOperation) {
		t.Fatalf("expected an oversized secret to fail, got %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := vault.Save(ctx, "account-three", []byte("secret")); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation to be preserved, got %v", err)
	}
}

func TestFileProtectedBlobStoreUsesOpaqueNamesAndAtomicReplacement(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "credentials")
	blobs := newFileProtectedBlobStore(directory, os.Rename)
	accountID := "session-v1"

	if err := blobs.Save(context.Background(), accountID, []byte("ciphertext-one")); err != nil {
		t.Fatal(err)
	}
	if err := blobs.Save(context.Background(), accountID, []byte("ciphertext-two")); err != nil {
		t.Fatal(err)
	}

	files, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	expectedName := credentialBlobKey(accountID) + ".bin"
	if len(files) != 1 || files[0].Name() != expectedName {
		t.Fatalf("expected one opaque credential file, got %#v", files)
	}
	if files[0].Name() == accountID || filepath.Base(files[0].Name()) == accountID {
		t.Fatal("credential file name exposed the logical account ID")
	}

	loaded, err := blobs.Load(context.Background(), accountID)
	if err != nil {
		t.Fatal(err)
	}
	if string(loaded) != "ciphertext-two" {
		t.Fatalf("unexpected replacement value %q", loaded)
	}

	if err := blobs.Delete(context.Background(), accountID); err != nil {
		t.Fatal(err)
	}
	if _, err := blobs.Load(context.Background(), accountID); !errors.Is(err, ports.ErrCredentialNotFound) {
		t.Fatalf("expected deleted credentials to be missing, got %v", err)
	}
}

func TestFileProtectedBlobStoreReadinessCreatesNoPersistentProbe(t *testing.T) {
	directory := filepath.Join(t.TempDir(), "nested", "credentials")
	blobs := newFileProtectedBlobStore(directory, os.Rename)
	if !blobs.Ready() {
		t.Fatal("expected a writable credential directory to be ready")
	}
	files, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 0 {
		t.Fatalf("readiness probe left files behind: %#v", files)
	}
}

type memoryProtectedBlobStore struct {
	values map[string][]byte
}

func (s *memoryProtectedBlobStore) Ready() bool { return true }

func (s *memoryProtectedBlobStore) Load(ctx context.Context, key string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	value, ok := s.values[key]
	if !ok {
		return nil, ports.ErrCredentialNotFound
	}
	return append([]byte(nil), value...), nil
}

func (s *memoryProtectedBlobStore) Save(ctx context.Context, key string, value []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	s.values[key] = append([]byte(nil), value...)
	return nil
}

func (s *memoryProtectedBlobStore) Delete(ctx context.Context, key string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, ok := s.values[key]; !ok {
		return ports.ErrCredentialNotFound
	}
	delete(s.values, key)
	return nil
}

type testProtector struct {
	key []byte
}

func (p testProtector) Ready() bool { return true }

func (p testProtector) Protect(secret, entropy []byte) ([]byte, error) {
	mac := hmac.New(sha256.New, p.key)
	_, _ = mac.Write(entropy)
	_, _ = mac.Write(secret)
	protected := append([]byte(nil), mac.Sum(nil)...)
	for index, value := range secret {
		protected = append(protected, value^p.key[index%len(p.key)])
	}
	return protected, nil
}

func (p testProtector) Unprotect(ciphertext, entropy []byte) ([]byte, error) {
	if len(ciphertext) < sha256.Size {
		return nil, errCredentialProtection
	}
	secret := make([]byte, len(ciphertext)-sha256.Size)
	for index, value := range ciphertext[sha256.Size:] {
		secret[index] = value ^ p.key[index%len(p.key)]
	}
	mac := hmac.New(sha256.New, p.key)
	_, _ = mac.Write(entropy)
	_, _ = mac.Write(secret)
	if !hmac.Equal(ciphertext[:sha256.Size], mac.Sum(nil)) {
		wipeCredentialBytes(secret)
		return nil, errCredentialProtection
	}
	return secret, nil
}

func TestCredentialBlobKeyIsStableHash(t *testing.T) {
	accountID := "session-v1"
	expected := sha256.Sum256([]byte(accountID))
	if credentialBlobKey(accountID) != hex.EncodeToString(expected[:]) {
		t.Fatal("credential key is not the stable account ID hash")
	}
}

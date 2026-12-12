package windows

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/westng/StudioX-Desktop/platform/ports"
)

const (
	maxCredentialIDBytes = 1024
	maxCredentialBytes   = 64 << 10
	maxProtectedBytes    = maxCredentialBytes + 4096
	credentialSalt       = "StudioX Desktop Windows credential v1"
)

var errCredentialProtection = errors.New("credential protection failed")

type credentialProtector interface {
	Protect(secret, entropy []byte) ([]byte, error)
	Unprotect(ciphertext, entropy []byte) ([]byte, error)
	Ready() bool
}

type protectedBlobStore interface {
	Load(ctx context.Context, key string) ([]byte, error)
	Save(ctx context.Context, key string, ciphertext []byte) error
	Delete(ctx context.Context, key string) error
	Ready() bool
}

type credentialVault struct {
	protector credentialProtector
	blobs     protectedBlobStore
}

func newCredentialVault(protector credentialProtector, blobs protectedBlobStore) (*credentialVault, error) {
	if protector == nil || blobs == nil {
		return nil, ports.ErrUnavailable
	}
	return &credentialVault{protector: protector, blobs: blobs}, nil
}

func (v *credentialVault) Ready() bool {
	return v != nil && v.protector.Ready() && v.blobs.Ready()
}

func (v *credentialVault) Load(ctx context.Context, accountID string) ([]byte, error) {
	ctx = nonNilCredentialContext(ctx)
	if err := validateCredentialRequest(ctx, accountID); err != nil {
		return nil, err
	}

	ciphertext, err := v.blobs.Load(ctx, accountID)
	if err != nil {
		return nil, err
	}
	defer wipeCredentialBytes(ciphertext)
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	entropy := credentialEntropy(accountID)
	defer wipeCredentialBytes(entropy)
	secret, err := v.protector.Unprotect(ciphertext, entropy)
	if err != nil || len(secret) > maxCredentialBytes {
		wipeCredentialBytes(secret)
		return nil, ports.ErrVaultOperation
	}
	if err := ctx.Err(); err != nil {
		wipeCredentialBytes(secret)
		return nil, err
	}
	return secret, nil
}

func (v *credentialVault) Save(ctx context.Context, accountID string, secret []byte) error {
	ctx = nonNilCredentialContext(ctx)
	if err := validateCredentialRequest(ctx, accountID); err != nil {
		return err
	}
	if len(secret) > maxCredentialBytes {
		return ports.ErrVaultOperation
	}

	entropy := credentialEntropy(accountID)
	defer wipeCredentialBytes(entropy)
	ciphertext, err := v.protector.Protect(secret, entropy)
	if err != nil {
		return ports.ErrVaultOperation
	}
	defer wipeCredentialBytes(ciphertext)
	if len(ciphertext) == 0 || len(ciphertext) > maxProtectedBytes {
		return ports.ErrVaultOperation
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := v.blobs.Save(ctx, accountID, ciphertext); err != nil {
		return err
	}
	return nil
}

func (v *credentialVault) Delete(ctx context.Context, accountID string) error {
	ctx = nonNilCredentialContext(ctx)
	if err := validateCredentialRequest(ctx, accountID); err != nil {
		return err
	}
	return v.blobs.Delete(ctx, accountID)
}

type fileProtectedBlobStore struct {
	directory string
	replace   func(source, destination string) error
}

func newFileProtectedBlobStore(directory string, replace func(source, destination string) error) *fileProtectedBlobStore {
	return &fileProtectedBlobStore{directory: directory, replace: replace}
}

func (s *fileProtectedBlobStore) Ready() bool {
	if s == nil || s.directory == "" || s.replace == nil {
		return false
	}
	if err := os.MkdirAll(s.directory, 0700); err != nil {
		return false
	}
	temporary, err := os.CreateTemp(s.directory, ".credential-ready-")
	if err != nil {
		return false
	}
	source := temporary.Name()
	if err := temporary.Close(); err != nil {
		_ = os.Remove(source)
		return false
	}
	destination, err := os.CreateTemp(s.directory, ".credential-ready-")
	if err != nil {
		_ = os.Remove(source)
		return false
	}
	destinationPath := destination.Name()
	if err := destination.Close(); err != nil {
		_ = os.Remove(source)
		_ = os.Remove(destinationPath)
		return false
	}
	if err := s.replace(source, destinationPath); err != nil {
		_ = os.Remove(source)
		_ = os.Remove(destinationPath)
		return false
	}
	if err := os.Remove(destinationPath); err != nil {
		return false
	}
	return true
}

func (s *fileProtectedBlobStore) Load(ctx context.Context, key string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	path, err := s.pathFor(key)
	if err != nil {
		return nil, ports.ErrVaultOperation
	}
	file, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, ports.ErrCredentialNotFound
	}
	if err != nil {
		return nil, ports.ErrVaultOperation
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > maxProtectedBytes {
		return nil, ports.ErrVaultOperation
	}
	ciphertext, err := io.ReadAll(io.LimitReader(file, maxProtectedBytes+1))
	if err != nil || len(ciphertext) == 0 || len(ciphertext) > maxProtectedBytes {
		wipeCredentialBytes(ciphertext)
		return nil, ports.ErrVaultOperation
	}
	if err := ctx.Err(); err != nil {
		wipeCredentialBytes(ciphertext)
		return nil, err
	}
	return ciphertext, nil
}

func (s *fileProtectedBlobStore) Save(ctx context.Context, key string, ciphertext []byte) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if len(ciphertext) == 0 || len(ciphertext) > maxProtectedBytes {
		return ports.ErrVaultOperation
	}
	path, err := s.pathFor(key)
	if err != nil {
		return ports.ErrVaultOperation
	}
	if err := os.MkdirAll(s.directory, 0700); err != nil {
		return ports.ErrVaultOperation
	}
	temporary, err := os.CreateTemp(s.directory, ".credential-*")
	if err != nil {
		return ports.ErrVaultOperation
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)

	written, err := temporary.Write(ciphertext)
	if err == nil && written != len(ciphertext) {
		err = io.ErrShortWrite
	}
	if err == nil {
		err = temporary.Sync()
	}
	closeErr := temporary.Close()
	if err != nil || closeErr != nil {
		return ports.ErrVaultOperation
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := s.replace(temporaryPath, path); err != nil {
		return ports.ErrVaultOperation
	}
	return nil
}

func (s *fileProtectedBlobStore) Delete(ctx context.Context, key string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	path, err := s.pathFor(key)
	if err != nil {
		return ports.ErrVaultOperation
	}
	if err := os.Remove(path); errors.Is(err, os.ErrNotExist) {
		return ports.ErrCredentialNotFound
	} else if err != nil {
		return ports.ErrVaultOperation
	}
	return nil
}

func (s *fileProtectedBlobStore) pathFor(key string) (string, error) {
	if s == nil || s.directory == "" || !validCredentialID(key) {
		return "", ports.ErrVaultOperation
	}
	return filepath.Join(s.directory, credentialBlobKey(key)+".bin"), nil
}

func validateCredentialRequest(ctx context.Context, accountID string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !validCredentialID(accountID) {
		return ports.ErrVaultOperation
	}
	return nil
}

func validCredentialID(accountID string) bool {
	return accountID != "" && len(accountID) <= maxCredentialIDBytes && !strings.ContainsRune(accountID, '\x00')
}

func credentialBlobKey(accountID string) string {
	digest := sha256.Sum256([]byte(accountID))
	return hex.EncodeToString(digest[:])
}

func credentialEntropy(accountID string) []byte {
	value := make([]byte, 0, len(credentialSalt)+1+len(accountID))
	value = append(value, credentialSalt...)
	value = append(value, 0)
	value = append(value, accountID...)
	digest := sha256.Sum256(value)
	wipeCredentialBytes(value)
	return append([]byte(nil), digest[:]...)
}

func nonNilCredentialContext(ctx context.Context) context.Context {
	if ctx == nil {
		return context.Background()
	}
	return ctx
}

func wipeCredentialBytes(value []byte) {
	for index := range value {
		value[index] = 0
	}
}

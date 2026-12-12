package macos

import (
	"context"
	"errors"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/westng/StudioX-Desktop/platform/ports"
)

const (
	maxCredentialAccountID = 1024
	maxCredentialSecret    = 1 << 20
)

var (
	errInvalidCredential = errors.New("invalid credential request")
	errKeychainOperation = errors.New("macOS credential operation failed")
)

type credentialBackend interface {
	Load(context.Context, string) ([]byte, error)
	Save(context.Context, string, []byte) error
	Delete(context.Context, string) error
}

// CredentialStore stores opaque values in the current user's macOS Keychain.
// Its zero value uses the system Keychain adapter. The backend field exists to
// keep operation semantics testable without accessing a real user Keychain.
type CredentialStore struct {
	backend credentialBackend
}

var (
	systemBackendOnce sync.Once
	systemBackend     credentialBackend
	systemBackendErr  error
)

func (store CredentialStore) Ready() bool {
	_, err := store.backendForCall()
	return err == nil
}

func (store CredentialStore) Load(ctx context.Context, accountID string) ([]byte, error) {
	ctx = nonNilContext(ctx)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := validateCredentialAccount(accountID); err != nil {
		return nil, err
	}
	backend, err := store.backendForCall()
	if err != nil {
		return nil, err
	}
	return backend.Load(ctx, accountID)
}

func (store CredentialStore) Save(ctx context.Context, accountID string, secret []byte) error {
	ctx = nonNilContext(ctx)
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := validateCredentialAccount(accountID); err != nil || len(secret) > maxCredentialSecret {
		return errInvalidCredential
	}
	backend, err := store.backendForCall()
	if err != nil {
		return err
	}
	return backend.Save(ctx, accountID, secret)
}

func (store CredentialStore) Delete(ctx context.Context, accountID string) error {
	ctx = nonNilContext(ctx)
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := validateCredentialAccount(accountID); err != nil {
		return err
	}
	backend, err := store.backendForCall()
	if err != nil {
		return err
	}
	return backend.Delete(ctx, accountID)
}

func (store CredentialStore) backendForCall() (credentialBackend, error) {
	if store.backend != nil {
		return store.backend, nil
	}
	systemBackendOnce.Do(func() {
		systemBackend, systemBackendErr = newSystemKeychain()
		if systemBackendErr == nil && systemBackend == nil {
			systemBackendErr = ports.ErrUnavailable
		}
	})
	if systemBackendErr != nil {
		return nil, ports.ErrUnavailable
	}
	return systemBackend, nil
}

func validateCredentialAccount(accountID string) error {
	if accountID == "" || len(accountID) > maxCredentialAccountID || !utf8.ValidString(accountID) || strings.IndexByte(accountID, 0) >= 0 {
		return errInvalidCredential
	}
	return nil
}

func nonNilContext(ctx context.Context) context.Context {
	if ctx == nil {
		return context.Background()
	}
	return ctx
}

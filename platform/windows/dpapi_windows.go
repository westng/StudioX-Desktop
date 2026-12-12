//go:build windows

package windows

import (
	"bytes"
	"crypto/rand"
	"os"
	"path/filepath"
	"runtime"
	"unsafe"

	"github.com/westng/StudioX-Desktop/platform/ports"
	syswindows "golang.org/x/sys/windows"
)

const cryptProtectUIForbidden = 0x1

var (
	credentialEnvelopeMagic = []byte{'S', 'X', 'W', 'C', 1}
	crypt32DLL              = syswindows.NewLazySystemDLL("crypt32.dll")
	kernel32DLL             = syswindows.NewLazySystemDLL("kernel32.dll")
	cryptProtectData        = crypt32DLL.NewProc("CryptProtectData")
	cryptUnprotectData      = crypt32DLL.NewProc("CryptUnprotectData")
	localFree               = kernel32DLL.NewProc("LocalFree")
)

type dpapiProtector struct{}

var _ credentialProtector = dpapiProtector{}

func (dpapiProtector) Protect(secret, entropy []byte) ([]byte, error) {
	if len(secret) > maxCredentialBytes || len(entropy) == 0 {
		return nil, errCredentialProtection
	}
	if err := cryptProtectData.Find(); err != nil || localFree.Find() != nil {
		return nil, errCredentialProtection
	}

	envelope := make([]byte, len(credentialEnvelopeMagic)+len(secret))
	copy(envelope, credentialEnvelopeMagic)
	copy(envelope[len(credentialEnvelopeMagic):], secret)
	defer wipeCredentialBytes(envelope)

	input := dataBlob(envelope)
	optionalEntropy := dataBlob(entropy)
	var output dataBlobWin
	result, _, _ := cryptProtectData.Call(
		uintptr(unsafe.Pointer(&input)),
		0,
		uintptr(unsafe.Pointer(&optionalEntropy)),
		0,
		0,
		cryptProtectUIForbidden,
		uintptr(unsafe.Pointer(&output)),
	)
	runtime.KeepAlive(&input)
	runtime.KeepAlive(&optionalEntropy)
	runtime.KeepAlive(&output)
	runtime.KeepAlive(envelope)
	runtime.KeepAlive(entropy)
	if result == 0 {
		freeDPAPIOutput(&output)
		return nil, errCredentialProtection
	}
	defer freeDPAPIOutput(&output)

	if output.Data == nil || output.Size == 0 || output.Size > maxProtectedBytes {
		return nil, errCredentialProtection
	}
	return append([]byte(nil), unsafe.Slice(output.Data, int(output.Size))...), nil
}

func (dpapiProtector) Unprotect(ciphertext, entropy []byte) ([]byte, error) {
	if len(ciphertext) == 0 || len(ciphertext) > maxProtectedBytes || len(entropy) == 0 {
		return nil, errCredentialProtection
	}
	if err := cryptUnprotectData.Find(); err != nil || localFree.Find() != nil {
		return nil, errCredentialProtection
	}

	input := dataBlob(ciphertext)
	optionalEntropy := dataBlob(entropy)
	var output dataBlobWin
	result, _, _ := cryptUnprotectData.Call(
		uintptr(unsafe.Pointer(&input)),
		0,
		uintptr(unsafe.Pointer(&optionalEntropy)),
		0,
		0,
		cryptProtectUIForbidden,
		uintptr(unsafe.Pointer(&output)),
	)
	runtime.KeepAlive(&input)
	runtime.KeepAlive(&optionalEntropy)
	runtime.KeepAlive(&output)
	runtime.KeepAlive(ciphertext)
	runtime.KeepAlive(entropy)
	if result == 0 {
		freeDPAPIOutput(&output)
		return nil, errCredentialProtection
	}
	defer freeDPAPIOutput(&output)

	if output.Data == nil || int(output.Size) < len(credentialEnvelopeMagic) || output.Size > maxCredentialBytes+uint32(len(credentialEnvelopeMagic)) {
		return nil, errCredentialProtection
	}
	plaintext := unsafe.Slice(output.Data, int(output.Size))
	if !bytes.HasPrefix(plaintext, credentialEnvelopeMagic) {
		return nil, errCredentialProtection
	}
	return append([]byte(nil), plaintext[len(credentialEnvelopeMagic):]...), nil
}

func (dpapiProtector) Ready() bool {
	probe := make([]byte, 32)
	if _, err := rand.Read(probe); err != nil {
		return false
	}
	defer wipeCredentialBytes(probe)
	entropy := make([]byte, 32)
	if _, err := rand.Read(entropy); err != nil {
		return false
	}
	defer wipeCredentialBytes(entropy)

	ciphertext, err := (dpapiProtector{}).Protect(probe, entropy)
	if err != nil {
		return false
	}
	defer wipeCredentialBytes(ciphertext)
	plaintext, err := (dpapiProtector{}).Unprotect(ciphertext, entropy)
	if err != nil {
		return false
	}
	defer wipeCredentialBytes(plaintext)
	return bytes.Equal(plaintext, probe)
}

type dataBlobWin struct {
	Size uint32
	Data *byte
}

func dataBlob(value []byte) dataBlobWin {
	if len(value) == 0 {
		return dataBlobWin{}
	}
	return dataBlobWin{Size: uint32(len(value)), Data: &value[0]}
}

func newCredentialStore() (*credentialVault, error) {
	root, err := os.UserConfigDir()
	if err != nil || root == "" {
		return nil, ports.ErrUnavailable
	}
	directory := filepath.Join(root, "StudioX", "Desktop", "Credentials")
	blobs := newFileProtectedBlobStore(directory, replaceWindowsFile)
	return newCredentialVault(dpapiProtector{}, blobs)
}

func freeDPAPIOutput(output *dataBlobWin) {
	if output == nil || output.Data == nil {
		return
	}
	clear(unsafe.Slice(output.Data, int(output.Size)))
	_, _, _ = localFree.Call(uintptr(unsafe.Pointer(output.Data)))
	output.Data = nil
	output.Size = 0
}

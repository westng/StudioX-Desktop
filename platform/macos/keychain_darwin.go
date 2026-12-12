//go:build darwin

package macos

import (
	"context"
	"errors"
	"runtime"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/westng/StudioX-Desktop/platform/ports"
)

const (
	securityFrameworkPath       = "/System/Library/Frameworks/Security.framework/Security"
	coreFoundationFrameworkPath = "/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation"
	cfStringEncodingUTF8        = uint32(0x08000100)
	errSecDuplicateItem         = int32(-25299)
	errSecItemNotFound          = int32(-25300)
)

type securityKeychain struct {
	secItemAdd           func(uintptr, *uintptr) int32
	secItemCopyMatching  func(uintptr, *uintptr) int32
	secItemUpdate        func(uintptr, uintptr) int32
	secItemDelete        func(uintptr) int32
	cfStringCreate       func(uintptr, string, uint32) uintptr
	cfDictionaryCreate   func(uintptr, []uintptr, []uintptr, int, unsafe.Pointer, unsafe.Pointer) uintptr
	cfDataCreateMutable  func(uintptr, int) uintptr
	cfDataAppendBytes    func(uintptr, []byte, int)
	cfDataGetLength      func(uintptr) int
	cfDataGetBytePtr     func(uintptr) unsafe.Pointer
	cfDataGetMutablePtr  func(uintptr) unsafe.Pointer
	cfRelease            func(uintptr)
	classKey             uintptr
	classGenericPassword uintptr
	attrService          uintptr
	attrAccount          uintptr
	attrAccessible       uintptr
	valueData            uintptr
	returnData           uintptr
	matchLimit           uintptr
	matchLimitOne        uintptr
	accessibleWhenUnlock uintptr
	booleanTrue          uintptr
	keyCallbacks         unsafe.Pointer
	valueCallbacks       unsafe.Pointer
}

func newSystemKeychain() (credentialBackend, error) {
	security, err := purego.Dlopen(securityFrameworkPath, purego.RTLD_NOW)
	if err != nil {
		return nil, ports.ErrUnavailable
	}
	coreFoundation, err := purego.Dlopen(coreFoundationFrameworkPath, purego.RTLD_NOW)
	if err != nil {
		return nil, ports.ErrUnavailable
	}

	api := &securityKeychain{}
	if err := registerKeychainFunction(&api.secItemAdd, security, "SecItemAdd"); err != nil {
		return nil, ports.ErrUnavailable
	}
	if err := registerKeychainFunction(&api.secItemCopyMatching, security, "SecItemCopyMatching"); err != nil {
		return nil, ports.ErrUnavailable
	}
	if err := registerKeychainFunction(&api.secItemUpdate, security, "SecItemUpdate"); err != nil {
		return nil, ports.ErrUnavailable
	}
	if err := registerKeychainFunction(&api.secItemDelete, security, "SecItemDelete"); err != nil {
		return nil, ports.ErrUnavailable
	}
	if err := registerKeychainFunction(&api.cfStringCreate, coreFoundation, "CFStringCreateWithCString"); err != nil {
		return nil, ports.ErrUnavailable
	}
	if err := registerKeychainFunction(&api.cfDictionaryCreate, coreFoundation, "CFDictionaryCreate"); err != nil {
		return nil, ports.ErrUnavailable
	}
	if err := registerKeychainFunction(&api.cfDataCreateMutable, coreFoundation, "CFDataCreateMutable"); err != nil {
		return nil, ports.ErrUnavailable
	}
	if err := registerKeychainFunction(&api.cfDataAppendBytes, coreFoundation, "CFDataAppendBytes"); err != nil {
		return nil, ports.ErrUnavailable
	}
	if err := registerKeychainFunction(&api.cfDataGetLength, coreFoundation, "CFDataGetLength"); err != nil {
		return nil, ports.ErrUnavailable
	}
	if err := registerKeychainFunction(&api.cfDataGetBytePtr, coreFoundation, "CFDataGetBytePtr"); err != nil {
		return nil, ports.ErrUnavailable
	}
	if err := registerKeychainFunction(&api.cfDataGetMutablePtr, coreFoundation, "CFDataGetMutableBytePtr"); err != nil {
		return nil, ports.ErrUnavailable
	}
	if err := registerKeychainFunction(&api.cfRelease, coreFoundation, "CFRelease"); err != nil {
		return nil, ports.ErrUnavailable
	}

	api.classKey, err = keychainValue(security, "kSecClass")
	if err != nil {
		return nil, ports.ErrUnavailable
	}
	api.classGenericPassword, err = keychainValue(security, "kSecClassGenericPassword")
	if err != nil {
		return nil, ports.ErrUnavailable
	}
	api.attrService, err = keychainValue(security, "kSecAttrService")
	if err != nil {
		return nil, ports.ErrUnavailable
	}
	api.attrAccount, err = keychainValue(security, "kSecAttrAccount")
	if err != nil {
		return nil, ports.ErrUnavailable
	}
	api.attrAccessible, err = keychainValue(security, "kSecAttrAccessible")
	if err != nil {
		return nil, ports.ErrUnavailable
	}
	api.valueData, err = keychainValue(security, "kSecValueData")
	if err != nil {
		return nil, ports.ErrUnavailable
	}
	api.returnData, err = keychainValue(security, "kSecReturnData")
	if err != nil {
		return nil, ports.ErrUnavailable
	}
	api.matchLimit, err = keychainValue(security, "kSecMatchLimit")
	if err != nil {
		return nil, ports.ErrUnavailable
	}
	api.matchLimitOne, err = keychainValue(security, "kSecMatchLimitOne")
	if err != nil {
		return nil, ports.ErrUnavailable
	}
	api.accessibleWhenUnlock, err = keychainValue(security, "kSecAttrAccessibleWhenUnlockedThisDeviceOnly")
	if err != nil {
		return nil, ports.ErrUnavailable
	}
	api.booleanTrue, err = keychainValue(coreFoundation, "kCFBooleanTrue")
	if err != nil {
		return nil, ports.ErrUnavailable
	}
	api.keyCallbacks, err = keychainSymbol(coreFoundation, "kCFTypeDictionaryKeyCallBacks")
	if err != nil {
		return nil, ports.ErrUnavailable
	}
	api.valueCallbacks, err = keychainSymbol(coreFoundation, "kCFTypeDictionaryValueCallBacks")
	if err != nil {
		return nil, ports.ErrUnavailable
	}

	return api, nil
}

func registerKeychainFunction(destination any, library uintptr, name string) error {
	address, err := purego.Dlsym(library, name)
	if err != nil {
		return err
	}
	purego.RegisterFunc(destination, address)
	return nil
}

func keychainSymbol(library uintptr, name string) (unsafe.Pointer, error) {
	address, err := purego.Dlsym(library, name)
	if err != nil {
		return nil, err
	}
	return pointerAtAddress(address), nil
}

func keychainValue(library uintptr, name string) (uintptr, error) {
	address, err := purego.Dlsym(library, name)
	if err != nil {
		return 0, err
	}
	return *(*uintptr)(pointerAtAddress(address)), nil
}

// pointerAtAddress converts a native symbol address returned by dlsym for use
// with APIs that accept or expose a native pointer.
func pointerAtAddress(address uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&address))
}

func (api *securityKeychain) Load(ctx context.Context, accountID string) ([]byte, error) {
	if err := nonNilContext(ctx).Err(); err != nil {
		return nil, err
	}
	query, references, err := api.query(
		accountID,
		[]uintptr{api.returnData, api.matchLimit},
		[]uintptr{api.booleanTrue, api.matchLimitOne},
	)
	if err != nil {
		return nil, errKeychainOperation
	}
	defer api.releaseAll(references)
	defer api.cfRelease(query)

	if err := nonNilContext(ctx).Err(); err != nil {
		return nil, err
	}
	var result uintptr
	status := api.secItemCopyMatching(query, &result)
	if status == errSecItemNotFound {
		return nil, ports.ErrCredentialNotFound
	}
	if status != 0 || result == 0 {
		return nil, errKeychainOperation
	}
	defer api.cfRelease(result)

	length := api.cfDataGetLength(result)
	if length < 0 || length > maxCredentialSecret {
		return nil, errKeychainOperation
	}
	dataPointer := api.cfDataGetBytePtr(result)
	if length > 0 && dataPointer == nil {
		return nil, errKeychainOperation
	}
	secret := make([]byte, length)
	if length > 0 {
		copy(secret, unsafe.Slice((*byte)(dataPointer), length))
	}
	if err := nonNilContext(ctx).Err(); err != nil {
		clear(secret)
		return nil, err
	}
	runtime.KeepAlive(secret)
	return secret, nil
}

func (api *securityKeychain) Save(ctx context.Context, accountID string, secret []byte) error {
	if err := nonNilContext(ctx).Err(); err != nil {
		return err
	}
	data := api.cfDataCreateMutable(0, len(secret))
	if data == 0 {
		return errKeychainOperation
	}
	if len(secret) > 0 {
		api.cfDataAppendBytes(data, secret, len(secret))
		runtime.KeepAlive(secret)
	}
	defer func() {
		api.wipeMutableData(data)
		api.cfRelease(data)
	}()

	query, queryReferences, err := api.query(accountID, nil, nil)
	if err != nil {
		return errKeychainOperation
	}
	defer api.releaseAll(queryReferences)
	defer api.cfRelease(query)

	updateAttributes, err := api.dictionary(
		[]uintptr{api.valueData},
		[]uintptr{data},
	)
	if err != nil {
		return errKeychainOperation
	}
	defer api.cfRelease(updateAttributes)

	if err := nonNilContext(ctx).Err(); err != nil {
		return err
	}
	status := api.secItemUpdate(query, updateAttributes)
	if status == 0 {
		return nil
	}
	if status != errSecItemNotFound {
		return errKeychainOperation
	}

	serviceValue, err := api.string("com.westng.StudioX-Desktop")
	if err != nil {
		return errKeychainOperation
	}
	defer api.cfRelease(serviceValue)
	accountValue, err := api.string(accountID)
	if err != nil {
		return errKeychainOperation
	}
	defer api.cfRelease(accountValue)
	addAttributes, err := api.dictionary(
		[]uintptr{api.classKey, api.attrService, api.attrAccount, api.valueData, api.attrAccessible},
		[]uintptr{api.classGenericPassword, serviceValue, accountValue, data, api.accessibleWhenUnlock},
	)
	if err != nil {
		return errKeychainOperation
	}
	defer api.cfRelease(addAttributes)

	if err := nonNilContext(ctx).Err(); err != nil {
		return err
	}
	status = api.secItemAdd(addAttributes, nil)
	if status == 0 {
		return nil
	}
	if status == errSecDuplicateItem {
		status = api.secItemUpdate(query, updateAttributes)
		if status == 0 {
			return nil
		}
	}
	return errKeychainOperation
}

func (api *securityKeychain) Delete(ctx context.Context, accountID string) error {
	if err := nonNilContext(ctx).Err(); err != nil {
		return err
	}
	query, references, err := api.query(accountID, nil, nil)
	if err != nil {
		return errKeychainOperation
	}
	defer api.releaseAll(references)
	defer api.cfRelease(query)
	if err := nonNilContext(ctx).Err(); err != nil {
		return err
	}
	status := api.secItemDelete(query)
	if status == errSecItemNotFound {
		return ports.ErrCredentialNotFound
	}
	if status != 0 {
		return errKeychainOperation
	}
	return nil
}

func (api *securityKeychain) query(accountID string, extraKeys, extraValues []uintptr) (uintptr, []uintptr, error) {
	service, err := api.string("com.westng.StudioX-Desktop")
	if err != nil {
		return 0, nil, err
	}
	account, err := api.string(accountID)
	if err != nil {
		api.cfRelease(service)
		return 0, nil, err
	}
	keys := []uintptr{api.classKey, api.attrService, api.attrAccount}
	values := []uintptr{api.classGenericPassword, service, account}
	keys = append(keys, extraKeys...)
	values = append(values, extraValues...)
	query, err := api.dictionary(
		keys,
		values,
	)
	if err != nil {
		api.cfRelease(service)
		api.cfRelease(account)
		return 0, nil, err
	}
	return query, []uintptr{service, account}, nil
}

func (api *securityKeychain) string(value string) (uintptr, error) {
	stringRef := api.cfStringCreate(0, value, cfStringEncodingUTF8)
	if stringRef == 0 {
		return 0, errors.New("could not create Keychain query string")
	}
	return stringRef, nil
}

func (api *securityKeychain) dictionary(keys, values []uintptr) (uintptr, error) {
	if len(keys) != len(values) {
		return 0, errors.New("invalid Keychain query")
	}
	dictionary := api.cfDictionaryCreate(0, keys, values, len(keys), api.keyCallbacks, api.valueCallbacks)
	runtime.KeepAlive(keys)
	runtime.KeepAlive(values)
	if dictionary == 0 {
		return 0, errors.New("could not create Keychain query")
	}
	return dictionary, nil
}

func (api *securityKeychain) wipeMutableData(data uintptr) {
	length := api.cfDataGetLength(data)
	if length <= 0 || length > maxCredentialSecret {
		return
	}
	dataPointer := api.cfDataGetMutablePtr(data)
	if dataPointer == nil {
		return
	}
	clear(unsafe.Slice((*byte)(dataPointer), length))
}

func (api *securityKeychain) releaseAll(references []uintptr) {
	for _, reference := range references {
		if reference != 0 {
			api.cfRelease(reference)
		}
	}
}

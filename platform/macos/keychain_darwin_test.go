//go:build darwin

package macos

import (
	"context"
	"errors"
	"strings"
	"testing"
	"unsafe"

	"github.com/westng/StudioX-Desktop/platform/ports"
)

type fakeCFObject struct {
	text string
	data []byte
	dict map[uintptr]uintptr
}

type fakeSecurityKeychain struct {
	api            *securityKeychain
	objects        map[uintptr]*fakeCFObject
	items          map[string][]byte
	nextReference  uintptr
	lastMutable    *fakeCFObject
	copyStatus     int32
	updateStatus   int32
	addStatus      int32
	deleteStatus   int32
	lastAddRequest map[uintptr]uintptr
}

func newFakeSecurityKeychain() *fakeSecurityKeychain {
	fake := &fakeSecurityKeychain{
		objects: make(map[uintptr]*fakeCFObject),
		items:   make(map[string][]byte),
	}
	fake.api = &securityKeychain{
		classKey:             9,
		classGenericPassword: 10,
		attrService:          11,
		attrAccount:          12,
		attrAccessible:       13,
		valueData:            14,
		returnData:           15,
		matchLimit:           16,
		matchLimitOne:        17,
		accessibleWhenUnlock: 18,
		booleanTrue:          19,
	}
	fake.api.cfStringCreate = func(_ uintptr, value string, _ uint32) uintptr {
		return fake.newObject(&fakeCFObject{text: value})
	}
	fake.api.cfDictionaryCreate = func(_ uintptr, keys, values []uintptr, count int, _, _ unsafe.Pointer) uintptr {
		entries := make(map[uintptr]uintptr, count)
		for index := 0; index < count; index++ {
			entries[keys[index]] = values[index]
		}
		return fake.newObject(&fakeCFObject{dict: entries})
	}
	fake.api.cfDataCreateMutable = func(_ uintptr, capacity int) uintptr {
		object := &fakeCFObject{data: make([]byte, 0, capacity)}
		fake.lastMutable = object
		return fake.newObject(object)
	}
	fake.api.cfDataAppendBytes = func(reference uintptr, value []byte, length int) {
		fake.objects[reference].data = append(fake.objects[reference].data, value[:length]...)
	}
	fake.api.cfDataGetLength = func(reference uintptr) int {
		return len(fake.objects[reference].data)
	}
	fake.api.cfDataGetBytePtr = func(reference uintptr) unsafe.Pointer {
		data := fake.objects[reference].data
		if len(data) == 0 {
			return nil
		}
		return unsafe.Pointer(&data[0])
	}
	fake.api.cfDataGetMutablePtr = fake.api.cfDataGetBytePtr
	fake.api.cfRelease = func(uintptr) {}
	fake.api.secItemUpdate = fake.update
	fake.api.secItemAdd = fake.add
	fake.api.secItemCopyMatching = fake.copyMatching
	fake.api.secItemDelete = fake.delete
	return fake
}

func (fake *fakeSecurityKeychain) newObject(object *fakeCFObject) uintptr {
	fake.nextReference++
	if fake.objects == nil {
		fake.objects = make(map[uintptr]*fakeCFObject)
	}
	fake.objects[fake.nextReference] = object
	return fake.nextReference
}

func (fake *fakeSecurityKeychain) accountID(query uintptr) string {
	queryEntries := fake.objects[query].dict
	if queryEntries[fake.api.classKey] != fake.api.classGenericPassword {
		return "invalid-query"
	}
	accountReference := queryEntries[fake.api.attrAccount]
	return fake.objects[accountReference].text
}

func (fake *fakeSecurityKeychain) valueData(attributes uintptr) []byte {
	dataReference := fake.objects[attributes].dict[fake.api.valueData]
	return fake.objects[dataReference].data
}

func (fake *fakeSecurityKeychain) update(query, attributes uintptr) int32 {
	if fake.updateStatus != 0 {
		return fake.updateStatus
	}
	accountID := fake.accountID(query)
	if accountID == "invalid-query" {
		return errSecItemNotFound
	}
	if _, exists := fake.items[accountID]; !exists {
		return errSecItemNotFound
	}
	fake.items[accountID] = append([]byte(nil), fake.valueData(attributes)...)
	return 0
}

func (fake *fakeSecurityKeychain) add(attributes uintptr, _ *uintptr) int32 {
	fake.lastAddRequest = fake.objects[attributes].dict
	if fake.addStatus != 0 {
		return fake.addStatus
	}
	if fake.lastAddRequest[fake.api.classKey] != fake.api.classGenericPassword {
		return errSecDuplicateItem
	}
	accountReference := fake.lastAddRequest[fake.api.attrAccount]
	accountID := fake.objects[accountReference].text
	if _, exists := fake.items[accountID]; exists {
		return errSecDuplicateItem
	}
	fake.items[accountID] = append([]byte(nil), fake.valueData(attributes)...)
	return 0
}

func (fake *fakeSecurityKeychain) copyMatching(query uintptr, result *uintptr) int32 {
	if fake.copyStatus != 0 {
		return fake.copyStatus
	}
	accountID := fake.accountID(query)
	if accountID == "invalid-query" {
		return errSecItemNotFound
	}
	secret, exists := fake.items[accountID]
	if !exists {
		return errSecItemNotFound
	}
	*result = fake.newObject(&fakeCFObject{data: append([]byte(nil), secret...)})
	return 0
}

func (fake *fakeSecurityKeychain) delete(query uintptr) int32 {
	if fake.deleteStatus != 0 {
		return fake.deleteStatus
	}
	accountID := fake.accountID(query)
	if accountID == "invalid-query" {
		return errSecItemNotFound
	}
	if _, exists := fake.items[accountID]; !exists {
		return errSecItemNotFound
	}
	delete(fake.items, accountID)
	return 0
}

func TestSecurityKeychainUpsertsAndClearsTemporarySecret(t *testing.T) {
	fake := newFakeSecurityKeychain()
	fake.items["account"] = []byte("old secret")
	secret := []byte("new secret")
	if err := fake.api.Save(context.Background(), "account", secret); err != nil {
		t.Fatalf("Save returned an error: %v", err)
	}
	if string(fake.items["account"]) != "new secret" {
		t.Fatalf("saved secret is %q", fake.items["account"])
	}
	if fake.lastMutable == nil || !allZero(fake.lastMutable.data) {
		t.Fatal("temporary mutable Keychain buffer was not cleared")
	}
	if fake.lastAddRequest != nil {
		t.Fatal("updating an existing item unexpectedly attempted to add it")
	}

	fake = newFakeSecurityKeychain()
	if err := fake.api.Save(context.Background(), "account", []byte("first secret")); err != nil {
		t.Fatalf("first Save returned an error: %v", err)
	}
	if string(fake.items["account"]) != "first secret" {
		t.Fatalf("added secret is %q", fake.items["account"])
	}
	if fake.lastAddRequest[fake.api.attrAccessible] != fake.api.accessibleWhenUnlock {
		t.Fatal("new Keychain item did not use the device-only unlocked access class")
	}
	if fake.lastMutable == nil || !allZero(fake.lastMutable.data) {
		t.Fatal("temporary mutable Keychain buffer was not cleared")
	}
}

func TestSecurityKeychainReturnsOwnedLoadAndStableErrors(t *testing.T) {
	fake := newFakeSecurityKeychain()
	fake.items["account"] = []byte("credential")

	loaded, err := fake.api.Load(context.Background(), "account")
	if err != nil || string(loaded) != "credential" {
		t.Fatalf("Load returned %q, %v", loaded, err)
	}
	loaded[0] = 'X'
	if string(fake.items["account"]) != "credential" {
		t.Fatal("Load result shares storage with the Keychain item")
	}
	if _, err := fake.api.Load(context.Background(), "missing"); !errors.Is(err, ports.ErrCredentialNotFound) {
		t.Fatalf("missing item returned %v", err)
	}

	fake.copyStatus = -9876
	if _, err := fake.api.Load(context.Background(), "account"); !errors.Is(err, errKeychainOperation) || strings.Contains(err.Error(), "9876") {
		t.Fatalf("Keychain status was not normalized: %v", err)
	}
	fake.copyStatus = 0
	fake.items["oversized"] = make([]byte, maxCredentialSecret+1)
	if _, err := fake.api.Load(context.Background(), "oversized"); !errors.Is(err, errKeychainOperation) {
		t.Fatalf("oversized credential returned %v", err)
	}
}

func TestSecurityKeychainDeleteAndContext(t *testing.T) {
	fake := newFakeSecurityKeychain()
	fake.items["account"] = []byte("secret")
	if err := fake.api.Delete(context.Background(), "account"); err != nil {
		t.Fatalf("Delete returned an error: %v", err)
	}
	if _, exists := fake.items["account"]; exists {
		t.Fatal("Delete left the item in the fake Keychain")
	}
	if err := fake.api.Delete(context.Background(), "account"); !errors.Is(err, ports.ErrCredentialNotFound) {
		t.Fatalf("deleting a missing item returned %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := fake.api.Save(ctx, "account", []byte("secret")); !errors.Is(err, context.Canceled) {
		t.Fatalf("Save with canceled context returned %v", err)
	}
	if err := fake.api.Delete(ctx, "account"); !errors.Is(err, context.Canceled) {
		t.Fatalf("Delete with canceled context returned %v", err)
	}
	if _, err := fake.api.Load(ctx, "account"); !errors.Is(err, context.Canceled) {
		t.Fatalf("Load with canceled context returned %v", err)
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

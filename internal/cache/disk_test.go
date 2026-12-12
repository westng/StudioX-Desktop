package cache

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

type fixedKeyProvider struct {
	key []byte
}

func (p fixedKeyProvider) CacheKey() ([]byte, error) {
	return append([]byte(nil), p.key...), nil
}

func newTestDisk(t *testing.T, capacity int64) (*Disk, fixedKeyProvider, string) {
	t.Helper()
	dir := t.TempDir()
	provider := fixedKeyProvider{key: make([]byte, 32)}
	if _, err := rand.Read(provider.key); err != nil {
		t.Fatal(err)
	}
	cache, err := NewDisk(dir, capacity, provider)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cache.Close() })
	return cache, provider, dir
}

func diskTestKey(materialID string, block int64) Key {
	return Key{
		SubjectID:         "employee-private-id",
		CatalogGeneration: 1,
		MaterialID:        materialID,
		VersionID:         "version-private-id",
		ContentDigest:     "sha256:private-digest",
		BlockIndex:        block,
	}
}

func TestDiskEncryptsBlocksAndDoesNotExposeIdentityInFilenames(t *testing.T) {
	cache, provider, dir := newTestDisk(t, 1024)
	key := diskTestKey("material-private-id", 7)
	plaintext := []byte("private media bytes")
	if err := cache.PutWithError(key, plaintext); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("entry count = %d", len(entries))
	}
	filename := entries[0].Name()
	for _, sensitive := range []string{key.SubjectID, key.MaterialID, key.VersionID, key.ContentDigest} {
		if strings.Contains(filename, sensitive) {
			t.Fatalf("cache filename contains identity %q", sensitive)
		}
	}
	encoded, err := os.ReadFile(filepath.Join(dir, filename))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(encoded, plaintext) {
		t.Fatal("plaintext media bytes were written to disk")
	}
	got, ok := cache.Get(key)
	if !ok || !bytes.Equal(got, plaintext) {
		t.Fatalf("decrypted block = %q, %v", got, ok)
	}

	if err := cache.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := NewDisk(dir, 1024, provider)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	got, ok = reopened.Get(key)
	if !ok || !bytes.Equal(got, plaintext) {
		t.Fatalf("reopened block = %q, %v", got, ok)
	}
}

func TestDiskRejectsTamperedBlockAndRemovesIt(t *testing.T) {
	cache, _, dir := newTestDisk(t, 1024)
	key := diskTestKey("material-1", 0)
	if err := cache.PutWithError(key, []byte("authorized media")); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatalf("entries = %v, err = %v", entries, err)
	}
	path := filepath.Join(dir, entries[0].Name())
	encoded, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	encoded[len(encoded)-1] ^= 0xff
	if err := os.WriteFile(path, encoded, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := cache.GetWithError(key); !errors.Is(err, ErrCorruptData) {
		t.Fatalf("tampered entry error = %v", err)
	}
	if snapshot := cache.Snapshot(); snapshot.Entries != 0 || snapshot.Bytes != 0 {
		t.Fatalf("corrupt entry remained indexed: %#v", snapshot)
	}
}

func TestDiskUsesBoundedLRUAndKeepsIdentityIsolated(t *testing.T) {
	cache, _, _ := newTestDisk(t, 4)
	key1 := diskTestKey("material-1", 0)
	key2 := diskTestKey("material-1", 1)
	keyOtherAccount := key1
	keyOtherAccount.SubjectID = "another-account"
	if err := cache.PutWithError(key1, []byte("aa")); err != nil {
		t.Fatal(err)
	}
	if err := cache.PutWithError(key2, []byte("bb")); err != nil {
		t.Fatal(err)
	}
	if data, ok := cache.Get(key1); !ok || string(data) != "aa" {
		t.Fatalf("first block = %q, %v", data, ok)
	}
	if err := cache.PutWithError(keyOtherAccount, []byte("cc")); err != nil {
		t.Fatal(err)
	}
	if _, ok := cache.Get(key2); ok {
		t.Fatal("least-recently-used block was not evicted")
	}
	if _, ok := cache.Get(keyOtherAccount); !ok {
		t.Fatal("account identity was not isolated")
	}
	if snapshot := cache.Snapshot(); snapshot.Entries != 2 || snapshot.Bytes != 4 || snapshot.Capacity != 4 {
		t.Fatalf("snapshot = %#v", snapshot)
	}
}

func TestDiskRequiresAValidKeyAndRejectsOversizedBlocks(t *testing.T) {
	if _, err := NewDisk(t.TempDir(), 16, fixedKeyProvider{key: make([]byte, 31)}); !errors.Is(err, ErrDiskKey) {
		t.Fatalf("invalid key error = %v", err)
	}
	cache, _, _ := newTestDisk(t, 4)
	if err := cache.PutWithError(diskTestKey("m", 0), []byte("too large")); !errors.Is(err, ErrCapacity) {
		t.Fatalf("oversized block error = %v", err)
	}
}

func TestDiskConcurrentReadsAndWrites(t *testing.T) {
	cache, _, _ := newTestDisk(t, 1<<20)
	const workers = 8
	var wait sync.WaitGroup
	for worker := 0; worker < workers; worker++ {
		worker := worker
		wait.Add(1)
		go func() {
			defer wait.Done()
			for iteration := 0; iteration < 50; iteration++ {
				key := diskTestKey("material", int64(worker*100+iteration))
				payload := []byte(hex.EncodeToString([]byte{byte(worker), byte(iteration)}))
				if err := cache.PutWithError(key, payload); err != nil {
					t.Errorf("put failed: %v", err)
					return
				}
				got, err := cache.GetWithError(key)
				if err != nil || !bytes.Equal(got, payload) {
					t.Errorf("get = %q, %v", got, err)
					return
				}
			}
		}()
	}
	wait.Wait()
}

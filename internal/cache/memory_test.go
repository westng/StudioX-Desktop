package cache

import "testing"

func TestMemoryIsBoundedLRUAndCopiesValues(t *testing.T) {
	m, err := NewMemory(4)
	if err != nil {
		t.Fatal(err)
	}
	key1 := Key{SubjectID: "u", CatalogGeneration: 1, MaterialID: "m", VersionID: "v1", ContentDigest: "d1", BlockIndex: 0}
	key2 := key1
	key2.BlockIndex = 1
	if !m.Put(key1, []byte("ab")) || !m.Put(key2, []byte("cd")) {
		t.Fatal("initial puts failed")
	}
	value, ok := m.Get(key1)
	if !ok || string(value) != "ab" {
		t.Fatalf("get = %q, %v", value, ok)
	}
	if !m.Put(Key{SubjectID: "u", CatalogGeneration: 1, MaterialID: "m", VersionID: "v1", ContentDigest: "d1", BlockIndex: 2}, []byte("ef")) {
		t.Fatal("evicting put failed")
	}
	if _, ok := m.Get(key2); ok {
		t.Fatal("least recently used block was not evicted")
	}
	value[0] = 'x'
	stored, _ := m.Get(key1)
	if string(stored) != "ab" {
		t.Fatalf("cache returned mutable backing storage: %q", stored)
	}
}

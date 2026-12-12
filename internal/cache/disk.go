package cache

import (
	"container/list"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	diskEntrySuffix  = ".blk"
	diskEntryVersion = byte(1)
	diskNonceSize    = 12
	diskHeaderSize   = 1 + diskNonceSize
)

var (
	ErrDiskClosed  = errors.New("disk cache is closed")
	ErrDiskKey     = errors.New("disk cache key must contain 32 bytes")
	ErrCorruptData = errors.New("disk cache entry is corrupt or unauthenticated")
)

// KeyProvider returns a fresh, caller-owned 32-byte key on every call. The
// platform implementation should protect the persistent key with DPAPI,
// Keychain, or an equivalent user-scoped credential store.
type KeyProvider interface {
	CacheKey() ([]byte, error)
}

// BlockCache is implemented by both the in-memory and encrypted disk caches.
type BlockCache interface {
	Get(Key) ([]byte, bool)
	Put(Key, []byte) bool
}

type diskEntry struct {
	name string
	size int64
	node *list.Element
}

// Disk is a capacity-bounded AES-GCM block cache. Cache filenames contain a
// keyed HMAC of the block identity, never the account or material identifiers.
// A single mutex serializes index changes and file operations so readers never
// observe a partially replaced cache entry.
type Disk struct {
	mu       sync.Mutex
	dir      string
	capacity int64
	bytes    int64
	secret   []byte
	indexKey []byte
	closed   bool
	items    map[string]*diskEntry
	lru      *list.List
}

// NewDisk creates or opens a private cache directory and indexes its existing
// encrypted blocks. Unreadable or malformed directory entries are ignored.
func NewDisk(dir string, capacity int64, keys KeyProvider) (*Disk, error) {
	if capacity <= 0 || capacity > math.MaxInt64-int64(diskHeaderSize+17) {
		return nil, ErrCapacity
	}
	if keys == nil {
		return nil, errors.New("disk cache key provider is required")
	}
	secret, err := keys.CacheKey()
	if err != nil {
		return nil, fmt.Errorf("load disk cache key: %w", err)
	}
	if len(secret) != 32 {
		zero(secret)
		return nil, ErrDiskKey
	}

	absoluteDir, err := filepath.Abs(dir)
	if err != nil {
		zero(secret)
		return nil, fmt.Errorf("resolve cache directory: %w", err)
	}
	if err := os.MkdirAll(absoluteDir, 0o700); err != nil {
		zero(secret)
		return nil, fmt.Errorf("create cache directory: %w", err)
	}
	info, err := os.Lstat(absoluteDir)
	if err != nil {
		zero(secret)
		return nil, fmt.Errorf("inspect cache directory: %w", err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		zero(secret)
		return nil, errors.New("cache directory must be a real directory")
	}
	if err := os.Chmod(absoluteDir, 0o700); err != nil {
		zero(secret)
		return nil, fmt.Errorf("protect cache directory: %w", err)
	}

	cache := &Disk{
		dir:      absoluteDir,
		capacity: capacity,
		secret:   append([]byte(nil), secret...),
		indexKey: deriveKey(secret, "studiox-cache-index-v1"),
		items:    make(map[string]*diskEntry),
		lru:      list.New(),
	}
	zero(secret)
	if err := cache.loadIndex(); err != nil {
		cache.Close()
		return nil, err
	}
	return cache, nil
}

// Get decrypts a block. Missing, corrupt, or unauthenticated blocks are cache
// misses. Corrupt files are removed so they cannot repeatedly fail reads.
func (d *Disk) Get(key Key) ([]byte, bool) {
	data, err := d.GetWithError(key)
	return data, err == nil
}

// GetWithError is the diagnostic form of Get. Callers may treat all errors as
// cache misses while retaining a stable reason for local diagnostics.
func (d *Disk) GetWithError(key Key) ([]byte, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return nil, ErrDiskClosed
	}
	identity, err := d.identity(key)
	if err != nil {
		return nil, err
	}
	entry, ok := d.items[identity]
	if !ok {
		return nil, os.ErrNotExist
	}
	file, err := os.Open(filepath.Join(d.dir, entry.name))
	if err != nil {
		d.removeLocked(identity)
		return nil, fmt.Errorf("read encrypted cache block: %w", err)
	}
	info, err := file.Stat()
	if err != nil {
		_ = file.Close()
		d.removeLocked(identity)
		return nil, fmt.Errorf("inspect encrypted cache block: %w", err)
	}
	maximumEncodedSize := d.capacity + int64(diskHeaderSize+16)
	if !info.Mode().IsRegular() || info.Size() > maximumEncodedSize {
		_ = file.Close()
		d.removeLocked(identity)
		return nil, ErrCorruptData
	}
	encoded, err := io.ReadAll(io.LimitReader(file, maximumEncodedSize+1))
	closeErr := file.Close()
	if err != nil || closeErr != nil {
		d.removeLocked(identity)
		return nil, fmt.Errorf("read encrypted cache block: %w", errors.Join(err, closeErr))
	}
	if int64(len(encoded)) > maximumEncodedSize {
		d.removeLocked(identity)
		return nil, ErrCorruptData
	}
	data, err := d.decrypt(identity, encoded)
	if err != nil {
		d.removeLocked(identity)
		return nil, err
	}
	d.lru.MoveToBack(entry.node)
	_ = os.Chtimes(filepath.Join(d.dir, entry.name), time.Now(), time.Now())
	return data, nil
}

// Put encrypts and atomically installs a block. The capacity accounts for
// plaintext payload bytes so the configured limit has consistent semantics
// across memory and disk implementations.
func (d *Disk) Put(key Key, data []byte) bool {
	return d.PutWithError(key, data) == nil
}

// PutWithError returns a stable error for diagnostics when a block cannot be
// encrypted, persisted, or indexed.
func (d *Disk) PutWithError(key Key, data []byte) error {
	if len(data) == 0 {
		return errors.New("empty cache blocks are not stored")
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return ErrDiskClosed
	}
	if int64(len(data)) > d.capacity {
		return ErrCapacity
	}
	identity, err := d.identity(key)
	if err != nil {
		return err
	}
	encoded, err := d.encrypt(identity, data)
	if err != nil {
		return err
	}
	name, err := randomEntryName(identity)
	if err != nil {
		return err
	}
	if err := d.writeAtomically(name, encoded); err != nil {
		return err
	}

	if previous, ok := d.items[identity]; ok {
		d.bytes -= previous.size
		_ = os.Remove(filepath.Join(d.dir, previous.name))
		d.lru.Remove(previous.node)
		delete(d.items, identity)
	}
	node := d.lru.PushBack(identity)
	d.items[identity] = &diskEntry{name: name, size: int64(len(data)), node: node}
	d.bytes += int64(len(data))
	d.evictLocked()
	return nil
}

func (d *Disk) Delete(key Key) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return false
	}
	identity, err := d.identity(key)
	if err != nil {
		return false
	}
	return d.removeLocked(identity)
}

func (d *Disk) Clear() Snapshot {
	d.mu.Lock()
	defer d.mu.Unlock()
	previous := Snapshot{Entries: len(d.items), Bytes: d.bytes, Capacity: d.capacity}
	if d.closed {
		return previous
	}
	for _, entry := range d.items {
		_ = os.Remove(filepath.Join(d.dir, entry.name))
	}
	d.items = make(map[string]*diskEntry)
	d.lru.Init()
	d.bytes = 0
	return previous
}

func (d *Disk) Snapshot() Snapshot {
	d.mu.Lock()
	defer d.mu.Unlock()
	return Snapshot{Entries: len(d.items), Bytes: d.bytes, Capacity: d.capacity}
}

// Close releases the in-memory encryption key. The cache must be reopened with
// its platform key provider before it can be used again.
func (d *Disk) Close() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.closed {
		return nil
	}
	zero(d.secret)
	zero(d.indexKey)
	d.secret = nil
	d.indexKey = nil
	d.closed = true
	return nil
}

func (d *Disk) identity(key Key) (string, error) {
	// CatalogGeneration and ReadBinding are populated by media.Reader. Keep
	// the lower-level cache usable for legacy callers that predate generation
	// binding. Reader keys always carry both fields, so authorized reads remain
	// isolated across catalog generations.
	if key.SubjectID == "" || key.MaterialID == "" || key.VersionID == "" || key.ContentDigest == "" || key.BlockIndex < 0 {
		return "", errors.New("cache block identity is incomplete")
	}
	encoded, err := json.Marshal(key)
	if err != nil {
		return "", err
	}
	mac := hmac.New(sha256.New, d.indexKey)
	_, _ = mac.Write(encoded)
	return hex.EncodeToString(mac.Sum(nil)), nil
}

func (d *Disk) encrypt(identity string, data []byte) ([]byte, error) {
	block, err := aes.NewCipher(d.secret)
	if err != nil {
		return nil, fmt.Errorf("initialize cache encryption: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("initialize cache authentication: %w", err)
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, fmt.Errorf("generate cache nonce: %w", err)
	}
	ciphertext := gcm.Seal(nil, nonce, data, []byte(identity))
	encoded := make([]byte, diskHeaderSize+len(ciphertext))
	encoded[0] = diskEntryVersion
	copy(encoded[1:diskHeaderSize], nonce)
	copy(encoded[diskHeaderSize:], ciphertext)
	return encoded, nil
}

func (d *Disk) decrypt(identity string, encoded []byte) ([]byte, error) {
	if len(encoded) < diskHeaderSize+16 || encoded[0] != diskEntryVersion {
		return nil, ErrCorruptData
	}
	block, err := aes.NewCipher(d.secret)
	if err != nil {
		return nil, fmt.Errorf("initialize cache decryption: %w", err)
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("initialize cache authentication: %w", err)
	}
	data, err := gcm.Open(nil, encoded[1:diskHeaderSize], encoded[diskHeaderSize:], []byte(identity))
	if err != nil {
		return nil, ErrCorruptData
	}
	return data, nil
}

func (d *Disk) writeAtomically(name string, encoded []byte) error {
	temporary, err := os.CreateTemp(d.dir, ".studiox-cache-*.tmp")
	if err != nil {
		return fmt.Errorf("create cache staging file: %w", err)
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	if err := temporary.Chmod(0o600); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("protect cache staging file: %w", err)
	}
	if _, err := temporary.Write(encoded); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("write encrypted cache block: %w", err)
	}
	if err := temporary.Sync(); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("sync encrypted cache block: %w", err)
	}
	if err := temporary.Close(); err != nil {
		return fmt.Errorf("close encrypted cache block: %w", err)
	}
	if err := os.Rename(temporaryPath, filepath.Join(d.dir, name)); err != nil {
		return fmt.Errorf("install encrypted cache block: %w", err)
	}
	return nil
}

func (d *Disk) loadIndex() error {
	entries, err := os.ReadDir(d.dir)
	if err != nil {
		return fmt.Errorf("read cache directory: %w", err)
	}
	type candidate struct {
		identity string
		name     string
		size     int64
		modified time.Time
	}
	candidates := make([]candidate, 0, len(entries))
	for _, item := range entries {
		name := item.Name()
		if strings.HasPrefix(name, ".studiox-cache-") && strings.HasSuffix(name, ".tmp") {
			_ = os.Remove(filepath.Join(d.dir, name))
			continue
		}
		identity, ok := parseEntryName(name)
		if !ok || item.IsDir() {
			continue
		}
		info, err := item.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		plainSize := info.Size() - int64(diskHeaderSize+16)
		if plainSize <= 0 || plainSize > d.capacity {
			_ = os.Remove(filepath.Join(d.dir, name))
			continue
		}
		candidates = append(candidates, candidate{identity: identity, name: name, size: plainSize, modified: info.ModTime()})
	}
	sort.Slice(candidates, func(i, j int) bool { return candidates[i].modified.Before(candidates[j].modified) })
	for _, candidate := range candidates {
		if previous, exists := d.items[candidate.identity]; exists {
			_ = os.Remove(filepath.Join(d.dir, previous.name))
			d.bytes -= previous.size
			d.lru.Remove(previous.node)
			delete(d.items, candidate.identity)
		}
		node := d.lru.PushBack(candidate.identity)
		d.items[candidate.identity] = &diskEntry{name: candidate.name, size: candidate.size, node: node}
		d.bytes += candidate.size
	}
	d.evictLocked()
	return nil
}

func (d *Disk) evictLocked() {
	for d.bytes > d.capacity {
		front := d.lru.Front()
		if front == nil {
			return
		}
		d.removeLocked(front.Value.(string))
	}
}

func (d *Disk) removeLocked(identity string) bool {
	entry, ok := d.items[identity]
	if !ok {
		return false
	}
	_ = os.Remove(filepath.Join(d.dir, entry.name))
	d.bytes -= entry.size
	d.lru.Remove(entry.node)
	delete(d.items, identity)
	return true
}

func randomEntryName(identity string) (string, error) {
	var nonce [16]byte
	if _, err := io.ReadFull(rand.Reader, nonce[:]); err != nil {
		return "", fmt.Errorf("generate cache filename: %w", err)
	}
	return identity + "-" + hex.EncodeToString(nonce[:]) + diskEntrySuffix, nil
}

func parseEntryName(name string) (string, bool) {
	if !strings.HasSuffix(name, diskEntrySuffix) || len(name) != 64+1+32+len(diskEntrySuffix) || name[64] != '-' {
		return "", false
	}
	if _, err := hex.DecodeString(name[:64]); err != nil {
		return "", false
	}
	if _, err := hex.DecodeString(name[65 : len(name)-len(diskEntrySuffix)]); err != nil {
		return "", false
	}
	return name[:64], true
}

func zero(value []byte) {
	for index := range value {
		value[index] = 0
	}
}

func deriveKey(master []byte, purpose string) []byte {
	mac := hmac.New(sha256.New, master)
	_, _ = mac.Write([]byte(purpose))
	return mac.Sum(nil)
}

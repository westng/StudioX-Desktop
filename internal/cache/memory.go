package cache

import (
	"container/list"
	"errors"
	"sync"
)

var ErrCapacity = errors.New("cache capacity must be positive")

type Key struct {
	SubjectID         string
	CatalogGeneration uint64
	MaterialID        string
	VersionID         string
	ContentDigest     string
	BlockIndex        int64
}

var _ BlockCache = (*Memory)(nil)

type Snapshot struct {
	Entries  int
	Bytes    int64
	Capacity int64
}

type Memory struct {
	mu       sync.Mutex
	capacity int64
	bytes    int64
	items    map[Key]*list.Element
	lru      *list.List
}

type entry struct {
	key  Key
	data []byte
}

func NewMemory(capacity int64) (*Memory, error) {
	if capacity <= 0 {
		return nil, ErrCapacity
	}
	return &Memory{capacity: capacity, items: make(map[Key]*list.Element), lru: list.New()}, nil
}

func (m *Memory) Get(key Key) ([]byte, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.items[key]
	if !ok {
		return nil, false
	}
	m.lru.MoveToBack(e)
	return append([]byte(nil), e.Value.(entry).data...), true
}

func (m *Memory) Put(key Key, data []byte) bool {
	if len(data) == 0 || int64(len(data)) > m.capacity {
		return false
	}
	owned := append([]byte(nil), data...)
	m.mu.Lock()
	defer m.mu.Unlock()
	if old, ok := m.items[key]; ok {
		m.bytes -= int64(len(old.Value.(entry).data))
		m.lru.Remove(old)
		delete(m.items, key)
	}
	for m.bytes+int64(len(owned)) > m.capacity {
		front := m.lru.Front()
		if front == nil {
			return false
		}
		old := front.Value.(entry)
		m.bytes -= int64(len(old.data))
		delete(m.items, old.key)
		m.lru.Remove(front)
	}
	e := m.lru.PushBack(entry{key: key, data: owned})
	m.items[key] = e
	m.bytes += int64(len(owned))
	return true
}

func (m *Memory) Delete(key Key) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.items[key]
	if !ok {
		return false
	}
	m.bytes -= int64(len(e.Value.(entry).data))
	delete(m.items, key)
	m.lru.Remove(e)
	return true
}

func (m *Memory) Clear() Snapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	old := Snapshot{Entries: len(m.items), Bytes: m.bytes, Capacity: m.capacity}
	m.items = make(map[Key]*list.Element)
	m.lru.Init()
	m.bytes = 0
	return old
}

func (m *Memory) Snapshot() Snapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	return Snapshot{Entries: len(m.items), Bytes: m.bytes, Capacity: m.capacity}
}

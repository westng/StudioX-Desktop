package diagnostics

import (
	"encoding/json"
	"io"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

const maxAttributeLength = 160

type Level string

const (
	LevelInfo  Level = "info"
	LevelWarn  Level = "warn"
	LevelError Level = "error"
)

type Event struct {
	At         time.Time         `json:"at"`
	Level      Level             `json:"level"`
	Code       string            `json:"code"`
	Attributes map[string]string `json:"attributes,omitempty"`
}

type Snapshot struct {
	GeneratedAt time.Time        `json:"generated_at"`
	Platform    string           `json:"platform"`
	GoVersion   string           `json:"go_version"`
	Events      []Event          `json:"events,omitempty"`
	Counters    map[string]int64 `json:"counters,omitempty"`
}

type Recorder struct {
	mu        sync.Mutex
	clock     func() time.Time
	platform  string
	maxEvents int
	events    []Event
	counters  map[string]int64
}

func New(platform string, maxEvents int) *Recorder {
	if strings.TrimSpace(platform) == "" {
		platform = runtime.GOOS + "/" + runtime.GOARCH
	}
	if maxEvents < 1 {
		maxEvents = 256
	}
	return &Recorder{clock: time.Now, platform: platform, maxEvents: maxEvents, counters: make(map[string]int64)}
}

func (r *Recorder) Record(level Level, code string, attributes map[string]string) {
	if r == nil || strings.TrimSpace(code) == "" {
		return
	}
	clean := sanitizeAttributes(attributes)
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, Event{At: r.clock().UTC(), Level: level, Code: truncate(code), Attributes: clean})
	if len(r.events) > r.maxEvents {
		r.events = append([]Event(nil), r.events[len(r.events)-r.maxEvents:]...)
	}
}

func (r *Recorder) Count(code string) {
	if r == nil || strings.TrimSpace(code) == "" {
		return
	}
	r.mu.Lock()
	r.counters[truncate(code)]++
	r.mu.Unlock()
}

func (r *Recorder) Snapshot() Snapshot {
	if r == nil {
		return Snapshot{}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	events := make([]Event, len(r.events))
	copy(events, r.events)
	for i := range events {
		if events[i].Attributes != nil {
			attrs := make(map[string]string, len(events[i].Attributes))
			for k, v := range events[i].Attributes {
				attrs[k] = v
			}
			events[i].Attributes = attrs
		}
	}
	counters := make(map[string]int64, len(r.counters))
	for key, value := range r.counters {
		counters[key] = value
	}
	return Snapshot{GeneratedAt: r.clock().UTC(), Platform: r.platform, GoVersion: runtime.Version(), Events: events, Counters: counters}
}

func (r *Recorder) Export(w io.Writer) error {
	if w == nil {
		return io.ErrClosedPipe
	}
	encoder := json.NewEncoder(w)
	encoder.SetEscapeHTML(false)
	return encoder.Encode(r.Snapshot())
}

func sanitizeAttributes(attributes map[string]string) map[string]string {
	if len(attributes) == 0 {
		return nil
	}
	keys := make([]string, 0, len(attributes))
	for key := range attributes {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	result := make(map[string]string, len(keys))
	for _, key := range keys {
		cleanKey := strings.ToLower(strings.TrimSpace(key))
		if cleanKey == "" || isSensitiveKey(cleanKey) {
			continue
		}
		value := strings.Join(strings.Fields(attributes[key]), " ")
		if strings.Contains(value, "://") || strings.HasPrefix(value, "/") || strings.HasPrefix(value, "\\") {
			value = "[redacted]"
		}
		result[truncate(cleanKey)] = truncate(value)
	}
	return result
}

func isSensitiveKey(key string) bool {
	for _, token := range []string{"token", "ticket", "secret", "credential", "authorization", "url", "path", "content", "body"} {
		if strings.Contains(key, token) {
			return true
		}
	}
	return false
}

func truncate(value string) string {
	if len(value) <= maxAttributeLength {
		return value
	}
	return value[:maxAttributeLength]
}

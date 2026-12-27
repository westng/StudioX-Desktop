package windows

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"math"
	"os"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf16"

	"github.com/westng/StudioX-Desktop/platform/ports"
)

var errInvalidWindowsPath = errors.New("path cannot be represented safely on Windows")

type treeNode struct {
	name      string
	directory bool
	children  map[string]*treeNode
	file      *ports.File
}

type readOnlyTree struct {
	activity ports.MountActivity
	ctx      context.Context
	root     *treeNode
}

type readOnlyInfo struct {
	name      string
	size      int64
	directory bool
	modified  time.Time
}

func (i readOnlyInfo) Name() string { return i.name }
func (i readOnlyInfo) Size() int64  { return i.size }
func (i readOnlyInfo) Mode() fs.FileMode {
	if i.directory {
		return fs.ModeDir | 0o555
	}
	return 0o444
}
func (i readOnlyInfo) ModTime() time.Time { return i.modified }
func (i readOnlyInfo) IsDir() bool        { return i.directory }
func (readOnlyInfo) Sys() any             { return nil }

func newReadOnlyTree(files []ports.File, ctx context.Context) (*readOnlyTree, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	root := &treeNode{name: "\\", directory: true, children: make(map[string]*treeNode)}
	for index := range files {
		file := files[index]
		if file.SizeBytes < 0 || file.ReadAt == nil {
			return nil, errInvalidWindowsPath
		}
		segments, err := splitWindowsRelativePath(file.Path)
		if err != nil {
			return nil, err
		}
		parent := root
		for segmentIndex, segment := range segments {
			key := strings.ToUpper(segment)
			child, exists := parent.children[key]
			last := segmentIndex == len(segments)-1
			if exists && child.name != segment {
				return nil, errInvalidWindowsPath
			}
			if last {
				if exists {
					return nil, errInvalidWindowsPath
				}
				copyOfFile := file
				parent.children[key] = &treeNode{name: segment, file: &copyOfFile}
				continue
			}
			if !exists {
				child = &treeNode{name: segment, directory: true, children: make(map[string]*treeNode)}
				parent.children[key] = child
			}
			if !child.directory {
				return nil, errInvalidWindowsPath
			}
			parent = child
		}
	}
	return &readOnlyTree{ctx: ctx, root: root}, nil
}

func splitWindowsRelativePath(value string) ([]string, error) {
	if value == "" || strings.ContainsRune(value, '\x00') {
		return nil, errInvalidWindowsPath
	}
	value = strings.ReplaceAll(value, "/", "\\")
	if strings.HasPrefix(value, "\\") {
		return nil, errInvalidWindowsPath
	}
	if strings.HasSuffix(value, "\\") || len(utf16.Encode([]rune(value))) > 32760 {
		return nil, errInvalidWindowsPath
	}
	segments := strings.Split(value, "\\")
	for _, segment := range segments {
		if err := validateWindowsSegment(segment); err != nil {
			return nil, err
		}
	}
	return segments, nil
}

func validateWindowsSegment(segment string) error {
	if segment == "" || segment == "." || segment == ".." ||
		strings.HasSuffix(segment, " ") || strings.HasSuffix(segment, ".") ||
		len(utf16.Encode([]rune(segment))) > 255 {
		return errInvalidWindowsPath
	}
	for _, character := range segment {
		if unicode.IsControl(character) || strings.ContainsRune(`<>:"|?*`, character) {
			return errInvalidWindowsPath
		}
	}
	stem := strings.ToUpper(strings.SplitN(segment, ".", 2)[0])
	switch stem {
	case "CON", "PRN", "AUX", "NUL", "CONIN$", "CONOUT$", "CLOCK$":
		return errInvalidWindowsPath
	}
	if isReservedNumberedDevice(stem, "COM") || isReservedNumberedDevice(stem, "LPT") {
		return errInvalidWindowsPath
	}
	return nil
}

func isReservedNumberedDevice(stem, prefix string) bool {
	if !strings.HasPrefix(stem, prefix) {
		return false
	}
	suffix := strings.TrimPrefix(stem, prefix)
	return suffix == "1" || suffix == "2" || suffix == "3" || suffix == "4" ||
		suffix == "5" || suffix == "6" || suffix == "7" || suffix == "8" || suffix == "9" ||
		suffix == "¹" || suffix == "²" || suffix == "³"
}

func (t *readOnlyTree) lookup(name string) (*treeNode, error) {
	segments, err := splitWindowsLookupPath(name)
	if err != nil {
		return nil, err
	}
	node := t.root
	for _, segment := range segments {
		if !node.directory {
			return nil, os.ErrNotExist
		}
		node = node.children[strings.ToUpper(segment)]
		if node == nil {
			return nil, os.ErrNotExist
		}
	}
	return node, nil
}

func splitWindowsLookupPath(value string) ([]string, error) {
	if value == "" || value == "\\" || value == "/" {
		return nil, nil
	}
	value = strings.ReplaceAll(value, "/", "\\")
	if strings.HasPrefix(value, "\\\\") {
		return nil, errInvalidWindowsPath
	}
	value = strings.TrimPrefix(value, "\\")
	value = strings.TrimSuffix(value, "\\")
	if value == "" {
		return nil, nil
	}
	segments := strings.Split(value, "\\")
	for _, segment := range segments {
		if err := validateWindowsSegment(segment); err != nil {
			return nil, err
		}
	}
	return segments, nil
}

func (t *readOnlyTree) openFile(name string, flag int) (*readOnlyHandle, error) {
	if flag != os.O_RDONLY {
		return nil, os.ErrPermission
	}
	node, err := t.lookup(name)
	if err != nil {
		return nil, err
	}
	if t.ctx.Err() != nil || !t.activity.Open() {
		return nil, os.ErrClosed
	}
	return &readOnlyHandle{tree: t, node: node}, nil
}

func (t *readOnlyTree) Mkdir(string, os.FileMode) error { return os.ErrPermission }
func (t *readOnlyTree) Remove(string) error             { return os.ErrPermission }
func (t *readOnlyTree) Rename(string, string) error     { return os.ErrPermission }

type readOnlyHandle struct {
	tree      *readOnlyTree
	node      *treeNode
	mu        sync.Mutex
	offset    int64
	dirOffset int
	closed    atomic.Bool
	reads     sync.RWMutex
}

func (h *readOnlyHandle) Read(p []byte) (int, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed.Load() {
		return 0, os.ErrClosed
	}
	n, err := h.ReadAt(p, h.offset)
	h.offset += int64(n)
	return n, err
}

func (h *readOnlyHandle) ReadAt(p []byte, offset int64) (int, error) {
	h.reads.RLock()
	defer h.reads.RUnlock()
	if h.closed.Load() {
		return 0, os.ErrClosed
	}
	if h.node.directory || h.node.file == nil {
		return 0, errors.New("cannot read a directory")
	}
	if offset < 0 {
		return 0, fs.ErrInvalid
	}
	if len(p) == 0 {
		return 0, nil
	}
	if offset >= h.node.file.SizeBytes {
		return 0, io.EOF
	}
	length := int64(len(p))
	if remaining := h.node.file.SizeBytes - offset; length > remaining {
		length = remaining
	}
	n, err := h.node.file.ReadAt(h.tree.ctx, offset, p[:int(length)])
	if n < 0 || int64(n) > length {
		return 0, errors.New("read callback returned an invalid length")
	}
	if err == nil && int64(n) < int64(len(p)) {
		return n, io.EOF
	}
	return n, err
}

func (h *readOnlyHandle) Write([]byte) (int, error) { return 0, os.ErrPermission }
func (h *readOnlyHandle) WriteAt([]byte, int64) (int, error) {
	return 0, os.ErrPermission
}
func (h *readOnlyHandle) Truncate(int64) error { return os.ErrPermission }
func (h *readOnlyHandle) Sync() error          { return nil }

func (h *readOnlyHandle) Seek(offset int64, whence int) (int64, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed.Load() {
		return 0, os.ErrClosed
	}
	var base int64
	switch whence {
	case io.SeekStart:
	case io.SeekCurrent:
		base = h.offset
	case io.SeekEnd:
		if h.node.file != nil {
			base = h.node.file.SizeBytes
		}
	default:
		return 0, fs.ErrInvalid
	}
	if offset < -base {
		return 0, fs.ErrInvalid
	}
	if offset > math.MaxInt64-base {
		return 0, fs.ErrInvalid
	}
	h.offset = base + offset
	return h.offset, nil
}

func (h *readOnlyHandle) Close() error {
	if h.closed.Swap(true) {
		return nil
	}
	// A final Close can race a positional read. Retain the handle until its
	// last callback has finished using the media cache.
	h.reads.Lock()
	h.tree.activity.Release()
	h.reads.Unlock()
	return nil
}

func (h *readOnlyHandle) Stat() (os.FileInfo, error) {
	if h.closed.Load() {
		return nil, os.ErrClosed
	}
	name := h.node.name
	size := int64(0)
	if h.node.file != nil {
		size = h.node.file.SizeBytes
	}
	return readOnlyInfo{name: name, size: size, directory: h.node.directory}, nil
}

func (h *readOnlyHandle) Readdir(count int) ([]os.FileInfo, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed.Load() {
		return nil, os.ErrClosed
	}
	if !h.node.directory {
		return nil, errors.New("cannot enumerate a file")
	}
	keys := make([]string, 0, len(h.node.children))
	for key := range h.node.children {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	entries := make([]os.FileInfo, 0, len(keys))
	for _, key := range keys {
		child := h.node.children[key]
		size := int64(0)
		if child.file != nil {
			size = child.file.SizeBytes
		}
		entries = append(entries, readOnlyInfo{name: child.name, size: size, directory: child.directory})
	}
	if count <= 0 {
		result := entries[h.dirOffset:]
		h.dirOffset = len(entries)
		return result, nil
	}
	if h.dirOffset >= len(entries) {
		return nil, io.EOF
	}
	end := min(h.dirOffset+count, len(entries))
	result := entries[h.dirOffset:end]
	h.dirOffset = end
	if len(result) < count {
		return result, io.EOF
	}
	return result, nil
}

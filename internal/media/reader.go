package media

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/westng/StudioX-Desktop/internal/cache"
	"github.com/westng/StudioX-Desktop/internal/domain"
)

type LeaseProvider interface {
	Acquire(ctx context.Context, file domain.AuthorizedFile) (domain.ReadLease, error)
}

type RangeSource interface {
	Head(ctx context.Context, lease domain.ReadLease) (domain.MediaSourceMetadata, error)
	Range(ctx context.Context, lease domain.ReadLease, metadata domain.MediaSourceMetadata, offset int64, length int) ([]byte, error)
}

type Authorizer = domain.CatalogAuthorizer

type Reader struct {
	leases     LeaseProvider
	source     RangeSource
	authorizer Authorizer
	cache      cache.BlockCache
	now        func() time.Time
	block      int64
}

func NewReader(leases LeaseProvider, source RangeSource, blocks cache.BlockCache, authorizer Authorizer, blockSize int64) (*Reader, error) {
	if leases == nil || source == nil || blocks == nil || authorizer == nil || blockSize <= 0 {
		return nil, fmt.Errorf("leases, source, cache, authorizer, and positive block size are required")
	}
	return &Reader{leases: leases, source: source, authorizer: authorizer, cache: blocks, now: time.Now, block: blockSize}, nil
}

func (r *Reader) ReadAt(ctx context.Context, file domain.AuthorizedFile, offset int64, dst []byte) (int, error) {
	if err := file.Validate(); err != nil {
		return 0, err
	}
	if err := r.authorizer.Authorize(file); err != nil {
		return 0, domain.ErrCatalogAuthorization
	}
	if offset < 0 {
		return 0, domain.ErrInvalidRange
	}
	if len(dst) == 0 || offset >= file.SizeBytes {
		return 0, nil
	}
	lease, err := r.leases.Acquire(ctx, file)
	if err != nil {
		return 0, err
	}
	checkRead := func() error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := r.authorizer.Authorize(file); err != nil {
			return domain.ErrCatalogAuthorization
		}
		return lease.ValidateFor(file, r.now())
	}
	want := int64(len(dst))
	if remain := file.SizeBytes - offset; want > remain {
		want = remain
	}
	var written int64
	var metadata domain.MediaSourceMetadata
	metadataLoaded := false
	for written < want {
		if err := checkRead(); err != nil {
			clear(dst[:written])
			return 0, err
		}
		absolute := offset + written
		index := absolute / r.block
		blockOffset := index * r.block
		blockLength := r.block
		if remain := file.SizeBytes - blockOffset; remain < blockLength {
			blockLength = remain
		}
		key := cache.Key{SubjectID: lease.SubjectID, CatalogGeneration: file.CatalogGeneration, MaterialID: lease.MaterialID, VersionID: lease.VersionID, ContentDigest: lease.ContentDigest, BlockIndex: index}
		block, ok := r.cache.Get(key)
		// A short cache hit could otherwise stall the loop or slice past the block.
		if !ok || int64(len(block)) != blockLength {
			if !metadataLoaded {
				metadata, err = r.source.Head(ctx, lease)
				if err != nil {
					clear(dst[:int(written)])
					return 0, err
				}
				if err := metadata.ValidateFor(file); err != nil {
					clear(dst[:int(written)])
					return 0, err
				}
				if err := checkRead(); err != nil {
					clear(dst[:written])
					return 0, err
				}
				metadataLoaded = true
			}
			if blockLength > int64(int(^uint(0)>>1)) {
				clear(dst[:int(written)])
				return 0, domain.ErrInvalidRange
			}
			block, err = r.source.Range(ctx, lease, metadata, blockOffset, int(blockLength))
			if err != nil {
				clear(dst[:int(written)])
				return 0, err
			}
			if int64(len(block)) != blockLength {
				clear(dst[:int(written)])
				return 0, domain.ErrSourceLengthMismatch
			}
			if err := checkRead(); err != nil {
				clear(dst[:written])
				return 0, err
			}
			r.cache.Put(key, block)
		}
		inBlock := absolute - blockOffset
		copyLength := min64(int64(len(block))-inBlock, want-written)
		copy(dst[written:written+copyLength], block[inBlock:inBlock+copyLength])
		written += copyLength
	}
	if err := checkRead(); err != nil {
		clear(dst[:written])
		return 0, err
	}
	return int(written), nil
}

func min64(a, b int64) int64 {
	if a < b {
		return a
	}
	return b
}

// HTTPRangeSource enforces HEAD/Range response identity and byte boundaries.
type HTTPRangeSource struct {
	Client *http.Client
}

func (s HTTPRangeSource) client() *http.Client {
	if s.Client != nil {
		return s.Client
	}
	return http.DefaultClient
}

func (s HTTPRangeSource) Head(ctx context.Context, lease domain.ReadLease) (domain.MediaSourceMetadata, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, lease.ReadURL.String(), nil)
	if err != nil {
		return domain.MediaSourceMetadata{}, domain.ErrSourceProtocol
	}
	resp, err := s.client().Do(req)
	if err != nil {
		return domain.MediaSourceMetadata{}, domain.ErrSourceUnavailable
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return domain.MediaSourceMetadata{}, mapHTTPStatus(resp.StatusCode)
	}
	if resp.ContentLength < 0 {
		return domain.MediaSourceMetadata{}, domain.ErrSourceProtocol
	}
	ranges := strings.EqualFold(strings.TrimSpace(resp.Header.Get("Accept-Ranges")), "bytes")
	last := time.Time{}
	if value := resp.Header.Get("Last-Modified"); value != "" {
		last, _ = http.ParseTime(value)
	}
	return domain.MediaSourceMetadata{SizeBytes: resp.ContentLength, SupportsRanges: ranges, ETag: resp.Header.Get("ETag"), LastModifiedUTC: last}, nil
}

func (s HTTPRangeSource) Range(ctx context.Context, lease domain.ReadLease, metadata domain.MediaSourceMetadata, offset int64, length int) ([]byte, error) {
	if offset < 0 || length <= 0 || offset > lease.SizeBytes-int64(length) {
		return nil, domain.ErrInvalidRange
	}
	end := offset + int64(length) - 1
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, lease.ReadURL.String(), nil)
	if err != nil {
		return nil, domain.ErrSourceProtocol
	}
	req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", offset, end))
	if metadata.ETag != "" {
		req.Header.Set("If-Match", metadata.ETag)
	} else if !metadata.LastModifiedUTC.IsZero() {
		req.Header.Set("If-Unmodified-Since", metadata.LastModifiedUTC.UTC().Format(http.TimeFormat))
	}
	resp, err := s.client().Do(req)
	if err != nil {
		return nil, domain.ErrSourceUnavailable
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusPartialContent {
		return nil, mapHTTPStatus(resp.StatusCode)
	}
	if resp.ContentLength != int64(length) {
		return nil, domain.ErrSourceLengthMismatch
	}
	if value := resp.Header.Get("Content-Range"); value != fmt.Sprintf("bytes %d-%d/%d", offset, end, lease.SizeBytes) {
		return nil, domain.ErrSourceProtocol
	}
	if metadata.ETag != "" && resp.Header.Get("ETag") != metadata.ETag {
		return nil, domain.ErrVersionConflict
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, int64(length)+1))
	if err != nil {
		return nil, domain.ErrSourceUnavailable
	}
	if len(body) != length {
		return nil, domain.ErrSourceLengthMismatch
	}
	return body, nil
}

func mapHTTPStatus(code int) error {
	switch code {
	case http.StatusUnauthorized, http.StatusForbidden:
		return domain.ErrReadRevoked
	case http.StatusNotFound:
		return domain.ErrSourceUnavailable
	case http.StatusConflict, http.StatusPreconditionFailed:
		return domain.ErrVersionConflict
	case http.StatusRequestTimeout, http.StatusBadGateway, http.StatusGatewayTimeout, http.StatusServiceUnavailable:
		return domain.ErrSourceUnavailable
	default:
		return domain.ErrSourceProtocol
	}
}

// LeaseGate is a small in-memory read admission controller. Revoke immediately prevents new leases
// and invalidates existing sessions in callers that hold the returned epoch.
type LeaseGate struct {
	mu      sync.RWMutex
	revoked bool
}

func (g *LeaseGate) Revoke() { g.mu.Lock(); g.revoked = true; g.mu.Unlock() }
func (g *LeaseGate) Resume() { g.mu.Lock(); g.revoked = false; g.mu.Unlock() }
func (g *LeaseGate) Check() error {
	g.mu.RLock()
	defer g.mu.RUnlock()
	if g.revoked {
		return domain.ErrReadRevoked
	}
	return nil
}

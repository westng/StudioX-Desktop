package media

import (
	"context"
	"net/url"
	"testing"
	"time"

	"github.com/westng/StudioX-Desktop/internal/cache"
	"github.com/westng/StudioX-Desktop/internal/catalog"
	"github.com/westng/StudioX-Desktop/internal/domain"
)

type allowAll struct{}

func (allowAll) Authorize(domain.AuthorizedFile) error { return nil }

type fakeLease struct {
	lease domain.ReadLease
	calls int
}

func (f *fakeLease) Acquire(context.Context, domain.AuthorizedFile) (domain.ReadLease, error) {
	f.calls++
	return f.lease, nil
}

type fakeSource struct {
	data   []byte
	ranges int
}

func (f *fakeSource) Head(context.Context, domain.ReadLease) (domain.MediaSourceMetadata, error) {
	return domain.MediaSourceMetadata{SizeBytes: int64(len(f.data)), SupportsRanges: true, ETag: "\"v1\""}, nil
}
func (f *fakeSource) Range(_ context.Context, _ domain.ReadLease, _ domain.MediaSourceMetadata, offset int64, length int) ([]byte, error) {
	f.ranges++
	return append([]byte(nil), f.data[offset:offset+int64(length)]...), nil
}
func testFile() domain.AuthorizedFile {
	binding, _ := domain.NewAuthorizedListEntryReadBinding("m", "v", 6, "d")
	return domain.AuthorizedFile{SubjectID: "u", MaterialID: "m", VersionID: "v", CatalogGeneration: 1, RelativePath: "clip.mp4", SizeBytes: 6, ContentDigest: "d", ReadBinding: binding}
}

func testCandidate() catalog.Candidate {
	file := testFile()
	return catalog.Candidate{SubjectID: file.SubjectID, MaterialID: file.MaterialID, VersionID: file.VersionID, RelativePath: file.RelativePath, SizeBytes: file.SizeBytes, HasSizeBytes: true, ContentDigest: file.ContentDigest, ReadBinding: file.ReadBinding}
}

func testLease(u *url.URL, expires time.Time) domain.ReadLease {
	file := testFile()
	return domain.ReadLease{SubjectID: file.SubjectID, CatalogGeneration: file.CatalogGeneration, MaterialID: file.MaterialID, VersionID: file.VersionID, SizeBytes: file.SizeBytes, ContentDigest: file.ContentDigest, ReadBinding: file.ReadBinding, ReadURL: u, ExpiresAt: expires}
}
func TestReaderUsesBoundedCacheAfterAuthorizedLease(t *testing.T) {
	u, _ := url.Parse("https://media.example/clip")
	lease := &fakeLease{lease: testLease(u, time.Now().Add(time.Minute))}
	source := &fakeSource{data: []byte("abcdef")}
	c, _ := cache.NewMemory(8)
	r, err := NewReader(lease, source, c, allowAll{}, 3)
	if err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 4)
	n, err := r.ReadAt(context.Background(), testFile(), 1, buf)
	if err != nil || n != 4 || string(buf) != "bcde" {
		t.Fatalf("read = %d %q %v", n, buf, err)
	}
	before := source.ranges
	n, err = r.ReadAt(context.Background(), testFile(), 1, buf)
	if err != nil || n != 4 || source.ranges != before {
		t.Fatalf("cached read = %d %q %v, ranges %d -> %d", n, buf, err, before, source.ranges)
	}
	if lease.calls != 2 {
		t.Fatalf("each read must re-authorize before cache access, calls=%d", lease.calls)
	}
}
func TestReaderRejectsExpiredLeaseBeforeCache(t *testing.T) {
	u, _ := url.Parse("https://media.example/clip")
	lease := &fakeLease{lease: testLease(u, time.Now().Add(-time.Second))}
	c, _ := cache.NewMemory(8)
	r, _ := NewReader(lease, &fakeSource{data: []byte("abcdef")}, c, allowAll{}, 3)
	if _, err := r.ReadAt(context.Background(), testFile(), 0, make([]byte, 1)); err != domain.ErrLeaseExpired {
		t.Fatalf("err = %v", err)
	}
}

func TestReaderRejectsOldGenerationEvenWhenBlockIsCached(t *testing.T) {
	u, _ := url.Parse("https://media.example/clip")
	lease := &fakeLease{lease: testLease(u, time.Now().Add(time.Minute))}
	source := &fakeSource{data: []byte("abcdef")}
	blocks, _ := cache.NewMemory(16)
	store := catalog.NewStore()
	first := catalog.Build("u", 1, []catalog.Candidate{testCandidate()})
	if !store.Publish(first) {
		t.Fatal("initial catalog was not published")
	}
	reader, err := NewReader(lease, source, blocks, store, 3)
	if err != nil {
		t.Fatal(err)
	}
	oldFile := first.Files[0]
	if _, err := reader.ReadAt(context.Background(), oldFile, 0, make([]byte, 3)); err != nil {
		t.Fatalf("initial read failed: %v", err)
	}
	rangesBefore := source.ranges
	second := catalog.Build("u", 2, []catalog.Candidate{testCandidate()})
	if !store.Publish(second) {
		t.Fatal("replacement catalog was not published")
	}
	if _, err := reader.ReadAt(context.Background(), oldFile, 0, make([]byte, 3)); err != domain.ErrCatalogAuthorization {
		t.Fatalf("old generation read error = %v", err)
	}
	if source.ranges != rangesBefore {
		t.Fatalf("old generation reached media source: ranges %d -> %d", rangesBefore, source.ranges)
	}
}

func TestReaderRejectsFileOutsideCurrentCatalogBeforeLeaseOrCache(t *testing.T) {
	u, _ := url.Parse("https://media.example/clip")
	leases := &fakeLease{lease: testLease(u, time.Now().Add(time.Minute))}
	source := &fakeSource{data: []byte("abcdef")}
	blocks, _ := cache.NewMemory(16)
	store := catalog.NewStore()
	snapshot := catalog.Build("u", 4, []catalog.Candidate{testCandidate()})
	if !store.Publish(snapshot) {
		t.Fatal("catalog was not published")
	}
	reader, err := NewReader(leases, source, blocks, store, 3)
	if err != nil {
		t.Fatal(err)
	}
	outside := snapshot.Files[0]
	outside.MaterialID = "other"
	buffer := make([]byte, 3)
	if _, err := reader.ReadAt(context.Background(), outside, 0, buffer); err != domain.ErrCatalogAuthorization {
		t.Fatalf("out-of-catalog file read error = %v", err)
	}
	if leases.calls != 0 || source.ranges != 0 || string(buffer) != "\x00\x00\x00" {
		t.Fatalf("unauthorized request had side effects: leases=%d ranges=%d buffer=%q", leases.calls, source.ranges, buffer)
	}
}

package syncer

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/westng/StudioX-Desktop/internal/catalog"
	"github.com/westng/StudioX-Desktop/internal/cloud"
	"github.com/westng/StudioX-Desktop/internal/domain"
)

type fakeCloud struct {
	sessions   []cloud.Session
	materials  []cloud.Material
	listErr    error
	sessionErr error
	query      cloud.ListQuery
	listCalls  int
}

func (f *fakeCloud) CurrentUser(context.Context) (cloud.Session, error) {
	if f.sessionErr != nil {
		return cloud.Session{}, f.sessionErr
	}
	if len(f.sessions) == 0 {
		return cloud.Session{SubjectID: "editor-1"}, nil
	}
	index := len(f.sessions) - 1
	if f.listCalls == 0 && len(f.sessions) > 1 {
		index = 0
	}
	return f.sessions[index], nil
}

func (f *fakeCloud) ListAllMaterials(_ context.Context, query cloud.ListQuery) ([]cloud.Material, error) {
	f.listCalls++
	f.query = query
	if f.listErr != nil {
		return nil, f.listErr
	}
	return append([]cloud.Material(nil), f.materials...), nil
}

func TestSyncPublishesCompleteUnfilteredCatalog(t *testing.T) {
	client := &fakeCloud{
		sessions: []cloud.Session{{SubjectID: "editor-1"}, {SubjectID: "editor-1"}},
		materials: []cloud.Material{{
			ID: "42", VersionID: "v7", RelativePath: "素材/剪辑 A.mov", SizeBytes: 2048, HasSizeBytes: true,
			ContentDigest: "sha256:abc",
		}},
	}
	store := catalog.NewStore()
	synchronizer, err := New(client, store)
	if err != nil {
		t.Fatal(err)
	}

	snapshot, err := synchronizer.Sync(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.SubjectID != "editor-1" || snapshot.Generation != 1 || len(snapshot.Files) != 1 {
		t.Fatalf("unexpected published catalog: %#v", snapshot)
	}
	if !reflect.DeepEqual(client.query, cloud.ListQuery{}) {
		t.Fatalf("catalog sync used a filtered listing: %#v", client.query)
	}
	if err := store.Authorize(snapshot.Files[0]); err != nil {
		t.Fatalf("published file was not authorized: %v", err)
	}
	if !snapshot.Files[0].ReadBinding.Valid() || !strings.HasPrefix(snapshot.Files[0].ReadBinding.ValueForExchange(), "authorized-list-entry:v1:") {
		t.Fatal("missing Cloud binding did not use the authorized-list fallback")
	}
}

func TestSyncRejectsDuplicateReadBindings(t *testing.T) {
	client := &fakeCloud{materials: []cloud.Material{
		{ID: "1", VersionID: "v1", RelativePath: "one.mov", SizeBytes: 10, HasSizeBytes: true, ContentDigest: "d", ReadBinding: "shared", HasReadBinding: true},
		{ID: "2", VersionID: "v1", RelativePath: "two.mov", SizeBytes: 10, HasSizeBytes: true, ContentDigest: "d", ReadBinding: "shared", HasReadBinding: true},
	}}
	store := catalog.NewStore()
	synchronizer, err := New(client, store)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := synchronizer.Sync(context.Background()); !errors.Is(err, ErrInvalidCatalog) {
		t.Fatalf("error = %v, want ErrInvalidCatalog", err)
	}
}

func TestSyncFailureRevokesPreviouslyAuthorizedCatalog(t *testing.T) {
	store := catalog.NewStore()
	old := catalog.Build("editor-1", 7, []catalog.Candidate{{
		SubjectID: "editor-1", MaterialID: "42", VersionID: "v6", RelativePath: "clip.mov",
		SizeBytes: 100, HasSizeBytes: true, ContentDigest: "sha256:old",
	}})
	if !store.ReplaceAccount(old) {
		t.Fatal("could not set up previous authorized catalog")
	}
	client := &fakeCloud{listErr: errors.New("page fetch failed")}
	synchronizer, err := New(client, store)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := synchronizer.Sync(context.Background()); err == nil {
		t.Fatal("sync succeeded despite a listing failure")
	}
	current := store.Current()
	if !current.IsReady() || current.Generation <= old.Generation || len(current.Files) != 0 {
		t.Fatalf("failed sync did not publish a deny-all catalog: %#v", current)
	}
	if err := store.Authorize(old.Files[0]); !errors.Is(err, domain.ErrCatalogAuthorization) {
		t.Fatalf("old file remained authorized: %v", err)
	}
}

func TestRevokePublishesDenyAllGeneration(t *testing.T) {
	store := catalog.NewStore()
	initial := catalog.Build("editor-1", 4, []catalog.Candidate{{
		SubjectID: "editor-1", MaterialID: "42", VersionID: "v6", RelativePath: "clip.mov",
		SizeBytes: 100, HasSizeBytes: true, ContentDigest: "sha256:old",
	}})
	if !store.ReplaceAccount(initial) {
		t.Fatal("could not set up authorized catalog")
	}
	synchronizer, err := New(&fakeCloud{}, store)
	if err != nil {
		t.Fatal(err)
	}

	synchronizer.Revoke()
	current := store.Current()
	if !current.IsReady() || current.Generation <= initial.Generation || len(current.Files) != 0 {
		t.Fatalf("revoke did not publish a deny-all generation: %#v", current)
	}
	if err := store.Authorize(initial.Files[0]); !errors.Is(err, domain.ErrCatalogAuthorization) {
		t.Fatalf("old file remained authorized after revoke: %v", err)
	}
}

func TestSyncRejectsInvalidMaterialAndRevokesOldCatalog(t *testing.T) {
	store := catalog.NewStore()
	old := catalog.Build("editor-1", 4, []catalog.Candidate{{
		SubjectID: "editor-1", MaterialID: "old", VersionID: "v1", RelativePath: "old.mov",
		SizeBytes: 100, HasSizeBytes: true, ContentDigest: "sha256:old",
	}})
	if !store.ReplaceAccount(old) {
		t.Fatal("could not set up previous authorized catalog")
	}
	client := &fakeCloud{materials: []cloud.Material{{
		ID: "new", VersionID: "v1", RelativePath: "../escape.mov", SizeBytes: 10, HasSizeBytes: true, ContentDigest: "sha256:new",
	}}}
	synchronizer, err := New(client, store)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := synchronizer.Sync(context.Background()); !errors.Is(err, ErrInvalidCatalog) {
		t.Fatalf("error = %v, want ErrInvalidCatalog", err)
	}
	if len(store.Current().Files) != 0 {
		t.Fatal("invalid listing left the previous catalog authorized")
	}
	if err := store.Authorize(old.Files[0]); !errors.Is(err, domain.ErrCatalogAuthorization) {
		t.Fatalf("old file remained authorized: %v", err)
	}
}

func TestSyncRevokesCatalogWhenSessionChangesDuringListing(t *testing.T) {
	store := catalog.NewStore()
	old := catalog.Build("editor-1", 2, []catalog.Candidate{{
		SubjectID: "editor-1", MaterialID: "42", VersionID: "v1", RelativePath: "clip.mov",
		SizeBytes: 100, HasSizeBytes: true, ContentDigest: "sha256:old",
	}})
	if !store.ReplaceAccount(old) {
		t.Fatal("could not set up previous authorized catalog")
	}
	client := &fakeCloud{
		sessions:  []cloud.Session{{SubjectID: "editor-1"}, {SubjectID: "editor-2"}},
		materials: []cloud.Material{{ID: "42", VersionID: "v2", RelativePath: "clip.mov", SizeBytes: 100, HasSizeBytes: true, ContentDigest: "sha256:new"}},
	}
	synchronizer, err := New(client, store)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := synchronizer.Sync(context.Background()); !errors.Is(err, ErrSessionChanged) {
		t.Fatalf("error = %v, want ErrSessionChanged", err)
	}
	if len(store.Current().Files) != 0 {
		t.Fatal("session change left the previous catalog authorized")
	}
}

func TestSyncCancellationRevokesCatalog(t *testing.T) {
	store := catalog.NewStore()
	old := catalog.Build("editor-1", 2, []catalog.Candidate{{
		SubjectID: "editor-1", MaterialID: "42", VersionID: "v1", RelativePath: "clip.mov",
		SizeBytes: 100, HasSizeBytes: true, ContentDigest: "sha256:old",
	}})
	if !store.ReplaceAccount(old) {
		t.Fatal("could not set up previous authorized catalog")
	}
	client := &blockingCloud{started: make(chan struct{})}
	synchronizer, err := New(client, store)
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, err := synchronizer.Sync(ctx)
		done <- err
	}()
	<-client.started
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
	if len(store.Current().Files) != 0 {
		t.Fatal("canceled sync left the previous catalog authorized")
	}
}

type blockingCloud struct {
	started chan struct{}
}

func (f *blockingCloud) CurrentUser(context.Context) (cloud.Session, error) {
	return cloud.Session{SubjectID: "editor-1"}, nil
}

func (f *blockingCloud) ListAllMaterials(ctx context.Context, _ cloud.ListQuery) ([]cloud.Material, error) {
	close(f.started)
	<-ctx.Done()
	return nil, ctx.Err()
}

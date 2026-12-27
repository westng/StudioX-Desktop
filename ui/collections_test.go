package ui

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"time"

	mygoui "github.com/egoist/mygo/ui"
)

type fakeCollectionService struct {
	fakeService
	detail func(context.Context, string) (CollectionDetail, error)
}

func (f fakeCollectionService) LoadCollectionDetail(ctx context.Context, collectionID string) (CollectionDetail, error) {
	if f.detail != nil {
		return f.detail(ctx, collectionID)
	}
	return CollectionDetail{}, nil
}

func TestCollectionsTwoColumnSelectionAndFiltering(t *testing.T) {
	svc := fakeCollectionService{
		fakeService: fakeService{
			collections: func(context.Context) ([]Collection, error) {
				return []Collection{
					{ID: "91", Name: "春季宣传片", Description: "主镜头合集", ItemCount: 2, UpdatedAt: "2026-12-10 18:20:00"},
					{ID: "92", Name: "达人切片", Description: "抖音投放素材", ItemCount: 1, UpdatedAt: "2026-12-09 09:00:00"},
				}, nil
			},
		},
		detail: func(_ context.Context, collectionID string) (CollectionDetail, error) {
			if collectionID == "91" {
				return CollectionDetail{
					Collection: Collection{ID: "91", Name: "春季宣传片", Description: "主镜头合集", ItemCount: 2},
					Items: []CollectionItem{
						{ID: "1", ResourceID: "5001", Name: "opening.mp4", RelativePath: "spring/opening.mp4", Status: "available", SizeBytes: 2048, Category: "宣传片 / 主镜头"},
						{ID: "2", ResourceID: "5002", Name: "cutaway.mov", RelativePath: "spring/cutaway.mov", Status: "missing", Missing: true},
					},
				}, nil
			}
			return CollectionDetail{}, errors.New("not found")
		},
	}
	app := NewApp(svc)
	app.signedIn.Set(true)

	app.openCollectionsPage()
	if app.selectedPage.Peek() != PageCollections {
		t.Fatalf("expected PageCollections, got %v", app.selectedPage.Peek())
	}
	if app.selectedCollectionID.Peek() != "" {
		t.Fatalf("expected no collection selected initially, got %q", app.selectedCollectionID.Peek())
	}

	outcome, err := app.fetchCollections(context.Background(), app.collectionsRequest.Peek())
	if err != nil {
		t.Fatal(err)
	}
	app.applyCollectionsOutcome(outcome)

	if got := len(app.filteredCollections()); got != 2 {
		t.Fatalf("expected 2 collections, got %d", got)
	}
	app.collectionsKeyword.Set("达人")
	if filtered := app.filteredCollections(); len(filtered) != 1 || filtered[0].ID != "92" {
		t.Fatalf("unexpected filtered collections: %+v", filtered)
	}
	app.collectionsKeyword.Set("")

	app.selectCollection(Collection{ID: "91", Name: "春季宣传片", ItemCount: 2})
	req := app.collectionDetailReq.Peek()
	if req.CollectionID != "91" || req.Sequence == 0 {
		t.Fatalf("expected detail request for collection 91, got %+v", req)
	}
	detailOutcome, err := app.fetchCollectionDetail(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	app.applyCollectionDetailOutcome(detailOutcome)

	items := app.filteredCollectionItems()
	if len(items) != 2 {
		t.Fatalf("expected 2 collection items, got %d", len(items))
	}
	if countCollectionVideoItems(items) != 2 {
		t.Fatalf("expected 2 video items, got %d", countCollectionVideoItems(items))
	}
	if countDownloadableCollectionItems(items) != 1 {
		t.Fatalf("expected 1 downloadable item, got %d", countDownloadableCollectionItems(items))
	}

	app.collectionDetailKeyword.Set("opening")
	if filtered := app.filteredCollectionItems(); len(filtered) != 1 || filtered[0].ResourceID != "5001" {
		t.Fatalf("unexpected filtered collection videos: %+v", filtered)
	}

	// Stale detail outcome for another collection must be ignored.
	app.applyCollectionDetailOutcome(collectionDetailOutcome{
		Sequence:     req.Sequence + 1,
		CollectionID: "92",
		Error:        "stale error",
	})
	if app.collectionDetailError.Peek() != "" {
		t.Fatalf("stale detail error overwrote active collection: %q", app.collectionDetailError.Peek())
	}

	// Download active collection skips missing item and triggers single download for the 1 valid item.
	app.downloadActiveCollectionArchive()
	downloadReq := app.downloadRequest.Peek()
	if downloadReq.MaterialIDs != "5001" || downloadReq.IsArchive {
		t.Fatalf("expected single download for non-missing item 5001, got %+v", downloadReq)
	}

	// A stale list must not clear an active selection or finish a newer refresh.
	app.refreshCollections()
	app.applyCollectionsOutcome(collectionsOutcome{Sequence: outcome.Sequence, Empty: true})
	if app.selectedCollectionID.Peek() != "91" || !app.collectionsLoading.Peek() {
		t.Fatal("stale list overwrote current selection")
	}
	app.applyCollectionsOutcome(collectionsOutcome{
		Sequence: app.collectionsRequest.Peek().Sequence,
		Items:    &collectionListSnapshot{Items: []Collection{{ID: "92", Name: "达人切片", ItemCount: 1}}},
		Empty:    false,
	})
	if app.selectedCollectionID.Peek() != "" || app.collectionDetail.Peek() != nil {
		t.Fatalf("expected selection cleared when collection removed, got id=%q detail=%+v", app.selectedCollectionID.Peek(), app.collectionDetail.Peek())
	}
}

func TestResetCollectionsStateClearsSelectionAndDetail(t *testing.T) {
	app := NewApp(fakeCollectionService{})
	app.collectionsItems.Set(&collectionListSnapshot{Items: []Collection{{ID: "91", Name: "A"}}})
	app.selectedCollectionID.Set("91")
	app.collectionDetail.Set(&collectionDetailSnapshot{Collection: Collection{ID: "91", Name: "A"}})
	app.collectionsKeyword.Set("A")
	app.collectionDetailKeyword.Set("clip")

	app.resetCollectionsState()
	if app.collectionsItems.Peek() != nil ||
		app.selectedCollectionID.Peek() != "" ||
		app.collectionDetail.Peek() != nil ||
		app.collectionsKeyword.Peek() != "" ||
		app.collectionDetailKeyword.Peek() != "" ||
		!app.collectionsEmpty.Peek() {
		t.Fatalf("collections state was not fully reset")
	}
}

func (fakeCollectionService) ListSharedCollections(context.Context) ([]Collection, error) {
	return []Collection{{ID: "31", Name: "共享"}}, nil
}

func TestSwitchCollectionScopeAndShareSelection(t *testing.T) {
	app := NewApp(fakeCollectionService{})
	app.signedIn.Set(true)
	app.openCollectionsPage()
	old := app.collectionsRequest.Peek()
	app.selectedCollectionID.Set("91")
	detail := &CollectionDetail{Collection: Collection{ID: "91"}, CanShare: true, SharedUsers: []CollectionUser{{ID: 7}, {ID: 8}}}
	app.collectionDetail.Set(detail)
	app.showCollectionShare()
	form := app.collectionShare
	form.toggle(CollectionUser{ID: 7})
	form.keyword.Set("user")
	form.search()
	form.toggle(CollectionUser{ID: 9})
	app.submitCollectionShare()
	req := form.save.Peek()
	if req == nil || req.id != "91" || !slices.Equal(req.original, []int64{7, 8}) || !slices.Equal(req.selected, []int64{8, 9}) {
		t.Fatal("incorrect replacement after search")
	}
	form.toggle(CollectionUser{ID: 8})
	app.submitCollectionShare()
	if form.save.Peek() != req || len(form.selected.Peek().users) != 2 {
		t.Fatal("edited pending save")
	}
	app.resetCollectionsState()
	app.switchCollectionScope(true)
	outcome, err := app.fetchCollections(context.Background(), app.collectionsRequest.Peek())
	if err != nil {
		t.Fatal(err)
	}
	app.applyCollectionsOutcome(outcome)
	app.applyCollectionsOutcome(collectionsOutcome{Sequence: old.Sequence, Empty: true})
	if list := app.filteredCollections(); len(list) != 1 || list[0].ID != "31" || app.selectedCollectionID.Peek() != "" || form.save.Peek() != nil {
		t.Fatal("stale scope or share state")
	}
	app.selectedCollectionID.Set("91")
	app.collectionDetail.Set(detail)
	app.showCollectionShare()
	if form.open.Peek() {
		t.Fatal("allowed editing from shared scope")
	}
}

func TestCollectionCreationSnapshotsSelectionAndClassifiesErrors(t *testing.T) {
	app := NewApp(fakeCollectionService{})
	app.signedIn.Set(true)
	app.materialsItems.Set(&materialListSnapshot{Items: []Material{{ID: "7"}, {ID: "9"}}})
	app.selectedMaterialIDs.Set("7,9")
	app.showCollectionForm()
	app.submitCollection()
	f := app.collectionForm
	if f.request.Peek() != nil || f.message.Peek() == "" {
		t.Fatal("blank name accepted")
	}
	app.clearMaterialSelection()
	f.name.Set(" 剪辑 ")
	app.submitCollection()
	req := f.request.Peek()
	app.submitCollection()
	if req == nil || req != f.request.Peek() || req.name != "剪辑" || !slices.Equal(req.ids, []string{"7", "9"}) {
		t.Fatal("selection or request changed")
	}
	result, err := app.createCollection(context.Background(), req)
	if err != nil || result.message != "当前账号无权将所选素材加入合集。" {
		t.Fatal("permission error not classified")
	}
}

func (fakeCollectionService) CreateCollection(context.Context, string, []string) (Collection, error) {
	return Collection{}, classifiedTestError{code: "forbidden"}
}

func TestPreviewNavigationStaysInFilteredCollection(t *testing.T) {
	app := NewApp(fakeCollectionService{})
	app.openCollectionsPage()
	app.selectedCollectionID.Set("91")
	app.materialsItems.Set(&materialListSnapshot{Items: []Material{{ID: "1"}, {ID: "99"}}})
	app.collectionDetail.Set(&CollectionDetail{Collection: Collection{ID: "91"}, Items: []CollectionItem{
		{ResourceID: "1", Name: "clip-a.mp4"}, {ResourceID: "2", Name: "clip-b.mov", Missing: true}, {ResourceID: "3", Name: "other.mp4"}, {ResourceID: "4", Name: "clip-c.mov"},
	}})
	app.collectionDetailKeyword.Set("clip")
	app.openMaterialPreview(Material{ID: "1", Name: "clip-a.mp4"})
	app.stepMaterialPreview(1)
	if app.previewMaterial.Peek().ID != "4" {
		t.Fatal("preview navigation left the filtered collection")
	}
	app.stepMaterialPreview(-1)
	if app.previewMaterial.Peek().ID != "1" {
		t.Fatal("backward preview failed")
	}
}

func TestCollectionDragIncludesFilteredOutItemsAndSkipsMissing(t *testing.T) {
	root := t.TempDir()
	svc := &dragPathFakeService{result: MaterialDragResult{Paths: []string{filepath.Join(root, "a.mp4"), filepath.Join(root, "b.mov")}}}
	app := NewApp(svc)
	app.signedIn.Set(true)
	app.selectedCollectionID.Set("91")
	app.collectionDetailKeyword.Set("a.mp4")
	app.collectionDetail.Set(&CollectionDetail{Collection: Collection{ID: "91"}, Items: []CollectionItem{
		{ResourceID: "1", Name: "a.mp4"}, {ResourceID: "2", Name: "b.mov"}, {ResourceID: "3", Missing: true},
	}})
	paths, err := app.dragActiveCollection().Files()
	if err != nil || !slices.Equal(paths, svc.result.Paths) || !slices.Equal(svc.ids, []string{"1", "2"}) || app.dragNotice.Peek() == "" {
		t.Fatal("unexpected collection drag")
	}
}

type collectionEditorFixture struct {
	fakeCollectionService
	saved chan []int64
}

func (collectionEditorFixture) CollectionShareableUsers(context.Context, string) ([]CollectionUser, error) {
	return []CollectionUser{{ID: 9, Nickname: "小李"}}, nil
}

func (s collectionEditorFixture) ShareCollection(_ context.Context, id string, original, selected []int64) error {
	if id != "91" || !slices.Equal(original, []int64{7}) {
		return errors.New("unexpected initial selection")
	}
	s.saved <- selected
	return nil
}

func (collectionEditorFixture) CreateCollection(_ context.Context, name string, ids []string) (Collection, error) {
	if name != "剪辑" || !slices.Equal(ids, []string{"7"}) {
		return Collection{}, errors.New("unexpected creation")
	}
	return Collection{ID: "91", Name: name, ItemCount: 1}, nil
}

func TestCollectionCreateAndShareDialogs(t *testing.T) {
	collection := Collection{ID: "91", Name: "剪辑", ItemCount: 1}
	svc := collectionEditorFixture{saved: make(chan []int64, 1)}
	svc.collections = func(context.Context) ([]Collection, error) { return []Collection{collection}, nil }
	svc.detail = func(context.Context, string) (CollectionDetail, error) {
		return CollectionDetail{Collection: collection, CanShare: true, SharedUsers: []CollectionUser{{ID: 7, Nickname: "小张"}}}, nil
	}
	app := NewApp(svc)
	app.signedIn.Set(true)
	app.account.Set(Account{ID: "1"})
	tester := mygoui.NewTesterWith(app.View, 1360, 860, mygoui.TesterOptions{Dark: true})
	defer tester.Close()
	tester.Frame()
	click := func(label string) {
		t.Helper()
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			tester.Frame()
			if _, ok := tester.Find(label); ok {
				if err := tester.Click(label); err != nil {
					t.Fatal(err)
				}
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		t.Fatalf("missing control %q", label)
	}
	app.materialsItems.Set(&materialListSnapshot{Items: []Material{{ID: "7", Name: "clip.mp4"}}})
	app.selectedMaterialIDs.Set("7")
	app.showCollectionForm()
	app.collectionForm.name.Set("剪辑")
	click("创建合集")
	click("管理合集分享")
	click("添加小李")
	click("保存分享")
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && app.collectionShare.open.Peek() {
		tester.Frame()
		time.Sleep(5 * time.Millisecond)
	}
	select {
	case saved := <-svc.saved:
		if !slices.Equal(saved, []int64{7, 9}) || app.collectionShare.open.Peek() {
			t.Fatal("recipient selection not confirmed")
		}
	default:
		t.Fatal("sharing was not submitted")
	}
	click("分享给我")
	tester.Frame()
	if !app.collectionsRequest.Peek().Shared || app.selectedCollectionID.Peek() != "" {
		t.Fatal("scope switch did not clear selection")
	}
}

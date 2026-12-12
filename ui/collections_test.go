package ui

import (
	"context"
	"errors"
	"testing"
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

	// Refreshing collections without ID 91 clears active selection.
	app.applyCollectionsOutcome(collectionsOutcome{
		Sequence: 99,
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

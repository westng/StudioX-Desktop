package ui

import "testing"

func TestMaterialCardTagLabelsAndOwnerHelpers(t *testing.T) {
	item := Material{
		ID:       "1",
		Name:     "demo.mov",
		Tags:     []string{"产品名称/血管弹力素", "素材渠道/抖音官旗", "素材方向/明星素材", "产品名称/血管弹力素"},
		Category: "产品名称/血管弹力素 / 素材渠道/抖音官旗",
	}
	tags := materialCardTagLabels(item)
	if len(tags) != 3 || tags[0] != "血管弹力素" || tags[1] != "抖音官旗" || tags[2] != "明星素材" {
		t.Fatalf("unexpected short tags: %+v", tags)
	}

	fallback := materialCardTagLabels(Material{Category: "项目/宣传片 / 镜头/主镜头"})
	if len(fallback) != 2 || fallback[0] != "宣传片" || fallback[1] != "主镜头" {
		t.Fatalf("unexpected category fallback tags: %+v", fallback)
	}

	if got := ownerAvatarInitial("剪辑师A"); got != "剪" {
		t.Fatalf("unexpected CJK avatar initial: %q", got)
	}
	if got := ownerAvatarInitial("alex"); got != "A" {
		t.Fatalf("unexpected ASCII avatar initial: %q", got)
	}
	if got := formatCardUploadTime("2024-05-08 09:30:00"); got != "2024-05-08" {
		t.Fatalf("unexpected past year date format: %q", got)
	}
}

func TestCollectionItemToMaterialPreservesCardMetadata(t *testing.T) {
	item := CollectionItem{
		ID:               "10",
		ResourceID:       "500",
		Name:             "clip.mov",
		RelativePath:     "spring/clip.mov",
		Status:           "available",
		SizeBytes:        4096,
		Category:         "产品/血管弹力素",
		Tags:             []string{"产品/血管弹力素"},
		OwnerLabel:       "剪辑师B",
		UploadTime:       "2026-12-09 10:00:00",
		DownloadCount:    12,
		HasDownloadCount: true,
	}
	material := item.ToMaterial()
	if material.ID != "500" || material.OwnerLabel != "剪辑师B" || material.UploadTime != "2026-12-09 10:00:00" || material.DownloadCount != 12 || !material.HasDownloadCount || len(material.Tags) != 1 {
		t.Fatalf("ToMaterial dropped metadata: %+v", material)
	}
}

func TestBuildMediaCardItemsFromMaterialsAssignsPosterBudget(t *testing.T) {
	items := []Material{
		{ID: "1", Name: "clip-1.mp4", RelativePath: "a/clip-1.mp4"},
		{ID: "2", Name: "script.pdf", RelativePath: "a/script.pdf"},
		{ID: "3", Name: "still.png", RelativePath: "a/still.png"},
		{ID: "4", Name: "clip-2.mov", RelativePath: "a/clip-2.mov"},
	}

	cards := buildMediaCardItemsFromMaterials(items, 2)
	if len(cards) != 4 {
		t.Fatalf("expected 4 cards, got %d", len(cards))
	}
	if cards[0].Position != 0 || cards[1].Position != -1 || cards[2].Position != 1 || cards[3].Position != -1 {
		t.Fatalf("unexpected poster positions: [%d, %d, %d, %d]", cards[0].Position, cards[1].Position, cards[2].Position, cards[3].Position)
	}
	if cards[0].Key != "1" || cards[0].Material.ID != "1" {
		t.Fatalf("unexpected card projection: %+v", cards[0])
	}
}

func TestBuildMediaCardItemsFromCollectionSkipsMissingPosterBudget(t *testing.T) {
	items := []CollectionItem{
		{ID: "1001", ResourceID: "5001", Name: "missing.mp4", RelativePath: "c/missing.mp4", Missing: true},
		{ID: "1002", ResourceID: "5002", Name: "valid.mp4", RelativePath: "c/valid.mp4", UploadTime: "2026-12-10 10:00:00"},
		{ID: "1003", ResourceID: "5003", Name: "notes.txt", RelativePath: "c/notes.txt"},
	}

	cards := buildMediaCardItemsFromCollection(items, 2)
	if len(cards) != 3 {
		t.Fatalf("expected 3 cards, got %d", len(cards))
	}
	if cards[0].Position != -1 || !cards[0].Missing {
		t.Fatalf("missing item should not consume poster budget: %+v", cards[0])
	}
	if cards[1].Key != "1002" || cards[1].Material.ID != "5002" || cards[1].Position != 0 || cards[1].UploadTime != "2026-12-10 10:00:00" {
		t.Fatalf("unexpected valid collection card: %+v", cards[1])
	}
	if cards[2].Position != -1 {
		t.Fatalf("non-media item should not consume poster budget: %+v", cards[2])
	}
}

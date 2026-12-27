package ui

import (
	"context"
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
)

const (
	collectionsListPaneWidth   = 292
	collectionsListPaneCompact = 236
)

type collectionDetailProvider interface {
	LoadCollectionDetail(ctx context.Context, collectionID string) (CollectionDetail, error)
}

type CollectionItem struct {
	LoadPoster       func(context.Context) ([]byte, error) `json:"-"`
	ID               string
	ResourceID       string
	Name             string
	RelativePath     string
	Status           string
	SizeBytes        int64
	Category         string
	Tags             []string
	OwnerLabel       string
	UploadTime       string
	DownloadCount    int
	HasDownloadCount bool
	Missing          bool
}

func (item CollectionItem) MaterialID() string {
	if id := strings.TrimSpace(item.ResourceID); id != "" {
		return id
	}
	return strings.TrimSpace(item.ID)
}

func (item CollectionItem) ToMaterial() Material {
	return Material{
		LoadPoster:       item.LoadPoster,
		ID:               item.MaterialID(),
		Name:             item.Name,
		Category:         item.Category,
		Tags:             append([]string(nil), item.Tags...),
		Status:           item.Status,
		RelativePath:     item.RelativePath,
		SizeBytes:        item.SizeBytes,
		OwnerLabel:       item.OwnerLabel,
		UploadTime:       item.UploadTime,
		DownloadCount:    item.DownloadCount,
		HasDownloadCount: item.HasDownloadCount,
	}
}

type sharedCollectionProvider interface {
	ListSharedCollections(context.Context) ([]Collection, error)
}

type collectionListRequest struct {
	Sequence uint64
	Shared   bool
}

type CollectionDetail struct {
	CanShare    bool
	SharedUsers []CollectionUser
	Collection  Collection
	Items       []CollectionItem
}

type collectionListSnapshot struct {
	Items []Collection
}

type collectionDetailSnapshot = CollectionDetail

type collectionDetailRequest struct {
	Sequence     uint64
	CollectionID string
}

type collectionDetailOutcome struct {
	Sequence     uint64
	CollectionID string
	Detail       *collectionDetailSnapshot
	Error        string
}

func (a *App) switchCollectionScope(shared bool) {
	if shared == a.collectionsRequest.Peek().Shared {
		return
	}
	a.closeMaterialPreview()
	a.resetCollectionsState()
	a.requestCollections(shared)
}

func (a *App) refreshCollections() {
	a.requestCollections(a.collectionsRequest.Peek().Shared)
}

func (a *App) requestCollections(shared bool) {
	if !a.ServiceAvailable() {
		a.collectionsLoading.Set(false)
		a.collectionsEmpty.Set(true)
		a.collectionsError.Set("")
		a.collectionsItems.Set(nil)
		return
	}
	a.collectionsLoading.Set(true)
	a.collectionsError.Set("")
	a.sequence++
	a.collectionsRequest.Set(collectionListRequest{Sequence: a.sequence, Shared: shared})
}

func (a *App) selectCollection(collection Collection) {
	id := strings.TrimSpace(collection.ID)
	if id == "" {
		return
	}
	if a.selectedCollectionID.Peek() != id {
		a.closeMaterialPreview()
		a.selectedCollectionID.Set(id)
		a.collectionDetailKeyword.Set("")
		a.collectionDetail.Set(nil)
		a.collectionDetailError.Set("")
	}
	a.loadCollectionDetail(id)
}

func (a *App) refreshSelectedCollectionDetail() {
	id := strings.TrimSpace(a.selectedCollectionID.Peek())
	if id == "" {
		return
	}
	a.loadCollectionDetail(id)
}

func (a *App) loadCollectionDetail(collectionID string) {
	collectionID = strings.TrimSpace(collectionID)
	if collectionID == "" {
		return
	}
	if !a.ServiceAvailable() {
		a.collectionDetailLoading.Set(false)
		a.collectionDetailError.Set("合集服务未接入")
		return
	}
	a.collectionDetailLoading.Set(true)
	a.collectionDetailError.Set("")
	a.sequence++
	a.collectionDetailReq.Set(collectionDetailRequest{
		Sequence:     a.sequence,
		CollectionID: collectionID,
	})
}

func (a *App) resetCollectionsState() {
	a.collectionForm.reset()
	a.collectionShare.reset()
	a.collectionsRequest.Set(collectionListRequest{})
	a.collectionDetailReq.Set(collectionDetailRequest{})
	a.collectionsLoading.Set(false)
	a.collectionsText.Set("")
	a.collectionsEmpty.Set(true)
	a.collectionsError.Set("")
	a.collectionsItems.Set(nil)
	a.collectionsKeyword.Set("")
	a.selectedCollectionID.Set("")
	a.collectionDetail.Set(nil)
	a.collectionDetailLoading.Set(false)
	a.collectionDetailError.Set("")
	a.collectionDetailKeyword.Set("")
}

func (a *App) applyCollectionsOutcome(result collectionsOutcome) {
	if result.Sequence == 0 || result.Sequence != a.collectionsRequest.Peek().Sequence {
		return
	}
	a.collectionsLoading.Set(false)
	a.collectionsText.Set(result.Text)
	a.collectionsEmpty.Set(result.Empty)
	a.collectionsError.Set(result.Error)
	if result.Error != "" {
		return
	}
	a.collectionsItems.Set(result.Items)
	selectedID := strings.TrimSpace(a.selectedCollectionID.Peek())
	if selectedID == "" {
		return
	}
	if result.Items == nil || !collectionListContains(result.Items.Items, selectedID) {
		if a.selectedPage.Peek() == PageCollections {
			a.closeMaterialPreview()
		}
		a.selectedCollectionID.Set("")
		a.collectionDetail.Set(nil)
		a.collectionDetailLoading.Set(false)
		a.collectionDetailError.Set("")
		a.collectionDetailKeyword.Set("")
		return
	}
	a.loadCollectionDetail(selectedID)
}

func (a *App) fetchCollectionDetail(ctx context.Context, request collectionDetailRequest) (collectionDetailOutcome, error) {
	if request.Sequence == 0 || strings.TrimSpace(request.CollectionID) == "" {
		return collectionDetailOutcome{Sequence: request.Sequence, CollectionID: request.CollectionID}, nil
	}
	if !a.ServiceAvailable() {
		return collectionDetailOutcome{
			Sequence:     request.Sequence,
			CollectionID: request.CollectionID,
			Error:        "合集服务未接入",
		}, nil
	}
	provider, ok := a.service.(collectionDetailProvider)
	if !ok {
		return collectionDetailOutcome{
			Sequence:     request.Sequence,
			CollectionID: request.CollectionID,
			Error:        "当前客户端暂不支持查看合集视频详情。",
		}, nil
	}
	detail, err := provider.LoadCollectionDetail(ctx, request.CollectionID)
	if err != nil {
		return collectionDetailOutcome{
			Sequence:     request.Sequence,
			CollectionID: request.CollectionID,
			Error:        "合集视频加载失败，请检查连接后重试。",
		}, nil
	}
	return collectionDetailOutcome{
		Sequence:     request.Sequence,
		CollectionID: request.CollectionID,
		Detail:       &detail,
	}, nil
}

func (a *App) applyCollectionDetailOutcome(result collectionDetailOutcome) {
	if result.Sequence == 0 {
		return
	}
	if result.Sequence != a.collectionDetailReq.Peek().Sequence || strings.TrimSpace(result.CollectionID) != strings.TrimSpace(a.selectedCollectionID.Peek()) {
		return
	}
	a.collectionDetailLoading.Set(false)
	if result.Error != "" {
		a.collectionDetail.Set(nil)
		a.collectionDetailError.Set(result.Error)
		return
	}
	a.collectionDetailError.Set("")
	a.collectionDetail.Set(result.Detail)
}

func (a *App) filteredCollections() []Collection {
	snapshot := a.collectionsItems.Get()
	if snapshot == nil || len(snapshot.Items) == 0 {
		return nil
	}
	keyword := strings.ToLower(strings.TrimSpace(a.collectionsKeyword.Get()))
	if keyword == "" {
		return snapshot.Items
	}
	matched := make([]Collection, 0, len(snapshot.Items))
	for _, item := range snapshot.Items {
		if strings.Contains(strings.ToLower(item.Name), keyword) ||
			strings.Contains(strings.ToLower(item.Description), keyword) {
			matched = append(matched, item)
		}
	}
	return matched
}

func (a *App) selectedCollectionSummary() (Collection, bool) {
	selectedID := strings.TrimSpace(a.selectedCollectionID.Get())
	if selectedID == "" {
		return Collection{}, false
	}
	if detail := a.collectionDetail.Get(); detail != nil && detail.Collection.ID == selectedID {
		return detail.Collection, true
	}
	if snapshot := a.collectionsItems.Get(); snapshot != nil {
		for _, item := range snapshot.Items {
			if item.ID == selectedID {
				return item, true
			}
		}
	}
	return Collection{ID: selectedID}, true
}

func (a *App) activeCollectionItems() []CollectionItem {
	selectedID := strings.TrimSpace(a.selectedCollectionID.Get())
	detail := a.collectionDetail.Get()
	if detail == nil || detail.Collection.ID != selectedID {
		return nil
	}
	return detail.Items
}

func (a *App) filteredCollectionItems() []CollectionItem {
	items := a.activeCollectionItems()
	if len(items) == 0 {
		return nil
	}
	keyword := strings.ToLower(strings.TrimSpace(a.collectionDetailKeyword.Get()))
	if keyword == "" {
		return items
	}
	matched := make([]CollectionItem, 0, len(items))
	for _, item := range items {
		if strings.Contains(strings.ToLower(item.Name), keyword) ||
			strings.Contains(strings.ToLower(item.RelativePath), keyword) ||
			strings.Contains(strings.ToLower(item.Category), keyword) ||
			strings.Contains(strings.ToLower(item.OwnerLabel), keyword) ||
			strings.Contains(strings.ToLower(strings.Join(item.Tags, " ")), keyword) {
			matched = append(matched, item)
		}
	}
	return matched
}

func (a *App) downloadCollectionItem(item CollectionItem) {
	if item.Missing {
		return
	}
	a.downloadSingleMaterial(item.ToMaterial())
}

func (a *App) dragActiveCollection() transfer.Data {
	if a.collectionDetailLoading.Peek() || a.collectionDetailError.Peek() != "" {
		return transfer.Data{}
	}
	items := a.activeCollectionItems()
	ids := make([]string, 0, len(items))
	for _, item := range items {
		if !item.Missing && item.ResourceID != "" {
			ids = append(ids, item.ResourceID)
		}
	}
	return a.dragFiles(ids, len(items)-len(ids))
}

func (a *App) downloadActiveCollectionArchive() {
	if !a.ServiceAvailable() || !a.signedIn.Peek() || a.downloadBusy.Peek() {
		return
	}
	items := a.activeCollectionItems()
	ids := make([]string, 0, len(items))
	for _, item := range items {
		if item.Missing {
			continue
		}
		if id := item.MaterialID(); id != "" {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return
	}
	if len(ids) == 1 {
		for _, item := range items {
			if !item.Missing && item.MaterialID() == ids[0] {
				a.downloadCollectionItem(item)
				return
			}
		}
	}
	name := "StudioX合集"
	if summary, ok := a.selectedCollectionSummary(); ok && strings.TrimSpace(summary.Name) != "" {
		name = summary.Name
	}
	suggested := sanitizeSuggestedDownloadName(fmt.Sprintf("%s-%d项-%s", name, len(ids), time.Now().Format("20060102-150405")), true)
	a.startMaterialDownload(ids, suggested, true)
}

func collectionListContains(items []Collection, id string) bool {
	for _, item := range items {
		if item.ID == id {
			return true
		}
	}
	return false
}

func countCollectionVideoItems(items []CollectionItem) int {
	count := 0
	for _, item := range items {
		if materialKind(item.ToMaterial()) == "video" {
			count++
		}
	}
	return count
}

func countDownloadableCollectionItems(items []CollectionItem) int {
	count := 0
	for _, item := range items {
		if !item.Missing && item.MaterialID() != "" {
			count++
		}
	}
	return count
}

func formatCollectionTimestamp(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	for _, layout := range []string{"2006-01-02 15:04:05", time.RFC3339, "2006-01-02"} {
		if parsed, err := time.Parse(layout, trimmed); err == nil {
			return parsed.Format("2006-01-02 15:04")
		}
	}
	return trimmed
}

func (a *App) collectionsPage() {
	container := ui.Box().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.MinWidth(0),
		s.Background(shellCanvasBg),
	)
	containerSize := container.Size()
	container.Children(func() {
		ui.Row().Style(
			s.Width(s.Fill),
			s.Height(s.Fill),
			s.MinWidth(0),
			s.Background(shellCanvasBg),
		).Children(func() {
			a.collectionsListPane(containerSize)
			a.collectionDetailPane(containerSize)
		})
	})
}

func (a *App) collectionsListPane(containerSize ui.Reader[ui.Size]) {
	bar := ui.Current().TitleBar()
	ui.Column().Style(
		s.Height(s.Fill),
		s.NoShrink(true),
		s.Background(shellCanvasBg),
		s.BorderWidth(0, 1, 0, 0),
		s.BorderColor(shellHairline),
		s.Dynamic(func() s.Attr {
			width := containerSize.Get().Width
			if width > 0 && width < 680 {
				return s.Width(collectionsListPaneCompact)
			}
			return s.Width(collectionsListPaneWidth)
		}),
	).Children(func() {
		ui.Row().DragWindow().Style(
			s.Width(s.Fill),
			s.NoShrink(true),
			s.Align(s.Center),
			s.Dynamic(func() s.Attr {
				height := float32(windowBandMinHeight)
				if a.sidebarExpanded.Get() && a.previewMaterial.Get() == nil {
					height = windowControlsBandHeight(bar.Get())
				}
				return s.Of(s.Height(height), s.Padding(0, 10, 0, 16))
			}),
		).Children(func() {
			ui.Text("我的合集").Style(
				s.FontSize(14),
				s.FontWeight(s.Semibold),
				s.TextColor(s.Palette.Text),
				s.NoWrap(true),
			)
			ui.Spacer()
			ui.ButtonBase().Label("刷新合集").Tooltip("刷新合集列表").Style(
				s.Width(28),
				s.Height(28),
				s.Radius(7),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Background(s.Transparent),
				s.Hover(s.Background(shellCanvasHover)),
				s.Dynamic(a.interactiveCursorAttr),
			).Disabled(func() bool {
				return !a.ServiceAvailable() || a.collectionsLoading.Get()
			}).Children(func() {
				studioIcon("refresh").Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.TextMuted))
			}).OnClick(a.refreshCollections)
		})

		ui.Box().Style(s.Width(s.Fill), s.Padding(2, 12, 10, 12), s.NoShrink(true)).Children(func() {
			ui.Row().Style(
				s.Width(s.Fill),
				s.Height(34),
				s.Padding(0, 11),
				s.Gap(8),
				s.Align(s.Center),
				s.Radius(17),
				s.Background(shellCardBg),
				s.BorderWidth(1),
				s.BorderColor(shellCardBorder),
			).Children(func() {
				studioIcon("search").Style(s.Width(14), s.Height(14), s.Shrink(0), s.TextColor(s.Palette.TextMuted))
				ui.TextInput(a.collectionsKeyword).Placeholder("搜索合集").Label("搜索合集").Style(
					s.Grow(1),
					s.Width(0),
					s.Height(30),
					s.Padding(0),
					s.BorderWidth(0),
					s.Background(s.Transparent),
				)
				ui.ButtonBase().Label("清除合集搜索").Tooltip("清除搜索").Style(
					s.Width(18),
					s.Height(18),
					s.Shrink(0),
					s.Radius(9),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Background(s.Transparent),
					s.Hover(s.Background(shellCanvasHover)),
					s.Dynamic(a.interactiveCursorAttr),
				).Hidden(func() bool {
					return strings.TrimSpace(a.collectionsKeyword.Get()) == ""
				}).Children(func() {
					studioIcon("close").Style(s.Width(11), s.Height(11), s.TextColor(s.Palette.TextMuted))
				}).OnClick(func() {
					a.collectionsKeyword.Set("")
				})
			})
		})

		ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill), s.Height(0)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(4, 10, 18, 10), s.Gap(4)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Padding(4, 6, 4, 6), s.Align(s.Center), s.Gap(6)).Children(func() {
					for index, label := range []string{"我创建的", "分享给我"} {
						shared := index == 1
						ui.ButtonBase().Label(label).Style(s.Height(28), s.Padding(0, 8), s.Radius(7), s.Dynamic(a.interactiveCursorAttr), s.Dynamic(func() s.Attr {
							if a.collectionsRequest.Get().Shared == shared {
								return s.Background(shellCanvasActive)
							}
							return s.Background(s.Transparent)
						})).Children(func() { ui.Text(label).Style(s.FontSize(12), s.NoWrap(true)) }).OnClick(func() { a.switchCollectionScope(shared) })
					}
					ui.Text(func() string {
						items := a.filteredCollections()
						if len(items) == 0 {
							return ""
						}
						return fmt.Sprintf("%d", len(items))
					}).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.NoWrap(true))
				})

				ui.Dynamic(func() {
					if errMsg := a.collectionsError.Get(); errMsg != "" {
						ui.Column().Style(
							s.Width(s.Fill),
							s.Padding(10, 10),
							s.Gap(8),
							s.Radius(10),
							s.Background(shellCardBg),
							s.BorderWidth(1),
							s.BorderColor(shellCardBorder),
						).Children(func() {
							ui.Text(errMsg).Style(s.FontSize(12), s.TextColor(s.Palette.Danger))
							ui.ButtonBase().Label("重试加载合集").Style(
								s.Height(26),
								s.Padding(0, 10),
								s.Radius(7),
								s.Background(shellCanvasActive),
								s.Hover(s.Background(shellCanvasHover)),
								s.Dynamic(a.interactiveCursorAttr),
							).Children(func() {
								ui.Text("重试").Style(s.FontSize(11), s.FontWeight(s.Medium))
							}).OnClick(a.refreshCollections)
						})
						return
					}

					allSnapshot := a.collectionsItems.Get()
					if a.collectionsLoading.Get() && (allSnapshot == nil || len(allSnapshot.Items) == 0) {
						ui.Text("正在加载合集…").Style(
							s.Padding(6, 6),
							s.FontSize(12),
							s.TextColor(s.Palette.TextMuted),
						)
						return
					}

					items := a.filteredCollections()
					if len(items) == 0 {
						emptyLabel := "没有个人合集"
						if a.collectionsRequest.Get().Shared {
							emptyLabel = "暂无分享给我的合集"
						}
						if !a.ServiceAvailable() {
							emptyLabel = "合集服务未接入"
						} else if strings.TrimSpace(a.collectionsKeyword.Get()) != "" {
							emptyLabel = "没有匹配的合集"
						}
						ui.Text(emptyLabel).Style(
							s.Padding(4, 6),
							s.FontSize(12),
							s.TextColor(s.Palette.TextMuted),
						)
						return
					}

					ui.For(items, func(item Collection) string { return item.ID }, func(item Collection) {
						a.collectionListRow(item)
					})
				})
			})
		})
	})
}

func (a *App) collectionListRow(item Collection) {
	current := item
	ui.ButtonBase().Label("合集："+current.Name).Style(
		s.Width(s.Fill),
		s.Padding(9, 10),
		s.Gap(10),
		s.Radius(9),
		s.Align(s.Start),
		s.Justify(s.Start),
		s.Dynamic(a.interactiveCursorAttr),
		s.Dynamic(func() s.Attr {
			if a.selectedCollectionID.Get() == current.ID {
				return s.Background(shellCanvasActive)
			}
			return s.Background(s.Transparent)
		}),
		s.Hover(s.Background(shellCanvasHover)),
	).OnClick(func() {
		a.selectCollection(current)
	}).Children(func() {
		ui.Box().Style(s.PaddingTop(2), s.NoShrink(true)).Children(func() {
			studioIcon("folder").Style(s.Width(15), s.Height(15), s.Dynamic(func() s.Attr {
				if a.selectedCollectionID.Get() == current.ID {
					return s.TextColor(s.Palette.Text)
				}
				return s.TextColor(s.Palette.TextMuted)
			}))
		})
		ui.Column().Style(s.Grow(1), s.Width(0), s.MinWidth(0), s.Gap(3)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Text(current.Name).Style(
					s.Grow(1),
					s.Width(0),
					s.MinWidth(0),
					s.FontSize(13),
					s.SingleLine(true),
					s.Dynamic(func() s.Attr {
						if a.selectedCollectionID.Get() == current.ID {
							return s.Of(s.FontWeight(s.Medium), s.TextColor(s.Palette.Text))
						}
						return s.TextColor(s.Palette.Text)
					}),
				)
				ui.Text(fmt.Sprintf("%d", current.ItemCount)).Style(
					s.FontSize(11),
					s.TextColor(s.Palette.TextMuted),
					s.NoWrap(true),
				)
			})
			metaParts := make([]string, 0, 2)
			if a.collectionsRequest.Get().Shared && current.OwnerLabel != "" {
				metaParts = append(metaParts, current.OwnerLabel)
			} else if desc := strings.TrimSpace(current.Description); desc != "" {
				metaParts = append(metaParts, desc)
			} else {
				metaParts = append(metaParts, fmt.Sprintf("%d 个素材", current.ItemCount))
			}
			if updated := formatCollectionTimestamp(current.UpdatedAt); updated != "" {
				metaParts = append(metaParts, updated)
			}
			ui.Text(strings.Join(metaParts, " · ")).Style(
				s.Width(s.Fill),
				s.MinWidth(0),
				s.FontSize(11),
				s.TextColor(s.Palette.TextMuted),
				s.SingleLine(true),
			)
		})
	})
}

func (a *App) collectionDetailPane(containerSize ui.Reader[ui.Size]) {
	detailBox := ui.Column().Style(
		s.Grow(1),
		s.Width(0),
		s.MinWidth(0),
		s.Height(s.Fill),
		s.Background(shellCanvasBg),
	)
	detailSize := detailBox.Size()
	detailBox.Children(func() {
		ui.Dynamic(func() {
			summary, selected := a.selectedCollectionSummary()
			if !selected {
				a.collectionDetailUnselectedState()
				return
			}
			a.collectionDetailHeader(summary, detailSize)
			a.collectionDetailBody(summary, detailSize)
		})
	})
}

func (a *App) collectionDetailUnselectedState() {
	if a.sidebarExpanded.Get() && a.previewMaterial.Get() == nil {
		a.canvasTopDragBand()
	}
	ui.Column().Style(
		s.Grow(1),
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Padding(24, 32),
		s.Gap(8),
	).Children(func() {
		studioIcon("folder").Style(s.Width(28), s.Height(28), s.TextColor(s.Palette.TextMuted))
		ui.Text("选择一个合集").Style(
			s.FontSize(15),
			s.FontWeight(s.Semibold),
			s.TextColor(s.Palette.Text),
		)
		ui.Text("从左侧合集列表中选择一个合集，以查看其中的视频列表").Style(
			s.FontSize(12),
			s.TextColor(s.Palette.TextMuted),
			s.TextAlign(s.Center),
		)
	})
}

func (a *App) collectionDetailHeader(summary Collection, detailSize ui.Reader[ui.Size]) {
	bar := ui.Current().TitleBar()
	ui.Column().DragWindow().Style(
		s.Width(s.Fill),
		s.NoShrink(true),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(shellHairline),
		s.Dynamic(func() s.Attr {
			insets := bar.Get()
			topPad := float32(12)
			rightPad := float32(20)
			if a.sidebarExpanded.Get() && a.previewMaterial.Get() == nil {
				if insets.Right > 0 {
					rightPad = insets.Right + 16
				}
				if insets.Height > 32 && insets.Right > 0 {
					topPad = max(topPad, insets.Height-20)
				}
			}
			leftPad := float32(24)
			if paneW := detailSize.Get().Width; paneW > 0 && paneW < 540 {
				leftPad = 16
				rightPad = max(rightPad-4, 14)
			}
			return s.Padding(topPad, rightPad, 12, leftPad)
		}),
		s.Gap(10),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(10), s.Align(s.Center)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(180), s.Gap(3)).Children(func() {
				title := strings.TrimSpace(summary.Name)
				if title == "" {
					title = "合集详情"
				}
				ui.Text(title).Style(
					s.Width(s.Fill),
					s.MinWidth(0),
					s.FontSize(16),
					s.FontWeight(s.Semibold),
					s.TextColor(s.Palette.Text),
					s.SingleLine(true),
				)
				ui.Text(func() string {
					items := a.activeCollectionItems()
					total := summary.ItemCount
					if len(items) > 0 || (a.collectionDetail.Get() != nil && a.collectionDetail.Get().Collection.ID == summary.ID) {
						total = len(items)
					}
					videoCount := countCollectionVideoItems(items)
					parts := make([]string, 0, 3)
					if len(items) > 0 && videoCount > 0 && videoCount != len(items) {
						parts = append(parts, fmt.Sprintf("共 %d 项 · %d 个视频", total, videoCount))
					} else if videoCount > 0 {
						parts = append(parts, fmt.Sprintf("共 %d 个视频", videoCount))
					} else {
						parts = append(parts, fmt.Sprintf("共 %d 项", total))
					}
					if desc := strings.TrimSpace(summary.Description); desc != "" {
						parts = append(parts, desc)
					}
					if updated := formatCollectionTimestamp(summary.UpdatedAt); updated != "" {
						parts = append(parts, "更新于 "+updated)
					}
					return strings.Join(parts, " · ")
				}).Style(
					s.Width(s.Fill),
					s.MinWidth(0),
					s.FontSize(12),
					s.TextColor(s.Palette.TextMuted),
					s.SingleLine(true),
				)
			})

			ui.Row().Style(s.Wrap(true), s.MinWidth(0), s.Gap(6), s.Align(s.Center)).Children(func() {
				ui.Row().Style(
					s.Dynamic(func() s.Attr {
						paneW := detailSize.Get().Width
						if paneW > 0 && paneW < 540 {
							return s.Width(144)
						}
						return s.Width(190)
					}),
					s.Height(30),
					s.Padding(0, 10),
					s.Gap(6),
					s.Align(s.Center),
					s.Radius(15),
					s.Background(shellCardBg),
					s.BorderWidth(1),
					s.BorderColor(shellCardBorder),
				).Children(func() {
					studioIcon("search").Style(s.Width(13), s.Height(13), s.Shrink(0), s.TextColor(s.Palette.TextMuted))
					ui.TextInput(a.collectionDetailKeyword).Placeholder("搜索视频").Label("搜索合集内视频").Style(
						s.Grow(1),
						s.Width(0),
						s.Height(26),
						s.Padding(0),
						s.BorderWidth(0),
						s.Background(s.Transparent),
					)
				})

				ui.ButtonBase().Label("网格视图").Tooltip("网格视图").Style(
					s.Width(30),
					s.Height(30),
					s.Radius(8),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Dynamic(a.interactiveCursorAttr),
					s.Dynamic(func() s.Attr {
						if a.collectionDetailLayout.Get() != "list" {
							return s.Background(shellCanvasActive)
						}
						return s.Background(s.Transparent)
					}),
					s.Hover(s.Background(shellCanvasHover)),
				).Children(func() {
					studioIcon("grid").Style(s.Width(14), s.Height(14), s.Dynamic(func() s.Attr {
						if a.collectionDetailLayout.Get() != "list" {
							return s.TextColor(s.Palette.Text)
						}
						return s.TextColor(s.Palette.TextMuted)
					}))
				}).OnClick(func() {
					a.collectionDetailLayout.Set("grid")
				})

				ui.ButtonBase().Label("列表视图").Tooltip("列表视图").Style(
					s.Width(30),
					s.Height(30),
					s.Radius(8),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Dynamic(a.interactiveCursorAttr),
					s.Dynamic(func() s.Attr {
						if a.collectionDetailLayout.Get() == "list" {
							return s.Background(shellCanvasActive)
						}
						return s.Background(s.Transparent)
					}),
					s.Hover(s.Background(shellCanvasHover)),
				).Children(func() {
					studioIcon("list").Style(s.Width(14), s.Height(14), s.Dynamic(func() s.Attr {
						if a.collectionDetailLayout.Get() == "list" {
							return s.TextColor(s.Palette.Text)
						}
						return s.TextColor(s.Palette.TextMuted)
					}))
				}).OnClick(func() {
					a.collectionDetailLayout.Set("list")
				})

				if detail := a.collectionDetail.Get(); detail != nil && detail.CanShare && !a.collectionsRequest.Get().Shared {
					ui.Button("分享").Label("管理合集分享").Disabled(func() bool {
						return a.collectionsLoading.Get() || a.collectionDetailLoading.Get() || a.collectionShare.save.Get() != nil
					}).OnClick(a.showCollectionShare)
				}
				ui.ButtonBase().Label("刷新合集视频").Tooltip("刷新合集视频").Style(
					s.Width(30),
					s.Height(30),
					s.Radius(8),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Background(s.Transparent),
					s.Hover(s.Background(shellCanvasHover)),
					s.Dynamic(a.interactiveCursorAttr),
				).Disabled(func() bool {
					return !a.ServiceAvailable() || a.collectionDetailLoading.Get()
				}).Children(func() {
					studioIcon("refresh").Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.TextMuted))
				}).OnClick(a.refreshSelectedCollectionDetail)

				ui.Box().Label("拖出整个合集").Tooltip("按住拖至剪辑软件，包含搜索范围外的可用素材").Style(
					s.Height(30), s.Padding(0, 10), s.Radius(15), s.Align(s.Center), s.Justify(s.Center), s.Background(shellCanvasActive), s.Dynamic(a.interactiveCursorAttr),
				).DragDataFrom(a.dragActiveCollection, transfer.DragOptions{Operations: transfer.Copy}).Children(func() {
					ui.Text("拖出全部").Style(s.FontSize(12), s.TextColor(s.Palette.Text), s.NoWrap(true))
				})
				ui.ButtonBase().Label("打包下载合集").Tooltip("下载合集内全部可用视频").Style(
					s.Height(30),
					s.Padding(0, 12),
					s.Gap(6),
					s.Radius(15),
					s.Background(shellPrimaryPillBg),
					s.Hover(s.Background(shellPrimaryPillHover)),
					s.Dynamic(a.interactiveCursorAttr),
				).Disabled(func() bool {
					return !a.ServiceAvailable() || a.downloadBusy.Get() || countDownloadableCollectionItems(a.activeCollectionItems()) == 0
				}).Children(func() {
					studioIcon("download").Style(s.Width(13), s.Height(13), s.TextColor(shellPrimaryPillText))
					ui.Text(func() string {
						if a.downloadBusy.Get() {
							return "下载中…"
						}
						return "下载全部"
					}).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(shellPrimaryPillText), s.NoWrap(true))
				}).OnClick(a.downloadActiveCollectionArchive)
			})
		})
	})
}

func (a *App) collectionDetailBody(summary Collection, detailSize ui.Reader[ui.Size]) {
	ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill), s.Height(0)).Children(func() {
		ui.Column().Style(
			s.Width(s.Fill),
			s.Dynamic(func() s.Attr {
				hPad := float32(24)
				if paneW := detailSize.Get().Width; paneW > 0 && paneW < 540 {
					hPad = 14
				}
				return s.Padding(16, hPad, 32, hPad)
			}),
			s.Gap(12),
		).Children(func() {
			a.collectionDownloadBanner()
			ui.Dynamic(func() {
				if errMsg := a.collectionDetailError.Get(); errMsg != "" {
					ui.Column().Style(
						s.Width(s.Fill),
						s.Padding(48, 24),
						s.Align(s.Center),
						s.Justify(s.Center),
						s.Gap(10),
					).Children(func() {
						studioIcon("diagnostic").Style(s.Width(28), s.Height(28), s.TextColor(s.Palette.TextMuted))
						ui.Text(errMsg).Style(s.FontSize(13), s.TextColor(s.Palette.Danger), s.TextAlign(s.Center))
						ui.ButtonBase().Label("重试加载合集视频").Style(
							s.Height(30),
							s.Padding(0, 14),
							s.Radius(8),
							s.Background(shellCanvasActive),
							s.Hover(s.Background(shellCanvasHover)),
							s.Dynamic(a.interactiveCursorAttr),
						).Children(func() {
							ui.Text("重试").Style(s.FontSize(12), s.FontWeight(s.Medium))
						}).OnClick(a.refreshSelectedCollectionDetail)
					})
					return
				}

				detail := a.collectionDetail.Get()
				if a.collectionDetailLoading.Get() && (detail == nil || detail.Collection.ID != summary.ID) {
					ui.Column().Style(
						s.Width(s.Fill),
						s.Padding(64, 24),
						s.Align(s.Center),
						s.Justify(s.Center),
						s.Gap(10),
					).Children(func() {
						studioIcon("video").Style(s.Width(28), s.Height(28), s.TextColor(s.Palette.TextMuted))
						ui.Text("正在加载合集视频列表…").Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
					})
					return
				}

				items := a.filteredCollectionItems()
				if len(items) == 0 {
					title := "该合集暂无视频"
					subtitle := "当前合集中还没有可展示的视频素材"
					if strings.TrimSpace(a.collectionDetailKeyword.Get()) != "" {
						title = "没有匹配的视频"
						subtitle = "尝试调整搜索关键词以查看更多内容"
					}
					ui.Column().Style(
						s.Width(s.Fill),
						s.Padding(64, 24),
						s.Align(s.Center),
						s.Justify(s.Center),
						s.Gap(8),
					).Children(func() {
						studioIcon("video").Style(s.Width(28), s.Height(28), s.TextColor(s.Palette.TextMuted))
						ui.Text(title).Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text))
						ui.Text(subtitle).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center))
					})
					return
				}

				a.mediaCardList(func() []mediaCardItem {
					return buildMediaCardItemsFromCollection(items, 0)
				}, mediaCardListOptions{
					Layout:           a.collectionDetailLayout.Get(),
					ShowRowActions:   true,
					ShowStatusBadges: true,
					ShowPlayOverlay:  true,
					FixedAspectRatio: true,
					FallbackReserved: collectionsListPaneWidth + 64,
					OnOpen: func(entry mediaCardItem) {
						a.openMaterialPreview(entry.Material)
					},
					OnDownload: func(entry mediaCardItem) {
						a.downloadSingleMaterial(entry.Material)
					},
					OnDrag: func(entry mediaCardItem) transfer.Data {
						if entry.Missing || entry.Material.ID == "" {
							return transfer.Data{}
						}
						return a.dragFiles([]string{entry.Material.ID}, 0)
					},
				})
			})
		})
	})
}

func (a *App) collectionDownloadBanner() {
	ui.Dynamic(func() {
		busy := a.downloadBusy.Get()
		status := a.downloadStatus.Get()
		errMsg := a.downloadError.Get()
		if !busy && status == "" && errMsg == "" {
			return
		}
		text := status
		isError := false
		if busy {
			if a.downloadIsArchive.Get() {
				text = fmt.Sprintf("正在打包下载 %d 个素材…", max(a.downloadItemCount.Get(), 1))
			} else {
				text = "正在下载视频…"
			}
		} else if errMsg != "" {
			text = errMsg
			isError = true
		}
		ui.Row().Style(
			s.Width(s.Fill),
			s.Padding(8, 12),
			s.Gap(8),
			s.Align(s.Center),
			s.Radius(10),
			s.Background(shellCardBg),
			s.BorderWidth(1),
			s.BorderColor(shellCardBorder),
		).Children(func() {
			iconName := "download"
			iconColor := s.Palette.Accent
			textColor := s.Palette.Text
			if isError {
				iconName = "diagnostic"
				iconColor = s.Palette.Danger
				textColor = s.Palette.Danger
			}
			studioIcon(iconName).Style(s.Width(14), s.Height(14), s.TextColor(iconColor))
			ui.Text(text).Style(s.Grow(1), s.Width(0), s.MinWidth(0), s.FontSize(12), s.TextColor(textColor), s.SingleLine(true))
			if !busy {
				ui.ButtonBase().Label("关闭下载提示").Tooltip("关闭提示").Style(
					s.Width(22),
					s.Height(22),
					s.Radius(6),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Background(s.Transparent),
					s.Hover(s.Background(shellCanvasHover)),
					s.Dynamic(a.interactiveCursorAttr),
				).Children(func() {
					studioIcon("close").Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.TextMuted))
				}).OnClick(a.clearDownloadNotice)
			}
		})
	})
}

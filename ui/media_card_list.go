package ui

import (
	"context"
	"fmt"
	"path"
	"strings"
	"time"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	_ "golang.org/x/image/webp"
)

const maxCardVisibleTags = 2

type mediaCardItem struct {
	Key        string
	Material   Material
	UploadTime string
	Missing    bool
	Position   int
}

type mediaCardListOptions struct {
	Layout           string
	Selectable       bool
	ShowRowActions   bool
	ShowStatusBadges bool
	ShowPlayOverlay  bool
	FixedAspectRatio bool
	MaxWidth         float32
	FallbackReserved float32
	OnOpen           func(item mediaCardItem)
	OnDownload       func(item mediaCardItem)
	IsSelected       func(materialID string) bool
	OnToggleSelect   func(materialID string)
	OnDrag           func(item mediaCardItem) transfer.Data
}

type mediaCardGridLayout struct {
	Columns int
	Compact bool
}

func buildMediaCardItemsFromMaterials(items []Material, posterBudget int) []mediaCardItem {
	if len(items) == 0 {
		return nil
	}
	result := make([]mediaCardItem, 0, len(items))
	posterPos := 0
	for _, item := range items {
		position := -1
		if kind := materialKind(item); (kind == "image" || kind == "video") && (posterBudget <= 0 || posterPos < posterBudget) {
			position = posterPos
			posterPos++
		}
		result = append(result, mediaCardItem{
			Key:        item.ID,
			Material:   item,
			UploadTime: item.UploadTime,
			Position:   position,
		})
	}
	return result
}

func buildMediaCardItemsFromCollection(items []CollectionItem, posterBudget int) []mediaCardItem {
	if len(items) == 0 {
		return nil
	}
	result := make([]mediaCardItem, 0, len(items))
	posterPos := 0
	for _, item := range items {
		material := item.ToMaterial()
		position := -1
		if kind := materialKind(material); !item.Missing && (kind == "image" || kind == "video") && (posterBudget <= 0 || posterPos < posterBudget) {
			position = posterPos
			posterPos++
		}
		key := strings.TrimSpace(item.ID)
		if key == "" {
			key = material.ID
		}
		result = append(result, mediaCardItem{
			Key:        key,
			Material:   material,
			UploadTime: item.UploadTime,
			Missing:    item.Missing,
			Position:   position,
		})
	}
	return result
}

func (a *App) mediaCardList(source func() []mediaCardItem, opts mediaCardListOptions) {
	items := ui.NewMemoFunc(source, nil)
	if opts.Layout == "list" {
		a.mediaCardListRows(items, opts)
		return
	}
	a.mediaCardGrid(items, opts)
}

// A search result only grows until a new search mounts a fresh list. Key by
// index so the poster callbacks in Material don't recreate existing cards.
func forMediaCards(items ui.Reader[[]mediaCardItem], column, columns int, render func(int, mediaCardItem)) {
	ui.For(func() []int {
		count := len(items.Get())
		indices := make([]int, 0, count/columns+1)
		for i := column; i < count; i += columns {
			indices = append(indices, i)
		}
		return indices
	}, func(i int) int { return i }, func(i int) {
		render(i, items.Peek()[i])
	})
}

func (a *App) mediaCardGrid(items ui.Reader[[]mediaCardItem], opts mediaCardListOptions) {
	windowSize := ui.Current().Size()
	gridStyle := []s.Attr{s.Width(s.Fill), s.Align(s.Stretch)}
	if opts.MaxWidth > 0 {
		gridStyle = append(gridStyle, s.MaxWidth(opts.MaxWidth))
	}
	grid := ui.Column().Style(gridStyle...)
	gridSize := grid.Size()
	grid.Children(func() {
		ui.DynamicOn(func() mediaCardGridLayout {
			availableWidth := gridSize.Get().Width
			if availableWidth <= 0 {
				reserved := opts.FallbackReserved
				if reserved <= 0 {
					reserved = 64
				}
				if a.sidebarExpanded.Get() {
					reserved += sidebarWidth
				}
				if a.previewMaterial.Get() != nil {
					reserved += a.previewWidth.Get() + 1
				}
				availableWidth = windowSize.Get().Width - reserved
			}
			if opts.MaxWidth > 0 {
				availableWidth = min(availableWidth, opts.MaxWidth)
			}
			compact := availableWidth < 560
			gridGap := float32(16)
			targetCardWidth := float32(208)
			if compact {
				gridGap = 12
				targetCardWidth = 176
			}
			return mediaCardGridLayout{
				Columns: max(1, int((availableWidth+gridGap)/targetCardWidth)),
				Compact: compact,
			}
		}, func(layout mediaCardGridLayout) {
			gridGap := float32(16)
			if layout.Compact {
				gridGap = 12
			}
			ui.Row().Style(s.Width(s.Fill), s.Gap(gridGap), s.Align(s.Start)).Children(func() {
				for column := range layout.Columns {
					ui.Column().Style(s.Grow(1), s.Width(0), s.MinWidth(0), s.Gap(gridGap)).Children(func() {
						forMediaCards(items, column, layout.Columns, func(_ int, entry mediaCardItem) {
							a.mediaCard(entry, opts)
						})
					})
				}
			})
		})
	})
}

func (a *App) mediaCard(entry mediaCardItem, opts mediaCardListOptions) {
	kind := materialKind(entry.Material)
	a.mediaUnifiedCard(entry, kind, opts)
}

func (a *App) loadMediaPosterSignal(box ui.Element, entry mediaCardItem, kind string) *ui.Signal[*ui.Bitmap] {
	if entry.Missing || (kind != "image" && kind != "video") || entry.Position < 0 {
		return nil
	}
	materialID := strings.TrimSpace(entry.Material.ID)
	if materialID == "" {
		return nil
	}
	load := entry.Material.LoadPoster
	if load == nil {
		load = func(ctx context.Context) ([]byte, error) { return a.service.LoadMaterialPoster(ctx, materialID) }
	}
	preview := ui.NewSignal[*ui.Bitmap](nil)
	visible := box.InView(ui.InViewOptions{Margin: s.Pad(320)})
	ui.Watch(func() uint64 {
		if visible.Get() {
			return a.mediaRevision.Get()
		}
		return 0
	}, func(revision, _ uint64) {
		if revision == 0 {
			preview.Set(nil)
			return
		}
		poster := ui.NewAsync[bool](nil, func(ctx context.Context, _ bool) (*ui.Bitmap, error) {
			if !a.ServiceAvailable() {
				return nil, nil
			}
			data, err := load(ctx)
			defer clear(data)
			if err != nil || len(data) == 0 || ctx.Err() != nil {
				return nil, nil
			}
			bitmap, err := ui.DecodeBitmapScaled(data, 720)
			if err != nil {
				return nil, nil
			}
			return bitmap, nil
		})
		ui.Watch(poster.Get, func(bitmap, _ *ui.Bitmap) { preview.Set(bitmap) })
	})
	return preview
}

func (a *App) mediaUnifiedCard(entry mediaCardItem, kind string, opts mediaCardListOptions) {
	item := entry.Material
	isVisual := kind == "image" || kind == "video"
	hovered := ui.NewSignal(false)
	video := a.hoverVideo(entry, kind, hovered)
	card := ui.Column().Label("预览素材："+materialName(item)).Style(
		s.Width(s.Fill),
		s.MinWidth(0),
		s.Radius(12),
		s.Background(shellCardBg),
		s.Overflow(s.Clip),
		s.Dynamic(func() s.Attr {
			if entry.Missing {
				return s.Opacity(0.62)
			}
			return a.interactiveCursorAttr()
		}),
		s.Dynamic(func() s.Attr {
			selected := opts.Selectable && opts.IsSelected != nil && opts.IsSelected(item.ID)
			previewing := !entry.Missing && a.previewMaterial.Get() != nil && a.previewMaterial.Get().ID == item.ID
			if selected {
				return s.Of(s.BorderWidth(2), s.BorderColor(s.Palette.Text))
			}
			if previewing {
				return s.Of(s.BorderWidth(2), s.BorderColor(s.Palette.Accent))
			}
			if hovered.Get() {
				return s.Of(s.BorderWidth(1), s.BorderColor(shellInputBorder))
			}
			return s.Of(s.BorderWidth(1), s.BorderColor(shellCardBorder))
		}),
	).OnHover(func(in bool) {
		hovered.Set(in)
	})
	if !entry.Missing && opts.OnOpen != nil {
		card.OnClick(func() {
			opts.OnOpen(entry)
		})
	}
	if !entry.Missing && opts.OnDrag != nil {
		card = card.DragDataFrom(func() transfer.Data { return opts.OnDrag(entry) }, transfer.DragOptions{Operations: transfer.Copy})
	}
	card.Children(func() {
		previewBox := ui.Box().Style(
			s.Width(s.Fill),
			s.AspectRatio(9.0/16.0),
			s.Position(s.Relative),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Background(shellCardHeaderBg),
			s.Overflow(s.Clip),
			s.BorderWidth(0, 0, 1, 0),
			s.BorderColor(shellHairline),
		)
		preview := a.loadMediaPosterSignal(previewBox, entry, kind)
		previewBox.Children(func() {
			ui.Dynamic(func() {
				if video != nil && video.Get() != nil {
					ui.Video(video.Get()).Fit(ui.Contain).Style(s.Width(s.Fill), s.Height(s.Fill))
					return
				}
				if preview != nil && preview.Get() != nil {
					ui.Image(func() ui.ImageSource { return preview.Get() }).Fit(ui.Contain).Style(s.Width(s.Fill), s.Height(s.Fill))
					return
				}
				ui.Column().Style(s.Align(s.Center), s.Justify(s.Center), s.Gap(6)).Children(func() {
					studioIcon(fileIconForKind(kind)).Style(s.Width(36), s.Height(36), s.TextColor(materialIconColor(kind)))
					if !isVisual {
						ui.Text(materialTypeLabel(item)).Style(s.FontSize(10), s.FontWeight(s.Medium), s.TextColor(s.Palette.TextMuted), s.NoWrap(true))
					}
				})
			})
			if opts.ShowPlayOverlay && !entry.Missing && kind == "video" {
				ui.Box().Style(
					s.Position(s.Absolute),
					s.Width(34),
					s.Height(34),
					s.Radius(17),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Dynamic(func() s.Attr {
						if hovered.Get() {
							return s.Background(s.RGBA(0, 0, 0, 0.72))
						}
						return s.Background(s.RGBA(0, 0, 0, 0.44))
					}),
				).Hidden(func() bool { return video != nil && video.Get() != nil }).Children(func() {
					studioIcon("play").Style(s.Width(14), s.Height(14), s.TextColor(s.Hex("#ffffff")))
				})
			}
			if opts.Selectable && opts.IsSelected != nil && opts.OnToggleSelect != nil {
				a.mediaCardSelectBadge(item, hovered, opts.IsSelected, opts.OnToggleSelect)
			}
			if opts.ShowStatusBadges {
				if entry.Missing {
					ui.Box().Style(
						s.Position(s.Absolute),
						s.Right(8),
						s.Top(8),
						s.ZIndex(2),
						s.Padding(2, 7),
						s.Radius(6),
						s.Background(shellDangerSoftBg),
					).Children(func() {
						ui.Text("已失效").Style(s.FontSize(10), s.FontWeight(s.Medium), s.TextColor(shellDangerSoftText), s.NoWrap(true))
					})
				} else if ext := materialTypeLabel(item); ext != "" && ext != "文件" {
					ui.Box().Style(
						s.Position(s.Absolute),
						s.Right(8),
						s.Top(8),
						s.ZIndex(2),
						s.Padding(2, 6),
						s.Radius(6),
						s.Background(s.RGBA(18, 19, 22, 0.74)),
					).Children(func() {
						ui.Text(ext).Style(s.FontSize(10), s.FontWeight(s.Medium), s.TextColor(s.Hex("#f4f4f5")), s.NoWrap(true))
					})
				}
			}
			sizeText := formatMaterialSize(item.SizeBytes)
			downloadText := ""
			if !entry.Missing && item.HasDownloadCount {
				downloadText = fmt.Sprintf("下载 %d 次", item.DownloadCount)
			}
			if sizeText != "" || downloadText != "" {
				ui.Row().Style(
					s.Position(s.Absolute),
					s.Left(8),
					s.Right(8),
					s.Bottom(8),
					s.ZIndex(1),
					s.Gap(6),
					s.Align(s.Center),
				).Children(func() {
					if sizeText != "" {
						ui.Box().Style(
							s.Padding(2, 6),
							s.Radius(5),
							s.Background(s.RGBA(18, 19, 22, 0.74)),
							s.NoShrink(true),
						).Children(func() {
							ui.Text(sizeText).Style(s.FontSize(10), s.TextColor(s.Hex("#f4f4f5")), s.NoWrap(true))
						})
					}
					ui.Spacer()
					if downloadText != "" {
						ui.Box().Style(
							s.Padding(2, 6),
							s.Radius(5),
							s.Background(s.RGBA(18, 19, 22, 0.74)),
							s.NoShrink(true),
						).Children(func() {
							ui.Text(downloadText).Style(s.FontSize(10), s.TextColor(s.Hex("#f4f4f5")), s.NoWrap(true))
						})
					}
				})
			}
		})

		ui.Column().Style(
			s.Width(s.Fill),
			s.MinWidth(0),
			s.Padding(10, 11, 11, 11),
			s.Gap(7),
		).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Height(20), s.Gap(6), s.Align(s.Center)).Children(func() {
				studioIcon(fileIconForKind(kind)).Style(s.Width(14), s.Height(14), s.Shrink(0), s.TextColor(materialIconColor(kind)))
				ui.Text(materialName(item)).Style(
					s.Grow(1),
					s.Width(0),
					s.MinWidth(0),
					s.SingleLine(true),
					s.FontSize(13),
					s.FontWeight(s.Medium),
					s.TextColor(s.Palette.Text),
				)
				if opts.ShowRowActions && !entry.Missing && opts.OnDownload != nil {
					ui.ButtonBase().Label("下载："+materialName(item)).Tooltip("下载").Style(
						s.Width(22),
						s.Height(22),
						s.Shrink(0),
						s.Radius(6),
						s.Align(s.Center),
						s.Justify(s.Center),
						s.Background(s.Transparent),
						s.Hover(s.Background(shellCanvasHover)),
						s.Dynamic(a.interactiveCursorAttr),
					).Disabled(func() bool {
						return !a.ServiceAvailable() || a.downloadBusy.Get()
					}).Children(func() {
						studioIcon("download").Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.TextMuted))
					}).OnClick(func() {
						opts.OnDownload(entry)
					})
				}
			})

			tags := materialCardTagLabels(item)
			ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Height(22), s.Gap(5), s.Align(s.Center), s.Overflow(s.Clip)).Children(func() {
				if len(tags) == 0 {
					ui.Text("暂无标签").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
					return
				}
				visibleCount := min(len(tags), maxCardVisibleTags)
				for _, tag := range tags[:visibleCount] {
					ui.Box().Style(
						s.Padding(2, 7),
						s.Radius(5),
						s.Background(shellCanvasHover),
						s.BorderWidth(1),
						s.BorderColor(shellCardBorder),
						s.MaxWidth(84),
						s.Overflow(s.Clip),
					).Children(func() {
						ui.Text(tag).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
					})
				}
				if hidden := len(tags) - visibleCount; hidden > 0 {
					ui.Box().Style(
						s.Padding(2, 6),
						s.Radius(5),
						s.Background(shellCanvasActive),
						s.NoShrink(true),
					).Children(func() {
						ui.Text(fmt.Sprintf("+%d", hidden)).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.NoWrap(true))
					})
				}
			})

			owner := strings.TrimSpace(item.OwnerLabel)
			uploadText := formatCardUploadTime(effectiveCardUploadTime(entry))
			ui.Row().Style(s.Width(s.Fill), s.MinWidth(0), s.Height(18), s.Gap(8), s.Align(s.Center)).Children(func() {
				ui.Row().Style(s.Grow(1), s.Width(0), s.MinWidth(0), s.Gap(5), s.Align(s.Center)).Children(func() {
					if owner != "" {
						ui.Box().Style(
							s.Width(17),
							s.Height(17),
							s.Radius(8.5),
							s.NoShrink(true),
							s.Align(s.Center),
							s.Justify(s.Center),
							s.Background(shellCanvasActive),
						).Children(func() {
							ui.Text(ownerAvatarInitial(owner)).Style(s.FontSize(9), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text), s.NoWrap(true))
						})
						ui.Text(owner).Style(s.Grow(1), s.Width(0), s.MinWidth(0), s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
					} else {
						ui.Text(materialKindLabel(kind)).Style(s.Grow(1), s.Width(0), s.MinWidth(0), s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
					}
				})
				if uploadText != "" {
					ui.Text(uploadText).Style(s.Shrink(0), s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.NoWrap(true))
				}
			})
		})
	})
}

func (a *App) mediaCardSelectBadge(item Material, hovered *ui.Signal[bool], isSelected func(string) bool, onToggle func(string)) {
	ui.ButtonBase().Label("选择素材："+materialName(item)).Style(
		s.Position(s.Absolute),
		s.Left(8),
		s.Top(8),
		s.ZIndex(2),
		s.Width(22),
		s.Height(22),
		s.Radius(7),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Dynamic(a.interactiveCursorAttr),
		s.Dynamic(func() s.Attr {
			if isSelected(item.ID) {
				return s.Of(
					s.Background(s.Hex("#ffffff")),
					s.BorderWidth(1),
					s.BorderColor(s.RGBA(0, 0, 0, 0.14)),
					s.Shadow(s.BoxShadow{Y: 2, Blur: 6, Color: s.RGBA(0, 0, 0, 0.28)}),
				)
			}
			return s.Of(
				s.Background(s.RGBA(24, 24, 27, 0.72)),
				s.BorderWidth(1.5),
				s.BorderColor(s.RGBA(255, 255, 255, 0.45)),
			)
		}),
		s.Hover(s.BorderColor(s.Hex("#ffffff"))),
	).Hidden(func() bool {
		return !hovered.Get() && !isSelected(item.ID)
	}).Children(func() {
		ui.Dynamic(func() {
			if isSelected(item.ID) {
				studioIcon("check").Style(s.Width(13), s.Height(13), s.TextColor(s.Hex("#18181b")))
			}
		})
	}).OnClick(func() {
		onToggle(item.ID)
	})
}

func (a *App) mediaCardListRows(items ui.Reader[[]mediaCardItem], opts mediaCardListOptions) {
	ui.Column().Style(
		s.Width(s.Fill),
		s.Radius(12),
		s.Overflow(s.Clip),
		s.Background(shellCardBg),
		s.BorderWidth(1),
		s.BorderColor(shellCardBorder),
	).Children(func() {
		forMediaCards(items, 0, 1, func(index int, entry mediaCardItem) {
			if index > 0 {
				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(shellHairline))
			}
			a.mediaListRow(entry, opts)
		})
	})
}

func (a *App) mediaListRow(entry mediaCardItem, opts mediaCardListOptions) {
	item := entry.Material
	kind := materialKind(item)
	hovered := ui.NewSignal(false)
	rowHeight := float32(72)
	row := ui.Row().Label("预览素材："+materialName(item)).Style(
		s.Width(s.Fill),
		s.Height(rowHeight),
		s.Gap(12),
		s.Padding(10, 14),
		s.Align(s.Center),
		s.Dynamic(func() s.Attr {
			if entry.Missing {
				return s.Opacity(0.62)
			}
			return a.interactiveCursorAttr()
		}),
		s.Dynamic(func() s.Attr {
			if !entry.Missing && a.previewMaterial.Get() != nil && a.previewMaterial.Get().ID == item.ID {
				return s.Background(shellCanvasActive)
			}
			if opts.Selectable && opts.IsSelected != nil && opts.IsSelected(item.ID) {
				return s.Background(shellCanvasHover)
			}
			return s.Background(s.Transparent)
		}),
		s.Hover(s.Background(shellCanvasHover)),
	).OnHover(func(in bool) {
		hovered.Set(in)
	})
	if !entry.Missing && opts.OnOpen != nil {
		row.OnClick(func() {
			opts.OnOpen(entry)
		})
	}
	if !entry.Missing && opts.OnDrag != nil {
		row.DragDataFrom(func() transfer.Data { return opts.OnDrag(entry) }, transfer.DragOptions{Operations: transfer.Copy})
	}
	row.Children(func() {
		if opts.Selectable && opts.IsSelected != nil && opts.OnToggleSelect != nil {
			ui.ButtonBase().Label("选择素材："+materialName(item)).Style(
				s.Width(20),
				s.Height(20),
				s.Shrink(0),
				s.Radius(6),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Dynamic(a.interactiveCursorAttr),
				s.Dynamic(func() s.Attr {
					if opts.IsSelected(item.ID) {
						return s.Of(s.Background(s.Hex("#ffffff")), s.BorderWidth(1), s.BorderColor(s.RGBA(0, 0, 0, 0.14)))
					}
					if hovered.Get() {
						return s.Of(s.Background(s.Transparent), s.BorderWidth(1.5), s.BorderColor(shellInputBorder))
					}
					return s.Of(s.Background(s.Transparent), s.BorderWidth(1), s.BorderColor(s.Transparent))
				}),
			).Children(func() {
				ui.Dynamic(func() {
					if opts.IsSelected(item.ID) {
						studioIcon("check").Style(s.Width(12), s.Height(12), s.TextColor(s.Hex("#18181b")))
					}
				})
			}).OnClick(func() {
				opts.OnToggleSelect(item.ID)
			})
		}

		a.mediaListRowThumbnail(entry, kind, opts, hovered)

		ui.Column().Style(s.Grow(1), s.Width(0), s.MinWidth(0), s.Gap(4)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(7), s.Align(s.Center)).Children(func() {
				ui.Text(materialName(item)).Style(
					s.Grow(1),
					s.Width(0),
					s.MinWidth(0),
					s.FontSize(13),
					s.FontWeight(s.Medium),
					s.TextColor(s.Palette.Text),
					s.SingleLine(true),
				)
				if opts.ShowStatusBadges {
					ui.Box().Style(
						s.Padding(2, 6),
						s.Radius(5),
						s.Background(shellCanvasHover),
						s.NoShrink(true),
					).Children(func() {
						ui.Text(materialTypeLabel(item)).Style(
							s.FontSize(10),
							s.FontWeight(s.Medium),
							s.TextColor(s.Palette.TextMuted),
							s.NoWrap(true),
						)
					})
					if entry.Missing {
						ui.Box().Style(
							s.Padding(2, 6),
							s.Radius(5),
							s.Background(shellDangerSoftBg),
							s.NoShrink(true),
						).Children(func() {
							ui.Text("已失效").Style(
								s.FontSize(10),
								s.FontWeight(s.Medium),
								s.TextColor(shellDangerSoftText),
								s.NoWrap(true),
							)
						})
					} else if status := materialStatusLabel(item.Status); status != "" && status != "可用" {
						ui.Box().Style(
							s.Padding(2, 6),
							s.Radius(5),
							s.Background(shellCanvasActive),
							s.NoShrink(true),
						).Children(func() {
							ui.Text(status).Style(
								s.FontSize(10),
								s.TextColor(s.Palette.TextMuted),
								s.NoWrap(true),
							)
						})
					}
				}
			})

			metaParts := make([]string, 0, 4)
			if tags := materialCardTagLabels(item); len(tags) > 0 {
				limit := min(len(tags), 3)
				tagSummary := strings.Join(tags[:limit], " / ")
				if len(tags) > limit {
					tagSummary += fmt.Sprintf(" +%d", len(tags)-limit)
				}
				metaParts = append(metaParts, tagSummary)
			}
			if owner := strings.TrimSpace(item.OwnerLabel); owner != "" {
				metaParts = append(metaParts, owner)
			}
			if uploaded := formatCollectionTimestamp(effectiveCardUploadTime(entry)); uploaded != "" {
				metaParts = append(metaParts, uploaded)
			}
			if len(metaParts) == 0 {
				if trimmed := strings.TrimSpace(item.RelativePath); trimmed != "" {
					metaParts = append(metaParts, trimmed)
				}
			}
			if len(metaParts) == 0 {
				metaParts = append(metaParts, materialKindLabel(kind))
			}
			ui.Text(strings.Join(metaParts, " · ")).Style(
				s.Width(s.Fill),
				s.MinWidth(0),
				s.FontSize(11),
				s.TextColor(s.Palette.TextMuted),
				s.SingleLine(true),
			)
		})

		ui.Row().Style(s.Shrink(0), s.Gap(8), s.Align(s.Center)).Children(func() {
			if !entry.Missing && item.HasDownloadCount {
				ui.Text(fmt.Sprintf("下载 %d 次", item.DownloadCount)).Style(
					s.FontSize(11),
					s.TextColor(s.Palette.TextMuted),
					s.NoWrap(true),
				)
			}
			if sizeText := formatMaterialSize(item.SizeBytes); sizeText != "" {
				ui.Text(sizeText).Style(
					s.Width(68),
					s.FontSize(11),
					s.TextColor(s.Palette.TextMuted),
					s.TextAlign(s.End),
					s.NoWrap(true),
				)
			}
			if opts.ShowRowActions && !entry.Missing {
				if opts.OnOpen != nil {
					ui.ButtonBase().Label("预览："+materialName(item)).Tooltip("预览").Style(
						s.Width(28),
						s.Height(28),
						s.Radius(7),
						s.Align(s.Center),
						s.Justify(s.Center),
						s.Background(s.Transparent),
						s.Hover(s.Background(shellCanvasActive)),
						s.Dynamic(a.interactiveCursorAttr),
					).Children(func() {
						iconName := "eye"
						if kind == "video" {
							iconName = "play"
						}
						studioIcon(iconName).Style(s.Width(13), s.Height(13), s.TextColor(s.Palette.TextMuted))
					}).OnClick(func() {
						opts.OnOpen(entry)
					})
				}
				if opts.OnDownload != nil {
					ui.ButtonBase().Label("下载："+materialName(item)).Tooltip("下载").Style(
						s.Width(28),
						s.Height(28),
						s.Radius(7),
						s.Align(s.Center),
						s.Justify(s.Center),
						s.Background(s.Transparent),
						s.Hover(s.Background(shellCanvasActive)),
						s.Dynamic(a.interactiveCursorAttr),
					).Disabled(func() bool {
						return !a.ServiceAvailable() || a.downloadBusy.Get()
					}).Children(func() {
						studioIcon("download").Style(s.Width(13), s.Height(13), s.TextColor(s.Palette.TextMuted))
					}).OnClick(func() {
						opts.OnDownload(entry)
					})
				}
			}
		})
	})
}

func (a *App) mediaListRowThumbnail(entry mediaCardItem, kind string, opts mediaCardListOptions, hovered *ui.Signal[bool]) {
	video := a.hoverVideo(entry, kind, hovered)
	box := ui.Box().Style(
		s.Width(92),
		s.Height(52),
		s.NoShrink(true),
		s.Radius(8),
		s.Overflow(s.Clip),
		s.Position(s.Relative),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Background(shellCardHeaderBg),
		s.BorderWidth(1),
		s.BorderColor(shellCardBorder),
	)
	preview := a.loadMediaPosterSignal(box, entry, kind)
	box.Children(func() {
		ui.Dynamic(func() {
			if video != nil && video.Get() != nil {
				ui.Video(video.Get()).Fit(ui.Contain).Style(s.Width(s.Fill), s.Height(s.Fill))
				return
			}
			if preview != nil && preview.Get() != nil {
				ui.Image(func() ui.ImageSource { return preview.Get() }).Fit(ui.Cover).Style(s.Width(s.Fill), s.Height(s.Fill))
				return
			}
			studioIcon(fileIconForKind(kind)).Style(s.Width(20), s.Height(20), s.TextColor(materialIconColor(kind)))
		})
		if opts.ShowPlayOverlay && !entry.Missing && kind == "video" {
			ui.Box().Style(
				s.Position(s.Absolute),
				s.Width(24),
				s.Height(24),
				s.Radius(12),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Background(s.RGBA(0, 0, 0, 0.56)),
			).Hidden(func() bool {
				return !hovered.Get() || (video != nil && video.Get() != nil)
			}).Children(func() {
				studioIcon("play").Style(s.Width(11), s.Height(11), s.TextColor(s.Hex("#ffffff")))
			})
		}
	})
}

func materialName(item Material) string {
	if strings.TrimSpace(item.Name) != "" {
		return item.Name
	}
	if strings.TrimSpace(item.RelativePath) != "" {
		return path.Base(strings.ReplaceAll(item.RelativePath, "\\", "/"))
	}
	return item.ID
}

func materialKind(item Material) string {
	materialPath := strings.ReplaceAll(item.RelativePath, "\\", "/")
	extension := strings.ToLower(path.Ext(materialPath))
	if extension == "" {
		extension = strings.ToLower(path.Ext(strings.ReplaceAll(materialName(item), "\\", "/")))
	}
	switch extension {
	case ".jpg", ".jpeg", ".png", ".gif", ".webp", ".heic", ".bmp":
		return "image"
	case ".mp4", ".mov", ".m4v", ".avi", ".mkv", ".webm":
		return "video"
	case ".mp3", ".wav", ".aac", ".flac", ".m4a", ".aiff", ".ogg":
		return "audio"
	case ".xls", ".xlsx", ".csv", ".numbers":
		return "spreadsheet"
	case ".doc", ".docx", ".pdf", ".ppt", ".pptx", ".key", ".pages":
		return "document"
	case ".txt", ".md", ".rtf", ".json", ".srt", ".vtt":
		return "text"
	case ".zip", ".rar", ".7z", ".tar", ".gz":
		return "archive"
	default:
		return "file"
	}
}

func fileIconForKind(kind string) string {
	switch kind {
	case "image":
		return "image"
	case "video":
		return "video"
	case "audio":
		return "audio"
	case "spreadsheet":
		return "spreadsheet"
	default:
		return "document"
	}
}

func materialIconColor(kind string) s.Color {
	if kind == "spreadsheet" {
		return s.Hex("#34c759")
	}
	return s.Hex("#2f8cff")
}

func materialTypeLabel(item Material) string {
	materialPath := strings.ReplaceAll(item.RelativePath, "\\", "/")
	extension := path.Ext(materialPath)
	if extension == "" {
		extension = path.Ext(strings.ReplaceAll(materialName(item), "\\", "/"))
	}
	extension = strings.TrimPrefix(strings.ToUpper(extension), ".")
	if extension == "" {
		return "文件"
	}
	return extension
}

func formatMaterialSize(size int64) string {
	if size <= 0 {
		return ""
	}
	const unit = 1024
	if size < unit {
		return fmt.Sprintf("%d B", size)
	}
	value := float64(size)
	units := []string{"KB", "MB", "GB", "TB"}
	for _, label := range units {
		value /= unit
		if value < unit || label == "TB" {
			return fmt.Sprintf("%.1f %s", value, label)
		}
	}
	return ""
}

func effectiveCardUploadTime(entry mediaCardItem) string {
	if trimmed := strings.TrimSpace(entry.Material.UploadTime); trimmed != "" {
		return trimmed
	}
	return strings.TrimSpace(entry.UploadTime)
}

func shortMaterialTagLabel(raw string) string {
	cleaned := strings.TrimSpace(strings.ReplaceAll(raw, "\\", "/"))
	if cleaned == "" {
		return ""
	}
	parts := strings.Split(cleaned, "/")
	for idx := len(parts) - 1; idx >= 0; idx-- {
		if segment := strings.TrimSpace(parts[idx]); segment != "" {
			return segment
		}
	}
	return cleaned
}

func materialCardTagLabels(item Material) []string {
	rawTags := item.Tags
	if len(rawTags) == 0 && strings.TrimSpace(item.Category) != "" {
		rawTags = strings.Split(item.Category, " / ")
	}
	if len(rawTags) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(rawTags))
	labels := make([]string, 0, len(rawTags))
	for _, raw := range rawTags {
		label := shortMaterialTagLabel(raw)
		if label == "" {
			continue
		}
		if _, exists := seen[label]; exists {
			continue
		}
		seen[label] = struct{}{}
		labels = append(labels, label)
	}
	return labels
}

func ownerAvatarInitial(owner string) string {
	trimmed := strings.TrimSpace(owner)
	if trimmed == "" {
		return "?"
	}
	r, _ := utf8.DecodeRuneInString(trimmed)
	if r == utf8.RuneError {
		return "?"
	}
	return strings.ToUpper(string(r))
}

func formatCardUploadTime(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	for _, layout := range []string{"2006-01-02 15:04:05", time.RFC3339, "2006-01-02"} {
		if parsed, err := time.Parse(layout, trimmed); err == nil {
			if parsed.Year() == time.Now().Year() {
				if layout == "2006-01-02" {
					return parsed.Format("01-02")
				}
				return parsed.Format("01-02 15:04")
			}
			return parsed.Format("2006-01-02")
		}
	}
	return trimmed
}

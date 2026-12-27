package ui

import (
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *App) shell() {
	ui.DynamicOn(a.selectedPage.Get, func(page Page) {
		if page == PageSettings {
			a.settingsPage()
			return
		}
		a.workspace(page)
	})
}

func (a *App) workspace(page Page) {
	ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Dynamic(func() s.Attr {
		if a.sidebarExpanded.Get() {
			return a.sidebarSurfaceBackground()
		}
		return s.Background(shellCanvasBg)
	})).Children(func() {
		ui.Show(a.sidebarExpanded.Get, func() {
			a.mainSidebar()
		})
		ui.Box().Style(
			s.Grow(1),
			s.Width(0),
			s.Height(s.Fill),
			s.MinWidth(0),
			s.Background(shellCanvasBg),
			s.Overflow(s.Clip),
			s.Dynamic(func() s.Attr {
				if a.sidebarExpanded.Get() {
					return s.Radius(canvasCornerRadius, 0, 0, 0)
				}
				return s.Radius(0)
			}),
		).Children(func() {
			ui.DynamicOn(func() bool {
				return (page == PageMaterials || page == PageCollections) && a.previewMaterial.Get() != nil
			}, func(previewOpen bool) {
				if !previewOpen {
					a.workspaceMainColumn(page, false)
					return
				}
				ui.Split(
					a.previewWidth,
					func() {
						a.workspaceMainColumn(page, true)
					},
					func() {
						a.materialPreviewPane()
					},
				).Second().Limits(ui.SplitLimits{
					FirstMin:  workspaceMainMinWidth,
					SecondMin: previewMinWidth,
					SecondMax: previewMaxWidth,
				}).Reset(previewDefaultWidth).Style(s.Width(s.Fill), s.Height(s.Fill))
			})
		})
	})
}

func (a *App) workspaceMainColumn(page Page, previewOpen bool) {
	ui.Column().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.MinWidth(0),
		s.Background(shellCanvasBg),
	).Children(func() {
		ui.Dynamic(func() {
			if !a.sidebarExpanded.Get() {
				a.collapsedWindowControlsBand(previewOpen)
				return
			}
			if previewOpen {
				a.splitMainTopBar(page)
				return
			}
			if page == PageCollections || page == PageUploadVideos {
				return
			}
			a.canvasTopDragBand()
		})
		ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Height(0), s.MinWidth(0)).Children(func() {
			ui.Show(func() bool { return a.dragNotice.Get() != "" }, func() {
				ui.Row().Style(s.Width(s.Fill), s.Padding(6, 14), s.Align(s.Center), s.Background(shellCardBg)).Children(func() {
					ui.Text(a.dragNotice).Style(s.Grow(1), s.FontSize(12), s.TextColor(s.Palette.Text))
					ui.Button("关闭提示").OnClick(func() { a.dragNotice.Set("") })
				})
			})
			if page == PageUploadVideos {
				a.videoUploadPage()
				return
			}
			if page == PageCollections {
				a.collectionsPage()
				return
			}
			a.materialsPage()
		})
	})
}

func (a *App) mainSidebar() {
	ui.Column().Style(
		s.Width(sidebarWidth),
		s.Height(s.Fill),
		s.NoShrink(true),
		s.Dynamic(a.sidebarSurfaceBackground),
	).Children(func() {
		a.sidebarWindowControlsBand()
		a.sidebarBrandHeader()
		ui.Column().Style(s.Width(s.Fill), s.Padding(4, 8, 8, 8), s.Gap(2)).Children(func() {
			a.navButton("上传成片", "upload", PageUploadVideos)
			a.navButton("素材库", "library", PageMaterials)
			a.navButton("我的合集", "folder", PageCollections)
			a.sidebarActionItem("连接诊断", "diagnostic", a.openDiagnostics)
		})
		ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(8, 8, 12, 8), s.Gap(2)).Children(func() {
				ui.Text("工作区").Style(
					s.Padding(6, 10, 4, 10),
					s.FontSize(11),
					s.FontWeight(s.Medium),
					s.TextColor(s.Palette.TextMuted),
				)
				ui.Text(a.globalError).Style(
					s.Padding(6, 10),
					s.FontSize(11),
					s.TextColor(s.Palette.Danger),
				).Hidden(func() bool { return a.globalError.Get() == "" })
			})
		})
		a.sidebarAccountFooter()
	})
}

func windowControlsBandHeight(insets ui.TitleBar) float32 {
	if insets.Left > 0 && insets.Right == 0 && insets.Bottom > 0 && (insets.Height == 0 || insets.Bottom < insets.Height) {
		return max(2*insets.Bottom-trafficLightHeight, windowControlBtnSize)
	}
	if insets.Height > 0 {
		return max(insets.Height, windowControlBtnSize)
	}
	return windowBandMinHeight
}

func (a *App) sidebarWindowControlsBand() {
	bar := ui.Current().TitleBar()
	ui.Row().DragWindow().Style(
		s.Width(s.Fill),
		s.Align(s.Center),
		s.NoShrink(true),
		s.Dynamic(func() s.Attr {
			insets := bar.Get()
			return s.Of(
				s.Height(windowControlsBandHeight(insets)),
				s.Padding(0, 10, 0, insets.Left+8),
			)
		}),
	).Children(func() {
		a.windowControlIconButton("收起侧栏", "sidebar", shellSidebarHover, nil, func() {
			a.setSidebarExpanded(false)
		})
		ui.Spacer()
		a.windowControlIconButton("后退", "back", shellSidebarHover, func() bool {
			return !a.canGoBack.Get()
		}, a.goBack)
		ui.Box().Style(s.Width(4))
		a.windowControlIconButton("前进", "forward", shellSidebarHover, func() bool {
			return !a.canGoForward.Get()
		}, a.goForward)
	})
}

func (a *App) collapsedWindowControlsBand(previewOpen bool) {
	bar := ui.Current().TitleBar()
	ui.Row().DragWindow().Style(
		s.Width(s.Fill),
		s.Align(s.Center),
		s.NoShrink(true),
		s.Dynamic(func() s.Attr {
			if previewOpen {
				return s.Of(s.BorderWidth(0, 0, 1, 0), s.BorderColor(shellHairline))
			}
			return s.Attr{}
		}),
		s.Dynamic(func() s.Attr {
			insets := bar.Get()
			rightPad := insets.Right + 16
			if previewOpen {
				rightPad = 12
			}
			return s.Of(
				s.Height(windowControlsBandHeight(insets)),
				s.Padding(0, rightPad, 0, insets.Left+8),
			)
		}),
	).Children(func() {
		a.windowControlIconButton("展开侧栏", "sidebar", shellCanvasHover, nil, func() {
			a.setSidebarExpanded(true)
		})
		ui.Box().Style(s.Width(8))
		a.windowControlIconButton("后退", "back", shellCanvasHover, func() bool {
			return !a.canGoBack.Get()
		}, a.goBack)
		ui.Box().Style(s.Width(4))
		a.windowControlIconButton("前进", "forward", shellCanvasHover, func() bool {
			return !a.canGoForward.Get()
		}, a.goForward)
		if previewOpen {
			ui.Box().Style(s.Width(10))
			ui.Text(func() string { return pageTitle(a.selectedPage.Get()) }).Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(s.Palette.TextMuted), s.NoWrap(true))
		}
		ui.Spacer()
	})
}

func (a *App) splitMainTopBar(page Page) {
	bar := ui.Current().TitleBar()
	ui.Row().DragWindow().Style(
		s.Width(s.Fill),
		s.Align(s.Center),
		s.NoShrink(true),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(shellHairline),
		s.Dynamic(func() s.Attr {
			insets := bar.Get()
			return s.Of(
				s.Height(windowControlsBandHeight(insets)),
				s.Padding(0, 14, 0, 18),
			)
		}),
	).Children(func() {
		title := "工作区 · 素材库"
		if page == PageCollections {
			title = "工作区 · 我的合集"
		}
		ui.Text(title).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(s.Palette.TextMuted), s.NoWrap(true))
		ui.Spacer()
		ui.Text(func() string {
			if page == PageCollections {
				if summary, ok := a.selectedCollectionSummary(); ok {
					return summary.Name
				}
				return ""
			}
			total := a.materialsTotal.Get()
			if total <= 0 {
				return ""
			}
			return fmt.Sprintf("共 %d 项", total)
		}).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.NoWrap(true))
	})
}

func (a *App) canvasTopDragBand() {
	bar := ui.Current().TitleBar()
	ui.Row().DragWindow().Style(
		s.Width(s.Fill),
		s.NoShrink(true),
		s.Dynamic(func() s.Attr {
			insets := bar.Get()
			height := float32(canvasTopDragHeight)
			if insets.Right > 0 && insets.Height > height {
				height = insets.Height
			}
			return s.Of(s.Height(height), s.Padding(0, insets.Right, 0, 0))
		}),
	)
}

func (a *App) windowControlIconButton(label, iconName string, hoverBg s.Color, disabled func() bool, action func()) {
	button := ui.ButtonBase().Label(label).Tooltip(label).Style(
		s.Width(windowControlBtnSize),
		s.Height(windowControlBtnSize),
		s.Radius(7),
		s.Background(s.Transparent),
		s.Hover(s.Background(hoverBg)),
	).Children(func() {
		studioIcon(iconName).Style(s.Width(15), s.Height(15), s.TextColor(s.Palette.TextMuted))
	}).OnClick(action)
	if disabled != nil {
		button.Disabled(disabled)
	}
}

func (a *App) sidebarBrandHeader() {
	notificationsOpen := ui.NewSignal(false)
	ui.Row().Style(
		s.Width(s.Fill),
		s.Height(36),
		s.Padding(0, 10, 0, 14),
		s.Align(s.Center),
		s.NoShrink(true),
	).Children(func() {
		ui.Text(AppDisplayName).Style(s.FontSize(16), s.FontWeight(s.Semibold))
		ui.Spacer()
		notifyBtn := ui.ButtonBase().Label("通知").Tooltip("通知").Style(
			s.Width(28),
			s.Height(28),
			s.Radius(7),
			s.Background(s.Transparent),
			s.Hover(s.Background(shellSidebarHover)),
			s.Dynamic(a.interactiveCursorAttr),
		).Children(func() {
			studioIcon("bell").Style(s.Width(15), s.Height(15), s.TextColor(s.Palette.TextMuted))
		}).OnClick(func() {
			notificationsOpen.Set(!notificationsOpen.Peek())
		})
		ui.PopoverBase(notifyBtn, notificationsOpen, func(panel ui.Element) {
			panel.Style(
				s.Width(240),
				s.Padding(12),
				s.Radius(12),
				s.Background(shellCardBg),
				s.BorderWidth(1),
				s.BorderColor(shellPopoverBorder),
				s.Shadow(s.BoxShadow{Y: 10, Blur: 26, Color: s.RGBA(0, 0, 0, 0.4)}),
			)
			ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
				ui.Text("通知").Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(s.Palette.Text))
				ui.Text("暂无新提醒").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			})
		}, ui.Placement{Side: ui.SideBottom, Align: s.End, Offset: 6})
		ui.Box().Style(s.Width(2))
		ui.ButtonBase().Label("搜索素材").Tooltip("搜索素材").Style(
			s.Width(28),
			s.Height(28),
			s.Radius(7),
			s.Background(s.Transparent),
			s.Hover(s.Background(shellSidebarHover)),
			s.Dynamic(a.interactiveCursorAttr),
		).Children(func() {
			studioIcon("search").Style(s.Width(15), s.Height(15), s.TextColor(s.Palette.TextMuted))
		}).OnClick(a.startNewMaterialSearch)
	})
}

func (a *App) sidebarActionItem(label, iconName string, action func()) {
	ui.ButtonBase().Label(label).Style(
		s.Width(s.Fill),
		s.Height(34),
		s.Padding(0, 10),
		s.Gap(10),
		s.Radius(8),
		s.Justify(s.Start),
		s.Background(s.Transparent),
		s.Hover(s.Background(shellSidebarHover)),
		s.Pressed(s.Background(shellSidebarActive)),
		s.Dynamic(a.interactiveCursorAttr),
	).Children(func() {
		studioIcon(iconName).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.TextMuted))
		ui.Text(label).Style(s.FontSize(13), s.NoWrap(true))
	}).OnClick(action)
}

func (a *App) navButton(label, iconName string, page Page) {
	ui.ButtonBase().Label(label).Style(
		s.Width(s.Fill),
		s.Height(34),
		s.Padding(0, 10),
		s.Gap(10),
		s.Radius(8),
		s.Justify(s.Start),
		s.Background(s.Transparent),
		s.Hover(s.Background(shellSidebarHover)),
		s.Pressed(s.Background(shellSidebarActive)),
		s.Dynamic(a.interactiveCursorAttr),
		s.Dynamic(func() s.Attr {
			if a.selectedPage.Get() == page {
				return s.Background(shellSidebarActive)
			}
			return s.Attr{}
		}),
	).Children(func() {
		studioIcon(iconName).Style(s.Width(16), s.Height(16), s.Dynamic(func() s.Attr {
			if a.selectedPage.Get() == page {
				return s.TextColor(s.Palette.Text)
			}
			return s.TextColor(s.Palette.TextMuted)
		}))
		ui.Text(label).Style(s.FontSize(13), s.NoWrap(true), s.Dynamic(func() s.Attr {
			if a.selectedPage.Get() == page {
				return s.FontWeight(s.Medium)
			}
			return s.Attr{}
		}))
	}).OnClick(func() {
		a.navigateToPage(page)
		a.globalError.Set("")
		if page == PageUploadVideos {
			if a.videoUploadWorkspace.Peek() == nil && !a.videoUploadLoading.Peek() {
				a.refreshVideoUploadWorkspace()
			}
			return
		}
		if page == PageMaterials {
			a.startMaterialSearch()
		}
		if page == PageCollections {
			a.refreshCollections()
		}
	})
}

func (a *App) sidebarServiceStatusRow() {
	ui.ButtonBase().Label("刷新授权目录").Style(
		s.Width(s.Fill),
		s.Padding(7, 10),
		s.Gap(9),
		s.Radius(8),
		s.Justify(s.Start),
		s.Background(s.Transparent),
		s.Hover(s.Background(shellSidebarHover)),
	).Disabled(func() bool {
		return !a.ServiceAvailable() || a.catalogBusy.Get()
	}).Children(func() {
		ui.Box().Style(
			s.Width(9),
			s.Height(9),
			s.Radius(5),
			s.NoShrink(true),
			s.Dynamic(func() s.Attr {
				if a.serviceStatus.Get() == "服务已连接" {
					return s.Background(loginStatusOnlineDot)
				}
				return s.Background(loginStatusOfflineDot)
			}),
		)
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(a.serviceStatus).Style(s.FontSize(12), s.NoWrap(true))
			ui.Text(a.catalogStatus).Style(s.FontSize(11), s.NoWrap(true), s.Dynamic(func() s.Attr {
				status := a.catalogStatus.Get()
				if !a.catalogBusy.Get() && status != mountUnavailableText && status != "授权目录尚未刷新" && !strings.HasPrefix(status, "授权目录已更新") {
					return s.TextColor(s.Palette.Danger)
				}
				return s.TextColor(s.Palette.TextMuted)
			}))
		})
	}).OnClick(a.refreshAuthorizedCatalog)
}

func (a *App) sidebarAccountFooter() {
	ui.Column().Style(s.Width(s.Fill), s.Padding(6, 8, 10, 8), s.NoShrink(true)).Children(func() {
		a.sidebarServiceStatusRow()
		profile := ui.ButtonBase().Label("账户与设置").Style(
			s.Width(s.Fill),
			s.Height(36),
			s.Padding(0, 8),
			s.Gap(9),
			s.Radius(8),
			s.Justify(s.Start),
			s.Background(s.Transparent),
			s.Hover(s.Background(shellSidebarHover)),
			s.Pressed(s.Background(shellSidebarActive)),
			s.Dynamic(func() s.Attr {
				if a.accountMenuOpen.Get() {
					return s.Background(shellSidebarActive)
				}
				return s.Attr{}
			}),
		).Children(func() {
			a.accountAvatar(24, 10)
			ui.Text(func() string { return accountDisplayName(a.account.Get()) }).Style(
				s.Grow(1),
				s.FontSize(13),
				s.FontWeight(s.Medium),
				s.NoWrap(true),
			)
		}).OnClick(func() {
			a.accountMenuOpen.Set(!a.accountMenuOpen.Peek())
		})

		ui.Popover(profile, a.accountMenuOpen, func(panel ui.Element) {
			panel.Style(
				s.Width(sidebarWidth-16),
				s.Padding(6),
				s.Radius(12),
				s.Background(shellPopoverBg),
				s.BorderWidth(1),
				s.BorderColor(shellPopoverBorder),
				s.Shadow(s.BoxShadow{Y: 8, Blur: 24, Color: shellShadowColor}),
			)
			ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Padding(6, 8, 8, 8), s.Align(s.Center)).Children(func() {
					a.accountAvatar(28, 10)
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
						ui.Text(func() string { return accountDisplayName(a.account.Get()) }).Style(
							s.FontSize(13),
							s.FontWeight(s.Medium),
							s.NoWrap(true),
						)
						ui.Text(AppDisplayName+" 员工版").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.NoWrap(true))
					})
				})
				shellDivider()
				ui.Column().Style(s.Width(s.Fill), s.Gap(3), s.Padding(6, 8)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
						ui.Text("服务状态").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
						ui.Spacer()
						ui.Text(a.serviceStatus).Style(s.FontSize(12), s.TextColor(s.Palette.Text))
					})
					ui.Text(a.catalogStatus).Style(s.FontSize(11), s.TextColor(s.Palette.Danger)).Hidden(func() bool {
						status := a.catalogStatus.Get()
						return status == mountUnavailableText || status == "授权目录尚未刷新" || strings.HasPrefix(status, "授权目录已更新")
					})
				})
				a.profileMenuItem("我的合集", "folder", "", true, func() {
					a.accountMenuOpen.Set(false)
					a.openCollectionsPage()
				})
				a.profileMenuItem("刷新授权内容", "refresh", "", false, func() {
					a.accountMenuOpen.Set(false)
					a.refreshAuthorizedCatalog()
				})
				shellDivider()
				a.profileMenuItem("个人资料", "person", "", false, func() {
					a.accountMenuOpen.Set(false)
					a.openSettings()
				})
				a.profileMenuItem("连接诊断", "diagnostic", "", false, func() {
					a.accountMenuOpen.Set(false)
					a.openDiagnostics()
				})
				a.profileMenuItem("设置", "settings", ui.ShortcutText(ui.Cmd, ui.KeyComma), false, func() {
					a.accountMenuOpen.Set(false)
					a.openSettings()
				})
				shellDivider()
				a.profileMenuItem("退出登录", "logout", "", false, func() {
					a.accountMenuOpen.Set(false)
					a.submitSignOut()
				})
			})
		}, ui.Placement{Side: ui.SideTop, Align: s.Start, Offset: 8})
	})
}

func (a *App) accountAvatar(size, fontSize float32) {
	ui.Box().Style(
		s.Width(size),
		s.Height(size),
		s.Radius(size/2),
		s.NoShrink(true),
		s.Background(shellAvatarBg),
		s.Align(s.Center),
		s.Justify(s.Center),
	).Children(func() {
		ui.Text(func() string { return accountAvatarMark(a.account.Get()) }).Style(
			s.FontSize(fontSize),
			s.FontWeight(s.Semibold),
			s.TextColor(shellAvatarText),
		)
	})
}

func (a *App) profileMenuItem(label, iconName, shortcut string, chevron bool, action func()) {
	ui.ButtonBase().Label(label).Style(
		s.Width(s.Fill),
		s.Height(32),
		s.Padding(0, 8),
		s.Gap(10),
		s.Radius(7),
		s.Justify(s.Start),
		s.Background(s.Transparent),
		s.Hover(s.Background(shellSidebarHover)),
		s.Pressed(s.Background(shellSidebarActive)),
	).Children(func() {
		studioIcon(iconName).Style(s.Width(15), s.Height(15), s.TextColor(s.Palette.TextMuted))
		ui.Text(label).Style(s.Grow(1), s.FontSize(13), s.NoWrap(true))
		if shortcut != "" {
			ui.Text(shortcut).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.NoWrap(true))
		}
		if chevron {
			studioIcon("chevron-right").Style(s.Width(13), s.Height(13), s.TextColor(s.Palette.TextMuted))
		}
	}).OnClick(action)
}

func shellDivider() {
	ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Margin(4, 0), s.Background(shellHairline))
}

func (a *App) materialsPage() {
	container := ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinWidth(0), s.Position(s.Relative), s.Background(shellCanvasBg))
	paneSize := container.Size()
	container.Children(func() {
		scroll := ui.ScrollView().TrackScroll(a.materialsScroll).Style(s.Width(s.Fill), s.Height(s.Fill))
		a.bindMaterialScroll(scroll)
		scroll.Children(func() {
			ui.Column().Style(
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Dynamic(func() s.Attr {
					paneWidth := paneSize.Get().Width
					hPad := float32(32)
					if paneWidth > 0 && paneWidth < 540 {
						hPad = 16
					} else if paneWidth > 0 && paneWidth < 700 {
						hPad = 20
					}
					topPad := float32(12)
					if a.previewMaterial.Get() != nil {
						topPad = 16
					}
					bottomPad := float32(44)
					if a.selectedMaterialIDs.Get() != "" {
						bottomPad = 100
					}
					return s.Padding(topPad, hPad, bottomPad, hPad)
				}),
			).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.MaxWidth(1440), s.Gap(18)).Children(func() {
					a.materialsToolbar(paneSize)
					a.materialTagFilters(paneSize)
					a.materialResults()
					a.materialsFooter()
				})
			})
		})
		a.materialsRefreshNotice()
		a.materialSelectionToolbar()
	})
}

func (a *App) materialsToolbar(paneSize ui.Reader[ui.Size]) {
	ui.Row().Style(s.Width(s.Fill), s.MinHeight(42), s.Wrap(true), s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Text("素材库").Style(
			s.FontWeight(s.Semibold),
			s.NoWrap(true),
			s.Dynamic(func() s.Attr {
				paneWidth := paneSize.Get().Width
				if paneWidth > 0 && paneWidth < 600 {
					return s.FontSize(20)
				}
				return s.FontSize(24)
			}),
		)
		ui.Spacer()
		ui.ButtonBase().Label("网格视图").Tooltip("网格视图").Style(
			s.Width(32),
			s.Height(32),
			s.Radius(16),
			s.Dynamic(func() s.Attr {
				if a.materialsLayout.Get() == "grid" {
					return s.Background(shellCanvasActive)
				}
				return s.Background(s.Transparent)
			}),
			s.Hover(s.Background(shellCanvasHover)),
		).Children(func() {
			studioIcon("grid").Style(s.Width(15), s.Height(15), s.Dynamic(func() s.Attr {
				if a.materialsLayout.Get() == "grid" {
					return s.TextColor(s.Palette.Text)
				}
				return s.TextColor(s.Palette.TextMuted)
			}))
		}).OnClick(func() { a.setMaterialsLayout("grid") })
		ui.ButtonBase().Label("列表视图").Tooltip("列表视图").Style(
			s.Width(32),
			s.Height(32),
			s.Radius(16),
			s.Dynamic(func() s.Attr {
				if a.materialsLayout.Get() == "list" {
					return s.Background(shellCanvasActive)
				}
				return s.Background(s.Transparent)
			}),
			s.Hover(s.Background(shellCanvasHover)),
		).Children(func() {
			studioIcon("list").Style(s.Width(15), s.Height(15), s.Dynamic(func() s.Attr {
				if a.materialsLayout.Get() == "list" {
					return s.TextColor(s.Palette.Text)
				}
				return s.TextColor(s.Palette.TextMuted)
			}))
		}).OnClick(func() { a.setMaterialsLayout("list") })
		a.materialUploadTimeButton()
		a.materialSortButton()
		ui.Row().Style(
			s.Dynamic(func() s.Attr {
				paneWidth := paneSize.Get().Width
				if paneWidth > 0 && paneWidth < 500 {
					return s.Width(148)
				}
				if paneWidth > 0 && paneWidth < 660 {
					return s.Width(176)
				}
				return s.Width(236)
			}),
			s.Height(34),
			s.Gap(7),
			s.Padding(0, 12),
			s.Align(s.Center),
			s.Radius(17),
			s.Background(s.Transparent),
			s.BorderWidth(1),
			s.BorderColor(shellInputBorder),
		).Children(func() {
			studioIcon("search").Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.TextMuted))
			ui.TextInput(a.searchKeyword).Placeholder("搜索素材库").OnSubmit(a.startMaterialSearch).Label("搜索素材库").Style(
				s.Grow(1),
				s.Width(0),
				s.Height(30),
				s.Padding(0),
				s.BorderWidth(0),
				s.Background(s.Transparent),
			)
		})
		ui.ButtonBase().Label("重置").Tooltip("重置搜索与筛选条件").Style(
			s.Height(34),
			s.Padding(0, 14),
			s.Gap(5),
			s.Radius(17),
			s.Background(shellPrimaryPillBg),
			s.TextColor(shellPrimaryPillText),
			s.Hover(s.Background(shellPrimaryPillHover)),
			s.Dynamic(a.interactiveCursorAttr),
		).Children(func() {
			studioIcon("refresh").Style(s.Width(13), s.Height(13), s.TextColor(shellPrimaryPillText))
			ui.Text("重置").Style(s.FontSize(13), s.FontWeight(s.Medium), s.TextColor(shellPrimaryPillText), s.NoWrap(true))
		}).OnClick(a.resetMaterialFilters)
	})
}

func (a *App) materialUploadTimeButton() {
	trigger := ui.ButtonBase().Label("上传时间").Tooltip("按上传时间筛选").Style(
		s.Height(34),
		s.Padding(0, 12),
		s.Gap(6),
		s.Radius(17),
		s.BorderWidth(1),
		s.BorderColor(shellInputBorder),
		s.Hover(s.Background(shellCanvasHover)),
		s.Dynamic(a.interactiveCursorAttr),
		s.Dynamic(func() s.Attr {
			if a.uploadTimeStart.Get() != "" && a.uploadTimeEnd.Get() != "" {
				return s.Background(shellCanvasActive)
			}
			return s.Background(s.Transparent)
		}),
	).Children(func() {
		studioIcon("calendar").Style(s.Width(14), s.Height(14), s.Dynamic(func() s.Attr {
			if a.uploadTimeStart.Get() != "" && a.uploadTimeEnd.Get() != "" {
				return s.TextColor(s.Palette.Text)
			}
			return s.TextColor(s.Palette.TextMuted)
		}))
		ui.Text(a.uploadTimeSummary).Style(
			s.FontSize(12),
			s.NoWrap(true),
			s.Dynamic(func() s.Attr {
				if a.uploadTimeStart.Get() != "" && a.uploadTimeEnd.Get() != "" {
					return s.Of(s.FontWeight(s.Medium), s.TextColor(s.Palette.Text))
				}
				return s.TextColor(s.Palette.TextMuted)
			}),
		)
		studioIcon("chevron-down").Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.TextMuted))
	}).OnClick(a.toggleUploadTimePopover)

	ui.Popover(trigger, a.uploadTimePopoverOpen, func(panel ui.Element) {
		panel.Style(
			s.Padding(0),
			s.Radius(12),
			s.Background(shellPopoverBg),
			s.BorderWidth(1),
			s.BorderColor(shellPopoverBorder),
			s.Shadow(s.BoxShadow{Y: 8, Blur: 24, Color: shellShadowColor}),
			s.Overflow(s.Clip),
		)
		ui.Row().Style(s.Align(s.Stretch)).Children(func() {
			ui.Column().Style(s.Width(116), s.NoShrink(true), s.Padding(10, 8), s.Gap(2)).Children(func() {
				for _, preset := range uploadTimePresets {
					currentPreset := preset
					ui.ButtonBase().Label(currentPreset).Style(
						s.Width(s.Fill),
						s.Height(32),
						s.Padding(0, 12),
						s.Radius(6),
						s.Align(s.Center),
						s.Justify(s.Start),
						s.Dynamic(a.interactiveCursorAttr),
						s.Dynamic(func() s.Attr {
							if a.uploadTimeLabel.Get() == currentPreset {
								return s.Background(shellSidebarActive)
							}
							return s.Background(s.Transparent)
						}),
						s.Hover(s.Background(shellSidebarHover)),
					).Children(func() {
						ui.Text(currentPreset).Style(
							s.FontSize(13),
							s.NoWrap(true),
							s.Dynamic(func() s.Attr {
								if a.uploadTimeLabel.Get() == currentPreset {
									return s.Of(s.FontWeight(s.Medium), s.TextColor(s.Palette.Text))
								}
								return s.TextColor(s.Palette.Text)
							}),
						)
					}).OnClick(func() {
						a.applyUploadTimePreset(currentPreset)
					})
				}
				ui.Show(func() bool {
					return a.uploadTimeStart.Get() != "" && a.uploadTimeEnd.Get() != ""
				}, func() {
					ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Margin(4, 4), s.Background(shellHairline))
					ui.ButtonBase().Label("全部时间").Style(
						s.Width(s.Fill),
						s.Height(30),
						s.Padding(0, 12),
						s.Radius(6),
						s.Align(s.Center),
						s.Justify(s.Start),
						s.Background(s.Transparent),
						s.Hover(s.Background(shellSidebarHover)),
						s.Dynamic(a.interactiveCursorAttr),
					).Children(func() {
						ui.Text("全部时间").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.NoWrap(true))
					}).OnClick(a.clearUploadTimeFilter)
				})
			})
			ui.Box().Style(s.Width(1), s.NoShrink(true), s.Background(shellHairline))
			a.uploadTimeDualMonthCalendar()
		})
	}, ui.Placement{Side: ui.SideBottom, Align: s.End, Offset: 8})
}

var uploadCalendarWeekdays = []string{"一", "二", "三", "四", "五", "六", "日"}

func (a *App) visibleUploadCalendarMonth(offset int) time.Time {
	base := a.uploadCalendarMonth.Get()
	if base.IsZero() {
		base = firstOfMonth(time.Now())
	}
	return firstOfMonth(base.AddDate(0, offset, 0))
}

func (a *App) peekUploadCalendarMonth(offset int) time.Time {
	base := a.uploadCalendarMonth.Peek()
	if base.IsZero() {
		base = firstOfMonth(time.Now())
	}
	return firstOfMonth(base.AddDate(0, offset, 0))
}

func uploadCalendarGridCell(month time.Time, slotIndex int) (time.Time, bool) {
	mondayOffset := (int(month.Weekday()) + 6) % 7
	cellDate := month.AddDate(0, 0, slotIndex-mondayOffset)
	inMonth := cellDate.Year() == month.Year() && cellDate.Month() == month.Month()
	return cellDate, inMonth
}

func (a *App) activeUploadCalendarSpan() (time.Time, time.Time, bool) {
	anchor := a.uploadRangeAnchor.Get()
	if !anchor.IsZero() {
		hover := a.uploadRangeHover.Get()
		if hover.IsZero() {
			hover = anchor
		}
		start := startOfLocalDay(anchor)
		end := startOfLocalDay(hover)
		if end.Before(start) {
			start, end = end, start
		}
		return start, end, true
	}
	draft := a.uploadDateRangeDraft.Get()
	if draft.IsZero() {
		return time.Time{}, time.Time{}, false
	}
	start := startOfLocalDay(draft.Start)
	end := startOfLocalDay(draft.End)
	if end.Before(start) {
		start, end = end, start
	}
	return start, end, true
}

func (a *App) uploadTimeDualMonthCalendar() {
	ui.Column().Style(s.Padding(16, 18), s.Gap(10), s.NoShrink(true)).Children(func() {
		ui.Row().Style(s.Gap(24), s.Align(s.Center)).Children(func() {
			ui.Row().Style(s.Width(238), s.Height(28), s.Align(s.Center)).Children(func() {
				ui.ButtonBase().Label("上个月份").Style(
					s.Width(28),
					s.Height(28),
					s.Radius(6),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Background(s.Transparent),
					s.Hover(s.Background(shellSidebarHover)),
					s.Dynamic(a.interactiveCursorAttr),
				).Children(func() {
					studioIcon("back").Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.Text))
				}).OnClick(func() {
					a.stepUploadCalendarMonth(-1)
				})
				ui.Spacer()
				ui.Text(func() string {
					month := a.visibleUploadCalendarMonth(0)
					return fmt.Sprintf("%d年%d月", month.Year(), int(month.Month()))
				}).Style(s.FontSize(14), s.FontWeight(s.Medium), s.NoWrap(true))
				ui.Spacer()
				ui.Box().Style(s.Width(28), s.Height(28))
			})
			ui.Row().Style(s.Width(238), s.Height(28), s.Align(s.Center)).Children(func() {
				ui.Box().Style(s.Width(28), s.Height(28))
				ui.Spacer()
				ui.Text(func() string {
					month := a.visibleUploadCalendarMonth(1)
					return fmt.Sprintf("%d年%d月", month.Year(), int(month.Month()))
				}).Style(s.FontSize(14), s.FontWeight(s.Medium), s.NoWrap(true))
				ui.Spacer()
				ui.ButtonBase().Label("下个月份").Style(
					s.Width(28),
					s.Height(28),
					s.Radius(6),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Background(s.Transparent),
					s.Hover(s.Background(shellSidebarHover)),
					s.Dynamic(a.interactiveCursorAttr),
				).Children(func() {
					studioIcon("forward").Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.Text))
				}).OnClick(func() {
					a.stepUploadCalendarMonth(1)
				})
			})
		})
		ui.Row().Style(s.Gap(24), s.Align(s.Start)).Children(func() {
			a.uploadCalendarMonthGrid(0)
			a.uploadCalendarMonthGrid(1)
		})
	})
}

func (a *App) uploadCalendarMonthGrid(monthOffset int) {
	today := startOfLocalDay(time.Now())
	ui.Column().Style(s.Width(238), s.Gap(2), s.NoShrink(true)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(28), s.Align(s.Center)).Children(func() {
			for _, weekday := range uploadCalendarWeekdays {
				ui.Box().Style(s.Width(34), s.Height(28), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Text(weekday).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.NoWrap(true))
				})
			}
		})
		for week := 0; week < 6; week++ {
			ui.Row().Style(s.Width(s.Fill), s.Height(34), s.Align(s.Center)).Children(func() {
				for col := 0; col < 7; col++ {
					slotIndex := week*7 + col
					colIndex := col
					cell := ui.ButtonBase().Label(func() string {
						month := a.visibleUploadCalendarMonth(monthOffset)
						cellDate, inMonth := uploadCalendarGridCell(month, slotIndex)
						if !inMonth {
							return ""
						}
						return cellDate.Format("2006-01-02")
					}).Style(
						s.Width(34),
						s.Height(34),
						s.Padding(0),
						s.Align(s.Center),
						s.Justify(s.Center),
						s.Dynamic(a.interactiveCursorAttr),
						s.Dynamic(func() s.Attr {
							month := a.visibleUploadCalendarMonth(monthOffset)
							cellDate, inMonth := uploadCalendarGridCell(month, slotIndex)
							if !inMonth {
								return s.Background(s.Transparent)
							}
							spanStart, spanEnd, hasSpan := a.activeUploadCalendarSpan()
							if !hasSpan || spanStart.Equal(spanEnd) || cellDate.Before(spanStart) || cellDate.After(spanEnd) {
								return s.Background(s.Transparent)
							}
							var leftRadius, rightRadius float32
							nextDay := cellDate.AddDate(0, 0, 1)
							if cellDate.Equal(spanStart) || colIndex == 0 || cellDate.Day() == 1 {
								leftRadius = 8
							}
							if cellDate.Equal(spanEnd) || colIndex == 6 || nextDay.Month() != cellDate.Month() {
								rightRadius = 8
							}
							return s.Of(
								s.Background(s.Palette.Accent.Alpha(0.16)),
								s.Radius(leftRadius, rightRadius, rightRadius, leftRadius),
							)
						}),
					)
					cell.OnHover(func(inside bool) {
						if !inside || a.uploadRangeAnchor.Peek().IsZero() {
							return
						}
						month := a.peekUploadCalendarMonth(monthOffset)
						cellDate, _ := uploadCalendarGridCell(month, slotIndex)
						a.uploadRangeHover.Set(cellDate)
					})
					cell.OnClick(func() {
						month := a.peekUploadCalendarMonth(monthOffset)
						cellDate, _ := uploadCalendarGridCell(month, slotIndex)
						a.pickUploadCalendarDay(cellDate)
					})
					cell.Children(func() {
						ui.Box().Style(
							s.Width(30),
							s.Height(30),
							s.Radius(8),
							s.Align(s.Center),
							s.Justify(s.Center),
							s.Dynamic(func() s.Attr {
								month := a.visibleUploadCalendarMonth(monthOffset)
								cellDate, inMonth := uploadCalendarGridCell(month, slotIndex)
								spanStart, spanEnd, hasSpan := a.activeUploadCalendarSpan()
								if inMonth && hasSpan && (cellDate.Equal(spanStart) || cellDate.Equal(spanEnd)) {
									return s.Background(s.Palette.Accent)
								}
								if inMonth && cellDate.Equal(today) {
									return s.Of(s.Background(shellSidebarHover), s.Hover(s.Background(shellSidebarActive)))
								}
								return s.Of(s.Background(s.Transparent), s.Hover(s.Background(shellSidebarHover)))
							}),
						).Children(func() {
							ui.Text(func() string {
								month := a.visibleUploadCalendarMonth(monthOffset)
								cellDate, _ := uploadCalendarGridCell(month, slotIndex)
								return fmt.Sprintf("%d", cellDate.Day())
							}).Style(
								s.FontSize(13),
								s.NoWrap(true),
								s.Dynamic(func() s.Attr {
									month := a.visibleUploadCalendarMonth(monthOffset)
									cellDate, inMonth := uploadCalendarGridCell(month, slotIndex)
									if !inMonth {
										return s.TextColor(s.Palette.TextMuted.Alpha(0.55))
									}
									spanStart, spanEnd, hasSpan := a.activeUploadCalendarSpan()
									if hasSpan && (cellDate.Equal(spanStart) || cellDate.Equal(spanEnd)) {
										return s.Of(s.FontWeight(s.Medium), s.TextColor(s.Palette.AccentText))
									}
									if cellDate.Equal(today) {
										return s.Of(s.FontWeight(s.Medium), s.TextColor(s.Palette.Text))
									}
									return s.TextColor(s.Palette.Text)
								}),
							)
						})
					})
				}
			})
		}
	})
}

func (a *App) materialSortButton() {
	trigger := ui.ButtonBase().Label("排序").Tooltip("素材排序方式").Style(
		s.Height(34),
		s.Padding(0, 12),
		s.Gap(6),
		s.Radius(17),
		s.BorderWidth(1),
		s.BorderColor(shellInputBorder),
		s.Hover(s.Background(shellCanvasHover)),
		s.Dynamic(a.interactiveCursorAttr),
		s.Dynamic(func() s.Attr {
			if a.sortValue.Get() != "" {
				return s.Background(shellCanvasActive)
			}
			return s.Background(s.Transparent)
		}),
	).Children(func() {
		studioIcon("sort").Style(s.Width(14), s.Height(14), s.Dynamic(func() s.Attr {
			if a.sortValue.Get() != "" {
				return s.TextColor(s.Palette.Text)
			}
			return s.TextColor(s.Palette.TextMuted)
		}))
		ui.Text(a.materialSortSummary).Style(
			s.FontSize(12),
			s.NoWrap(true),
			s.Dynamic(func() s.Attr {
				if a.sortValue.Get() != "" {
					return s.Of(s.FontWeight(s.Medium), s.TextColor(s.Palette.Text))
				}
				return s.TextColor(s.Palette.TextMuted)
			}),
		)
		studioIcon("chevron-down").Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.TextMuted))
	}).OnClick(a.toggleSortPopover)

	ui.Popover(trigger, a.sortPopoverOpen, func(panel ui.Element) {
		panel.Style(
			s.Width(168),
			s.Padding(6),
			s.Radius(12),
			s.Background(shellPopoverBg),
			s.BorderWidth(1),
			s.BorderColor(shellPopoverBorder),
			s.Shadow(s.BoxShadow{Y: 8, Blur: 24, Color: shellShadowColor}),
		)
		ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
			for _, option := range materialSortOptions {
				currentOption := option
				ui.ButtonBase().Label(currentOption.Label).Style(
					s.Width(s.Fill),
					s.Height(32),
					s.Padding(0, 10),
					s.Gap(8),
					s.Radius(8),
					s.Justify(s.Start),
					s.Hover(s.Background(shellSidebarHover)),
					s.Dynamic(a.interactiveCursorAttr),
					s.Dynamic(func() s.Attr {
						if a.sortValue.Get() == currentOption.Value {
							return s.Background(shellSidebarActive)
						}
						return s.Background(s.Transparent)
					}),
				).Children(func() {
					ui.Text(currentOption.Label).Style(s.Grow(1), s.FontSize(13), s.NoWrap(true))
					studioIcon("check").Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.Text)).Hidden(func() bool {
						return a.sortValue.Get() != currentOption.Value
					})
				}).OnClick(func() {
					a.selectMaterialSort(currentOption.Value)
				})
			}
		})
	}, ui.Placement{Side: ui.SideBottom, Align: s.End, Offset: 8})
}

func (a *App) materialTagFilters(paneSize ui.Reader[ui.Size]) {
	ui.Dynamic(func() {
		tagsError := a.materialTagsError.Get()
		loading := a.materialTagsLoading.Get()
		snapshot := a.materialTags.Get()

		if tagsError != "" {
			ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center), s.Padding(4, 0)).Children(func() {
				ui.Text(tagsError).Style(s.FontSize(12), s.TextColor(s.Palette.Danger))
				ui.ButtonBase().Label("重试加载分类").Style(
					s.Height(26),
					s.Padding(0, 10),
					s.Radius(7),
					s.Background(shellCanvasActive),
					s.Hover(s.Background(shellCanvasHover)),
					s.Dynamic(a.interactiveCursorAttr),
				).Children(func() {
					ui.Text("重试").Style(s.FontSize(12), s.NoWrap(true))
				}).OnClick(a.refreshMaterialTags)
			})
			return
		}

		if snapshot == nil {
			if loading {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(4, 0)).Children(func() {
					ui.Text("正在加载素材分类…").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				})
			}
			return
		}

		if len(snapshot.Groups) == 0 {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(4, 0)).Children(func() {
				ui.Text("暂无可用素材分类").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			})
			return
		}

		ui.Column().Style(s.Width(s.Fill), s.Gap(10), s.Padding(2, 0)).Children(func() {
			for _, group := range snapshot.Groups {
				currentGroup := group
				ui.Row().Style(
					s.Width(s.Fill),
					s.Align(s.Start),
					s.Dynamic(func() s.Attr {
						paneWidth := paneSize.Get().Width
						if paneWidth > 0 && paneWidth < 540 {
							return s.Gap(10)
						}
						return s.Gap(14)
					}),
				).Children(func() {
					ui.Text(currentGroup.Name).Style(
						s.Dynamic(func() s.Attr {
							paneWidth := paneSize.Get().Width
							if paneWidth > 0 && paneWidth < 540 {
								return s.Width(68)
							}
							return s.Width(84)
						}),
						s.Shrink(0),
						s.PaddingTop(5),
						s.FontSize(13),
						s.NoWrap(true),
						s.TextColor(s.Palette.TextMuted),
					)
					ui.Row().Style(
						s.Grow(1),
						s.Width(0),
						s.MinWidth(0),
						s.Wrap(true),
						s.Gap(6),
						s.Align(s.Center),
					).Children(func() {
						a.materialTagChip(
							currentGroup.Name+"：全部",
							"全部",
							func() bool {
								return !hasAnySelectedTagID(a.selectedTagIDs.Get(), currentGroup.AllIDs)
							},
							func() {
								a.clearMaterialTagGroup(currentGroup)
							},
						)
						for _, option := range currentGroup.Options {
							currentOption := option
							a.materialTagChip(
								currentGroup.Name+"："+currentOption.Label,
								currentOption.Label,
								func() bool {
									return hasSelectedTagID(a.selectedTagIDs.Get(), currentOption.ID)
								},
								func() {
									a.toggleMaterialTag(currentOption.ID)
								},
							)
						}
					})
				})
			}
		})
	})
}

func (a *App) materialTagChip(ariaLabel, text string, active func() bool, onClick func()) {
	ui.ButtonBase().Label(ariaLabel).Style(
		s.Height(28),
		s.Padding(0, 12),
		s.Radius(8),
		s.Dynamic(a.interactiveCursorAttr),
		s.Dynamic(func() s.Attr {
			if active() {
				return s.Of(s.Background(shellCanvasActive), s.TextColor(s.Palette.Text))
			}
			return s.Of(s.Background(s.Transparent), s.TextColor(s.Palette.Text))
		}),
		s.Hover(s.Background(shellCanvasHover)),
	).Children(func() {
		ui.Text(text).Style(s.FontSize(13), s.NoWrap(true), s.Dynamic(func() s.Attr {
			if active() {
				return s.Of(s.FontWeight(s.Medium), s.TextColor(s.Palette.Text))
			}
			return s.Of(s.FontWeight(s.Regular), s.TextColor(s.Palette.Text))
		}))
	}).OnClick(onClick)
}

func (a *App) visibleMaterials() []mediaCardItem {
	snapshot := a.materialsItems.Get()
	if snapshot == nil {
		return nil
	}
	return buildMediaCardItemsFromMaterials(snapshot.Items, 0)
}

func (a *App) materialsEmptyState() {
	ui.Column().Style(s.Width(s.Fill), s.Height(260), s.Align(s.Center), s.Justify(s.Center), s.Gap(9)).Children(func() {
		studioIcon("library").Style(s.Width(38), s.Height(38), s.TextColor(s.Palette.TextMuted))
		ui.Text("没有找到匹配的素材").Style(s.FontSize(16), s.FontWeight(s.Medium))
		ui.Text("调整搜索或筛选条件后重试").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	})
}

func (a *App) materialsLoadError() {
	ui.Column().Style(s.Width(s.Fill), s.Height(260), s.Align(s.Center), s.Justify(s.Center), s.Gap(10)).Children(func() {
		studioIcon("diagnostic").Style(s.Width(34), s.Height(34), s.TextColor(s.Palette.TextMuted))
		ui.Text(a.materialsError).Style(s.TextColor(s.Palette.Danger), s.TextAlign(s.Center))
		ui.Button("重试").Style(s.Padding(7, 15), s.Radius(8)).OnClick(a.startMaterialSearch)
	})
}

func (a *App) materialSelectionToolbar() {
	ui.Dynamic(func() {
		selectedKey := a.selectedMaterialIDs.Get()
		selectedIDs := parseSelectedTagIDs(selectedKey)
		busy := a.downloadBusy.Get()
		status := a.downloadStatus.Get()
		errMsg := a.downloadError.Get()
		showNotice := busy || status != "" || errMsg != ""
		if len(selectedIDs) == 0 && !showNotice {
			return
		}

		ui.Column().Style(
			s.Position(s.Absolute),
			s.Left(0),
			s.Right(0),
			s.Bottom(20),
			s.ZIndex(10),
			s.Padding(0, 12),
			s.Gap(8),
			s.Align(s.Center),
		).PassThrough(true).Children(func() {
			if showNotice {
				noticeText := status
				isError := false
				if busy {
					if a.downloadIsArchive.Get() {
						noticeText = fmt.Sprintf("正在打包下载 %d 个素材…", max(a.downloadItemCount.Get(), 1))
					} else {
						noticeText = "正在下载文件…"
					}
				} else if errMsg != "" {
					noticeText = errMsg
					isError = true
				}
				ui.Row().Style(
					s.Height(34),
					s.Padding(0, 10, 0, 14),
					s.Gap(8),
					s.Align(s.Center),
					s.Radius(17),
					s.Background(shellPopoverBg),
					s.BorderWidth(1),
					s.BorderColor(shellPopoverBorder),
					s.Shadow(s.BoxShadow{Y: 6, Blur: 18, Color: shellShadowColor}),
				).Children(func() {
					iconName := "download"
					iconColor := s.Palette.Accent
					textColor := s.Palette.Text
					if isError {
						iconName = "diagnostic"
						iconColor = s.Palette.Danger
						textColor = s.Palette.Danger
					}
					studioIcon(iconName).Style(s.Width(13), s.Height(13), s.TextColor(iconColor))
					ui.Text(noticeText).Style(s.FontSize(12), s.TextColor(textColor), s.NoWrap(true))
					if !busy {
						ui.ButtonBase().Label("关闭下载提示").Tooltip("关闭提示").Style(
							s.Width(20),
							s.Height(20),
							s.Radius(10),
							s.Align(s.Center),
							s.Justify(s.Center),
							s.Background(s.Transparent),
							s.Hover(s.Background(shellCanvasHover)),
							s.Dynamic(a.interactiveCursorAttr),
						).Children(func() {
							studioIcon("close").Style(s.Width(11), s.Height(11), s.TextColor(s.Palette.TextMuted))
						}).OnClick(a.clearDownloadNotice)
					}
				})
			}

			if len(selectedIDs) == 0 {
				return
			}
			snapshot := a.materialsItems.Get()
			allSelected := snapshot != nil && len(snapshot.Items) > 0 && len(selectedIDs) >= len(snapshot.Items)
			multiSelected := len(selectedIDs) > 1
			downloadAriaLabel := "下载所选素材"
			downloadButtonText := "下载"
			if multiSelected {
				downloadAriaLabel = "打包下载所选素材"
				downloadButtonText = "打包下载"
			}
			if busy {
				if a.downloadIsArchive.Get() {
					downloadButtonText = "正在打包…"
				} else {
					downloadButtonText = "正在下载…"
				}
			}

			ui.Row().Style(
				s.Height(48),
				s.Padding(0, 10, 0, 18),
				s.Gap(8),
				s.Align(s.Center),
				s.Radius(24),
				s.Background(shellPopoverBg),
				s.BorderWidth(1),
				s.BorderColor(shellPopoverBorder),
				s.Shadow(s.BoxShadow{Y: 10, Blur: 28, Color: shellShadowColor}),
			).Children(func() {
				ui.Text(fmt.Sprintf("已选择 %d 个", len(selectedIDs))).Style(
					s.FontSize(13),
					s.FontWeight(s.Medium),
					s.TextColor(s.Palette.Text),
					s.NoWrap(true),
				)
				ui.ButtonBase().Label(downloadAriaLabel).Style(
					s.Height(32),
					s.Padding(0, 14),
					s.Gap(6),
					s.Radius(16),
					s.Background(shellPrimaryPillBg),
					s.Hover(s.Background(shellPrimaryPillHover)),
					s.Dynamic(a.interactiveCursorAttr),
				).Disabled(func() bool {
					return !a.ServiceAvailable() || a.downloadBusy.Get()
				}).Children(func() {
					studioIcon("download").Style(s.Width(14), s.Height(14), s.TextColor(shellPrimaryPillText))
					ui.Text(downloadButtonText).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(shellPrimaryPillText), s.NoWrap(true))
				}).OnClick(a.downloadSelectedMaterials)

				selectToggleLabel := "全选已加载素材"
				if allSelected {
					selectToggleLabel = "取消全选"
				}
				ui.ButtonBase().Label(selectToggleLabel).Style(
					s.Height(32),
					s.Padding(0, 12),
					s.Gap(6),
					s.Radius(16),
					s.Background(shellCanvasActive),
					s.Hover(s.Background(shellCanvasHover)),
					s.Dynamic(a.interactiveCursorAttr),
				).Children(func() {
					studioIcon("check-square").Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.Text))
					ui.Text(selectToggleLabel).Style(s.FontSize(12), s.TextColor(s.Palette.Text), s.NoWrap(true))
				}).OnClick(func() {
					if allSelected {
						a.clearMaterialSelection()
						return
					}
					a.selectAllVisibleMaterials()
				})

				ui.ButtonBase().Label("复制所选名称").Style(
					s.Height(32),
					s.Padding(0, 12),
					s.Gap(6),
					s.Radius(16),
					s.Background(shellCanvasActive),
					s.Hover(s.Background(shellCanvasHover)),
					s.Dynamic(a.interactiveCursorAttr),
				).Children(func() {
					studioIcon("copy").Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.Text))
					ui.Text(func() string {
						if notice := a.selectionNotice.Get(); notice != "" {
							return notice
						}
						return "复制名称"
					}).Style(s.FontSize(12), s.TextColor(s.Palette.Text), s.NoWrap(true))
				}).OnClick(func() {
					items := a.selectedMaterials()
					names := make([]string, 0, len(items))
					for _, item := range items {
						names = append(names, materialName(item))
					}
					if len(names) > 0 {
						ui.Current().WriteClipboard(strings.Join(names, "\n"))
						a.selectionNotice.Set(fmt.Sprintf("已复制 %d 项", len(names)))
					}
				})

				ui.ButtonBase().Label("更多批量操作").Tooltip("更多操作").Style(
					s.Width(32),
					s.Height(32),
					s.Radius(16),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Background(s.Transparent),
					s.Hover(s.Background(shellCanvasHover)),
					s.Dynamic(a.interactiveCursorAttr),
				).Children(func() {
					studioIcon("more").Style(s.Width(15), s.Height(15), s.TextColor(s.Palette.TextMuted))
				}).PopoverMenuButton(func(menu *ui.Menu) {
					if _, ok := a.service.(collectionCreator); ok {
						menu.Item("新建合集").OnClick(a.showCollectionForm)
					}
					menu.Item("预览首项素材").OnClick(a.previewFirstSelectedMaterial)
					menu.Item("全选已加载素材").OnClick(a.selectAllVisibleMaterials)
					menu.Item("反选已加载素材").OnClick(a.invertVisibleMaterialSelection)
					menu.Item("刷新素材列表").OnClick(func() {
						a.refreshMaterialTags()
						a.startMaterialSearch()
					})
				})

				ui.ButtonBase().Label("取消选择").Tooltip("取消选择").Style(
					s.Width(32),
					s.Height(32),
					s.Radius(16),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Background(s.Transparent),
					s.Hover(s.Background(shellCanvasHover)),
					s.Dynamic(a.interactiveCursorAttr),
				).Children(func() {
					studioIcon("close").Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.TextMuted))
				}).OnClick(a.clearMaterialSelection)
			})
		})
	})
}

func (a *App) currentPreviewPaneWidth(paneSize ui.Reader[ui.Size]) float32 {
	paneWidth := paneSize.Get().Width
	if paneWidth <= 0 {
		paneWidth = a.previewWidth.Get()
	}
	return paneWidth
}

func (a *App) materialPreviewPane() {
	pane := ui.Column().Label("右侧预览面板").Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.MinWidth(0),
		s.Background(shellCanvasBg),
	)
	paneSize := pane.Size()
	pane.Children(func() {
		a.materialPreviewTopBar()
		ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill), s.Height(0), s.MinWidth(0)).Children(func() {
			ui.Dynamic(func() {
				current := a.previewMaterial.Get()
				if current == nil {
					return
				}
				item := *current
				kind := materialKind(item)

				ui.Column().Style(
					s.Width(s.Fill),
					s.Dynamic(func() s.Attr {
						paneWidth := a.currentPreviewPaneWidth(paneSize)
						if paneWidth < 390 {
							return s.Of(s.Padding(14, 14, 26, 14), s.Gap(12))
						}
						if paneWidth >= 580 {
							return s.Of(s.Padding(20, 24, 32, 24), s.Gap(18))
						}
						return s.Of(s.Padding(18, 18, 30, 18), s.Gap(16))
					}),
				).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Center)).Children(func() {
						studioIcon(fileIconForKind(kind)).Style(s.Width(17), s.Height(17), s.Shrink(0), s.TextColor(materialIconColor(kind)))
						ui.Column().Style(s.Grow(1), s.Width(0), s.MinWidth(0), s.Gap(2)).Children(func() {
							ui.Text(materialName(item)).Style(
								s.Width(s.Fill),
								s.MinWidth(0),
								s.FontWeight(s.Semibold),
								s.SingleLine(true),
								s.Dynamic(func() s.Attr {
									if a.currentPreviewPaneWidth(paneSize) >= 580 {
										return s.FontSize(15)
									}
									return s.FontSize(14)
								}),
							)
							subtitle := materialKindLabel(kind)
							if size := formatMaterialSize(item.SizeBytes); size != "" {
								subtitle += " · " + size
							}
							ui.Text(subtitle).Style(s.Width(s.Fill), s.MinWidth(0), s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
						})
						ui.Row().Style(s.Shrink(0), s.Gap(2), s.Align(s.Center)).Children(func() {
							ui.ButtonBase().Label("上一个素材").Tooltip("上一个素材").Style(
								s.Width(28),
								s.Height(28),
								s.Radius(7),
								s.Align(s.Center),
								s.Justify(s.Center),
								s.Background(s.Transparent),
								s.Hover(s.Background(shellCanvasHover)),
								s.Dynamic(a.interactiveCursorAttr),
							).Children(func() {
								studioIcon("back").Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.TextMuted))
							}).OnClick(func() { a.stepMaterialPreview(-1) })
							ui.ButtonBase().Label("下一个素材").Tooltip("下一个素材").Style(
								s.Width(28),
								s.Height(28),
								s.Radius(7),
								s.Align(s.Center),
								s.Justify(s.Center),
								s.Background(s.Transparent),
								s.Hover(s.Background(shellCanvasHover)),
								s.Dynamic(a.interactiveCursorAttr),
							).Children(func() {
								studioIcon("forward").Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.TextMuted))
							}).OnClick(func() { a.stepMaterialPreview(1) })
						})
					})

					a.materialPreviewStage(item, kind, paneSize)

					ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
						ui.ButtonBase().Label("下载当前素材").Style(
							s.Grow(1),
							s.Height(34),
							s.Gap(6),
							s.Radius(9),
							s.Align(s.Center),
							s.Justify(s.Center),
							s.Background(shellPrimaryPillBg),
							s.Hover(s.Background(shellPrimaryPillHover)),
							s.Dynamic(a.interactiveCursorAttr),
						).Disabled(func() bool {
							return !a.ServiceAvailable() || a.downloadBusy.Get()
						}).Children(func() {
							studioIcon("download").Style(s.Width(14), s.Height(14), s.TextColor(shellPrimaryPillText))
							ui.Text(func() string {
								if a.downloadBusy.Get() {
									return "正在下载…"
								}
								return "下载文件"
							}).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(shellPrimaryPillText), s.NoWrap(true))
						}).OnClick(func() {
							a.downloadSingleMaterial(item)
						})
						ui.ButtonBase().Label("切换当前预览素材选择状态").Tooltip("选择或取消选择素材").Style(
							s.Width(34),
							s.Height(34),
							s.Radius(9),
							s.Align(s.Center),
							s.Justify(s.Center),
							s.BorderWidth(1),
							s.BorderColor(shellCardBorder),
							s.Dynamic(a.interactiveCursorAttr),
							s.Dynamic(func() s.Attr {
								if hasSelectedTagID(a.selectedMaterialIDs.Get(), item.ID) {
									return s.Background(shellCanvasActive)
								}
								return s.Background(s.Transparent)
							}),
							s.Hover(s.Background(shellCanvasHover)),
						).Children(func() {
							ui.Dynamic(func() {
								if hasSelectedTagID(a.selectedMaterialIDs.Get(), item.ID) {
									studioIcon("check").Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.Text))
									return
								}
								studioIcon("check-square").Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.TextMuted))
							})
						}).OnClick(func() {
							a.toggleMaterialSelection(item.ID)
						})
						ui.ButtonBase().Label("重新加载预览").Style(
							s.Height(34),
							s.Padding(0, 14),
							s.Gap(6),
							s.Radius(9),
							s.Align(s.Center),
							s.Justify(s.Center),
							s.Background(s.Transparent),
							s.BorderWidth(1),
							s.BorderColor(shellCardBorder),
							s.Hover(s.Background(shellCanvasHover)),
							s.Dynamic(a.interactiveCursorAttr),
						).Children(func() {
							studioIcon("refresh").Style(s.Width(13), s.Height(13), s.TextColor(s.Palette.TextMuted))
							ui.Text("刷新").Style(s.FontSize(12), s.TextColor(s.Palette.Text))
						}).OnClick(a.reloadMaterialPreview)
					})
					ui.Text(func() string {
						if errMsg := a.downloadError.Get(); errMsg != "" {
							return errMsg
						}
						return a.downloadStatus.Get()
					}).Style(
						s.FontSize(11),
						s.Dynamic(func() s.Attr {
							if a.downloadError.Get() != "" {
								return s.TextColor(s.Palette.Danger)
							}
							return s.TextColor(s.Palette.TextMuted)
						}),
					).Hidden(func() bool {
						return a.downloadError.Get() == "" && a.downloadStatus.Get() == ""
					})

					a.materialPreviewMetadataSection(item, kind, paneSize)
				})
			})
		})
	})
}

func (a *App) materialPreviewTopBar() {
	bar := ui.Current().TitleBar()
	ui.Row().DragWindow().Label("预览顶部栏").Style(
		s.Width(s.Fill),
		s.Align(s.Center),
		s.NoShrink(true),
		s.Gap(6),
		s.Background(shellCanvasBg),
		s.BorderWidth(0, 0, 1, 0),
		s.BorderColor(shellHairline),
		s.Dynamic(func() s.Attr {
			insets := bar.Get()
			return s.Of(
				s.Height(windowControlsBandHeight(insets)),
				s.Padding(0, insets.Right+10, 0, 10),
			)
		}),
	).Children(func() {
		ui.Row().Style(
			s.Grow(1),
			s.Width(0),
			s.MinWidth(0),
			s.Gap(4),
			s.Align(s.Center),
			s.Overflow(s.Clip),
		).Children(func() {
			ui.Dynamic(func() {
				current := a.previewMaterial.Get()
				var tabs []Material
				if snap := a.previewTabs.Get(); snap != nil && len(snap.Items) > 0 {
					tabs = snap.Items
				} else if current != nil {
					tabs = []Material{*current}
				}
				maxTabWidth := float32(220)
				if len(tabs) >= 4 {
					maxTabWidth = 128
				} else if len(tabs) >= 2 {
					maxTabWidth = 164
				}
				for _, tab := range tabs {
					currentTab := tab
					tabKind := materialKind(currentTab)
					active := current != nil && current.ID == currentTab.ID
					ui.Row().Label("预览标签："+materialName(currentTab)).Style(
						s.Height(28),
						s.MinWidth(64),
						s.MaxWidth(maxTabWidth),
						s.Padding(0, 4, 0, 9),
						s.Gap(6),
						s.Radius(8),
						s.Overflow(s.Clip),
						s.Align(s.Center),
						s.Dynamic(a.interactiveCursorAttr),
						s.Dynamic(func() s.Attr {
							if active {
								return s.Of(
									s.Background(shellCardBg),
									s.BorderWidth(1),
									s.BorderColor(shellHairline),
								)
							}
							return s.Of(
								s.Background(s.Transparent),
								s.BorderWidth(1),
								s.BorderColor(s.Transparent),
							)
						}),
						s.Hover(s.Background(shellCanvasHover)),
					).OnClick(func() {
						a.openMaterialPreview(currentTab)
					}).Children(func() {
						studioIcon(fileIconForKind(tabKind)).Style(
							s.Width(13),
							s.Height(13),
							s.Shrink(0),
							s.TextColor(materialIconColor(tabKind)),
						)
						ui.Text(materialName(currentTab)).Style(
							s.Grow(1),
							s.Width(0),
							s.MinWidth(0),
							s.FontSize(12),
							s.SingleLine(true),
							s.Dynamic(func() s.Attr {
								if active {
									return s.Of(s.FontWeight(s.Medium), s.TextColor(s.Palette.Text))
								}
								return s.TextColor(s.Palette.TextMuted)
							}),
						)
						ui.ButtonBase().Label("关闭标签："+materialName(currentTab)).Tooltip("关闭标签").Style(
							s.Width(18),
							s.Height(18),
							s.Shrink(0),
							s.Radius(5),
							s.Align(s.Center),
							s.Justify(s.Center),
							s.Background(s.Transparent),
							s.Hover(s.Background(shellCanvasActive)),
							s.Dynamic(a.interactiveCursorAttr),
						).Children(func() {
							studioIcon("close").Style(s.Width(11), s.Height(11), s.TextColor(s.Palette.TextMuted))
						}).OnClick(func() {
							a.closeMaterialPreviewTab(currentTab.ID)
						})
					})
				}
			})
		})

		ui.Row().Style(s.Shrink(0), s.Gap(2), s.Align(s.Center)).Children(func() {
			ui.ButtonBase().Label("切换预览宽度").Tooltip("展开或还原预览宽度").Style(
				s.Width(28),
				s.Height(28),
				s.Radius(7),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Background(s.Transparent),
				s.Hover(s.Background(shellCanvasHover)),
				s.Dynamic(a.interactiveCursorAttr),
			).Children(func() {
				ui.Dynamic(func() {
					if a.previewWidth.Get() >= previewExpandedWidth-20 {
						studioIcon("shrink").Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.TextMuted))
						return
					}
					studioIcon("expand").Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.TextMuted))
				})
			}).OnClick(a.togglePreviewExpandedWidth)

			ui.ButtonBase().Label("关闭预览").Tooltip("关闭预览").Style(
				s.Width(28),
				s.Height(28),
				s.Radius(7),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Background(s.Transparent),
				s.Hover(s.Background(shellCanvasHover)),
				s.Dynamic(a.interactiveCursorAttr),
			).Children(func() {
				studioIcon("panel-right").Style(s.Width(15), s.Height(15), s.TextColor(s.Palette.TextMuted))
			}).OnClick(a.closeMaterialPreview)
		})
	})
}

type previewMetaEntry struct {
	Label string
	Value string
}

type previewMetaLayout struct {
	Compact bool
	Wide    bool
}

func (a *App) materialPreviewMetadataSection(item Material, kind string, paneSize ui.Reader[ui.Size]) {
	sizeText := formatMaterialSize(item.SizeBytes)
	if sizeText == "" {
		sizeText = "未知"
	}
	entries := []previewMetaEntry{
		{Label: "文件名", Value: materialName(item)},
		{Label: "格式类型", Value: fmt.Sprintf("%s（%s）", materialKindLabel(kind), materialTypeLabel(item))},
		{Label: "文件大小", Value: sizeText},
	}
	if status := materialStatusLabel(item.Status); status != "" {
		entries = append(entries, previewMetaEntry{Label: "状态", Value: status})
	}
	if owner := strings.TrimSpace(item.OwnerLabel); owner != "" {
		entries = append(entries, previewMetaEntry{Label: "上传人", Value: owner})
	}
	if uploaded := formatCollectionTimestamp(item.UploadTime); uploaded != "" {
		entries = append(entries, previewMetaEntry{Label: "上传时间", Value: uploaded})
	}
	if item.HasDownloadCount {
		entries = append(entries, previewMetaEntry{Label: "下载次数", Value: fmt.Sprintf("%d 次", item.DownloadCount)})
	}
	if strings.TrimSpace(item.RelativePath) != "" {
		entries = append(entries, previewMetaEntry{Label: "目录路径", Value: item.RelativePath})
	}
	if strings.TrimSpace(item.Category) != "" {
		entries = append(entries, previewMetaEntry{Label: "分类标签", Value: item.Category})
	}

	ui.DynamicOn(func() previewMetaLayout {
		paneWidth := a.currentPreviewPaneWidth(paneSize)
		return previewMetaLayout{
			Compact: paneWidth < 390,
			Wide:    paneWidth >= 580,
		}
	}, func(layout previewMetaLayout) {
		ui.Column().Style(
			s.Width(s.Fill),
			s.Padding(16, 0, 0, 0),
			s.Gap(12),
			s.Background(s.Transparent),
			s.BorderWidth(1, 0, 0, 0),
			s.BorderColor(shellHairline),
		).Children(func() {
			ui.Text("素材信息").Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted))
			if layout.Wide {
				for idx := 0; idx < len(entries); idx += 2 {
					leftEntry := entries[idx]
					var rightEntry *previewMetaEntry
					if idx+1 < len(entries) {
						candidate := entries[idx+1]
						rightEntry = &candidate
					}
					ui.Row().Style(s.Width(s.Fill), s.Gap(20), s.Align(s.Start)).Children(func() {
						a.previewMetaCell(leftEntry.Label, leftEntry.Value)
						if rightEntry != nil {
							a.previewMetaCell(rightEntry.Label, rightEntry.Value)
						} else {
							ui.Box().Style(s.Grow(1), s.Width(0))
						}
					})
				}
				return
			}
			labelWidth := float32(70)
			if layout.Compact {
				labelWidth = 58
			}
			for _, entry := range entries {
				a.previewMetaRow(entry.Label, entry.Value, labelWidth)
			}
		})
	})
}

func (a *App) previewMetaCell(label, value string) {
	ui.Column().Style(s.Grow(1), s.Width(0), s.MinWidth(0), s.Gap(3)).Children(func() {
		ui.Text(label).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		ui.Text(value).Style(s.FontSize(12), s.TextColor(s.Palette.Text))
	})
}

func clampPreviewFloat(value, minVal, maxVal float32) float32 {
	if value < minVal {
		return minVal
	}
	if value > maxVal {
		return maxVal
	}
	return value
}

func (a *App) previewStageHeightAttr(paneSize ui.Reader[ui.Size], ratio, minHeight, maxHeight float32) s.Attr {
	paneWidth := a.currentPreviewPaneWidth(paneSize)
	hPad := float32(18)
	if paneWidth < 390 {
		hPad = 14
	} else if paneWidth >= 580 {
		hPad = 24
	}
	contentWidth := max(paneWidth-hPad*2, 240)
	return s.Height(clampPreviewFloat(contentWidth*ratio, minHeight, maxHeight))
}

func (a *App) materialPreviewStage(item Material, kind string, paneSize ui.Reader[ui.Size]) {
	videoHeightAttr := s.Dynamic(func() s.Attr {
		return a.previewStageHeightAttr(paneSize, 9.0/16.0, 196, 440)
	})
	imageHeightAttr := s.Dynamic(func() s.Attr {
		return a.previewStageHeightAttr(paneSize, 0.68, 216, 460)
	})
	fallbackHeightAttr := s.Dynamic(func() s.Attr {
		return a.previewStageHeightAttr(paneSize, 0.44, 168, 236)
	})

	ui.Column().Style(
		s.Width(s.Fill),
		s.Radius(12),
		s.Overflow(s.Clip),
		s.Background(s.Hex("#0d0e11")),
		s.BorderWidth(1),
		s.BorderColor(shellCardBorder),
	).Children(func() {
		ui.Dynamic(func() {
			if a.previewLoading.Get() {
				ui.Column().Style(s.Width(s.Fill), videoHeightAttr, s.Align(s.Center), s.Justify(s.Center), s.Gap(10)).Children(func() {
					studioIcon(fileIconForKind(kind)).Style(s.Width(30), s.Height(30), s.TextColor(s.Palette.Accent))
					ui.Text(func() string {
						if note := a.previewNote.Get(); note != "" {
							return note
						}
						return "正在加载预览…"
					}).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				})
				return
			}
			if errMsg := a.previewError.Get(); errMsg != "" {
				ui.Column().Style(s.Width(s.Fill), videoHeightAttr, s.Padding(20), s.Align(s.Center), s.Justify(s.Center), s.Gap(10)).Children(func() {
					studioIcon("diagnostic").Style(s.Width(28), s.Height(28), s.TextColor(s.Palette.TextMuted))
					ui.Text(errMsg).Style(s.FontSize(12), s.TextColor(s.Palette.Danger), s.TextAlign(s.Center))
					ui.ButtonBase().Label("重试预览").Style(
						s.Height(28),
						s.Padding(0, 12),
						s.Radius(8),
						s.Background(shellCanvasActive),
						s.Hover(s.Background(shellCanvasHover)),
						s.Dynamic(a.interactiveCursorAttr),
					).Children(func() {
						ui.Text("重试预览").Style(s.FontSize(12))
					}).OnClick(a.reloadMaterialPreview)
				})
				return
			}
			if player := a.previewPlayer.Get(); player != nil {
				if kind == "audio" {
					ui.Column().Style(s.Width(s.Fill), fallbackHeightAttr, s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
						studioIcon("audio").Style(s.Width(38), s.Height(38), s.TextColor(s.Palette.Accent))
						ui.Text(materialName(item)).Style(s.FontSize(12), s.TextColor(s.Hex("#f4f4f5")), s.NoWrap(true))
					})
				} else {
					ui.Box().Style(s.Width(s.Fill), videoHeightAttr, s.Background(s.Hex("#000000")), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Video(player).Fit(ui.Contain).Style(s.Width(s.Fill), s.Height(s.Fill))
					})
				}
				a.materialPreviewPlayerControls(player, paneSize)
				return
			}
			if bitmap := a.previewBitmap.Get(); bitmap != nil {
				ui.Box().Style(s.Width(s.Fill), imageHeightAttr, s.Background(s.Hex("#000000")), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Image(bitmap).Fit(ui.Contain).Style(s.Width(s.Fill), s.Height(s.Fill))
				})
				if note := a.previewNote.Get(); note != "" {
					ui.Row().Style(s.Width(s.Fill), s.Padding(8, 12), s.Background(shellCardBg)).Children(func() {
						ui.Text(note).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
					})
				}
				return
			}
			note := a.previewNote.Get()
			if note == "" {
				note = "该文件类型暂不支持内嵌预览"
			}
			ui.Column().Style(s.Width(s.Fill), fallbackHeightAttr, s.Padding(20), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
				studioIcon(fileIconForKind(kind)).Style(s.Width(38), s.Height(38), s.TextColor(materialIconColor(kind)))
				ui.Text(materialTypeLabel(item)).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(s.Hex("#f4f4f5")))
				ui.Text(note).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center))
			})
		})
	})
}

func (a *App) materialPreviewPlayerControls(player *ui.VideoPlayer, paneSize ui.Reader[ui.Size]) {
	progress := ui.NewSignal(0.0)
	scrubbing := ui.NewSignal(false)
	muted := ui.NewSignal(player.Muted())

	ui.Watch(func() float64 {
		if dur := player.Duration(); dur > 0 {
			return min(1, max(0, float64(player.Position())/float64(dur)))
		}
		return 0
	}, func(ratio, _ float64) {
		if !scrubbing.Peek() {
			progress.Set(ratio)
		}
	})

	ui.Watch(progress.Get, func(ratio, _ float64) {
		if !scrubbing.Peek() {
			return
		}
		dur := player.Duration()
		if dur > 0 {
			player.Seek(time.Duration(ratio * float64(dur)))
		}
	})

	ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(10, 12),
		s.Gap(6),
		s.Background(shellCardBg),
		s.BorderWidth(1, 0, 0, 0),
		s.BorderColor(shellCardBorder),
	).Children(func() {
		ui.Slider(progress, 0, 1).Label("播放进度").OnPress(func(down bool) {
			scrubbing.Set(down)
			if !down {
				if dur := player.Duration(); dur > 0 {
					player.Seek(time.Duration(progress.Peek() * float64(dur)))
				}
			}
		}).Style(s.Width(s.Fill))
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.ButtonBase().Label("播放或暂停").Style(
				s.Width(28),
				s.Height(28),
				s.Radius(8),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Background(shellCanvasActive),
				s.Hover(s.Background(shellCanvasHover)),
				s.Dynamic(a.interactiveCursorAttr),
			).Children(func() {
				ui.Dynamic(func() {
					if player.IsPlaying() {
						studioIcon("pause").Style(s.Width(13), s.Height(13), s.TextColor(s.Palette.Text))
						return
					}
					studioIcon("play").Style(s.Width(13), s.Height(13), s.TextColor(s.Palette.Text))
				})
			}).OnClick(func() {
				if player.Playing() {
					player.Pause()
					return
				}
				if player.Ended() {
					player.Seek(0)
				}
				player.Play()
			})

			ui.Text(func() string {
				return fmt.Sprintf("%s / %s", formatMediaDuration(player.Position()), formatMediaDuration(player.Duration()))
			}).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.NoWrap(true))

			ui.Spacer()

			ui.Box().Style(s.Padding(2, 7), s.Radius(6), s.Background(shellCanvasActive)).Hidden(func() bool {
				return !a.previewIsProxy.Get() || a.currentPreviewPaneWidth(paneSize) < 390
			}).Children(func() {
				ui.Text("代理预览").Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.NoWrap(true))
			})

			ui.ButtonBase().Label("静音切换").Style(
				s.Width(28),
				s.Height(28),
				s.Radius(8),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Background(s.Transparent),
				s.Hover(s.Background(shellCanvasHover)),
				s.Dynamic(a.interactiveCursorAttr),
			).Children(func() {
				ui.Dynamic(func() {
					if muted.Get() {
						studioIcon("volume-muted").Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.TextMuted))
						return
					}
					studioIcon("volume").Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.Text))
				})
			}).OnClick(func() {
				next := !player.Muted()
				player.SetMuted(next)
				muted.Set(next)
			})
		})
		ui.Dynamic(func() {
			if player.Err() != nil {
				ui.Text("视频解码或播放中断，请点击刷新重试。").Style(s.FontSize(11), s.TextColor(s.Palette.Danger))
			}
		})
	})
}

func (a *App) previewMetaRow(label, value string, labelWidth float32) {
	ui.Row().Style(s.Width(s.Fill), s.Gap(10), s.Align(s.Start)).Children(func() {
		ui.Text(label).Style(s.Width(labelWidth), s.Shrink(0), s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		ui.Text(value).Style(s.Grow(1), s.Width(0), s.MinWidth(0), s.FontSize(12), s.TextColor(s.Palette.Text))
	})
}

func materialKindLabel(kind string) string {
	switch kind {
	case "video":
		return "视频"
	case "image":
		return "图片"
	case "audio":
		return "音频"
	case "spreadsheet":
		return "表格"
	case "document":
		return "文档"
	case "text":
		return "文本"
	case "archive":
		return "压缩包"
	default:
		return "文件"
	}
}

func materialStatusLabel(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "":
		return ""
	case "available":
		return "可用"
	case "processing", "preparing":
		return "处理中"
	default:
		return status
	}
}

func formatMediaDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	totalSeconds := int(d.Seconds())
	minutes := totalSeconds / 60
	seconds := totalSeconds % 60
	if minutes >= 60 {
		hours := minutes / 60
		minutes %= 60
		return fmt.Sprintf("%02d:%02d:%02d", hours, minutes, seconds)
	}
	return fmt.Sprintf("%02d:%02d", minutes, seconds)
}

func (a *App) materialResults() {
	ui.DynamicOn(func() uint64 {
		if snapshot := a.materialsItems.Get(); snapshot != nil {
			return snapshot.SearchSequence
		}
		return 0
	}, func(_ uint64) {
		ui.Show(a.materialsEmpty, func() {
			ui.Dynamic(func() {
				if a.materialsError.Get() != "" && a.searchRequest.Get().Page == 1 {
					a.materialsLoadError()
				} else if !a.materialsLoading.Get() && !a.hasMoreMaterials() {
					a.materialsEmptyState()
				}
			})
		}, func() {
			ui.DynamicOn(a.materialsLayout.Get, func(layout string) {
				a.mediaCardList(a.visibleMaterials, mediaCardListOptions{
					Layout:           layout,
					Selectable:       true,
					ShowStatusBadges: true,
					ShowPlayOverlay:  true,
					FixedAspectRatio: true,
					MaxWidth:         1440,
					OnOpen: func(entry mediaCardItem) {
						a.openMaterialPreview(entry.Material)
					},
					IsSelected: func(id string) bool {
						return hasSelectedTagID(a.selectedMaterialIDs.Get(), id)
					},
					OnToggleSelect: a.toggleMaterialSelection,
					OnDrag:         a.materialDragData,
				})
			})
		})
	})
}

func (a *App) bindMaterialScroll(scroll ui.Element) {
	// Desktop wheels and trackpads send scroll deltas even at the top edge.
	var distance float32
	var lastPull time.Time
	var triggered bool
	scroll.OnScroll(func(event ui.ScrollEvent) bool {
		if event.Momentum || event.Mods != 0 || max(event.DX, -event.DX) >= max(event.DY, -event.DY) {
			return false
		}
		if event.DY > 0 || a.materialsScroll.Y() > 0 {
			distance = 0
			triggered = false
			if event.DY > 0 && a.materialsScroll.Y() >= a.materialsScroll.MaxY() && a.materialsError.Peek() != "" {
				a.loadMoreMaterials()
			}
			return false
		}
		now := ui.Current().Now()
		if now.Sub(lastPull) > 350*time.Millisecond {
			distance = 0
			triggered = false
		}
		lastPull = now
		distance -= event.DY
		if distance >= 72 && !triggered {
			triggered = true
			a.refreshMaterials()
		}
		return true
	})
}

func (a *App) materialsRefreshNotice() {
	ui.Dynamic(func() {
		message := ""
		if a.materialsRefreshing.Get() {
			message = "正在刷新…"
		} else if !a.materialsEmpty.Get() && a.searchRequest.Get().Page == 1 && a.materialsError.Get() != "" {
			message = "刷新失败，下拉重试"
		}
		if message != "" {
			ui.Row().IgnoreInput(true).Style(s.Position(s.Absolute), s.Top(8), s.Width(s.Fill), s.Justify(s.Center), s.ZIndex(12)).Children(func() {
				ui.Text(message).Style(s.Padding(6, 12), s.Radius(14), s.Background(shellPopoverBg), s.FontSize(12), s.TextColor(s.Palette.Text))
			})
		}
	})
}

func (a *App) materialsFooter() {
	ui.Dynamic(func() {
		loading := a.materialsLoading.Get()
		errorText := a.materialsError.Get()
		empty := a.materialsEmpty.Get()
		more := a.hasMoreMaterials()
		message := ""
		switch {
		case loading && (empty || a.searchRequest.Get().Page > 1):
			message = "正在加载…"
		case errorText != "" && a.searchRequest.Get().Page > 1:
			message = "加载失败，上滑重试"
		case more:
			message = "上滑加载更多"
		case !empty && !loading:
			message = "已全部加载"
		default:
			return
		}
		footer := ui.Text(message).Style(s.Width(s.Fill), s.TextAlign(s.Center), s.TextColor(s.Palette.TextMuted), s.FontSize(12))
		if more && !loading && errorText == "" {
			// A fresh marker checks the new layout, including batches shorter than the viewport.
			visible := footer.InView(ui.InViewOptions{})
			ui.Watch(visible.Get, func(inView, _ bool) {
				if inView {
					a.loadMoreMaterials()
				}
			})
		}
	})
}

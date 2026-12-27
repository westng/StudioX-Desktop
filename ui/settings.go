package ui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type settingsNavEntry struct {
	section  settingsSection
	label    string
	icon     string
	keywords string
}

type settingsNavGroup struct {
	title string
	items []settingsNavEntry
}

var settingsGroups = []settingsNavGroup{
	{
		title: "账户",
		items: []settingsNavEntry{
			{
				section:  settingsAccount,
				label:    "账户",
				icon:     "person",
				keywords: "账户 个人资料 邮箱 用户名 登出 退出 凭据 account profile email sign out logout",
			},
		},
	},
	{
		title: "应用",
		items: []settingsNavEntry{
			{
				section:  settingsGeneral,
				label:    "常规",
				icon:     "settings",
				keywords: "常规 视图 网格 列表 加载数量 侧边栏 恢复默认 general layout grid list page sidebar default",
			},
			{
				section:  settingsAppearance,
				label:    "外观",
				icon:     "appearance",
				keywords: "外观 视觉风格 颜色模式 主题 预设 强调色 背景 前景 字体 字号 动态效果 半透明 侧边栏 对比度 指针光标 深色 浅色 跟随系统 appearance theme preset accent background foreground font contrast cursor",
			},
			{
				section:  settingsPlayback,
				label:    "播放设置",
				icon:     "play",
				keywords: "播放设置 视频 预览 悬停 自动播放 静音 声音 循环 playback video preview hover sound loop",
			},
			{
				section:  settingsShortcuts,
				label:    "键盘快捷键",
				icon:     "keyboard",
				keywords: "键盘 快捷键 导航 搜索 刷新 keyboard shortcuts hotkeys keybindings",
			},
		},
	},
	{
		title: "数据与存储",
		items: []settingsNavEntry{
			{
				section:  settingsMount,
				label:    "挂载与授权",
				icon:     "drive",
				keywords: "挂载 授权 目录 只读 盘符 generation mount catalog readonly authorization",
			},
			{
				section:  settingsStorage,
				label:    "设备存储",
				icon:     "storage",
				keywords: "设备存储 存储 缓存 清理 空间 加密 storage cache clear disk space",
			},
		},
	},
	{
		title: "系统",
		items: []settingsNavEntry{
			{
				section:  settingsDiagnostics,
				label:    "诊断",
				icon:     "diagnostic",
				keywords: "诊断 连接 日志 计数 脱敏 报告 diagnostics health log report",
			},
			{
				section:  settingsAbout,
				label:    "关于",
				icon:     "info",
				keywords: "关于 版本 平台 更新 安全 隐私 about version platform update privacy",
			},
		},
	},
}

func (a *App) settingsPage() {
	ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Dynamic(a.sidebarSurfaceBackground)).Children(func() {
		a.settingsSidebar()
		ui.Column().Style(
			s.Grow(1),
			s.Height(s.Fill),
			s.MinWidth(0),
			s.Background(shellCanvasBg),
			s.Radius(canvasCornerRadius, 0, 0, 0),
			s.Overflow(s.Clip),
		).Children(func() {
			a.canvasTopDragBand()
			ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(20, 40, 64, 40)).Children(func() {
					ui.DynamicOn(a.settingsSelection.Get, func(section settingsSection) {
						switch section {
						case settingsGeneral:
							a.generalSettings()
						case settingsAppearance:
							a.appearanceSettings()
						case settingsPlayback:
							a.playbackSettings()
						case settingsShortcuts:
							a.shortcutsSettings()
						case settingsMount:
							a.mountSettings()
						case settingsStorage:
							a.storageSettings()
						case settingsDiagnostics:
							a.diagnosticsSettings()
						case settingsAbout:
							a.aboutSettings()
						default:
							a.accountSettings()
						}
					})
				})
			})
		})
	})
}

func (a *App) settingsSidebar() {
	bar := ui.Current().TitleBar()
	ui.Column().Style(
		s.Width(sidebarWidth),
		s.Height(s.Fill),
		s.NoShrink(true),
		s.Dynamic(a.sidebarSurfaceBackground),
	).Children(func() {
		ui.Row().DragWindow().Style(
			s.Width(s.Fill),
			s.NoShrink(true),
			s.Dynamic(func() s.Attr {
				insets := bar.Get()
				return s.Height(windowControlsBandHeight(insets))
			}),
		)
		ui.Column().Style(s.Width(s.Fill), s.Padding(2, 8, 6, 8), s.Gap(8), s.NoShrink(true)).Children(func() {
			ui.ButtonBase().Label("返回应用").Style(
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
				studioIcon("arrow-left").Style(s.Width(15), s.Height(15), s.TextColor(s.Palette.TextMuted))
				ui.Text("返回应用").Style(s.FontSize(13), s.FontWeight(s.Medium))
			}).OnClick(func() {
				a.navigateToPage(PageMaterials)
			})
			ui.Box().Style(s.Width(s.Fill), s.Padding(0, 2)).Children(func() {
				ui.SearchField(a.settingsSearch).Placeholder("搜索").Label("搜索设置").Style(
					s.Width(s.Fill),
					s.Height(34),
					s.Radius(17),
					s.Padding(6, 28, 6, 30),
					s.Background(s.Transparent),
					s.BorderWidth(1),
					s.BorderColor(shellInputBorder),
				)
			})
		})
		ui.ScrollView().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(6, 8, 12, 8), s.Gap(2)).Children(func() {
				ui.Text("个人资料").Style(
					s.Padding(8, 10, 4, 10),
					s.FontSize(11),
					s.FontWeight(s.Medium),
					s.TextColor(s.Palette.TextMuted),
				)
				ui.ButtonBase().Label("当前个人资料").Style(
					s.Width(s.Fill),
					s.Height(36),
					s.Padding(0, 10),
					s.Gap(10),
					s.Radius(8),
					s.Justify(s.Start),
					s.Background(s.Transparent),
					s.Hover(s.Background(shellSidebarHover)),
				).Children(func() {
					a.accountAvatar(24, 10)
					ui.Text(func() string { return accountDisplayName(a.account.Get()) }).Style(
						s.Grow(1),
						s.FontSize(13),
						s.FontWeight(s.Medium),
						s.NoWrap(true),
					)
					studioIcon("arrow-up-right").Style(s.Width(13), s.Height(13), s.TextColor(s.Palette.TextMuted))
				}).OnClick(func() {
					a.selectSettingsSection(settingsAccount)
				})
				ui.Dynamic(func() {
					query := strings.ToLower(strings.TrimSpace(a.settingsSearch.Get()))
					matchedAny := false
					for _, group := range settingsGroups {
						matchedItems := make([]settingsNavEntry, 0, len(group.items))
						for _, entry := range group.items {
							if matchesSettingsQuery(query, group.title, entry) {
								matchedItems = append(matchedItems, entry)
							}
						}
						if len(matchedItems) == 0 {
							continue
						}
						matchedAny = true
						ui.Text(group.title).Style(
							s.Padding(16, 10, 4, 10),
							s.FontSize(11),
							s.FontWeight(s.Medium),
							s.TextColor(s.Palette.TextMuted),
						)
						for _, entry := range matchedItems {
							a.settingsNavButton(entry.label, entry.icon, entry.section)
						}
					}
					if !matchedAny {
						ui.Text("没有匹配的设置").Style(
							s.Padding(14, 10),
							s.FontSize(12),
							s.TextColor(s.Palette.TextMuted),
						)
					}
				})
			})
		})
		ui.Row().Style(
			s.Width(s.Fill),
			s.Padding(8, 18, 14, 18),
			s.Align(s.Center),
			s.NoShrink(true),
		).Children(func() {
			ui.Text(a.serviceStatus).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			ui.Spacer()
			ui.Text("v"+Version).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		})
	})
}

func matchesSettingsQuery(query, groupTitle string, entry settingsNavEntry) bool {
	if query == "" {
		return true
	}
	searchable := strings.ToLower(groupTitle + " " + entry.label + " " + entry.keywords)
	for _, term := range strings.Fields(query) {
		if !strings.Contains(searchable, term) {
			return false
		}
	}
	return true
}

func (a *App) selectSettingsSection(section settingsSection) {
	a.settingsSelection.Set(section)
	a.preferencesStatus.Set("")
	if section != settingsStorage {
		a.cacheClearStatus.Set("")
	}
	if section != settingsDiagnostics {
		a.diagnosticsCopied.Set(false)
	}
	switch section {
	case settingsAccount, settingsMount, settingsStorage:
		a.refreshRuntimeOverview()
	case settingsDiagnostics:
		a.refreshRuntimeOverview()
		a.refreshDiagnostics()
	}
}

func (a *App) settingsNavButton(label, iconName string, section settingsSection) {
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
			if a.settingsSelection.Get() == section {
				return s.Background(shellSidebarActive)
			}
			return s.Attr{}
		}),
	).Children(func() {
		studioIcon(iconName).Style(s.Width(16), s.Height(16), s.Dynamic(func() s.Attr {
			if a.settingsSelection.Get() == section {
				return s.TextColor(s.Palette.Text)
			}
			return s.TextColor(s.Palette.TextMuted)
		}))
		ui.Text(label).Style(s.FontSize(13), s.NoWrap(true), s.Dynamic(func() s.Attr {
			if a.settingsSelection.Get() == section {
				return s.FontWeight(s.Medium)
			}
			return s.Attr{}
		}))
	}).OnClick(func() {
		a.selectSettingsSection(section)
	})
}

func (a *App) settingsSectionContainer(title, subtitle string, body func()) {
	ui.Column().Style(s.Width(s.Fill), s.MaxWidth(720), s.PaddingTop(44), s.PaddingBottom(64)).Children(func() {
		ui.Text(title).Style(s.FontSize(26), s.FontWeight(s.Semibold))
		ui.Text(subtitle).Style(s.PaddingTop(6), s.FontSize(13), s.TextColor(s.Palette.TextMuted))
		body()
	})
}

func settingsSubheader(title string) {
	ui.Text(title).Style(s.PaddingTop(36), s.PaddingBottom(10), s.FontSize(14), s.FontWeight(s.Semibold))
	shellDivider()
}

func (a *App) settingsInfoRow(label, description string, value func() string) {
	a.settingsControlRow(label, description, func() {
		ui.Text(value).Style(
			s.MaxWidth(280),
			s.FontSize(13),
			s.TextAlign(s.End),
			s.TextColor(s.Palette.TextMuted),
		)
	})
}

func (a *App) settingsControlRow(label, description string, control func()) {
	ui.Column().Style(s.Width(s.Fill)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.MinHeight(68), s.Gap(20), s.Align(s.Center), s.Padding(12, 0)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
				ui.Text(label).Style(s.FontSize(14), s.Dynamic(func() s.Attr {
					return s.FontWeight(resolveLabelWeight(a.fontWeight.Get()))
				}))
				ui.Text(description).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			})
			control()
		})
		shellDivider()
	})
}

func (a *App) sidebarSurfaceBackground() s.Attr {
	if a.translucentSide.Get() && ui.Current().Vibrancy().Get() {
		return s.Background(s.Transparent)
	}
	return s.Background(shellSidebarBg)
}

func resolveLabelWeight(weight string) s.Weight {
	switch weight {
	case "半粗":
		return s.Semibold
	default:
		return s.Medium
	}
}

func (a *App) accountSettings() {
	a.settingsSectionContainer("账户", "查看你的账户详情与凭据安全状态", func() {
		settingsSubheader("详细信息")
		a.settingsInfoRow("姓名", "与你的 Studio X 账户关联的名称", func() string { return displayValue(a.account.Get().DisplayName) })
		a.settingsInfoRow("用户 ID", "用于身份绑定与访问控制", func() string { return displayValue(a.account.Get().ID) })
		a.settingsInfoRow("电子邮箱", "与你的账户关联的电子邮箱地址", func() string { return displayValue(a.account.Get().Email) })
		a.settingsInfoRow("凭据保护", "本地会话刷新凭据的加密存储方式", func() string { return a.runtimeOverview.Get().CredentialStore })
		a.settingsInfoRow("服务状态", "当前客户端连接状态", func() string { return a.serviceStatus.Get() })

		settingsSubheader("会话")
		ui.Row().Style(s.Width(s.Fill), s.MinHeight(68), s.Gap(20), s.Align(s.Center), s.Padding(12, 0)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
				ui.Text("退出登录").Style(s.FontSize(14), s.FontWeight(s.Medium))
				ui.Text("退出后将撤销当前授权目录并清理本地会话，需重新登录才能访问素材。").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			})
			ui.ButtonBase().Label("退出登录").Style(
				s.Height(32),
				s.Padding(0, 14),
				s.Radius(8),
				s.Background(shellDangerSoftBg),
				s.Hover(s.Background(shellDangerSoftHover)),
			).Disabled(func() bool {
				return !a.ServiceAvailable() || a.signOutBusy.Get()
			}).Children(func() {
				ui.Text("退出登录").Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(shellDangerSoftText))
			}).OnClick(a.submitSignOut)
		})
	})
}

func (a *App) generalSettings() {
	a.settingsSectionContainer("常规", "配置素材库浏览习惯与默认工作区行为", func() {
		settingsSubheader("素材浏览")
		a.settingsControlRow("默认视图", "打开素材库时使用的默认展示布局", func() {
			ui.Segmented(a.layoutSelection, "网格", "列表").Label("默认视图")
		})
		a.settingsControlRow("每次加载数量", "首次打开和触底时每次加载的素材数量", func() {
			ui.Segmented(a.pageSizeSelection, "20 项", "50 项", "100 项").Label("每次加载数量")
		})
		a.settingsControlRow("展开工作区侧边栏", "返回主工作区时保持左侧导航栏展开", func() {
			ui.Switch(a.sidebarExpanded, "").Label("展开工作区侧边栏")
		})

		settingsSubheader("同步与重置")
		a.settingsControlRow("授权目录同步", "从 Cloud 拉取最新完整授权清单并原子切换", func() {
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				ui.Text(a.catalogStatus).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.MaxWidth(200), s.NoWrap(true))
				ui.Button("刷新目录").Style(s.Radius(8)).Disabled(func() bool {
					return !a.ServiceAvailable() || a.catalogBusy.Get()
				}).OnClick(a.refreshAuthorizedCatalog)
			})
		})
		a.settingsControlRow("恢复默认设置", "恢复主题、缩放、视图、加载数量和播放偏好", func() {
			ui.Button("恢复默认").Style(s.Radius(8)).OnClick(a.resetPreferences)
		})
		ui.Text(a.preferencesStatus).Style(s.PaddingTop(10), s.FontSize(12), s.TextColor(s.Palette.TextMuted)).Hidden(func() bool {
			return a.preferencesStatus.Get() == ""
		})
	})
}

func (a *App) playbackSettings() {
	a.settingsSectionContainer("播放设置", "适用于素材库和我的合集", func() {
		a.settingsControlRow("悬停自动播放", "指针停在视频卡片上时播放，移开后停止", func() {
			ui.Switch(a.hoverAutoplay, "").Label("悬停自动播放")
		})
		a.settingsControlRow("开启预览声音", "同时控制悬停预览和完整预览的声音", func() {
			ui.Switch(a.previewSound, "").Label("开启预览声音")
		})
		a.settingsControlRow("循环悬停预览", "悬停视频播完后从头播放", func() {
			ui.Switch(a.hoverLoop, "").Label("循环悬停预览")
		})
		ui.Text(a.preferencesStatus).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted)).Hidden(func() bool { return a.preferencesStatus.Get() == "" })
	})
}

func (a *App) appearanceSettings() {
	a.settingsSectionContainer("外观", "选择应用中显示的颜色和字体", func() {
		settingsSubheader("视觉风格")
		a.settingsControlRow("颜色模式", "使用浅色或深色模式，或跟随系统设置", func() {
			ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
				a.colorModePreviewCard("跟随系统", ThemeModeSystem)
				a.colorModePreviewCard("浅色", ThemeModeLight)
				a.colorModePreviewCard("深色", ThemeModeDark)
			})
		})

		ui.Show(func() bool {
			return a.separateLightDark.Get() && a.themeMode.Get() == ThemeModeSystem
		}, func() {
			a.settingsControlRow("当前编辑配色", "分别配置跟随系统时的浅色与深色外观", func() {
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					a.appearancePillToggle("深色配色", func() bool { return a.editingDark.Get() }, func() {
						a.editingDark.Set(true)
						a.syncPaletteInputs()
					})
					a.appearancePillToggle("浅色配色", func() bool { return !a.editingDark.Get() }, func() {
						a.editingDark.Set(false)
						a.syncPaletteInputs()
					})
				})
			})
		})

		a.settingsControlRow("主题", "先选择一个预设，再调整其颜色和字体", func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				a.appearanceIconButton("导入主题", "从剪贴板导入主题 JSON", "download", func() {
					a.importThemeJSON(ui.Current().Clipboard().Text())
				})
				a.appearanceIconButton("复制主题", "复制当前主题配置 JSON", "copy", func() {
					if payload := a.exportCurrentThemeJSON(); payload != "" {
						ui.Current().WriteClipboard(payload)
						a.appearanceNotice.Set("已复制当前主题配置到剪贴板。")
					}
				})
				a.themePresetMenuButton()
			})
		})

		a.settingsControlRow("强调色", "设置高亮显示和选中控件的颜色", func() {
			a.accentMenuButton()
		})

		a.settingsControlRow("背景", "设置应用内容的背景颜色", func() {
			a.hexColorPill("背景颜色", a.bgHexInput, nil, func() s.Color {
				return parseThemeHex(a.activePalette().Background, defaultBackgroundHex(a.editingDarkMode()))
			}, func(hex string) {
				a.applyBackgroundHex(hex)
			}, func() {
				a.applyBackgroundHex(a.bgHexInput.Peek())
			})
		})

		a.settingsControlRow("前景", "选择主要文本颜色", func() {
			a.hexColorPill("前景颜色", a.fgHexInput, nil, func() s.Color {
				return parseThemeHex(a.activePalette().Foreground, defaultForegroundHex(a.editingDarkMode()))
			}, func(hex string) {
				a.applyForegroundHex(hex)
			}, func() {
				a.applyForegroundHex(a.fgHexInput.Peek())
			})
		})

		a.settingsControlRow("字体", "设置菜单和控件的字体", func() {
			a.fontFamilyMenuButton()
		})

		ui.Text(a.appearanceNotice).Style(
			s.PaddingTop(10),
			s.FontSize(12),
			s.TextColor(s.Palette.TextMuted),
		).Hidden(func() bool {
			return a.appearanceNotice.Get() == ""
		})

		ui.Row().Style(s.Width(s.Fill), s.PaddingTop(32), s.PaddingBottom(8), s.Align(s.Center)).Children(func() {
			ui.ButtonBase().Label("高级").Style(
				s.Height(30),
				s.Padding(0, 6, 0, 0),
				s.Gap(6),
				s.Radius(6),
				s.Background(s.Transparent),
				s.Dynamic(a.interactiveCursorAttr),
			).Children(func() {
				ui.Text("高级").Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted))
				ui.Dynamic(func() {
					iconName := "chevron-right"
					if a.advancedOpen.Get() {
						iconName = "chevron-down"
					}
					studioIcon(iconName).Style(s.Width(13), s.Height(13), s.TextColor(s.Palette.TextMuted))
				})
			}).OnClick(func() {
				a.advancedOpen.Set(!a.advancedOpen.Peek())
			})
		})

		ui.Show(a.advancedOpen.Get, func() {
			shellDivider()
			a.settingsControlRow("界面字号", "调整 Studio X 的基础字号", func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.TextInput(a.fontSizeInput).OnSubmit(func() {
						a.applyFontSizeInput(a.fontSizeInput.Peek())
					}).Label("界面字号").Style(
						s.Width(54),
						s.Height(30),
						s.Radius(8),
						s.Padding(0, 10),
						s.Background(shellCardBg),
						s.BorderWidth(1),
						s.BorderColor(shellInputBorder),
						s.TextAlign(s.Center),
					)
					ui.Text("px").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				})
			})

			a.settingsControlRow("减少动态效果", "减少动画效果或匹配系统设置", func() {
				ui.Segmented(a.reducedMotionIdx, "系统", "开启", "关闭").Label("减少动态效果")
			})

			a.settingsControlRow("分别设置浅色和深色模式", "分别选择各自的主题、颜色和字体", func() {
				ui.Switch(a.separateLightDark, "").Label("分别设置浅色和深色模式")
			})

			a.settingsControlRow("界面字体样式", "调整界面文字的粗细和样式", func() {
				a.fontWeightMenuButton()
			})

			a.settingsControlRow("半透明侧边栏", "让背景透过侧边栏显示", func() {
				ui.Switch(a.translucentSide, "").Label("半透明侧边栏")
			})

			a.settingsControlRow("对比度", "调整文字和控件与背景的对比度", func() {
				ui.Row().Style(s.Gap(12), s.Align(s.Center)).Children(func() {
					ui.Slider(a.contrastSlider, 0, 100).Label("对比度").Style(s.Width(148))
					ui.Text(func() string {
						return strconv.Itoa(a.contrastValue.Get())
					}).Style(s.Width(28), s.FontSize(12), s.TextAlign(s.End), s.TextColor(s.Palette.TextMuted))
				})
			})

			a.settingsControlRow("使用指针光标", "悬停交互元素时切换为指针光标", func() {
				ui.Switch(a.pointerCursor, "").Label("使用指针光标")
			})
		})
	})
}

func (a *App) colorModePreviewCard(label, mode string) {
	ui.ButtonBase().Label(label).Tooltip(label).Style(
		s.Width(72),
		s.Height(48),
		s.Padding(3),
		s.Radius(11),
		s.Background(s.Transparent),
		s.Dynamic(a.interactiveCursorAttr),
		s.Dynamic(func() s.Attr {
			if a.themeMode.Get() == mode {
				return s.Of(s.BorderWidth(2), s.BorderColor(s.Palette.Accent))
			}
			return s.Of(s.BorderWidth(1), s.BorderColor(shellCardBorder))
		}),
	).Children(func() {
		switch mode {
		case ThemeModeSystem:
			ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Radius(7), s.Overflow(s.Clip)).Children(func() {
				miniThemeHalf(false)
				miniThemeHalf(true)
			})
		case ThemeModeLight:
			miniThemeWindow(false)
		default:
			miniThemeWindow(true)
		}
	}).OnClick(func() {
		a.selectThemeMode(mode)
	})
}

func miniThemeHalf(dark bool) {
	bg := s.Hex("#f4f4f6")
	bar := s.Hex("#d4d4d8")
	accent := s.Hex("#2563eb")
	if dark {
		bg = s.Hex("#18181b")
		bar = s.Hex("#3f3f46")
		accent = s.Hex("#3b82f6")
	}
	ui.Column().Style(
		s.Grow(1),
		s.Width(0),
		s.Height(s.Fill),
		s.Background(bg),
		s.Padding(6, 5),
		s.Gap(4),
	).Children(func() {
		ui.Box().Style(s.Width(14), s.Height(3), s.Radius(1.5), s.Background(bar))
		ui.Box().Style(s.Width(20), s.Height(3), s.Radius(1.5), s.Background(bar))
		ui.Box().Style(s.Width(16), s.Height(3), s.Radius(1.5), s.Background(accent))
	})
}

func miniThemeWindow(dark bool) {
	sidebarBg := s.Hex("#ececef")
	canvasBg := s.Hex("#ffffff")
	linePrimary := s.Hex("#d4d4d8")
	lineMuted := s.Hex("#e4e4e7")
	accent := s.Hex("#2563eb")
	if dark {
		sidebarBg = s.Hex("#232327")
		canvasBg = s.Hex("#141416")
		linePrimary = s.Hex("#3f3f46")
		lineMuted = s.Hex("#27272a")
		accent = s.Hex("#3b82f6")
	}
	ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Radius(7), s.Overflow(s.Clip)).Children(func() {
		ui.Column().Style(s.Width(20), s.Height(s.Fill), s.Background(sidebarBg), s.Padding(6, 4), s.Gap(3)).Children(func() {
			ui.Box().Style(s.Width(10), s.Height(2.5), s.Radius(1.2), s.Background(linePrimary))
			ui.Box().Style(s.Width(12), s.Height(2.5), s.Radius(1.2), s.Background(lineMuted))
			ui.Box().Style(s.Width(8), s.Height(2.5), s.Radius(1.2), s.Background(lineMuted))
		})
		ui.Column().Style(s.Grow(1), s.Width(0), s.Height(s.Fill), s.Background(canvasBg), s.Padding(7, 6), s.Gap(4)).Children(func() {
			ui.Box().Style(s.Width(22), s.Height(3), s.Radius(1.5), s.Background(linePrimary))
			ui.Box().Style(s.Width(30), s.Height(3), s.Radius(1.5), s.Background(lineMuted))
			ui.Box().Style(s.Width(18), s.Height(3), s.Radius(1.5), s.Background(accent))
		})
	})
}

func (a *App) appearanceIconButton(label, tooltip, iconName string, action func()) {
	ui.ButtonBase().Label(label).Tooltip(tooltip).Style(
		s.Width(30),
		s.Height(30),
		s.Radius(8),
		s.Background(s.Transparent),
		s.Hover(s.Background(shellCanvasHover)),
		s.Dynamic(a.interactiveCursorAttr),
	).Children(func() {
		studioIcon(iconName).Style(s.Width(15), s.Height(15), s.TextColor(s.Palette.TextMuted))
	}).OnClick(action)
}

func (a *App) appearancePillToggle(label string, active func() bool, action func()) {
	ui.ButtonBase().Label(label).Style(
		s.Height(28),
		s.Padding(0, 12),
		s.Radius(14),
		s.Dynamic(a.interactiveCursorAttr),
		s.Dynamic(func() s.Attr {
			if active() {
				return s.Of(s.Background(shellCanvasActive), s.BorderWidth(1), s.BorderColor(shellInputBorder))
			}
			return s.Of(s.Background(s.Transparent), s.BorderWidth(1), s.BorderColor(shellCardBorder))
		}),
		s.Hover(s.Background(shellCanvasHover)),
	).Children(func() {
		ui.Text(label).Style(s.FontSize(12), s.NoWrap(true))
	}).OnClick(action)
}

func (a *App) themePresetMenuButton() {
	ui.ButtonBase().Label("主题预设").Style(
		s.Height(32),
		s.MinWidth(144),
		s.Padding(0, 12),
		s.Gap(8),
		s.Radius(16),
		s.Background(shellCardBg),
		s.BorderWidth(1),
		s.BorderColor(shellInputBorder),
		s.Hover(s.Background(shellCanvasHover)),
		s.Dynamic(a.interactiveCursorAttr),
	).Children(func() {
		ui.Text("Aa").Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(s.Palette.TextMuted), s.NoWrap(true))
		ui.Text(func() string { return a.activePalette().Preset }).Style(s.Grow(1), s.FontSize(12), s.FontWeight(s.Medium), s.NoWrap(true))
		studioIcon("chevron-down").Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.TextMuted))
	}).PopoverMenuButton(func(menu *ui.Menu) {
		current := a.activePalettePeek().Preset
		for _, preset := range themePresets {
			name := preset.Name
			menu.Item(name).Checked(current == name).OnClick(func() {
				a.selectThemePreset(name)
			})
		}
	})
}

func (a *App) accentMenuButton() {
	menuOpen := ui.NewSignal(false)
	ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Show(func() bool {
			return isCustomAccent(a.activePalette().Accent)
		}, func() {
			a.hexColorPill("强调色颜色", a.accentHexInput, a.accentPickerOpen, func() s.Color {
				return accentColorForOption(a.activePalette().Accent, a.editingDarkMode())
			}, func(hex string) {
				a.applyAccentHex(hex)
			}, func() {
				a.applyAccentHex(a.accentHexInput.Peek())
			})
		})

		trigger := ui.ButtonBase().Label("强调色选择").Style(
			s.Height(32),
			s.Padding(0, 12),
			s.Gap(8),
			s.Radius(16),
			s.Background(shellCardBg),
			s.BorderWidth(1),
			s.BorderColor(shellInputBorder),
			s.Hover(s.Background(shellCanvasHover)),
			s.Dynamic(a.interactiveCursorAttr),
		).Children(func() {
			ui.Box().Style(
				s.Width(11),
				s.Height(11),
				s.Radius(5.5),
				s.NoShrink(true),
				s.BorderWidth(1),
				s.BorderColor(s.RGBA(255, 255, 255, 0.14)),
				s.Dynamic(func() s.Attr {
					return s.Background(accentColorForOption(a.activePalette().Accent, a.editingDarkMode()))
				}),
			)
			ui.Text(func() string { return accentDisplayLabel(a.activePalette().Accent) }).Style(s.FontSize(12), s.FontWeight(s.Medium), s.NoWrap(true))
			studioIcon("chevron-down").Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.TextMuted))
		}).OnClick(func() {
			a.accentPickerOpen.Set(false)
			menuOpen.Set(!menuOpen.Peek())
		})

		ui.PopoverBase(trigger, menuOpen, func(panel ui.Element) {
			panel.Style(
				s.Width(204),
				s.Padding(6),
				s.Radius(14),
				s.Background(shellCardBg),
				s.BorderWidth(1),
				s.BorderColor(shellPopoverBorder),
				s.Shadow(s.BoxShadow{Y: 12, Blur: 30, Color: s.RGBA(0, 0, 0, 0.44)}),
			)
			ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
				dark := a.editingDarkMode()
				current := a.activePalette().Accent
				for _, option := range accentOptions {
					opt := option
					selected := !isCustomAccent(current) && current == opt.Name
					dotColor := s.Hex(opt.DarkHex)
					if !dark {
						dotColor = s.Hex(opt.LightHex)
					}
					ui.ButtonBase().Label("强调色："+opt.Name).Style(
						s.Width(s.Fill),
						s.Height(32),
						s.Padding(0, 10),
						s.Radius(8),
						s.Gap(10),
						s.Align(s.Center),
						s.Justify(s.Start),
						s.Background(s.Transparent),
						s.Hover(s.Background(shellCanvasHover)),
						s.Dynamic(a.interactiveCursorAttr),
					).Children(func() {
						ui.Box().Style(
							s.Width(12),
							s.Height(12),
							s.Radius(6),
							s.NoShrink(true),
							s.BorderWidth(1),
							s.BorderColor(s.RGBA(255, 255, 255, 0.16)),
							s.Background(dotColor),
						)
						ui.Text(opt.Name).Style(s.Grow(1), s.FontSize(13), s.TextColor(s.Palette.Text), s.NoWrap(true))
						if selected {
							studioIcon("check").Style(s.Width(14), s.Height(14), s.NoShrink(true), s.TextColor(s.Palette.Text))
						}
					}).OnClick(func() {
						menuOpen.Set(false)
						a.accentPickerOpen.Set(false)
						a.selectAccentColor(opt.Name)
					})
				}

				customSelected := isCustomAccent(current)
				ui.ButtonBase().Label("强调色：自定义").Style(
					s.Width(s.Fill),
					s.Height(32),
					s.Padding(0, 10),
					s.Radius(8),
					s.Gap(10),
					s.Align(s.Center),
					s.Justify(s.Start),
					s.Background(s.Transparent),
					s.Hover(s.Background(shellCanvasHover)),
					s.Dynamic(a.interactiveCursorAttr),
				).Children(func() {
					ui.Text("自定义").Style(s.Grow(1), s.FontSize(13), s.TextColor(s.Palette.Text), s.NoWrap(true))
					if customSelected {
						studioIcon("check").Style(s.Width(14), s.Height(14), s.NoShrink(true), s.TextColor(s.Palette.Text))
					}
				}).OnClick(func() {
					menuOpen.Set(false)
					if !isCustomAccent(a.activePalettePeek().Accent) {
						a.selectAccentColor(accentHexForOption(a.activePalettePeek().Accent, a.editingDarkModePeek()))
					}
					a.accentPickerOpen.Set(true)
				})
			})
		}, ui.Placement{Side: ui.SideBottom, Align: s.End, Offset: 6})
	})
}

func (a *App) hexColorPill(
	label string,
	value *ui.Signal[string],
	externalOpen *ui.Signal[bool],
	swatch func() s.Color,
	onPickHex func(string),
	onSubmit func(),
) {
	pickerOpen := externalOpen
	if pickerOpen == nil {
		pickerOpen = ui.NewSignal(false)
	}

	ui.Row().Style(
		s.Height(32),
		s.Padding(0, 10, 0, 6),
		s.Gap(6),
		s.Radius(16),
		s.Align(s.Center),
		s.Background(shellCardBg),
		s.BorderWidth(1),
		s.BorderColor(shellInputBorder),
	).Children(func() {
		swatchBtn := ui.ButtonBase().Label("选择"+label).Tooltip("点击选择颜色").Style(
			s.Width(22),
			s.Height(22),
			s.Radius(11),
			s.NoShrink(true),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Background(s.Transparent),
			s.Hover(s.Background(shellCanvasHover)),
			s.Cursor(s.CursorPointer),
		).Children(func() {
			ui.Box().Style(
				s.Width(13),
				s.Height(13),
				s.Radius(6.5),
				s.NoShrink(true),
				s.BorderWidth(1),
				s.BorderColor(shellInputBorder),
				s.Dynamic(func() s.Attr { return s.Background(swatch()) }),
			)
		}).OnClick(func() {
			pickerOpen.Set(!pickerOpen.Peek())
		})

		ui.PopoverBase(swatchBtn, pickerOpen, func(panel ui.Element) {
			panel.Style(
				s.Width(222),
				s.Padding(5),
				s.Radius(14),
				s.Background(shellCardBg),
				s.BorderWidth(1),
				s.BorderColor(shellPopoverBorder),
				s.Shadow(s.BoxShadow{Y: 12, Blur: 30, Color: s.RGBA(0, 0, 0, 0.45)}),
			)
			a.compactHSVColorPicker(label, swatch, onPickHex)
		}, ui.Placement{Side: ui.SideBottom, Align: s.Start, Offset: 8})

		input := ui.TextInput(value).OnSubmit(onSubmit).Label(label).Style(
			s.Width(72),
			s.Height(26),
			s.Padding(0),
			s.BorderWidth(0),
			s.Background(s.Transparent),
			s.FontSize(12),
		)
		input.OnFocus(func(focused bool) {
			if focused {
				pickerOpen.Set(false)
			} else {
				onSubmit()
			}
		})
	})
}

func (a *App) fontFamilyMenuButton() {
	ui.ButtonBase().Label("界面字体").Style(
		s.Height(32),
		s.Padding(0, 12),
		s.Gap(8),
		s.Radius(16),
		s.Background(shellCardBg),
		s.BorderWidth(1),
		s.BorderColor(shellInputBorder),
		s.Hover(s.Background(shellCanvasHover)),
		s.Dynamic(a.interactiveCursorAttr),
	).Children(func() {
		ui.Text(func() string { return a.activePalette().Font }).Style(s.FontSize(12), s.FontWeight(s.Medium), s.NoWrap(true))
		studioIcon("chevron-down").Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.TextMuted))
	}).PopoverMenuButton(func(menu *ui.Menu) {
		current := a.activePalettePeek().Font
		for _, candidate := range supportedFonts {
			fontName := candidate
			menu.Item(fontName).Checked(current == fontName).OnClick(func() {
				a.selectFontFamily(fontName)
			})
		}
	})
}

func (a *App) fontWeightMenuButton() {
	ui.ButtonBase().Label("界面字体样式").Style(
		s.Height(32),
		s.Padding(0, 12),
		s.Gap(8),
		s.Radius(16),
		s.Background(shellCardBg),
		s.BorderWidth(1),
		s.BorderColor(shellInputBorder),
		s.Hover(s.Background(shellCanvasHover)),
		s.Dynamic(a.interactiveCursorAttr),
	).Children(func() {
		ui.Text(a.fontWeight).Style(s.FontSize(12), s.FontWeight(s.Medium), s.NoWrap(true))
		studioIcon("chevron-down").Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.TextMuted))
	}).PopoverMenuButton(func(menu *ui.Menu) {
		current := a.fontWeight.Peek()
		for _, candidate := range supportedWeights {
			weightName := candidate
			menu.Item(weightName).Checked(current == weightName).OnClick(func() {
				a.selectFontWeight(weightName)
			})
		}
	})
}

type shortcutDocItem struct {
	label       string
	description string
	shortcut    string
}

func (a *App) shortcutsSettings() {
	navigationShortcuts := []shortcutDocItem{
		{label: "打开系统设置", description: "快速进入客户端设置页面", shortcut: ui.ShortcutText(ui.Cmd, ui.KeyComma)},
		{label: "切换侧边栏", description: "在工作区展开或收起左侧导航栏", shortcut: ui.ShortcutText(ui.Cmd, ui.KeyBackslash)},
		{label: "切换到素材库", description: "直接返回主素材浏览视图", shortcut: ui.ShortcutText(ui.Cmd, ui.Key1)},
		{label: "切换到我的合集", description: "查看当前账号的个人合集", shortcut: ui.ShortcutText(ui.Cmd, ui.Key2)},
		{label: "后退", description: "返回上一个访问的页面", shortcut: ui.ShortcutText(ui.Cmd, ui.KeyBracketLeft)},
		{label: "前进", description: "前往下一个已访问的页面", shortcut: ui.ShortcutText(ui.Cmd, ui.KeyBracketRight)},
		{label: "退出系统设置", description: "在设置页面按 Esc 返回素材库", shortcut: ui.ShortcutText(0, ui.KeyEscape)},
	}
	materialShortcuts := []shortcutDocItem{
		{label: "新建素材搜索", description: "清空筛选条件并重置素材库搜索", shortcut: ui.ShortcutText(ui.Cmd, ui.KeyK)},
		{label: "刷新授权目录", description: "重新同步完整授权清单并刷新只读挂载", shortcut: ui.ShortcutText(ui.Cmd, ui.KeyR)},
	}

	a.settingsSectionContainer("键盘快捷键", "使用快捷键在素材库、合集与系统设置间高效切换", func() {
		settingsSubheader("导航")
		for _, item := range navigationShortcuts {
			entry := item
			a.settingsControlRow(entry.label, entry.description, func() {
				shortcutKeyBadge(entry.shortcut)
			})
		}

		settingsSubheader("素材与目录")
		for _, item := range materialShortcuts {
			entry := item
			a.settingsControlRow(entry.label, entry.description, func() {
				shortcutKeyBadge(entry.shortcut)
			})
		}
	})
}

func shortcutKeyBadge(text string) {
	ui.Box().Style(
		s.Height(28),
		s.Padding(0, 10),
		s.Radius(7),
		s.Background(shellCardBg),
		s.BorderWidth(1),
		s.BorderColor(shellCardBorder),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.NoShrink(true),
	).Children(func() {
		ui.Text(text).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(s.Palette.Text), s.NoWrap(true))
	})
}

func (a *App) mountSettings() {
	a.settingsSectionContainer("挂载与授权", "查看只读虚拟挂载状态与 Cloud 授权目录版本", func() {
		ui.Row().Style(
			s.Width(s.Fill),
			s.MarginTop(28),
			s.Padding(16, 18),
			s.Radius(12),
			s.Background(shellCardBg),
			s.BorderWidth(1),
			s.BorderColor(shellCardBorder),
			s.Gap(14),
			s.Align(s.Center),
		).Children(func() {
			studioIcon("drive").Style(s.Width(22), s.Height(22), s.TextColor(s.Palette.TextMuted))
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
				ui.Text(func() string {
					mount := a.runtimeOverview.Get().Mount
					if mount.PendingUnmount {
						return "旧工作区待卸载"
					}
					if mount.Mounted {
						return "只读虚拟卷已挂载 · " + mount.MountLabel
					}
					return "只读虚拟卷未挂载"
				}).Style(s.FontSize(14), s.FontWeight(s.Semibold))
				ui.Text(func() string {
					mount := a.runtimeOverview.Get().Mount
					if mount.PendingUnmount {
						return "旧目录读取已停用，请关闭占用的素材后刷新授权目录。"
					}
					return mount.StatusDescription
				}).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			})
			ui.Button("刷新授权目录").Style(s.Radius(8)).Disabled(func() bool {
				return !a.ServiceAvailable() || a.catalogBusy.Get()
			}).OnClick(a.refreshAuthorizedCatalog)
		})

		settingsSubheader("授权目录")
		a.settingsInfoRow("目录状态", "完整拉取并校验通过后才会原子切换目录版本", func() string {
			if a.runtimeOverview.Get().Mount.CatalogReady {
				return "已就绪"
			}
			return "尚未同步"
		})
		a.settingsInfoRow("目录版本 (Generation)", "目录版本切换后，旧版本读取权限自动失效", func() string {
			generation := a.runtimeOverview.Get().Mount.CatalogGeneration
			if generation == 0 {
				return "未建立"
			}
			return fmt.Sprintf("#%d", generation)
		})
		a.settingsInfoRow("已授权素材数", "当前账号在最新授权清单中可读的素材数量", func() string {
			return fmt.Sprintf("%d 项", a.runtimeOverview.Get().Mount.AuthorizedCount)
		})
		a.settingsInfoRow("授权来源", "客户端不以本地缓存或文件路径扩大授权范围", func() string { return "Cloud 完整授权清单" })

		settingsSubheader("只读挂载")
		a.settingsInfoRow("挂载状态", "剪辑软件通过只读挂载点访问已授权素材", func() string {
			mount := a.runtimeOverview.Get().Mount
			if mount.PendingUnmount {
				return "待卸载"
			}
			if mount.Mounted {
				return "已挂载"
			}
			return "未挂载"
		})
		a.settingsInfoRow("活动句柄", "最近一次检查时，工作区内仍打开的文件和目录", func() string {
			return fmt.Sprintf("%d 个", a.runtimeOverview.Get().Mount.ActiveHandles)
		})
		a.settingsInfoRow("挂载标识", "仅展示脱敏标识，不暴露未脱敏本地绝对路径", func() string {
			return displayValue(a.runtimeOverview.Get().Mount.MountLabel)
		})
		a.settingsInfoRow("访问模式", "系统级只读保护，防止误改或污染云端素材", func() string {
			return "仅只读（拒绝写入/重命名/删除）"
		})
	})
}

func (a *App) storageSettings() {
	a.settingsSectionContainer("设备存储", "查看本地加密媒体块缓存占用并按需清理", func() {
		ui.Column().Style(
			s.Width(s.Fill),
			s.MarginTop(28),
			s.Padding(18),
			s.Radius(12),
			s.Background(shellCardBg),
			s.BorderWidth(1),
			s.BorderColor(shellCardBorder),
			s.Gap(12),
		).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					studioIcon("storage").Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.TextMuted))
					ui.Text("加密媒体块缓存").Style(s.FontSize(14), s.FontWeight(s.Semibold))
				})
				ui.Spacer()
				ui.Text(func() string {
					storage := a.runtimeOverview.Get().Storage
					if !storage.Available || storage.CapacityBytes <= 0 {
						return "未接入本地缓存"
					}
					return fmt.Sprintf("%s / %s", formatStorageBytes(storage.UsedBytes), formatStorageBytes(storage.CapacityBytes))
				}).Style(s.FontSize(13), s.FontWeight(s.Medium))
			})
			ui.ProgressBar(func() float64 {
				storage := a.runtimeOverview.Get().Storage
				if !storage.Available || storage.CapacityBytes <= 0 || storage.UsedBytes <= 0 {
					return 0
				}
				ratio := float64(storage.UsedBytes) / float64(storage.CapacityBytes)
				if ratio > 1 {
					return 1
				}
				return ratio
			}).Style(s.Width(s.Fill), s.Height(6), s.Radius(3))
			ui.Text(func() string {
				storage := a.runtimeOverview.Get().Storage
				if !storage.Available {
					return "当前运行模式未启用本地磁盘缓存，登录后接入服务端自动开启。"
				}
				blockSize := storage.BlockSizeBytes
				if blockSize <= 0 {
					blockSize = 4 << 20
				}
				return fmt.Sprintf("已缓存 %d 个数据块 · 单块 %s · AES-256-GCM 磁盘加密", storage.Entries, formatStorageBytes(blockSize))
			}).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		})

		settingsSubheader("缓存策略")
		a.settingsInfoRow("当前占用", "明文有效负载占用的有界磁盘空间", func() string {
			storage := a.runtimeOverview.Get().Storage
			if !storage.Available {
				return "未接入"
			}
			return formatStorageBytes(storage.UsedBytes)
		})
		a.settingsInfoRow("容量上限", "达到上限时按最近最少使用 (LRU) 自动淘汰旧块", func() string {
			storage := a.runtimeOverview.Get().Storage
			if !storage.Available || storage.CapacityBytes <= 0 {
				return "默认 2.0 GB"
			}
			return formatStorageBytes(storage.CapacityBytes)
		})
		a.settingsInfoRow("加密与隔离", "缓存文件不保存素材名或路径，按账号与目录版本隔离", func() string {
			return "AES-256-GCM · 凭据库密钥保护"
		})

		settingsSubheader("存储管理")
		a.settingsControlRow("清理本地缓存", "删除本地所有已缓存的加密媒体块，不影响云端素材与当前授权", func() {
			ui.ButtonBase().Label("清理本地缓存").Style(
				s.Height(32),
				s.Padding(0, 14),
				s.Gap(6),
				s.Radius(8),
				s.Background(shellDangerSoftBg),
				s.Hover(s.Background(shellDangerSoftHover)),
			).Disabled(func() bool {
				storage := a.runtimeOverview.Get().Storage
				return !a.ServiceAvailable() || !storage.Available || a.cacheClearBusy.Get()
			}).Children(func() {
				studioIcon("trash").Style(s.Width(14), s.Height(14), s.TextColor(shellDangerSoftText))
				ui.Text(func() string {
					if a.cacheClearBusy.Get() {
						return "清理中..."
					}
					return "清理缓存"
				}).Style(s.FontSize(12), s.FontWeight(s.Medium), s.TextColor(shellDangerSoftText))
			}).OnClick(a.clearMediaCache)
		})
		ui.Text(a.cacheClearStatus).Style(s.PaddingTop(10), s.FontSize(12), s.TextColor(s.Palette.TextMuted)).Hidden(func() bool {
			return a.cacheClearStatus.Get() == ""
		})
	})
}

func (a *App) diagnosticsSettings() {
	a.settingsSectionContainer("诊断", "查看脱敏后的客户端连接与运行状态", func() {
		ui.Row().Style(s.Width(s.Fill), s.PaddingTop(28), s.PaddingBottom(12), s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Text(a.diagnosticsSummary).Style(s.FontSize(15), s.FontWeight(s.Medium))
			ui.Spacer()
			ui.ButtonBase().Label("复制脱敏诊断").Style(
				s.Height(32),
				s.Padding(0, 12),
				s.Gap(6),
				s.Radius(8),
				s.Background(shellCardBg),
				s.BorderWidth(1),
				s.BorderColor(shellCardBorder),
				s.Hover(s.Background(shellCanvasHover)),
			).Disabled(func() bool {
				return strings.TrimSpace(a.diagnosticsDetails.Get()) == ""
			}).Children(func() {
				studioIcon("copy").Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.TextMuted))
				ui.Text(func() string {
					if a.diagnosticsCopied.Get() {
						return "已复制"
					}
					return "复制报告"
				}).Style(s.FontSize(12), s.FontWeight(s.Medium))
			}).OnClick(func() {
				details := strings.TrimSpace(a.diagnosticsDetails.Peek())
				if details == "" {
					return
				}
				ui.Current().WriteClipboard(details)
				a.diagnosticsCopied.Set(true)
			})
			ui.Button("刷新诊断").Style(s.Radius(8)).Disabled(func() bool { return !a.ServiceAvailable() }).OnClick(a.refreshDiagnostics)
		})
		shellDivider()
		a.settingsInfoRow("服务连接", "当前 Cloud 业务服务接入状态", func() string { return a.serviceStatus.Get() })
		a.settingsInfoRow("运行平台", "当前操作系统与处理器架构", func() string { return a.runtimeOverview.Get().Platform })
		a.settingsInfoRow("Go 运行时", "共享业务核心编译运行时版本", func() string { return a.runtimeOverview.Get().GoVersion })
		ui.Text(a.diagnosticsError).Style(s.PaddingTop(12), s.TextColor(s.Palette.Danger)).Hidden(func() bool {
			return a.diagnosticsError.Get() == ""
		})
		ui.Text(a.runtimeError).Style(s.PaddingTop(8), s.TextColor(s.Palette.Danger)).Hidden(func() bool {
			return a.runtimeError.Get() == ""
		})
		ui.Text("脱敏诊断快照").Style(s.PaddingTop(24), s.PaddingBottom(8), s.FontSize(13), s.FontWeight(s.Medium))
		ui.Text(func() string {
			details := strings.TrimSpace(a.diagnosticsDetails.Get())
			if details == "" {
				return "点击「刷新诊断」生成最新脱敏运行快照（不包含凭据、URL 或未脱敏路径）。"
			}
			return details
		}).Style(
			s.Width(s.Fill),
			s.Padding(16),
			s.Radius(12),
			s.Background(shellCardBg),
			s.BorderWidth(1),
			s.BorderColor(shellCardBorder),
			s.TextColor(s.Palette.TextMuted),
			s.FontSize(12),
			s.LineHeight(1.5),
		)
	})
}

func (a *App) aboutSettings() {
	a.settingsSectionContainer("关于 "+AppDisplayName, "剪辑员工桌面客户端版本与运行环境", func() {
		ui.Row().Style(
			s.Width(s.Fill),
			s.MarginTop(28),
			s.Padding(18),
			s.Radius(12),
			s.Background(shellCardBg),
			s.BorderWidth(1),
			s.BorderColor(shellCardBorder),
			s.Gap(14),
			s.Align(s.Center),
		).Children(func() {
			ui.Box().Style(
				s.Width(42),
				s.Height(42),
				s.Radius(11),
				s.Background(shellCanvasActive),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.NoShrink(true),
			).Children(func() {
				studioIcon("library").Style(s.Width(20), s.Height(20), s.TextColor(s.Palette.Text))
			})
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
				ui.Text(AppDisplayName+" 剪辑员工端").Style(s.FontSize(15), s.FontWeight(s.Semibold))
				ui.Text("版本 "+Version+" · Go / MyGo 原生桌面客户端").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			})
		})

		settingsSubheader("版本与环境")
		a.settingsInfoRow("客户端版本", "当前安装的应用程序构建版本", func() string { return Version })
		a.settingsInfoRow("运行平台", "当前操作系统与 CPU 架构", func() string { return a.runtimeOverview.Get().Platform })
		a.settingsInfoRow("Go 运行时", "共享核心模块运行时版本", func() string { return a.runtimeOverview.Get().GoVersion })
		a.settingsInfoRow("界面框架", "原生 GPU 渲染界面框架", func() string { return "MyGo " + mygo.Version })
		a.settingsInfoRow("更新通道", "当前构建的自动更新状态", func() string { return "开发版本（未启用自动更新）" })

		settingsSubheader("安全与只读原则")
		ui.Text("Studio X 剪辑员工端仅通过 Cloud 完整授权清单提供素材访问权限，本地缓存采用 AES-256-GCM 加密并与当前账号及目录版本绑定，挂载卷仅允许只读访问，不在日志或诊断中保存凭据、媒体地址或未脱敏路径。").Style(
			s.PaddingTop(14),
			s.FontSize(12),
			s.TextColor(s.Palette.TextMuted),
			s.LineHeight(1.6),
		)
	})
}

func formatStorageBytes(size int64) string {
	if size <= 0 {
		return "0 B"
	}
	return formatMaterialSize(size)
}

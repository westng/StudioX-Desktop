package ui

import (
	"runtime"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	sidebarWidth          = 248
	windowBandMinHeight   = 44
	trafficLightHeight    = 14
	windowControlBtnSize  = 28
	canvasTopDragHeight   = 18
	canvasCornerRadius    = 12
	previewDefaultWidth   = 460
	previewExpandedWidth  = 680
	previewMinWidth       = 300
	previewMaxWidth       = 860
	workspaceMainMinWidth = 340
)

var (
	shellSidebarBg        = s.Palette.Surface
	shellCanvasBg         = s.Palette.Background
	shellSidebarHover     = s.Palette.SurfaceHover
	shellSidebarActive    = s.Palette.SurfacePressed
	shellCanvasHover      = s.Palette.SurfaceHover
	shellCanvasActive     = s.Palette.SurfacePressed
	shellPopoverBg        = s.Palette.Surface
	shellPopoverBorder    = s.Palette.BorderStrong
	shellHairline         = s.Palette.Border
	shellInputBorder      = s.Palette.BorderStrong
	shellCardBg           = s.Palette.Surface
	shellCardHeaderBg     = s.Palette.SurfaceHover
	shellCardBorder       = s.Palette.Border
	shellAvatarBg         = s.LightDark(s.Hex("#5d7552"), s.Hex("#6d835d"))
	shellAvatarText       = s.Hex("#f5f5f5")
	shellPrimaryPillBg    = s.Palette.Inverse
	shellPrimaryPillHover = s.LightDark(s.Hex("#27272a"), s.Hex("#e5e5e5"))
	shellPrimaryPillText  = s.Palette.InverseText
	shellDangerSoftBg     = s.LightDark(s.RGBA(220, 38, 38, 0.12), s.Hex("#4d1c1c"))
	shellDangerSoftHover  = s.LightDark(s.RGBA(220, 38, 38, 0.2), s.Hex("#612222"))
	shellDangerSoftText   = s.LightDark(s.Hex("#dc2626"), s.Hex("#f87171"))
	shellShadowColor      = s.LightDark(s.RGBA(0, 0, 0, 0.14), s.RGBA(0, 0, 0, 0.48))
)

func studioThemes() (*ui.Theme, *ui.Theme) {
	return buildStudioThemes(DefaultPreferences())
}

func buildStudioThemes(prefs Preferences) (*ui.Theme, *ui.Theme) {
	normalized := normalizePreferences(prefs)
	light := buildModeTheme(normalized.LightPalette, normalized, false)
	dark := buildModeTheme(normalized.DarkPalette, normalized, true)
	return light, dark
}

func buildModeTheme(palette AppearancePalette, prefs Preferences, dark bool) *ui.Theme {
	var base ui.Theme
	if dark {
		base = *ui.DarkTheme()
	} else {
		base = *ui.LightTheme()
	}

	bg := parseThemeHex(palette.Background, defaultBackgroundHex(dark))
	fg := parseThemeHex(palette.Foreground, defaultForegroundHex(dark))
	contrast := float32(prefs.Contrast) / 100.0

	base.Background = bg
	base.Text = fg
	base.Inverse = fg
	base.InverseText = bg
	if dark {
		base.Surface = bg.Mix(fg, 0.045+contrast*0.03)
		base.SurfaceHover = bg.Mix(fg, 0.08+contrast*0.045)
		base.SurfacePressed = bg.Mix(fg, 0.12+contrast*0.055)
		base.Border = bg.Mix(fg, 0.07+contrast*0.07)
		base.BorderStrong = bg.Mix(fg, 0.12+contrast*0.11)
		base.TextMuted = bg.Mix(fg, 0.44+contrast*0.24)
	} else {
		base.Surface = bg.Mix(fg, 0.035+contrast*0.02)
		base.SurfaceHover = bg.Mix(fg, 0.065+contrast*0.035)
		base.SurfacePressed = bg.Mix(fg, 0.095+contrast*0.045)
		base.Border = bg.Mix(fg, 0.06+contrast*0.08)
		base.BorderStrong = bg.Mix(fg, 0.11+contrast*0.12)
		base.TextMuted = bg.Mix(fg, 0.42+contrast*0.24)
	}

	accentColor := accentColorForOption(palette.Accent, dark)
	themed := base.WithAccent(accentColor)
	themed.Radius = 8
	themed.FontSize = float32(prefs.FontSize)
	themed.Font = resolveFontFamily(palette.Font)
	return themed
}

func defaultBackgroundHex(dark bool) string {
	if dark {
		return defaultDarkPalette().Background
	}
	return defaultLightPalette().Background
}

func defaultForegroundHex(dark bool) string {
	if dark {
		return defaultDarkPalette().Foreground
	}
	return defaultLightPalette().Foreground
}

func parseThemeHex(raw, fallback string) s.Color {
	if normalized, ok := normalizeHexColor(raw); ok {
		return s.Hex(normalized)
	}
	return s.Hex(fallback)
}

func accentColorForOption(name string, dark bool) s.Color {
	return s.Hex(accentHexForOption(name, dark))
}

func resolveFontFamily(font string) string {
	switch font {
	case "无衬线":
		if runtime.GOOS == "windows" {
			return "Microsoft YaHei UI"
		}
		return "PingFang SC"
	case "等宽":
		if runtime.GOOS == "windows" {
			return "Consolas"
		}
		return "SF Mono"
	default:
		return ""
	}
}

func resolveBodyFontWeight(weight string) s.Weight {
	switch weight {
	case "中等":
		return s.Medium
	case "半粗":
		return s.Semibold
	default:
		return s.Regular
	}
}

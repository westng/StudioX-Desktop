package ui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
)

const (
	ThemeModeSystem = "system"
	ThemeModeLight  = "light"
	ThemeModeDark   = "dark"

	ReducedMotionSystem = "system"
	ReducedMotionOn     = "on"
	ReducedMotionOff    = "off"

	defaultFontSize = 14
	minFontSize     = 12
	maxFontSize     = 20
	defaultContrast = 60
)

var (
	supportedPageSizes = []int{20, 50, 100}
	supportedUIScales  = []float32{0.9, 1.0, 1.1, 1.25}
	supportedFonts     = []string{"系统", "无衬线", "等宽"}
	supportedWeights   = []string{"常规", "中等", "半粗"}
)

type ThemePresetDefinition struct {
	Name            string
	DarkBackground  string
	DarkForeground  string
	LightBackground string
	LightForeground string
	Accent          string
	Font            string
}

var themePresets = []ThemePresetDefinition{
	{
		Name:            "Studio X",
		DarkBackground:  "#141414",
		DarkForeground:  "#F3F3F3",
		LightBackground: "#FFFFFF",
		LightForeground: "#111111",
		Accent:          "默认",
		Font:            "系统",
	},
	{
		Name:            "石板灰",
		DarkBackground:  "#181B20",
		DarkForeground:  "#ECEFF4",
		LightBackground: "#F7F8FA",
		LightForeground: "#1C2128",
		Accent:          "默认",
		Font:            "系统",
	},
	{
		Name:            "午夜蓝",
		DarkBackground:  "#0F172A",
		DarkForeground:  "#F1F5F9",
		LightBackground: "#F8FAFC",
		LightForeground: "#0F172A",
		Accent:          "靛紫",
		Font:            "系统",
	},
	{
		Name:            "深海绿",
		DarkBackground:  "#101A18",
		DarkForeground:  "#EDF7F4",
		LightBackground: "#F5FAF8",
		LightForeground: "#10231F",
		Accent:          "翠绿",
		Font:            "系统",
	},
	{
		Name:            "暖灰",
		DarkBackground:  "#1A1816",
		DarkForeground:  "#F5F1EC",
		LightBackground: "#FAF8F5",
		LightForeground: "#1E1A17",
		Accent:          "琥珀",
		Font:            "系统",
	},
	{
		Name:            "高对比度",
		DarkBackground:  "#0A0A0A",
		DarkForeground:  "#FFFFFF",
		LightBackground: "#FFFFFF",
		LightForeground: "#000000",
		Accent:          "默认",
		Font:            "系统",
	},
}

type AccentOption struct {
	Name     string
	DarkHex  string
	LightHex string
}

var accentOptions = []AccentOption{
	{Name: "默认", DarkHex: "#3B82F6", LightHex: "#2563EB"},
	{Name: "蓝色", DarkHex: "#3B82F6", LightHex: "#2563EB"},
	{Name: "绿色", DarkHex: "#4CAF50", LightHex: "#16A34A"},
	{Name: "黄色", DarkHex: "#D4A039", LightHex: "#CA8A04"},
	{Name: "粉色", DarkHex: "#E86A9C", LightHex: "#DB2777"},
	{Name: "橙色", DarkHex: "#D96B27", LightHex: "#EA580C"},
	{Name: "紫色", DarkHex: "#8B5CF6", LightHex: "#7C3AED"},
	{Name: "白色", DarkHex: "#FFFFFF", LightHex: "#18181B"},
}

var legacyAccentOptions = []AccentOption{
	{Name: "翠绿", DarkHex: "#10B981", LightHex: "#059669"},
	{Name: "琥珀", DarkHex: "#F59E0B", LightHex: "#D97706"},
	{Name: "珊瑚红", DarkHex: "#EF4444", LightHex: "#DC2626"},
	{Name: "靛紫", DarkHex: "#8B5CF6", LightHex: "#7C3AED"},
	{Name: "石墨", DarkHex: "#71717A", LightHex: "#52525B"},
}

type AppearancePalette struct {
	Preset     string `json:"preset"`
	Accent     string `json:"accent"`
	Background string `json:"background"`
	Foreground string `json:"foreground"`
	Font       string `json:"font"`
}

// Preferences stores strictly non-sensitive desktop presentation settings.
type Preferences struct {
	HoverAutoplay      bool              `json:"hover_autoplay"`
	PreviewSound       bool              `json:"preview_sound"`
	HoverLoop          bool              `json:"hover_loop"`
	ThemeMode          string            `json:"theme_mode"`
	SeparateLightDark  bool              `json:"separate_light_dark"`
	DarkPalette        AppearancePalette `json:"dark_palette"`
	LightPalette       AppearancePalette `json:"light_palette"`
	FontSize           int               `json:"font_size"`
	FontWeight         string            `json:"font_weight"`
	ReducedMotion      string            `json:"reduced_motion"`
	TranslucentSidebar bool              `json:"translucent_sidebar"`
	Contrast           int               `json:"contrast"`
	PointerCursor      bool              `json:"pointer_cursor"`
	MaterialsLayout    string            `json:"materials_layout"`
	PageSize           int               `json:"page_size"`
	UIScale            float32           `json:"ui_scale"`
	SidebarExpanded    bool              `json:"sidebar_expanded"`
}

type PreferencesStore interface {
	Load() (Preferences, error)
	Save(Preferences) error
}

func defaultDarkPalette() AppearancePalette {
	preset := themePresets[0]
	return AppearancePalette{
		Preset:     preset.Name,
		Accent:     preset.Accent,
		Background: preset.DarkBackground,
		Foreground: preset.DarkForeground,
		Font:       preset.Font,
	}
}

func defaultLightPalette() AppearancePalette {
	preset := themePresets[0]
	return AppearancePalette{
		Preset:     preset.Name,
		Accent:     preset.Accent,
		Background: preset.LightBackground,
		Foreground: preset.LightForeground,
		Font:       preset.Font,
	}
}

func DefaultPreferences() Preferences {
	return Preferences{
		HoverAutoplay:      true,
		HoverLoop:          true,
		ThemeMode:          ThemeModeDark,
		SeparateLightDark:  false,
		DarkPalette:        defaultDarkPalette(),
		LightPalette:       defaultLightPalette(),
		FontSize:           defaultFontSize,
		FontWeight:         "常规",
		ReducedMotion:      ReducedMotionSystem,
		TranslucentSidebar: true,
		Contrast:           defaultContrast,
		PointerCursor:      false,
		MaterialsLayout:    "grid",
		PageSize:           50,
		UIScale:            1.0,
		SidebarExpanded:    true,
	}
}

func paletteForPreset(name string, dark bool) AppearancePalette {
	preset := lookupThemePreset(name)
	if dark {
		return AppearancePalette{
			Preset:     preset.Name,
			Accent:     preset.Accent,
			Background: preset.DarkBackground,
			Foreground: preset.DarkForeground,
			Font:       preset.Font,
		}
	}
	return AppearancePalette{
		Preset:     preset.Name,
		Accent:     preset.Accent,
		Background: preset.LightBackground,
		Foreground: preset.LightForeground,
		Font:       preset.Font,
	}
}

func lookupThemePreset(name string) ThemePresetDefinition {
	for _, preset := range themePresets {
		if preset.Name == name {
			return preset
		}
	}
	return themePresets[0]
}

func lookupAccentOption(name string) AccentOption {
	for _, option := range accentOptions {
		if option.Name == name {
			return option
		}
	}
	for _, option := range legacyAccentOptions {
		if option.Name == name {
			return option
		}
	}
	return accentOptions[0]
}

func isCustomAccent(accent string) bool {
	_, ok := normalizeHexColor(accent)
	return ok
}

func normalizeAccentSetting(raw string) string {
	if normalized, ok := normalizeHexColor(raw); ok {
		return normalized
	}
	return lookupAccentOption(raw).Name
}

func accentHexForOption(name string, dark bool) string {
	if normalized, ok := normalizeHexColor(name); ok {
		return normalized
	}
	option := lookupAccentOption(name)
	if dark {
		return option.DarkHex
	}
	return option.LightHex
}

func accentDisplayLabel(raw string) string {
	if isCustomAccent(raw) {
		return "自定义"
	}
	return lookupAccentOption(raw).Name
}

func normalizeHexColor(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	trimmed = strings.TrimPrefix(trimmed, "#")
	if len(trimmed) != 6 {
		return "", false
	}
	if _, err := strconv.ParseUint(trimmed, 16, 32); err != nil {
		return "", false
	}
	return "#" + strings.ToUpper(trimmed), true
}

func normalizePalette(palette AppearancePalette, dark bool) AppearancePalette {
	fallback := defaultLightPalette()
	if dark {
		fallback = defaultDarkPalette()
	}
	normalized := paletteForPreset(palette.Preset, dark)
	if palette.Preset == "" {
		normalized = fallback
	}
	if palette.Accent != "" {
		normalized.Accent = normalizeAccentSetting(palette.Accent)
	}
	if bg, ok := normalizeHexColor(palette.Background); ok {
		normalized.Background = bg
	}
	if fg, ok := normalizeHexColor(palette.Foreground); ok {
		normalized.Foreground = fg
	}
	for _, candidate := range supportedFonts {
		if palette.Font == candidate {
			normalized.Font = candidate
			break
		}
	}
	return normalized
}

func normalizePreferences(prefs Preferences) Preferences {
	normalized := DefaultPreferences()
	switch prefs.ThemeMode {
	case ThemeModeSystem, ThemeModeLight, ThemeModeDark:
		normalized.ThemeMode = prefs.ThemeMode
	}
	normalized.SeparateLightDark = prefs.SeparateLightDark
	normalized.DarkPalette = normalizePalette(prefs.DarkPalette, true)
	normalized.LightPalette = normalizePalette(prefs.LightPalette, false)
	if prefs.FontSize >= minFontSize && prefs.FontSize <= maxFontSize {
		normalized.FontSize = prefs.FontSize
	}
	for _, weight := range supportedWeights {
		if prefs.FontWeight == weight {
			normalized.FontWeight = weight
			break
		}
	}
	switch prefs.ReducedMotion {
	case ReducedMotionSystem, ReducedMotionOn, ReducedMotionOff:
		normalized.ReducedMotion = prefs.ReducedMotion
	}
	normalized.TranslucentSidebar = prefs.TranslucentSidebar
	if prefs.Contrast >= 0 && prefs.Contrast <= 100 {
		normalized.Contrast = prefs.Contrast
	}
	normalized.HoverAutoplay = prefs.HoverAutoplay
	normalized.PreviewSound = prefs.PreviewSound
	normalized.HoverLoop = prefs.HoverLoop
	normalized.PointerCursor = prefs.PointerCursor
	switch prefs.MaterialsLayout {
	case "grid", "list":
		normalized.MaterialsLayout = prefs.MaterialsLayout
	}
	for _, candidate := range supportedPageSizes {
		if prefs.PageSize == candidate {
			normalized.PageSize = candidate
			break
		}
	}
	for _, candidate := range supportedUIScales {
		if prefs.UIScale == candidate {
			normalized.UIScale = candidate
			break
		}
	}
	normalized.SidebarExpanded = prefs.SidebarExpanded
	return normalized
}

func reducedMotionIndex(mode string) int {
	switch mode {
	case ReducedMotionOn:
		return 1
	case ReducedMotionOff:
		return 2
	default:
		return 0
	}
}

func reducedMotionFromIndex(index int) string {
	switch index {
	case 1:
		return ReducedMotionOn
	case 2:
		return ReducedMotionOff
	default:
		return ReducedMotionSystem
	}
}

func themeSourceForMode(mode string) mygo.ThemeSource {
	switch mode {
	case ThemeModeLight:
		return mygo.ThemeLight
	case ThemeModeSystem:
		return mygo.ThemeSystem
	default:
		return mygo.ThemeDark
	}
}

func themeModeIndex(mode string) int {
	switch mode {
	case ThemeModeSystem:
		return 0
	case ThemeModeLight:
		return 1
	default:
		return 2
	}
}

func themeModeFromIndex(index int) string {
	switch index {
	case 0:
		return ThemeModeSystem
	case 1:
		return ThemeModeLight
	default:
		return ThemeModeDark
	}
}

func layoutIndex(layout string) int {
	if layout == "list" {
		return 1
	}
	return 0
}

func layoutFromIndex(index int) string {
	if index == 1 {
		return "list"
	}
	return "grid"
}

func pageSizeIndex(size int) int {
	for index, candidate := range supportedPageSizes {
		if candidate == size {
			return index
		}
	}
	return 1
}

func pageSizeFromIndex(index int) int {
	if index >= 0 && index < len(supportedPageSizes) {
		return supportedPageSizes[index]
	}
	return 50
}

func uiScaleIndex(scale float32) int {
	for index, candidate := range supportedUIScales {
		if candidate == scale {
			return index
		}
	}
	return 1
}

func uiScaleFromIndex(index int) float32 {
	if index >= 0 && index < len(supportedUIScales) {
		return supportedUIScales[index]
	}
	return 1.0
}

// FilePreferencesStore persists non-sensitive UI preferences in a user-private
// JSON file.
type FilePreferencesStore struct {
	path string
}

func NewFilePreferencesStore(path string) *FilePreferencesStore {
	return &FilePreferencesStore{path: path}
}

func defaultPreferencesStore() PreferencesStore {
	configDir, err := os.UserConfigDir()
	if err != nil || configDir == "" {
		return nil
	}
	return NewFilePreferencesStore(filepath.Join(configDir, "StudioX", "Desktop", "preferences.json"))
}

func (store *FilePreferencesStore) Load() (Preferences, error) {
	if store == nil || store.path == "" {
		return DefaultPreferences(), nil
	}
	raw, err := os.ReadFile(store.path)
	if err != nil {
		if os.IsNotExist(err) {
			return DefaultPreferences(), nil
		}
		return DefaultPreferences(), err
	}
	decoded := DefaultPreferences()
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return DefaultPreferences(), err
	}
	return normalizePreferences(decoded), nil
}

func (store *FilePreferencesStore) Save(prefs Preferences) error {
	if store == nil || store.path == "" {
		return nil
	}
	normalized := normalizePreferences(prefs)
	dir := filepath.Dir(store.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	encoded, err := json.MarshalIndent(normalized, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".preferences-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(encoded); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpPath, store.path)
}

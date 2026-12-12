package ui

import "github.com/egoist/mygo/ui"

var studioFallbackIcons = map[string]*ui.SVG{
	"new":            iconSVG(`<path d="M11 4H6a2 2 0 0 0-2 2v12a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2v-5"/><path d="M18.5 3.5a2.12 2.12 0 0 1 3 3L12 16l-4 1 1-4z"/>`),
	"library":        iconSVG(`<rect x="3.5" y="4" width="17" height="16" rx="2"/><path d="M8 4v16M11 8h6M11 12h6M11 16h4"/>`),
	"folder":         iconSVG(`<path d="M3.5 7.5h6l2 2h9v8a2 2 0 0 1-2 2h-13a2 2 0 0 1-2-2z"/><path d="M3.5 9.5v-2a2 2 0 0 1 2-2h4l2 2"/>`),
	"settings":       iconSVG(`<path d="M12 8.5a3.5 3.5 0 1 0 0 7 3.5 3.5 0 0 0 0-7z"/><path d="m19.4 13.5 1.1.8-1.4 2.5-1.3-.5a7.8 7.8 0 0 1-1.5.9l-.2 1.4h-2.9L13 17.2a7.8 7.8 0 0 1-1.8 0l-.4 1.4H8l-.2-1.4a7.8 7.8 0 0 1-1.5-.9l-1.3.5-1.4-2.5 1.1-.8a7.5 7.5 0 0 1 0-1.8l-1.1-.8L5 8.4l1.3.5a7.8 7.8 0 0 1 1.5-.9L8 6.6h2.9l.4 1.4a7.8 7.8 0 0 1 1.8 0l.2-1.4h2.9l.2 1.4a7.8 7.8 0 0 1 1.5.9l1.3-.5 1.4 2.5-1.1.8a7.5 7.5 0 0 1 0 1.8z"/>`),
	"search":         iconSVG(`<circle cx="10.8" cy="10.8" r="6.8"/><path d="m16 16 4.5 4.5"/>`),
	"person":         iconSVG(`<circle cx="12" cy="8" r="3.3"/><path d="M5 20a7 7 0 0 1 14 0"/>`),
	"back":           iconSVG(`<path d="m15 6-6 6 6 6"/>`),
	"forward":        iconSVG(`<path d="m9 6 6 6-6 6"/>`),
	"arrow-left":     iconSVG(`<path d="m11 6-6 6 6 6"/><path d="M5 12h14"/>`),
	"arrow-right":    iconSVG(`<path d="m13 6 6 6-6 6"/><path d="M5 12h14"/>`),
	"arrow-up-right": iconSVG(`<path d="M7 17 17 7"/><path d="M9 7h8v8"/>`),
	"chevron-down":   iconSVG(`<path d="m6 9 6 6 6-6"/>`),
	"chevron-right":  iconSVG(`<path d="m9 6 6 6-6 6"/>`),
	"sidebar":        iconSVG(`<rect x="3.5" y="4" width="17" height="16" rx="2.5"/><path d="M9 4v16"/>`),
	"panel-right":    iconSVG(`<rect x="3.5" y="4" width="17" height="16" rx="2.5"/><path d="M15 4v16"/>`),
	"expand":         iconSVG(`<path d="M14 4h6v6M10 20H4v-6M20 4l-7 7M4 20l7-7"/>`),
	"shrink":         iconSVG(`<path d="M4 14h6v6M20 10h-6V4M10 14l-6 6M14 10l6-6"/>`),
	"refresh":        iconSVG(`<path d="M20 11a8 8 0 0 0-14.2-4.8L4 8"/><path d="M4 4v4h4"/><path d="M4 13a8 8 0 0 0 14.2 4.8L20 16"/><path d="M20 20v-4h-4"/>`),
	"logout":         iconSVG(`<path d="M10 17l5-5-5-5"/><path d="M15 12H4"/><path d="M14 4h4a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2h-4"/>`),
	"arrow-up":       iconSVG(`<path d="M12 19V5"/><path d="m5.5 11.5 6.5-6.5 6.5 6.5"/>`),
	"plus":           iconSVG(`<path d="M12 5v14M5 12h14"/>`),
	"more":           iconSVG(`<circle cx="5" cy="12" r="1"/><circle cx="12" cy="12" r="1"/><circle cx="19" cy="12" r="1"/>`),
	"cloud":          iconSVG(`<path d="M7 18a5 5 0 0 1-.7-9.95A6.5 6.5 0 0 1 18.8 9.6 4.25 4.25 0 0 1 18 18H7z"/><path d="M10 13h4"/>`),
	"diagnostic":     iconSVG(`<path d="M3 12h3l2.1-6 4.1 12 2.1-6H21"/>`),
	"image":          iconSVG(`<rect x="3.5" y="4" width="17" height="16" rx="2"/><circle cx="9" cy="9" r="1.4"/><path d="m4 17 5-5 3 3 3-4 5 6"/>`),
	"video":          iconSVG(`<rect x="3.5" y="5" width="12.5" height="14" rx="2"/><path d="m16 10 4.5-3v10L16 14z"/><path d="m8.5 9 4.5 3-4.5 3z"/>`),
	"audio":          iconSVG(`<path d="M9 18V5l12-2v13"/><circle cx="6" cy="18" r="3"/><circle cx="18" cy="16" r="3"/>`),
	"spreadsheet":    iconSVG(`<rect x="4" y="3.5" width="16" height="17" rx="2"/><path d="M9 3.5v17M15 3.5v17M4 9h16M4 15h16"/>`),
	"document":       iconSVG(`<path d="M7 3.5h7l5 5v12H7a2 2 0 0 1-2-2v-13a2 2 0 0 1 2-2z"/><path d="M14 3.5v5h5M9 13h6M9 17h6"/>`),
	"filter":         iconSVG(`<path d="M4 6h16M7 12h10M10 18h4"/>`),
	"calendar":       iconSVG(`<rect x="3.5" y="5" width="17" height="15.5" rx="2"/><path d="M8 3.5v3M16 3.5v3M3.5 9.5h17"/>`),
	"sort":           iconSVG(`<path d="m7 15 5 5 5-5"/><path d="m7 9 5-5 5 5"/>`),
	"grid":           iconSVG(`<rect x="4" y="4" width="6" height="6" rx="1"/><rect x="14" y="4" width="6" height="6" rx="1"/><rect x="4" y="14" width="6" height="6" rx="1"/><rect x="14" y="14" width="6" height="6" rx="1"/>`),
	"list":           iconSVG(`<path d="M9 6h11M9 12h11M9 18h11"/><circle cx="4.5" cy="6" r=".6"/><circle cx="4.5" cy="12" r=".6"/><circle cx="4.5" cy="18" r=".6"/>`),
	"sliders":        iconSVG(`<path d="M4 7h9M17 7h3M4 17h3M11 17h9"/><circle cx="15" cy="7" r="2"/><circle cx="9" cy="17" r="2"/>`),
	"appearance":     iconSVG(`<circle cx="12" cy="12" r="4"/><path d="M12 2.5v2M12 19.5v2M4.93 4.93l1.41 1.41M17.66 17.66l1.41 1.41M2.5 12h2M19.5 12h2M4.93 19.07l1.41-1.41M17.66 6.34l1.41-1.41"/>`),
	"keyboard":       iconSVG(`<rect x="3" y="6" width="18" height="12" rx="2"/><path d="M7 10h.01M10.5 10h.01M14 10h.01M17 10h.01M8 14h8"/>`),
	"drive":          iconSVG(`<path d="M4 13.5 6.4 7a2 2 0 0 1 1.88-1.33h7.44A2 2 0 0 1 17.6 7L20 13.5"/><rect x="4" y="13.5" width="16" height="5" rx="1.8"/><circle cx="16.5" cy="16" r=".6"/><circle cx="13.5" cy="16" r=".6"/>`),
	"storage":        iconSVG(`<ellipse cx="12" cy="6.5" rx="7.5" ry="3"/><path d="M4.5 6.5v5c0 1.66 3.36 3 7.5 3s7.5-1.34 7.5-3v-5"/><path d="M4.5 11.5v5c0 1.66 3.36 3 7.5 3s7.5-1.34 7.5-3v-5"/>`),
	"info":           iconSVG(`<circle cx="12" cy="12" r="8.5"/><path d="M12 11v5"/><circle cx="12" cy="8" r=".6"/>`),
	"copy":           iconSVG(`<rect x="9" y="9" width="11" height="11" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/>`),
	"trash":          iconSVG(`<path d="M4 7h16"/><path d="M10 11v6M14 11v6"/><path d="M6 7l1 12a2 2 0 0 0 2 2h6a2 2 0 0 0 2-2l1-12"/><path d="M9 7V4.5A1.5 1.5 0 0 1 10.5 3h3A1.5 1.5 0 0 1 15 4.5V7"/>`),
	"upload":         iconSVG(`<path d="M12 15V4"/><path d="m7.5 8.5 4.5-4.5 4.5 4.5"/><path d="M4.5 19.5h15"/>`),
	"download":       iconSVG(`<path d="M12 4v11"/><path d="m7.5 11.5 4.5 4.5 4.5-4.5"/><path d="M4.5 19.5h15"/>`),
	"close":          iconSVG(`<path d="M18 6 6 18M6 6l12 12"/>`),
	"check":          iconSVG(`<path d="m5 12.5 4.2 4.2L19 7"/>`),
	"play":           iconSVG(`<path d="M7.5 5.5 18.5 12 7.5 18.5z"/>`),
	"pause":          iconSVG(`<rect x="6.5" y="5.5" width="3.8" height="13" rx="1"/><rect x="13.7" y="5.5" width="3.8" height="13" rx="1"/>`),
	"volume":         iconSVG(`<path d="M11 5.5 6.5 9H3.5v6h3L11 18.5z"/><path d="M15.2 9.2a4.5 4.5 0 0 1 0 5.6"/><path d="M18.2 6.8a8 8 0 0 1 0 10.4"/>`),
	"volume-muted":   iconSVG(`<path d="M11 5.5 6.5 9H3.5v6h3L11 18.5z"/><path d="m21 9-6 6M15 9l6 6"/>`),
	"eye":            iconSVG(`<path d="M2.5 12s3.5-6.5 9.5-6.5S21.5 12 21.5 12s-3.5 6.5-9.5 6.5S2.5 12 2.5 12z"/><circle cx="12" cy="12" r="2.8"/>`),
	"check-square":   iconSVG(`<rect x="4" y="4" width="16" height="16" rx="3"/><path d="m8.2 12.2 2.6 2.6 5-5.2"/>`),
	"folder-plus":    iconSVG(`<path d="M3.5 7.5h6l2 2h9v8a2 2 0 0 1-2 2h-13a2 2 0 0 1-2-2z"/><path d="M3.5 9.5v-2a2 2 0 0 1 2-2h4l2 2"/><path d="M12 12v5M9.5 14.5h5"/>`),
	"tag":            iconSVG(`<path d="M20.59 13.41 13.42 20.58a2 2 0 0 1-2.83 0L3.5 13.5V4.5h9l8.09 8.09a2 2 0 0 1 0 2.82z"/><circle cx="8.5" cy="9.5" r="1.2"/>`),
	"lock":           iconSVG(`<rect x="5" y="11" width="14" height="9" rx="2"/><path d="M8 11V7.8a4 4 0 0 1 8 0V11"/>`),
	"shield":         iconSVG(`<path d="M12 3.5 5 6.5v5.3c0 4.4 3 7.8 7 9.2 4-1.4 7-4.8 7-9.2V6.5z"/><path d="m9.2 12.2 2 2 3.8-4"/>`),
	"building":       iconSVG(`<rect x="4.5" y="3.5" width="15" height="17" rx="2"/><path d="M9 7.5h1.5M13.5 7.5H15M9 11.5h1.5M13.5 11.5H15M9 15.5h6"/>`),
	"feishu":         feishuBrandSVG(),
	"bell":           iconSVG(`<path d="M6 8a6 6 0 0 1 12 0c0 7 3 9 3 9H3s3-2 3-9"/><path d="M10.3 21a1.94 1.94 0 0 0 3.4 0"/>`),
}

func feishuBrandSVG() *ui.SVG {
	// Simplified multi-tone Feishu / Lark wing mark (clean paths without SVG masks for crisp native rendering).
	document := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none">` +
		`<path d="M21.4 2.8 4.2 8.1a.9.9 0 0 0-.36 1.5l4.6 4.6 5.6.42a1.2 1.2 0 0 0 .93-.35l6.8-10.3a.72.72 0 0 0-.37-1.17Z" fill="#00D6B9"/>` +
		`<path d="M21.8 3.2 11.5 13.5a1.2 1.2 0 0 0-.35.93l.42 5.6 4.6 4.6a.9.9 0 0 0 1.5-.36l4.9-19.9a.72.72 0 0 0-.77-1.17Z" fill="#3370FF"/>` +
		`<path d="M21.6 3.0 13.7 11.0a2.1 2.1 0 0 0 0 2.96l-2.1 2.1.42 4.0 9.8-16.7a.5.5 0 0 0-.22-.36Z" fill="#1456F0"/>` +
		`</svg>`
	return ui.MustParseSVG([]byte(document))
}

func iconSVG(paths string) *ui.SVG {
	document := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">` + paths + `</svg>`
	return ui.MustParseSVG([]byte(document))
}

func studioIcon(name string) ui.Element {
	return ui.Icon(studioFallbackIcons[name])
}

func feishuBrandIcon() *ui.ImageElement {
	return ui.Image(studioFallbackIcons["feishu"])
}

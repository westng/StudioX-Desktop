package ui

import (
	"fmt"
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type hsvColor struct {
	h float64
	s float64
	v float64
}

func colorToHSV(c s.Color) hsvColor {
	r := float64(c.R) / 255
	g := float64(c.G) / 255
	b := float64(c.B) / 255
	hi := math.Max(r, math.Max(g, b))
	lo := math.Min(r, math.Min(g, b))
	delta := hi - lo

	var h float64
	switch {
	case delta == 0:
		h = 0
	case hi == r:
		h = 60 * math.Mod((g-b)/delta, 6)
	case hi == g:
		h = 60 * ((b-r)/delta + 2)
	default:
		h = 60 * ((r-g)/delta + 4)
	}
	if h < 0 {
		h += 360
	}

	sat := 0.0
	if hi > 0 {
		sat = delta / hi
	}
	return hsvColor{h: h, s: sat, v: hi}
}

func (c hsvColor) clamped() hsvColor {
	h := math.Mod(c.h, 360)
	if h < 0 {
		h += 360
	}
	return hsvColor{
		h: h,
		s: math.Max(0, math.Min(1, c.s)),
		v: math.Max(0, math.Min(1, c.v)),
	}
}

func (c hsvColor) rgbColor() s.Color {
	clamped := c.clamped()
	chroma := clamped.v * clamped.s
	sector := clamped.h / 60
	second := chroma * (1 - math.Abs(math.Mod(sector, 2)-1))

	var r, g, b float64
	switch {
	case sector < 1:
		r, g = chroma, second
	case sector < 2:
		r, g = second, chroma
	case sector < 3:
		g, b = chroma, second
	case sector < 4:
		g, b = second, chroma
	case sector < 5:
		r, b = second, chroma
	default:
		r, b = chroma, second
	}
	match := clamped.v - chroma
	return s.RGB(
		uint8(math.Round(math.Max(0, math.Min(1, r+match))*255)),
		uint8(math.Round(math.Max(0, math.Min(1, g+match))*255)),
		uint8(math.Round(math.Max(0, math.Min(1, b+match))*255)),
	)
}

func colorToHexString(c s.Color) string {
	return fmt.Sprintf("#%02X%02X%02X", c.R, c.G, c.B)
}

func (a *App) compactHSVColorPicker(label string, current func() s.Color, onPickHex func(string)) {
	hsv := ui.NewSignal(colorToHSV(current()))
	lastSet := current()

	ui.Watch(current, func(next, _ s.Color) {
		if next != lastSet {
			lastSet = next
			prev := hsv.Peek()
			converted := colorToHSV(next)
			if converted.s == 0 {
				converted.h = prev.h
			}
			hsv.Set(converted)
		}
	})

	applyHSV := func(next hsvColor) {
		clamped := next.clamped()
		hsv.Set(clamped)
		rgb := clamped.rgbColor()
		lastSet = rgb
		onPickHex(colorToHexString(rgb))
	}

	ui.Column().Style(
		s.Width(s.Fill),
		s.Radius(10),
		s.Overflow(s.Clip),
		s.Gap(0),
	).Children(func() {
		svBox := ui.Box().Focusable().Role(ui.RoleSlider).Label(label+"色板").Style(
			s.Width(s.Fill),
			s.Height(178),
			s.Cursor(s.CursorCrosshair),
		)
		svSize := svBox.Size()
		svDragging := false
		updateSV := func(ev ui.PointerEvent) {
			size := svSize.Peek()
			if size.Width <= 0 || size.Height <= 0 {
				return
			}
			cur := hsv.Peek()
			sat := float64(ev.X / size.Width)
			val := 1 - float64(ev.Y/size.Height)
			applyHSV(hsvColor{h: cur.h, s: sat, v: val})
		}
		svBox.OnPointer(func(ev ui.PointerEvent) {
			switch ev.Kind {
			case ui.PointerPress:
				if ev.Button != 0 {
					return
				}
				svDragging = true
				updateSV(ev)
			case ui.PointerMove:
				if svDragging {
					updateSV(ev)
				}
			case ui.PointerRelease, ui.PointerCancel:
				if svDragging && ev.Kind == ui.PointerRelease && ev.Button == 0 {
					updateSV(ev)
				}
				svDragging = false
			}
		})
		svBox.OnKey(func(ev ui.KeyEvent) bool {
			if ev.Mods != 0 {
				return false
			}
			cur := hsv.Peek()
			switch ev.Key {
			case ui.KeyLeft:
				cur.s -= 0.02
			case ui.KeyRight:
				cur.s += 0.02
			case ui.KeyUp:
				cur.v += 0.02
			case ui.KeyDown:
				cur.v -= 0.02
			default:
				return false
			}
			applyHSV(cur)
			return true
		})
		svBox.Draw(func(p *ui.Painter, r ui.Rect) {
			cur := hsv.Peek()
			pureHue := hsvColor{h: cur.h, s: 1, v: 1}.rgbColor()
			p.FillGradient(r, ui.LinearGradient{From: s.RGB(255, 255, 255), To: pureHue, Angle: 90}, 0)
			p.FillGradient(r, ui.LinearGradient{From: s.RGBA(0, 0, 0, 0), To: s.RGB(0, 0, 0), Angle: 180}, 0)

			cx := r.X + r.W*float32(cur.s)
			cy := r.Y + r.H*float32(1-cur.v)
			const thumbSize float32 = 18
			thumbRect := ui.Rect{X: cx - thumbSize/2, Y: cy - thumbSize/2, W: thumbSize, H: thumbSize}
			p.Fill(thumbRect, cur.rgbColor(), thumbSize/2)
			p.Border(thumbRect, s.RGB(255, 255, 255), 2, thumbSize/2)
			p.Border(ui.Rect{X: thumbRect.X - 1, Y: thumbRect.Y - 1, W: thumbRect.W + 2, H: thumbRect.H + 2}, s.RGBA(0, 0, 0, 0.35), 1, thumbSize/2+1)
		})
		ui.Effect(func() {
			hsv.Get()
			svBox.Repaint()
		})

		hueStops := [...]s.Color{
			s.RGB(255, 0, 0),
			s.RGB(255, 255, 0),
			s.RGB(0, 255, 0),
			s.RGB(0, 255, 255),
			s.RGB(0, 0, 255),
			s.RGB(255, 0, 255),
			s.RGB(255, 0, 0),
		}
		hueBar := ui.Box().Focusable().Role(ui.RoleSlider).Label(label+"色相").Style(
			s.Width(s.Fill),
			s.Height(24),
			s.Cursor(s.CursorPointer),
		)
		hueSize := hueBar.Size()
		hueDragging := false
		updateHue := func(ev ui.PointerEvent) {
			size := hueSize.Peek()
			if size.Width <= 0 {
				return
			}
			cur := hsv.Peek()
			ratio := max(0, min(1, float64(ev.X/size.Width)))
			nextHue := ratio * 360
			if nextHue >= 360 {
				nextHue = 359.99
			}
			applyHSV(hsvColor{h: nextHue, s: cur.s, v: cur.v})
		}
		hueBar.OnPointer(func(ev ui.PointerEvent) {
			switch ev.Kind {
			case ui.PointerPress:
				if ev.Button != 0 {
					return
				}
				hueDragging = true
				updateHue(ev)
			case ui.PointerMove:
				if hueDragging {
					updateHue(ev)
				}
			case ui.PointerRelease, ui.PointerCancel:
				if hueDragging && ev.Kind == ui.PointerRelease && ev.Button == 0 {
					updateHue(ev)
				}
				hueDragging = false
			}
		})
		hueBar.OnKey(func(ev ui.KeyEvent) bool {
			if ev.Mods != 0 {
				return false
			}
			cur := hsv.Peek()
			switch ev.Key {
			case ui.KeyLeft:
				cur.h -= 5
			case ui.KeyRight:
				cur.h += 5
			default:
				return false
			}
			applyHSV(cur)
			return true
		})
		hueBar.Draw(func(p *ui.Painter, r ui.Rect) {
			segW := r.W / 6
			for idx := range 6 {
				p.FillGradient(
					ui.Rect{X: r.X + segW*float32(idx), Y: r.Y, W: segW + 0.5, H: r.H},
					ui.LinearGradient{From: hueStops[idx], To: hueStops[idx+1], Angle: 90},
					0,
				)
			}
			cur := hsv.Peek()
			const thumbSize float32 = 20
			ratio := float32(cur.h / 360)
			minX := r.X + thumbSize/2
			maxX := r.X + r.W - thumbSize/2
			cx := minX + (maxX-minX)*ratio
			cy := r.Y + r.H/2
			thumbRect := ui.Rect{X: cx - thumbSize/2, Y: cy - thumbSize/2, W: thumbSize, H: thumbSize}
			pureHue := hsvColor{h: cur.h, s: 1, v: 1}.rgbColor()
			p.Fill(thumbRect, pureHue, thumbSize/2)
			p.Border(thumbRect, s.RGB(255, 255, 255), 2, thumbSize/2)
			p.Border(ui.Rect{X: thumbRect.X - 1, Y: thumbRect.Y - 1, W: thumbRect.W + 2, H: thumbRect.H + 2}, s.RGBA(0, 0, 0, 0.3), 1, thumbSize/2+1)
		})
		ui.Effect(func() {
			hsv.Get()
			hueBar.Repaint()
		})
	})
}

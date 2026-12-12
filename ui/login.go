package ui

import (
	"context"
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	loginBgColor          = s.Hex("#09090b")
	loginTextPrimary      = s.Hex("#fafafa")
	loginTextSecondary    = s.RGBA(255, 255, 255, 0.72)
	loginTextMuted        = s.RGBA(255, 255, 255, 0.50)
	loginPillBg           = s.RGBA(255, 255, 255, 0.06)
	loginPillBorder       = s.RGBA(255, 255, 255, 0.11)
	loginFeaturePillBg    = s.RGBA(0, 0, 0, 0.54)
	loginCapsuleBg        = s.RGBA(10, 10, 14, 0.86)
	loginCapsuleBorder    = s.RGBA(255, 255, 255, 0.16)
	loginFieldBg          = s.RGBA(255, 255, 255, 0.05)
	loginFieldBorder      = s.RGBA(255, 255, 255, 0.10)
	loginAccentDot        = s.Hex("#818cf8")
	loginAccentPrimary    = s.Hex("#4f46e5")
	loginAccentHover      = s.Hex("#4338ca")
	loginAccentPressed    = s.Hex("#3730a3")
	loginStatusOnlineDot  = s.Hex("#34d399")
	loginStatusOfflineDot = s.Hex("#f59e0b")
	loginErrorBg          = s.RGBA(220, 38, 38, 0.15)
	loginErrorBorder      = s.RGBA(248, 113, 113, 0.34)
	loginErrorText        = s.Hex("#fca5a5")
	loginFloatingCardBg   = s.RGBA(10, 10, 14, 0.66)
	loginCapsuleShadows   = []s.BoxShadow{
		{Y: 24, Blur: 64, Color: s.RGBA(0, 0, 0, 0.62)},
		{Y: 1, Blur: 0, Color: s.RGBA(255, 255, 255, 0.10), Inset: true},
	}
	loginActionShadows = []s.BoxShadow{
		{Y: 8, Blur: 22, Color: s.RGBA(79, 70, 229, 0.42)},
		{Y: 1, Blur: 0, Color: s.RGBA(255, 255, 255, 0.22), Inset: true},
	}
	loginAmbientCardShadows = []s.BoxShadow{
		{Y: 20, Blur: 48, Color: s.RGBA(0, 0, 0, 0.46)},
		{Y: 1, Blur: 0, Color: s.RGBA(255, 255, 255, 0.06), Inset: true},
	}
	loginFloatingShadows = []s.BoxShadow{
		{Y: 12, Blur: 32, Color: s.RGBA(0, 0, 0, 0.42)},
		{Y: 1, Blur: 0, Color: s.RGBA(255, 255, 255, 0.08), Inset: true},
	}
	loginModalShadows = []s.BoxShadow{
		{Y: 28, Blur: 80, Color: s.RGBA(0, 0, 0, 0.72)},
		{Y: 1, Blur: 0, Color: s.RGBA(255, 255, 255, 0.12), Inset: true},
	}
)

type feishuConnectionsSnapshot struct {
	Items []FeishuLoginConnection
}

type feishuConnectionsOutcome struct {
	Sequence uint64
	Snapshot *feishuConnectionsSnapshot
	Error    string
}

type feishuAuthorizeRequest struct {
	Sequence     uint64
	ConnectionID int
}

type feishuAuthorizeOutcome struct {
	Sequence     uint64
	ConnectionID int
	URL          string
	Error        string
}

type feishuExchangeRequest struct {
	Sequence uint64
}

type feishuPhoneRequest struct {
	Sequence uint64
}

type feishuPhonePayload struct {
	Ticket string
	Phone  string
}

type feishuLoginOutcome struct {
	Sequence uint64
	Result   FeishuLoginResult
	Error    string
}

type loginAmbientCardSpec struct {
	tag      string
	duration string
	accent   s.Color
	tint     s.Color
	barWide  float32
	barShort float32
}

var loginAmbientCardRows = [][]loginAmbientCardSpec{
	{
		{tag: "9:16 MOV", duration: "00:38", accent: s.Hex("#6366f1"), tint: s.Hex("#151624"), barWide: 112, barShort: 64},
		{tag: "4K MP4", duration: "01:12", accent: s.Hex("#0ea5e9"), tint: s.Hex("#111a22"), barWide: 96, barShort: 56},
		{tag: "SET · 18", duration: "SYNC", accent: s.Hex("#10b981"), tint: s.Hex("#101d19"), barWide: 124, barShort: 74},
		{tag: "PRO RES", duration: "00:24", accent: s.Hex("#8b5cf6"), tint: s.Hex("#181524"), barWide: 104, barShort: 60},
		{tag: "HDR 10", duration: "1080P", accent: s.Hex("#f59e0b"), tint: s.Hex("#1f1912"), barWide: 118, barShort: 68},
		{tag: "9:16 MP4", duration: "00:46", accent: s.Hex("#ec4899"), tint: s.Hex("#20141c"), barWide: 98, barShort: 52},
	},
	{
		{tag: "CLIP 01", duration: "00:52", accent: s.Hex("#14b8a6"), tint: s.Hex("#111e1f"), barWide: 120, barShort: 72},
		{tag: "HOOK 3S", duration: "00:15", accent: s.Hex("#6366f1"), tint: s.Hex("#161726"), barWide: 92, barShort: 54},
		{tag: "STUDIO", duration: "01:05", accent: s.Hex("#f97316"), tint: s.Hex("#201813"), barWide: 110, barShort: 64},
		{tag: "SELECT", duration: "00:41", accent: s.Hex("#38bdf8"), tint: s.Hex("#111b24"), barWide: 126, barShort: 70},
		{tag: "REEL 9:16", duration: "00:29", accent: s.Hex("#a855f7"), tint: s.Hex("#1a1524"), barWide: 102, barShort: 58},
		{tag: "SET · 32", duration: "SYNC", accent: s.Hex("#22c55e"), tint: s.Hex("#121e17"), barWide: 116, barShort: 62},
	},
	{
		{tag: "9:16 MOV", duration: "00:34", accent: s.Hex("#818cf8"), tint: s.Hex("#161726"), barWide: 106, barShort: 60},
		{tag: "MOUNT", duration: "READY", accent: s.Hex("#34d399"), tint: s.Hex("#101e1a"), barWide: 122, barShort: 76},
		{tag: "RAW 4K", duration: "02:08", accent: s.Hex("#60a5fa"), tint: s.Hex("#121a26"), barWide: 94, barShort: 52},
		{tag: "MASTER", duration: "00:44", accent: s.Hex("#c084fc"), tint: s.Hex("#1b1524"), barWide: 118, barShort: 66},
		{tag: "CUT 04", duration: "00:57", accent: s.Hex("#fb7185"), tint: s.Hex("#21151b"), barWide: 100, barShort: 58},
		{tag: "EXPORT", duration: "MP4", accent: s.Hex("#fbbf24"), tint: s.Hex("#1f1a12"), barWide: 114, barShort: 68},
	},
	{
		{tag: "SET · 12", duration: "SYNC", accent: s.Hex("#2dd4bf"), tint: s.Hex("#101d1d"), barWide: 116, barShort: 66},
		{tag: "9:16 MP4", duration: "00:28", accent: s.Hex("#818cf8"), tint: s.Hex("#151624"), barWide: 104, barShort: 56},
		{tag: "B-ROLL", duration: "00:19", accent: s.Hex("#f472b6"), tint: s.Hex("#20151e"), barWide: 96, barShort: 54},
		{tag: "UPLOAD", duration: "FAST", accent: s.Hex("#4ade80"), tint: s.Hex("#121e18"), barWide: 120, barShort: 72},
		{tag: "60 FPS", duration: "01:24", accent: s.Hex("#38bdf8"), tint: s.Hex("#111a23"), barWide: 108, barShort: 62},
		{tag: "LIBRARY", duration: "LIVE", accent: s.Hex("#a78bfa"), tint: s.Hex("#181524"), barWide: 114, barShort: 64},
	},
}

const (
	loginAmbientCardWidth  float32 = 244
	loginAmbientCardHeight float32 = 150
	loginAmbientCardGap    float32 = 18
	loginAmbientCardStride float32 = loginAmbientCardWidth + loginAmbientCardGap
)

type loginAmbientRowMotion struct {
	period    time.Duration
	direction float32
	basePhase float32
}

var loginAmbientMotionSpecs = []loginAmbientRowMotion{
	{period: 44 * time.Second, direction: -1, basePhase: -42},
	{period: 52 * time.Second, direction: 1, basePhase: 26},
	{period: 40 * time.Second, direction: -1, basePhase: -18},
	{period: 56 * time.Second, direction: 1, basePhase: 48},
}

type loginBackdropMotion struct {
	pointerNormX  *ui.Signal[float32]
	pointerNormY  *ui.Signal[float32]
	pointerActive *ui.Signal[bool]
	spotX         *ui.Animated
	spotY         *ui.Animated
	spotStrength  *ui.Animated
	ambientPulse  *ui.Animated
}

func clampFloat32(value, minVal, maxVal float32) float32 {
	if value < minVal {
		return minVal
	}
	if value > maxVal {
		return maxVal
	}
	return value
}

func (a *App) loginPage() {
	motion := &loginBackdropMotion{
		pointerNormX:  ui.NewSignal(float32(0.50)),
		pointerNormY:  ui.NewSignal(float32(0.44)),
		pointerActive: ui.NewSignal(false),
	}
	motion.spotX = ui.Spring(motion.pointerNormX.Get, ui.SpringOptions{Duration: 340 * time.Millisecond, Bounce: 0, Precision: 0.0005})
	motion.spotY = ui.Spring(motion.pointerNormY.Get, ui.SpringOptions{Duration: 340 * time.Millisecond, Bounce: 0, Precision: 0.0005})
	motion.spotStrength = ui.Spring(func() float32 {
		if motion.pointerActive.Get() {
			return 1
		}
		return 0
	}, ui.SpringOptions{Duration: 420 * time.Millisecond, Bounce: 0, Precision: 0.002})
	motion.ambientPulse = ui.Loop(9*time.Second, ui.Bounce(ui.EaseInOut))

	var root ui.Element
	root = ui.ZStack().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Background(loginBgColor),
		s.Overflow(s.Clip),
	).OnPointerMove(func(x, y float32) {
		bounds := root.LayoutBounds()
		if bounds.W <= 0 || bounds.H <= 0 {
			return
		}
		motion.pointerNormX.Set(clampFloat32(x/bounds.W, 0, 1))
		motion.pointerNormY.Set(clampFloat32(y/bounds.H, 0, 1))
		motion.pointerActive.Set(true)
	}).OnHover(func(in bool) {
		if !in {
			motion.pointerActive.Set(false)
			motion.pointerNormX.Set(0.50)
			motion.pointerNormY.Set(0.44)
		}
	}).Children(func() {
		a.loginAmbientBackdrop(motion)
		a.loginForegroundLayout()
		a.loginFloatingStatusBadge()
		a.loginFeishuEntityModal()
		a.loginFeishuPhoneModal()
	})
}

func (a *App) loginAmbientBackdrop(motion *loginBackdropMotion) {
	ui.ZStack().Style(
		s.Position(s.Absolute),
		s.Insets(0),
		s.Overflow(s.Clip),
		s.Align(s.Center),
		s.Justify(s.Center),
	).PassThrough(true).Children(func() {
		// Tilted ambient media card wall (-6deg, matching Overture's rotated grid)
		ui.Column().Style(
			s.Width(4800),
			s.Gap(18),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Rotate(-6),
			s.Scale(1.08),
			s.Blur(0.55),
			s.Opacity(0.95),
			ui.LivePose(func() s.Transform {
				if a.reducedMotion.Get() == ReducedMotionOn {
					return s.Transform{}
				}
				weight := float32(0.30) + 0.70*motion.spotStrength.Get()
				dx := (motion.spotX.Get() - 0.50) * -26 * weight
				dy := (motion.spotY.Get() - 0.44) * -16 * weight
				return s.Transform{X: dx, Y: dy}
			}),
		).Children(func() {
			for rowIdx, row := range loginAmbientCardRows {
				spec := loginAmbientMotionSpecs[rowIdx%len(loginAmbientMotionSpecs)]
				cycleWidth := float32(len(row)) * loginAmbientCardStride
				rowLoop := ui.Loop(spec.period, ui.Linear)
				ui.Row().Style(
					s.Gap(loginAmbientCardGap),
					s.Align(s.Center),
					ui.LivePose(func() s.Transform {
						if a.reducedMotion.Get() == ReducedMotionOn {
							return s.Transform{X: spec.basePhase}
						}
						progress := rowLoop.Get()
						var xOffset float32
						if spec.direction < 0 {
							xOffset = spec.basePhase + cycleWidth*0.5 - progress*cycleWidth
						} else {
							xOffset = spec.basePhase - cycleWidth*0.5 + progress*cycleWidth
						}
						return s.Transform{X: xOffset}
					}),
				).Children(func() {
					for repeat := 0; repeat < 3; repeat++ {
						for _, card := range row {
							loginAmbientMediaCard(card)
						}
					}
				})
			}
		})

		// Interactive spotlight veil + perimeter vignette + mouse-following luminous cone
		var spotlightLayer ui.Element
		spotlightLayer = ui.Box().Style(
			s.Position(s.Absolute),
			s.Insets(0),
			s.Width(s.Fill),
			s.Height(s.Fill),
		).PassThrough(true).Draw(func(p *ui.Painter, r ui.Rect) {
			if r.W <= 0 || r.H <= 0 {
				return
			}
			cx := motion.spotX.Peek()
			cy := motion.spotY.Peek()
			active := clampFloat32(motion.spotStrength.Peek(), 0, 1)
			pulse := float32(0)
			if a.reducedMotion.Peek() != ReducedMotionOn && !p.ReduceMotion() {
				pulse = clampFloat32(motion.ambientPulse.Peek(), 0, 1)
			}
			maxDim := r.W
			if r.H > maxDim {
				maxDim = r.H
			}
			minDim := r.W
			if r.H < minDim {
				minDim = r.H
			}

			// 1. Dynamic spotlight veil: opens up right under the cursor so background cards illuminate cleanly.
			veilRadius := maxDim * 0.44
			p.FillRadialGradient(r, ui.RadialGradient{
				Center: ui.Point{X: cx, Y: cy},
				Radius: veilRadius,
				Stops: []ui.GradientStop{
					{Color: s.RGBA(9, 9, 13, 0.42-0.36*active), At: 0},
					{Color: s.RGBA(9, 9, 13, 0.54-0.28*active), At: 0.24},
					{Color: s.RGBA(9, 9, 13, 0.76-0.06*active), At: 0.56},
					{Color: s.RGBA(9, 9, 13, 0.90), At: 1},
				},
			}, 0)

			// 2. Perimeter obsidian edge fades so moving rows emerge smoothly from the viewport edges.
			topH := r.H * 0.24
			p.FillGradient(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: topH}, ui.LinearGradient{
				From: s.RGBA(9, 9, 11, 0.88), To: s.Transparent, Angle: 180,
			}, 0)
			botH := r.H * 0.28
			p.FillGradient(ui.Rect{X: r.X, Y: r.Y + r.H - botH, W: r.W, H: botH}, ui.LinearGradient{
				From: s.Transparent, To: s.RGBA(9, 9, 11, 0.92), Angle: 180,
			}, 0)
			sideW := r.W * 0.14
			p.FillGradient(ui.Rect{X: r.X, Y: r.Y, W: sideW, H: r.H}, ui.LinearGradient{
				From: s.RGBA(9, 9, 11, 0.90), To: s.Transparent, Angle: 90,
			}, 0)
			p.FillGradient(ui.Rect{X: r.X + r.W - sideW, Y: r.Y, W: sideW, H: r.H}, ui.LinearGradient{
				From: s.Transparent, To: s.RGBA(9, 9, 11, 0.90), Angle: 90,
			}, 0)

			// 3. Soft center hero readability halo + subtle breathing indigo aura.
			p.FillRadialGradient(r, ui.RadialGradient{
				Center: ui.Point{X: 0.50, Y: 0.44},
				Radius: minDim * 0.48,
				Stops: []ui.GradientStop{
					{Color: s.RGBA(9, 9, 12, 0.28), At: 0},
					{Color: s.RGBA(9, 9, 12, 0.12), At: 0.55},
					{Color: s.Transparent, At: 1},
				},
			}, 0)
			p.FillRadialGradient(r, ui.RadialGradient{
				Center: ui.Point{X: 0.50, Y: 0.43},
				Radius: minDim * 0.58,
				Oklab:  true,
				Stops: []ui.GradientStop{
					{Color: s.RGBA(129, 140, 248, 0.085+0.045*pulse), At: 0},
					{Color: s.RGBA(99, 102, 241, 0.04+0.02*pulse), At: 0.52},
					{Color: s.Transparent, At: 1},
				},
			}, 0)

			// 4. Interactive cursor spotlight glow cone (indigo halo + cool-white specular core).
			if active > 0.005 {
				p.FillRadialGradient(r, ui.RadialGradient{
					Center: ui.Point{X: cx, Y: cy},
					Radius: 360,
					Oklab:  true,
					Stops: []ui.GradientStop{
						{Color: s.RGBA(129, 140, 248, 0.28*active), At: 0},
						{Color: s.RGBA(99, 102, 241, 0.11*active), At: 0.42},
						{Color: s.Transparent, At: 1},
					},
				}, 0)
				p.FillRadialGradient(r, ui.RadialGradient{
					Center: ui.Point{X: cx, Y: cy},
					Radius: 155,
					Oklab:  true,
					Stops: []ui.GradientStop{
						{Color: s.RGBA(255, 255, 255, 0.16*active), At: 0},
						{Color: s.RGBA(199, 210, 254, 0.06*active), At: 0.48},
						{Color: s.Transparent, At: 1},
					},
				}, 0)
			}
		})

		ui.Effect(func() {
			_ = motion.spotX.Get()
			_ = motion.spotY.Get()
			_ = motion.spotStrength.Get()
			_ = motion.ambientPulse.Get()
			_ = a.reducedMotion.Get()
			spotlightLayer.Repaint()
		})
	})
}

func loginAmbientMediaCard(spec loginAmbientCardSpec) {
	ui.Column().Style(
		s.Width(loginAmbientCardWidth),
		s.Height(loginAmbientCardHeight),
		s.NoShrink(true),
		s.Radius(18),
		s.Background(spec.tint),
		s.BorderWidth(1),
		s.BorderColor(s.RGBA(255, 255, 255, 0.15)),
		s.Shadow(loginAmbientCardShadows),
		s.Padding(12),
		s.Justify(s.SpaceBetween),
		s.Overflow(s.Clip),
	).Children(func() {
		// Top preview stage mock
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween), s.Align(s.Center)).Children(func() {
			ui.Row().Style(
				s.Padding(3, 8),
				s.Radius(999),
				s.Background(s.RGBA(0, 0, 0, 0.42)),
				s.BorderWidth(1),
				s.BorderColor(s.RGBA(255, 255, 255, 0.08)),
				s.Align(s.Center),
				s.Gap(5),
			).Children(func() {
				ui.Box().Style(s.Width(5), s.Height(5), s.Radius(3), s.Background(spec.accent))
				ui.Text(spec.tag).Style(s.FontSize(9.5), s.FontWeight(s.Medium), s.LetterSpacing(0.4), s.TextColor(s.RGBA(255, 255, 255, 0.56)), s.SingleLine(true))
			})
			ui.Text(spec.duration).Style(s.FontSize(9.5), s.TextColor(s.RGBA(255, 255, 255, 0.24)), s.SingleLine(true))
		})

		// Middle subtle media waveform / frame block
		ui.Row().Style(
			s.Width(s.Fill),
			s.Height(46),
			s.Radius(10),
			s.Background(s.RGBA(255, 255, 255, 0.03)),
			s.BorderWidth(1),
			s.BorderColor(s.RGBA(255, 255, 255, 0.075)),
			s.Align(s.Center),
			s.Justify(s.Center),
		).Children(func() {
			ui.Row().Style(
				s.Width(26),
				s.Height(26),
				s.Radius(13),
				s.Background(s.RGBA(255, 255, 255, 0.06)),
				s.BorderWidth(1),
				s.BorderColor(s.RGBA(255, 255, 255, 0.14)),
				s.Align(s.Center),
				s.Justify(s.Center),
			).Children(func() {
				studioIcon("play").Style(s.Width(10), s.Height(10), s.TextColor(s.RGBA(255, 255, 255, 0.62)))
			})
		})

		// Bottom metadata lines
		ui.Column().Style(s.Gap(5)).Children(func() {
			ui.Box().Style(s.Width(spec.barWide), s.Height(6), s.Radius(3), s.Background(s.RGBA(255, 255, 255, 0.14)))
			ui.Box().Style(s.Width(spec.barShort), s.Height(5), s.Radius(3), s.Background(s.RGBA(255, 255, 255, 0.07)))
		})
	})
}

func (a *App) loginForegroundLayout() {
	ui.Column().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
	).Children(func() {
		a.loginTopHeaderBar()
		ui.Column().Style(
			s.Grow(1),
			s.Width(s.Fill),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Padding(20, 28, 48, 28),
		).Children(func() {
			ui.Column().Style(
				s.Width(720),
				s.MaxWidth(s.Fill),
				s.Align(s.Center),
				s.Gap(26),
			).Children(func() {
				a.loginHeroSection()
				a.loginFormCapsule()
			})
		})
	})
}

func (a *App) loginTopHeaderBar() {
	bar := ui.Current().TitleBar()
	ui.Row().DragWindow().Style(
		s.Width(s.Fill),
		s.NoShrink(true),
		s.Align(s.Center),
		s.Justify(s.End),
		s.Dynamic(func() s.Attr {
			insets := bar.Get()
			height := float32(56)
			if insets.Height+12 > height {
				height = insets.Height + 12
			}
			leftPad := insets.Left + 18
			if leftPad < 24 {
				leftPad = 24
			}
			rightPad := insets.Right + 24
			if rightPad < 24 {
				rightPad = 24
			}
			return s.Of(s.Height(height), s.Padding(0, rightPad, 0, leftPad))
		}),
	).Children(func() {
		// Right minimal pill status
		ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
			ui.Row().Style(
				s.Padding(5, 11),
				s.Radius(999),
				s.Background(s.RGBA(255, 255, 255, 0.045)),
				s.BorderWidth(1),
				s.BorderColor(s.RGBA(255, 255, 255, 0.09)),
				s.Align(s.Center),
				s.Gap(6),
			).Children(func() {
				ui.Box().Style(
					s.Width(6),
					s.Height(6),
					s.Radius(3),
					s.Dynamic(func() s.Attr {
						if a.ServiceAvailable() {
							return s.Background(loginStatusOnlineDot)
						}
						return s.Background(loginStatusOfflineDot)
					}),
				)
				ui.Text("v"+Version).Style(
					s.FontSize(11.5),
					s.FontWeight(s.Medium),
					s.TextColor(s.RGBA(255, 255, 255, 0.64)),
					s.SingleLine(true),
				)
			})
		})
	})
}

func (a *App) loginHeroSection() {
	ui.Column().Style(
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Gap(18),
	).Children(func() {
		// Eyebrow pill (Overture signature top badge)
		ui.Row().Style(
			s.Padding(6, 14),
			s.Radius(999),
			s.Background(loginPillBg),
			s.BorderWidth(1),
			s.BorderColor(loginPillBorder),
			s.Align(s.Center),
			s.Gap(8),
		).Children(func() {
			ui.Box().Style(
				s.Width(7),
				s.Height(7),
				s.Radius(4),
				s.Background(loginAccentDot),
			)
			ui.Text(AppDisplayName+" · 剪辑员工专属工作台").Style(
				s.FontSize(12.5),
				s.FontWeight(s.Semibold),
				s.TextColor(s.RGBA(255, 255, 255, 0.86)),
				s.SingleLine(true),
			)
		})

		// Bold two-line display headline
		ui.Column().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
			ui.Text("面向高效剪辑团队的").Style(
				s.FontSize(40),
				s.FontWeight(s.Semibold),
				s.LineHeight(1.16),
				s.LetterSpacing(-0.6),
				s.TextAlign(s.Center),
				s.TextColor(loginTextPrimary),
			)
			ui.Text("一站式授权素材工作台").Style(
				s.FontSize(40),
				s.FontWeight(s.Semibold),
				s.LineHeight(1.16),
				s.LetterSpacing(-0.6),
				s.TextAlign(s.Center),
				s.TextColor(loginTextPrimary),
			)
		})

		// Concise subtitle
		ui.Text("集中检索授权素材、同步云端合集与成片交付，登录工作账号即刻开始协作。").Style(
			s.MaxWidth(560),
			s.FontSize(15),
			s.LineHeight(1.6),
			s.TextAlign(s.Center),
			s.TextColor(loginTextSecondary),
		)

		// Feature pills strip (Overture's 4 sleek dark-glass capability chips)
		ui.Row().Style(
			s.Gap(8),
			s.Wrap(true),
			s.Justify(s.Center),
			s.Align(s.Center),
			s.PaddingTop(4),
		).Children(func() {
			loginFeaturePill("library", "授权素材库")
			loginFeaturePill("folder", "云端合集同步")
			loginFeaturePill("upload", "成片快速上传")
			loginFeaturePill("shield", "钥匙串凭证托管")
		})
	})
}

func loginFeaturePill(iconName, label string) {
	ui.Row().Style(
		s.Padding(7, 14),
		s.Radius(999),
		s.Background(loginFeaturePillBg),
		s.BorderWidth(1),
		s.BorderColor(loginPillBorder),
		s.Align(s.Center),
		s.Gap(7),
	).Children(func() {
		studioIcon(iconName).Style(s.Width(14), s.Height(14), s.TextColor(s.RGBA(255, 255, 255, 0.72)))
		ui.Text(label).Style(
			s.FontSize(12.5),
			s.FontWeight(s.Medium),
			s.TextColor(s.RGBA(255, 255, 255, 0.84)),
			s.SingleLine(true),
		)
	})
}

func (a *App) loginFormCapsule() {
	ui.Column().Style(
		s.Width(556),
		s.MaxWidth(s.Fill),
		s.Align(s.Center),
		s.Gap(14),
		s.PaddingTop(6),
	).Children(func() {
		// Single-row Overture frosted-glass login pill
		ui.Row().Style(
			s.Width(s.Fill),
			s.Height(52),
			s.Radius(26),
			s.Background(loginCapsuleBg),
			s.BorderWidth(1),
			s.BorderColor(s.RGBA(255, 255, 255, 0.20)),
			s.Shadow(loginCapsuleShadows),
			s.Padding(5, 5, 5, 18),
			s.Align(s.Center),
			s.Gap(10),
		).Children(func() {
			ui.Row().Style(
				s.Grow(1),
				s.Width(0),
				s.Align(s.Center),
				s.Gap(8),
			).Children(func() {
				studioIcon("person").Style(s.Width(15), s.Height(15), s.NoShrink(true), s.TextColor(s.RGBA(255, 255, 255, 0.48)))
				ui.TextInput(a.username).Placeholder("工作账号").OnSubmit(a.submitLogin).Label("账号").Style(
					s.Grow(1),
					s.Width(0),
					s.Height(36),
					s.Padding(0),
					s.BorderWidth(0),
					s.Background(s.Transparent),
					s.FontSize(14),
					s.TextColor(loginTextPrimary),
				)
			})

			ui.Box().Style(
				s.Width(1),
				s.Height(20),
				s.NoShrink(true),
				s.Background(s.RGBA(255, 255, 255, 0.14)),
			)

			ui.Row().Style(
				s.Grow(1),
				s.Width(0),
				s.Align(s.Center),
				s.Gap(8),
			).Children(func() {
				studioIcon("lock").Style(s.Width(15), s.Height(15), s.NoShrink(true), s.TextColor(s.RGBA(255, 255, 255, 0.48)))
				ui.TextInput(a.password).Password(true).Placeholder("请输入密码").OnSubmit(a.submitLogin).Label("密码").Style(
					s.Grow(1),
					s.Width(0),
					s.Height(36),
					s.Padding(0),
					s.BorderWidth(0),
					s.Background(s.Transparent),
					s.FontSize(14),
					s.TextColor(loginTextPrimary),
				)
			})

			ui.ButtonBase().Label("登录").Disabled(func() bool {
				return !a.ServiceAvailable() || a.loginBusy.Get() || a.feishuExchanging.Get()
			}).OnClick(a.submitLogin).Style(
				s.Height(40),
				s.MinWidth(116),
				s.Padding(0, 18),
				s.Radius(20),
				s.Background(loginAccentPrimary),
				s.Hover(s.Background(loginAccentHover)),
				s.Pressed(s.Background(loginAccentPressed)),
				s.Shadow(loginActionShadows),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Gap(6),
				s.NoShrink(true),
				s.Dynamic(func() s.Attr {
					if !a.ServiceAvailable() || a.loginBusy.Get() || a.feishuExchanging.Get() {
						return s.Opacity(0.55)
					}
					return s.Opacity(1)
				}),
				s.Dynamic(a.interactiveCursorAttr),
			).Children(func() {
				ui.Text(func() string {
					if a.loginBusy.Get() {
						return "登录中…"
					}
					return "登录"
				}).Style(
					s.FontSize(13.5),
					s.FontWeight(s.Semibold),
					s.TextColor(loginTextPrimary),
					s.SingleLine(true),
				)
				studioIcon("arrow-right").Style(s.Width(14), s.Height(14), s.TextColor(loginTextPrimary))
			})
		})

		// Feishu quick login shortcut row
		ui.Row().Style(
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Gap(10),
		).Children(func() {
			ui.ButtonBase().Label("飞书快捷登录").Disabled(func() bool {
				return !a.ServiceAvailable() || a.loginBusy.Get() || a.feishuExchanging.Get()
			}).OnClick(a.openFeishuDialog).Style(
				s.Height(40),
				s.Padding(0, 18),
				s.Radius(20),
				s.Background(s.RGBA(255, 255, 255, 0.06)),
				s.Hover(s.Background(s.RGBA(255, 255, 255, 0.11))),
				s.Pressed(s.Background(s.RGBA(255, 255, 255, 0.14))),
				s.BorderWidth(1),
				s.BorderColor(s.RGBA(255, 255, 255, 0.14)),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Gap(8),
				s.Dynamic(func() s.Attr {
					if !a.ServiceAvailable() || a.loginBusy.Get() || a.feishuExchanging.Get() {
						return s.Opacity(0.55)
					}
					return s.Opacity(1)
				}),
				s.Dynamic(a.interactiveCursorAttr),
			).Children(func() {
				feishuBrandIcon().Style(s.Width(16), s.Height(16), s.NoShrink(true))
				ui.Text(func() string {
					if a.feishuExchanging.Get() {
						return "正在确认飞书登录…"
					}
					return "飞书快捷登录"
				}).Style(
					s.FontSize(13.5),
					s.FontWeight(s.Medium),
					s.TextColor(loginTextPrimary),
					s.SingleLine(true),
				)
				studioIcon("chevron-right").Style(s.Width(13), s.Height(13), s.TextColor(s.RGBA(255, 255, 255, 0.56)))
			})
		})

		// Styled inline error callout (only visible when loginError is non-empty)
		ui.Show(func() bool { return a.loginError.Get() != "" }, func() {
			ui.Row().Style(
				s.Width(s.Fill),
				s.Radius(14),
				s.Background(loginErrorBg),
				s.BorderWidth(1),
				s.BorderColor(loginErrorBorder),
				s.Padding(9, 14),
				s.Align(s.Center),
				s.Gap(8),
			).Children(func() {
				studioIcon("info").Style(s.Width(14), s.Height(14), s.NoShrink(true), s.TextColor(loginErrorText))
				ui.Text(a.loginError).Style(
					s.Grow(1),
					s.FontSize(12.5),
					s.LineHeight(1.45),
					s.TextColor(loginErrorText),
				)
			})
		})

		// Subtle caption under capsule (Overture footer hint)
		ui.Text("使用企业工作账号访问已获授权素材，登录凭据由本机系统钥匙串加密保存。").Style(
			s.FontSize(12),
			s.TextAlign(s.Center),
			s.TextColor(s.RGBA(255, 255, 255, 0.62)),
		)
	})
}

func (a *App) loginFloatingStatusBadge() {
	ui.Row().Style(
		s.Position(s.Absolute),
		s.Right(26),
		s.Bottom(22),
		s.Radius(16),
		s.Background(loginFloatingCardBg),
		s.BorderWidth(1),
		s.BorderColor(loginPillBorder),
		s.Shadow(loginFloatingShadows),
		s.Padding(10, 14),
		s.Align(s.Center),
		s.Gap(10),
	).Children(func() {
		ui.Row().Style(
			s.Width(32),
			s.Height(32),
			s.Radius(16),
			s.Background(s.RGBA(255, 255, 255, 0.08)),
			s.BorderWidth(1),
			s.BorderColor(s.RGBA(255, 255, 255, 0.10)),
			s.Align(s.Center),
			s.Justify(s.Center),
		).Children(func() {
			studioIcon("cloud").Style(s.Width(15), s.Height(15), s.TextColor(s.RGBA(255, 255, 255, 0.68)))
		})
		ui.Column().Style(s.Gap(1)).Children(func() {
			ui.Text(a.serviceStatus).Style(
				s.FontSize(13),
				s.FontWeight(s.Semibold),
				s.TextColor(loginTextPrimary),
				s.SingleLine(true),
			)
			ui.Text(AppDisplayName+" · 授权连接就绪").Style(
				s.FontSize(11),
				s.FontWeight(s.Medium),
				s.TextColor(loginTextMuted),
				s.SingleLine(true),
			)
		})
	})
}

func (a *App) loginFeishuEntityModal() {
	ui.Show(a.feishuDialogOpen.Get, func() {
		ui.ZStack().Style(
			s.Position(s.Absolute),
			s.Insets(0),
			s.ZIndex(40),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Padding(24),
		).Children(func() {
			// Backdrop dismiss layer
			ui.Box().Style(
				s.Position(s.Absolute),
				s.Insets(0),
				s.Background(s.RGBA(0, 0, 0, 0.68)),
			).OnClick(func() {
				if a.feishuPendingConnID.Peek() == 0 && !a.feishuExchanging.Peek() {
					a.closeFeishuDialog()
				}
			})

			// Modal card
			ui.Column().Style(
				s.Width(428),
				s.MaxWidth(s.Fill),
				s.Radius(20),
				s.Background(s.Hex("#111116")),
				s.BorderWidth(1),
				s.BorderColor(s.RGBA(255, 255, 255, 0.14)),
				s.Shadow(loginModalShadows),
				s.Padding(20),
				s.Gap(16),
				s.Overflow(s.Clip),
			).Children(func() {
				// Modal header
				ui.Row().Style(
					s.Width(s.Fill),
					s.Align(s.Start),
					s.Justify(s.SpaceBetween),
					s.Gap(12),
				).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(10), s.Grow(1), s.Width(0)).Children(func() {
						ui.Row().Style(
							s.Width(34),
							s.Height(34),
							s.Radius(10),
							s.Background(s.RGBA(255, 255, 255, 0.06)),
							s.BorderWidth(1),
							s.BorderColor(s.RGBA(255, 255, 255, 0.10)),
							s.Align(s.Center),
							s.Justify(s.Center),
							s.NoShrink(true),
						).Children(func() {
							feishuBrandIcon().Style(s.Width(18), s.Height(18))
						})
						ui.Column().Style(s.Gap(2), s.Grow(1), s.Width(0)).Children(func() {
							ui.Text("选择飞书主体").Style(
								s.FontSize(16),
								s.FontWeight(s.Semibold),
								s.TextColor(loginTextPrimary),
								s.SingleLine(true),
							)
							ui.Text("选择所属企业主体，随后在飞书窗口完成扫码或一键授权").Style(
								s.FontSize(12),
								s.TextColor(loginTextMuted),
								s.SingleLine(true),
							)
						})
					})
					ui.ButtonBase().Label("关闭飞书主体弹窗").Disabled(func() bool {
						return a.feishuPendingConnID.Get() != 0 || a.feishuExchanging.Get()
					}).OnClick(a.closeFeishuDialog).Style(
						s.Width(28),
						s.Height(28),
						s.Radius(8),
						s.Background(s.Transparent),
						s.Hover(s.Background(s.RGBA(255, 255, 255, 0.08))),
						s.Align(s.Center),
						s.Justify(s.Center),
						s.NoShrink(true),
						s.Dynamic(a.interactiveCursorAttr),
					).Children(func() {
						studioIcon("close").Style(s.Width(14), s.Height(14), s.TextColor(loginTextSecondary))
					})
				})

				// Inline dialog error banner
				ui.Show(func() bool { return a.feishuDialogError.Get() != "" }, func() {
					ui.Row().Style(
						s.Width(s.Fill),
						s.Radius(12),
						s.Background(loginErrorBg),
						s.BorderWidth(1),
						s.BorderColor(loginErrorBorder),
						s.Padding(8, 12),
						s.Align(s.Center),
						s.Gap(8),
					).Children(func() {
						studioIcon("info").Style(s.Width(14), s.Height(14), s.NoShrink(true), s.TextColor(loginErrorText))
						ui.Text(a.feishuDialogError).Style(
							s.Grow(1),
							s.FontSize(12),
							s.LineHeight(1.45),
							s.TextColor(loginErrorText),
						)
					})
				})

				// Entity list body
				ui.DynamicOn(func() string {
					req := a.feishuConnectionsReq.Get()
					loading := a.feishuConnectionsLoad.Get()
					errMsg := a.feishuConnectionsError.Get()
					snap := a.feishuConnections.Get()
					pendingID := a.feishuPendingConnID.Get()
					count := 0
					if snap != nil {
						count = len(snap.Items)
					}
					return fmt.Sprintf("%d|%t|%s|%d|%d", req, loading, errMsg, count, pendingID)
				}, func(_ string) {
					if a.feishuConnectionsLoad.Peek() {
						ui.Row().Style(
							s.Width(s.Fill),
							s.MinHeight(112),
							s.Align(s.Center),
							s.Justify(s.Center),
							s.Gap(8),
						).Children(func() {
							ui.Text("正在加载可用的飞书主体…").Style(s.FontSize(13), s.TextColor(loginTextSecondary))
						})
						return
					}
					if errMsg := a.feishuConnectionsError.Peek(); errMsg != "" {
						ui.Column().Style(
							s.Width(s.Fill),
							s.MinHeight(112),
							s.Align(s.Center),
							s.Justify(s.Center),
							s.Gap(12),
						).Children(func() {
							ui.Text(errMsg).Style(s.FontSize(13), s.TextColor(loginTextSecondary), s.TextAlign(s.Center))
							ui.ButtonBase().Label("重试加载飞书主体").OnClick(a.retryFeishuConnections).Style(
								s.Height(34),
								s.Padding(0, 14),
								s.Radius(10),
								s.Background(s.RGBA(255, 255, 255, 0.08)),
								s.Hover(s.Background(s.RGBA(255, 255, 255, 0.13))),
								s.BorderWidth(1),
								s.BorderColor(s.RGBA(255, 255, 255, 0.14)),
								s.Align(s.Center),
								s.Justify(s.Center),
								s.Gap(6),
								s.Dynamic(a.interactiveCursorAttr),
							).Children(func() {
								studioIcon("refresh").Style(s.Width(13), s.Height(13), s.TextColor(loginTextPrimary))
								ui.Text("重试").Style(s.FontSize(12.5), s.FontWeight(s.Medium), s.TextColor(loginTextPrimary))
							})
						})
						return
					}
					snap := a.feishuConnections.Peek()
					if snap == nil || len(snap.Items) == 0 {
						ui.Row().Style(
							s.Width(s.Fill),
							s.MinHeight(112),
							s.Align(s.Center),
							s.Justify(s.Center),
						).Children(func() {
							ui.Text("暂无可用的飞书主体").Style(s.FontSize(13), s.TextColor(loginTextMuted))
						})
						return
					}

					pendingID := a.feishuPendingConnID.Peek()
					ui.ScrollView().Style(
						s.Width(s.Fill),
						s.MaxHeight(320),
					).Children(func() {
						ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
							for _, conn := range snap.Items {
								item := conn
								isPending := pendingID == item.ID
								ui.ButtonBase().Label("飞书主体："+item.Name).Disabled(pendingID != 0).OnClick(func() {
									a.selectFeishuConnection(item.ID)
								}).Style(
									s.Width(s.Fill),
									s.MinHeight(52),
									s.Padding(10, 14),
									s.Radius(14),
									s.Background(s.RGBA(255, 255, 255, 0.045)),
									s.Hover(s.Background(s.RGBA(255, 255, 255, 0.09))),
									s.Pressed(s.Background(s.RGBA(255, 255, 255, 0.12))),
									s.BorderWidth(1),
									s.BorderColor(s.RGBA(255, 255, 255, 0.10)),
									s.Align(s.Center),
									s.Justify(s.SpaceBetween),
									s.Gap(12),
									s.Dynamic(a.interactiveCursorAttr),
								).Children(func() {
									ui.Row().Style(s.Align(s.Center), s.Gap(10), s.Grow(1), s.Width(0)).Children(func() {
										ui.Row().Style(
											s.Width(30),
											s.Height(30),
											s.Radius(9),
											s.Background(s.RGBA(99, 102, 241, 0.16)),
											s.BorderWidth(1),
											s.BorderColor(s.RGBA(129, 140, 248, 0.24)),
											s.Align(s.Center),
											s.Justify(s.Center),
											s.NoShrink(true),
										).Children(func() {
											studioIcon("building").Style(s.Width(14), s.Height(14), s.TextColor(loginAccentDot))
										})
										ui.Text(item.Name).Style(
											s.Grow(1),
											s.FontSize(13.5),
											s.FontWeight(s.Medium),
											s.TextColor(loginTextPrimary),
											s.SingleLine(true),
										)
									})
									if isPending {
										ui.Text("前往飞书…").Style(
											s.FontSize(12),
											s.FontWeight(s.Medium),
											s.TextColor(loginAccentDot),
											s.NoShrink(true),
											s.SingleLine(true),
										)
									} else {
										studioIcon("chevron-right").Style(s.Width(14), s.Height(14), s.NoShrink(true), s.TextColor(loginTextMuted))
									}
								})
							}
						})
					})
				})
			})
		})
	})
}

func (a *App) loginFeishuPhoneModal() {
	ui.Show(a.feishuPhoneDialogOpen.Get, func() {
		ui.ZStack().Style(
			s.Position(s.Absolute),
			s.Insets(0),
			s.ZIndex(45),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.Padding(24),
		).Children(func() {
			ui.Box().Style(
				s.Position(s.Absolute),
				s.Insets(0),
				s.Background(s.RGBA(0, 0, 0, 0.72)),
			).OnClick(func() {
				if !a.feishuPhoneBusy.Peek() {
					a.closeFeishuPhoneDialog()
				}
			})

			ui.Column().Style(
				s.Width(408),
				s.MaxWidth(s.Fill),
				s.Radius(20),
				s.Background(s.Hex("#111116")),
				s.BorderWidth(1),
				s.BorderColor(s.RGBA(255, 255, 255, 0.14)),
				s.Shadow(loginModalShadows),
				s.Padding(20),
				s.Gap(16),
			).Children(func() {
				ui.Column().Style(s.Gap(4)).Children(func() {
					ui.Text("补全手机号").Style(s.FontSize(16), s.FontWeight(s.Semibold), s.TextColor(loginTextPrimary))
					ui.Text("飞书账号尚未提供手机号，请补全后继续。新账号仍需管理员启用。").Style(
						s.FontSize(12.5),
						s.LineHeight(1.5),
						s.TextColor(loginTextSecondary),
					)
				})

				ui.Row().Style(
					s.Width(s.Fill),
					s.Height(42),
					s.Radius(12),
					s.Background(loginFieldBg),
					s.BorderWidth(1),
					s.BorderColor(loginFieldBorder),
					s.Padding(0, 12),
					s.Align(s.Center),
				).Children(func() {
					ui.TextInput(a.feishuPhoneInput).Placeholder("请输入 11 位手机号").OnSubmit(a.submitFeishuPhone).Label("飞书补全手机号").Style(
						s.Grow(1),
						s.Width(0),
						s.Height(36),
						s.Padding(0),
						s.BorderWidth(0),
						s.Background(s.Transparent),
						s.FontSize(14),
						s.TextColor(loginTextPrimary),
					)
				})

				ui.Show(func() bool { return a.feishuPhoneError.Get() != "" }, func() {
					ui.Text(a.feishuPhoneError).Style(s.FontSize(12), s.TextColor(loginErrorText))
				})

				ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(10)).Children(func() {
					ui.ButtonBase().Label("取消补全手机号").Disabled(a.feishuPhoneBusy.Get).OnClick(a.closeFeishuPhoneDialog).Style(
						s.Height(36),
						s.Padding(0, 16),
						s.Radius(10),
						s.Background(s.RGBA(255, 255, 255, 0.06)),
						s.Hover(s.Background(s.RGBA(255, 255, 255, 0.11))),
						s.BorderWidth(1),
						s.BorderColor(s.RGBA(255, 255, 255, 0.12)),
						s.Align(s.Center),
						s.Justify(s.Center),
						s.Dynamic(a.interactiveCursorAttr),
					).Children(func() {
						ui.Text("取消").Style(s.FontSize(13), s.TextColor(loginTextSecondary))
					})
					ui.ButtonBase().Label("提交手机号继续").Disabled(a.feishuPhoneBusy.Get).OnClick(a.submitFeishuPhone).Style(
						s.Height(36),
						s.Padding(0, 18),
						s.Radius(10),
						s.Background(loginAccentPrimary),
						s.Hover(s.Background(loginAccentHover)),
						s.Align(s.Center),
						s.Justify(s.Center),
						s.Dynamic(a.interactiveCursorAttr),
					).Children(func() {
						ui.Text(func() string {
							if a.feishuPhoneBusy.Get() {
								return "提交中…"
							}
							return "继续"
						}).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(loginTextPrimary))
					})
				})
			})
		})
	})
}

func (a *App) openFeishuDialog() {
	if !a.ServiceAvailable() || a.loginBusy.Peek() || a.feishuExchanging.Peek() {
		return
	}
	a.loginError.Set("")
	a.feishuDialogError.Set("")
	a.feishuPendingConnID.Set(0)
	a.feishuDialogOpen.Set(true)
	a.retryFeishuConnections()
}

func (a *App) closeFeishuDialog() {
	a.feishuDialogOpen.Set(false)
	a.feishuDialogError.Set("")
	a.feishuPendingConnID.Set(0)
}

func (a *App) retryFeishuConnections() {
	if !a.ServiceAvailable() {
		a.feishuConnectionsLoad.Set(false)
		a.feishuConnectionsError.Set("当前桌面服务尚未接入，请稍后重试。")
		return
	}
	a.sequence++
	a.feishuConnectionsLoad.Set(true)
	a.feishuConnectionsError.Set("")
	a.feishuDialogError.Set("")
	a.feishuConnectionsReq.Set(a.sequence)
}

func (a *App) selectFeishuConnection(connectionID int) {
	if connectionID <= 0 || a.feishuPendingConnID.Peek() != 0 || a.feishuExchanging.Peek() {
		return
	}
	a.sequence++
	a.feishuPendingConnID.Set(connectionID)
	a.feishuDialogError.Set("")
	a.feishuAuthorizeReq.Set(feishuAuthorizeRequest{Sequence: a.sequence, ConnectionID: connectionID})
}

func (a *App) closeFeishuPhoneDialog() {
	a.feishuPhoneDialogOpen.Set(false)
	a.feishuPhoneTicket.Set("")
	a.feishuPhoneInput.Set("")
	a.feishuPhoneError.Set("")
	a.feishuPhoneBusy.Set(false)
}

func (a *App) submitFeishuPhone() {
	if a.feishuPhoneBusy.Peek() {
		return
	}
	ticket := strings.TrimSpace(a.feishuPhoneTicket.Peek())
	phone := strings.TrimSpace(a.feishuPhoneInput.Peek())
	if ticket == "" {
		a.feishuPhoneError.Set("授权票据已失效，请重新发起飞书登录。")
		return
	}
	if len(phone) != 11 || phone[0] != '1' {
		a.feishuPhoneError.Set("请输入正确的 11 位手机号。")
		return
	}
	for i := 0; i < len(phone); i++ {
		if phone[i] < '0' || phone[i] > '9' {
			a.feishuPhoneError.Set("请输入正确的 11 位手机号。")
			return
		}
	}
	a.sequence++
	seq := a.sequence
	a.feishuAuthMu.Lock()
	a.feishuPhoneBySeq[seq] = feishuPhonePayload{Ticket: ticket, Phone: phone}
	a.feishuAuthMu.Unlock()
	a.feishuPhoneBusy.Set(true)
	a.feishuPhoneError.Set("")
	a.feishuPhoneReq.Set(feishuPhoneRequest{Sequence: seq})
}

func (a *App) startFeishuTicketExchange(ticket string) {
	ticket = strings.TrimSpace(ticket)
	if ticket == "" {
		a.feishuPendingConnID.Set(0)
		a.feishuDialogError.Set("授权链接已失效，请重新发起。")
		return
	}
	a.sequence++
	seq := a.sequence
	a.feishuAuthMu.Lock()
	a.feishuTicketBySeq[seq] = ticket
	a.feishuAuthMu.Unlock()
	a.feishuDialogOpen.Set(false)
	a.feishuPendingConnID.Set(0)
	a.feishuExchanging.Set(true)
	a.loginError.Set("")
	a.feishuExchangeReq.Set(feishuExchangeRequest{Sequence: seq})
}

func (a *App) fetchFeishuConnections(ctx context.Context, sequence uint64) (feishuConnectionsOutcome, error) {
	if sequence == 0 {
		return feishuConnectionsOutcome{}, nil
	}
	provider, ok := a.service.(feishuLoginProvider)
	if !ok {
		return feishuConnectionsOutcome{Sequence: sequence, Error: "当前环境暂不支持飞书快捷登录。"}, nil
	}
	items, err := provider.ListFeishuLoginConnections(ctx)
	if err != nil {
		return feishuConnectionsOutcome{Sequence: sequence, Error: "飞书主体加载失败，请重试。"}, nil
	}
	return feishuConnectionsOutcome{Sequence: sequence, Snapshot: &feishuConnectionsSnapshot{Items: items}}, nil
}

func (a *App) applyFeishuConnectionsOutcome(result feishuConnectionsOutcome) {
	if result.Sequence == 0 || result.Sequence != a.feishuConnectionsReq.Peek() {
		return
	}
	a.feishuConnectionsLoad.Set(false)
	if result.Error != "" {
		a.feishuConnectionsError.Set(result.Error)
		return
	}
	a.feishuConnectionsError.Set("")
	snapshot := result.Snapshot
	if snapshot == nil {
		snapshot = &feishuConnectionsSnapshot{}
	}
	a.feishuConnections.Set(snapshot)
}

func (a *App) fetchFeishuAuthorizeURL(ctx context.Context, req feishuAuthorizeRequest) (feishuAuthorizeOutcome, error) {
	if req.Sequence == 0 || req.ConnectionID <= 0 {
		return feishuAuthorizeOutcome{}, nil
	}
	provider, ok := a.service.(feishuLoginProvider)
	if !ok {
		return feishuAuthorizeOutcome{Sequence: req.Sequence, ConnectionID: req.ConnectionID, Error: "当前环境暂不支持飞书快捷登录。"}, nil
	}
	authURL, err := provider.FeishuAuthorizeURL(ctx, req.ConnectionID)
	if err != nil || strings.TrimSpace(authURL) == "" {
		return feishuAuthorizeOutcome{Sequence: req.Sequence, ConnectionID: req.ConnectionID, Error: "获取飞书授权地址失败，请重试。"}, nil
	}
	return feishuAuthorizeOutcome{Sequence: req.Sequence, ConnectionID: req.ConnectionID, URL: authURL}, nil
}

func (a *App) applyFeishuAuthorizeOutcome(result feishuAuthorizeOutcome) {
	if result.Sequence == 0 || result.Sequence != a.feishuAuthorizeReq.Peek().Sequence {
		return
	}
	if result.Error != "" {
		a.feishuPendingConnID.Set(0)
		a.feishuDialogError.Set(result.Error)
		return
	}
	if a.openFeishuOAuth == nil {
		a.feishuPendingConnID.Set(0)
		a.feishuDialogError.Set("当前环境无法打开飞书授权窗口。")
		return
	}
	a.openFeishuOAuth(result.URL, func(ticket string) {
		a.postUI(func() {
			a.startFeishuTicketExchange(ticket)
		})
	}, func() {
		a.postUI(func() {
			if a.feishuPendingConnID.Peek() == result.ConnectionID {
				a.feishuPendingConnID.Set(0)
			}
		})
	})
}

func (a *App) performFeishuTicketExchange(ctx context.Context, req feishuExchangeRequest) (feishuLoginOutcome, error) {
	if req.Sequence == 0 {
		return feishuLoginOutcome{}, nil
	}
	a.feishuAuthMu.Lock()
	ticket := a.feishuTicketBySeq[req.Sequence]
	delete(a.feishuTicketBySeq, req.Sequence)
	a.feishuAuthMu.Unlock()
	provider, ok := a.service.(feishuLoginProvider)
	if !ok {
		return feishuLoginOutcome{Sequence: req.Sequence, Error: "当前环境暂不支持飞书快捷登录。"}, nil
	}
	res, err := provider.ExchangeFeishuLoginTicket(ctx, ticket)
	if err != nil {
		return feishuLoginOutcome{Sequence: req.Sequence, Error: "飞书登录结果处理失败，请重新发起登录。"}, nil
	}
	return feishuLoginOutcome{Sequence: req.Sequence, Result: res}, nil
}

func (a *App) applyFeishuExchangeOutcome(outcome feishuLoginOutcome) {
	if outcome.Sequence == 0 || outcome.Sequence != a.feishuExchangeReq.Peek().Sequence {
		return
	}
	a.feishuExchanging.Set(false)
	if outcome.Error != "" {
		a.loginError.Set(outcome.Error)
		return
	}
	a.applyFeishuLoginResult(outcome.Result, false)
}

func (a *App) performFeishuPhoneComplete(ctx context.Context, req feishuPhoneRequest) (feishuLoginOutcome, error) {
	if req.Sequence == 0 {
		return feishuLoginOutcome{}, nil
	}
	a.feishuAuthMu.Lock()
	payload := a.feishuPhoneBySeq[req.Sequence]
	delete(a.feishuPhoneBySeq, req.Sequence)
	a.feishuAuthMu.Unlock()
	provider, ok := a.service.(feishuLoginProvider)
	if !ok {
		return feishuLoginOutcome{Sequence: req.Sequence, Error: "当前环境暂不支持飞书快捷登录。"}, nil
	}
	res, err := provider.CompleteFeishuPhone(ctx, payload.Ticket, payload.Phone)
	if err != nil {
		return feishuLoginOutcome{Sequence: req.Sequence, Error: "手机号提交失败，请重试；若授权已过期，请重新发起飞书登录。"}, nil
	}
	return feishuLoginOutcome{Sequence: req.Sequence, Result: res}, nil
}

func (a *App) applyFeishuPhoneOutcome(outcome feishuLoginOutcome) {
	if outcome.Sequence == 0 || outcome.Sequence != a.feishuPhoneReq.Peek().Sequence {
		return
	}
	a.feishuPhoneBusy.Set(false)
	if outcome.Error != "" {
		a.feishuPhoneError.Set(outcome.Error)
		return
	}
	a.applyFeishuLoginResult(outcome.Result, true)
}

func (a *App) applyFeishuLoginResult(res FeishuLoginResult, fromPhoneDialog bool) {
	if res.ResultCode == "FEISHU_LOGIN_PHONE_REQUIRED" && strings.TrimSpace(res.PhoneTicket) != "" {
		a.feishuDialogOpen.Set(false)
		a.feishuPhoneTicket.Set(res.PhoneTicket)
		a.feishuPhoneInput.Set("")
		a.feishuPhoneError.Set("")
		a.feishuPhoneDialogOpen.Set(true)
		return
	}
	if res.ResultCode == "FEISHU_LOGIN_SUCCESS" && strings.TrimSpace(res.Account.ID) != "" {
		a.closeFeishuDialog()
		a.closeFeishuPhoneDialog()
		a.loginError.Set("")
		a.password.Set("")
		a.account.Set(res.Account)
		a.signedIn.Set(true)
		a.resetPageHistory(PageMaterials)
		a.refreshAuthorizedCatalog()
		a.refreshMaterialTags()
		a.startMaterialSearch()
		return
	}
	msg := strings.TrimSpace(res.Message)
	if msg == "" {
		msg = "飞书登录未完成，请重试。"
	}
	if fromPhoneDialog {
		a.closeFeishuPhoneDialog()
	}
	a.loginError.Set(msg)
}

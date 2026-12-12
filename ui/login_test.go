package ui

import (
	"context"
	"image"
	"math"
	"strings"
	"testing"
	"time"

	mygoui "github.com/egoist/mygo/ui"
)

type fakeFeishuService struct {
	fakeService
	connections      []FeishuLoginConnection
	authURL          string
	exchangeResult   FeishuLoginResult
	phoneResult      FeishuLoginResult
	lastAuthConnID   int
	lastExchangeTick string
	lastPhoneTicket  string
	lastPhoneNumber  string
}

func (f *fakeFeishuService) ListFeishuLoginConnections(context.Context) ([]FeishuLoginConnection, error) {
	return f.connections, nil
}

func (f *fakeFeishuService) FeishuAuthorizeURL(_ context.Context, connectionID int) (string, error) {
	f.lastAuthConnID = connectionID
	return f.authURL, nil
}

func (f *fakeFeishuService) ExchangeFeishuLoginTicket(_ context.Context, ticket string) (FeishuLoginResult, error) {
	f.lastExchangeTick = ticket
	return f.exchangeResult, nil
}

func (f *fakeFeishuService) CompleteFeishuPhone(_ context.Context, phoneTicket, phone string) (FeishuLoginResult, error) {
	f.lastPhoneTicket = phoneTicket
	f.lastPhoneNumber = phone
	return f.phoneResult, nil
}

func TestLoginPageOvertureLayoutAndValidation(t *testing.T) {
	app := NewApp(fakeService{})
	app.signedIn.Set(false)
	app.serviceStatus.Set("服务已接入")

	tester := mygoui.NewTesterWith(app.View, 1280, 820, mygoui.TesterOptions{Dark: true})
	defer tester.Close()
	tester.SetTitleBar(mygoui.TitleBar{Height: 44, Left: 76})
	tester.Frame()

	accountRect, ok := tester.Find("账号")
	if !ok {
		t.Fatal("expected account input on login page")
	}
	passwordRect, ok := tester.Find("密码")
	if !ok {
		t.Fatal("expected password input on login page")
	}
	submitRect, ok := tester.Find("登录")
	if !ok {
		t.Fatal("expected login button on login page")
	}
	feishuRect, ok := tester.Find("飞书快捷登录")
	if !ok {
		t.Fatal("expected feishu quick login button on login page")
	}
	if math.Abs(float64(passwordRect.Y-accountRect.Y)) > 4 || passwordRect.X <= accountRect.X {
		t.Fatalf("expected single-row Overture capsule with password to the right of account: account=%+v password=%+v", accountRect, passwordRect)
	}
	if math.Abs(float64(submitRect.Y-accountRect.Y)) > 6 || submitRect.X <= passwordRect.X {
		t.Fatalf("expected inline login pill button to sit to the right of password input: password=%+v submit=%+v", passwordRect, submitRect)
	}
	if feishuRect.Y <= submitRect.Y {
		t.Fatalf("expected feishu quick login button below login capsule: submit=%+v feishu=%+v", submitRect, feishuRect)
	}

	if err := tester.Click("登录"); err != nil {
		t.Fatalf("failed to click login button: %v", err)
	}
	tester.Frame()
	if app.loginError.Peek() == "" {
		t.Fatal("expected validation error when submitting empty credentials")
	}
}

func TestFeishuQuickLoginEntityModalAndPhoneFlow(t *testing.T) {
	validTicket := strings.Repeat("a", 64)
	phoneTicket := strings.Repeat("b", 64)
	svc := &fakeFeishuService{
		connections: []FeishuLoginConnection{
			{ID: 3, Name: "杭州主体"},
			{ID: 7, Name: "深圳主体"},
		},
		authURL: "https://open.feishu.cn/authen/v1/authorize?state=test-state",
		exchangeResult: FeishuLoginResult{
			ResultCode:  "FEISHU_LOGIN_PHONE_REQUIRED",
			PhoneTicket: phoneTicket,
		},
		phoneResult: FeishuLoginResult{
			ResultCode: "FEISHU_LOGIN_SUCCESS",
			Account: Account{
				ID:          "feishu-editor",
				DisplayName: "飞书剪辑师",
			},
		},
	}
	app := NewApp(svc)
	app.signedIn.Set(false)
	app.serviceStatus.Set("服务已接入")

	var openedURL string
	var triggerTicket func(string)
	app.openFeishuOAuth = func(authorizeURL string, onTicket func(string), _ func()) {
		openedURL = authorizeURL
		triggerTicket = onTicket
	}

	tester := mygoui.NewTesterWith(app.View, 1280, 820, mygoui.TesterOptions{Dark: true})
	defer tester.Close()
	tester.SetTitleBar(mygoui.TitleBar{Height: 44, Left: 76})
	tester.Frame()

	if err := tester.Click("飞书快捷登录"); err != nil {
		t.Fatalf("failed to click feishu quick login: %v", err)
	}
	waitUntil(t, tester, 2*time.Second, func() bool {
		_, ok := tester.Find("飞书主体：杭州主体")
		return ok
	})
	if !app.feishuDialogOpen.Peek() {
		t.Fatal("expected feishu entity modal to be open")
	}
	if _, ok := tester.Find("飞书主体：深圳主体"); !ok {
		t.Fatal("expected second feishu entity option in modal")
	}

	if err := tester.Click("飞书主体：杭州主体"); err != nil {
		t.Fatalf("failed to click feishu entity option: %v", err)
	}
	waitUntil(t, tester, 2*time.Second, func() bool {
		return openedURL != "" && triggerTicket != nil
	})
	if svc.lastAuthConnID != 3 || openedURL != svc.authURL {
		t.Fatalf("unexpected authorize call: connID=%d url=%q", svc.lastAuthConnID, openedURL)
	}

	triggerTicket(validTicket)
	waitUntil(t, tester, 2*time.Second, func() bool {
		return app.feishuPhoneDialogOpen.Peek()
	})
	if svc.lastExchangeTick != validTicket {
		t.Fatalf("unexpected exchanged ticket: %q", svc.lastExchangeTick)
	}
	if _, ok := tester.Find("飞书补全手机号"); !ok {
		t.Fatal("expected phone completion modal input")
	}

	app.feishuPhoneInput.Set("13800138000")
	tester.Frame()
	if err := tester.Click("提交手机号继续"); err != nil {
		t.Fatalf("failed to click phone confirm button: %v", err)
	}
	waitUntil(t, tester, 2*time.Second, func() bool {
		return app.signedIn.Peek()
	})
	if svc.lastPhoneTicket != phoneTicket || svc.lastPhoneNumber != "13800138000" {
		t.Fatalf("unexpected phone completion request: ticket=%q phone=%q", svc.lastPhoneTicket, svc.lastPhoneNumber)
	}
	if app.account.Peek().DisplayName != "飞书剪辑师" {
		t.Fatalf("unexpected signed-in account: %+v", app.account.Peek())
	}
}

func TestExtractFeishuTicket(t *testing.T) {
	valid := strings.Repeat("0123456789abcdef", 4)
	cases := []struct {
		name string
		raw  string
		want string
	}{
		{name: "query", raw: "https://studiox.example.com/login?feishu_ticket=" + valid + "&foo=1", want: valid},
		{name: "hash", raw: "https://studiox.example.com/#/login?feishu_ticket=" + valid, want: valid},
		{name: "invalid_short", raw: "https://studiox.example.com/login?feishu_ticket=abc123", want: ""},
		{name: "invalid_upper", raw: "https://studiox.example.com/login?feishu_ticket=" + strings.ToUpper(valid), want: ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := extractFeishuTicket(tc.raw); got != tc.want {
				t.Fatalf("extractFeishuTicket(%q) = %q, want %q", tc.raw, got, tc.want)
			}
		})
	}
}

func waitUntil(t *testing.T, tester *mygoui.Tester, timeout time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		tester.Frame()
		if cond() {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	tester.Frame()
	if !cond() {
		t.Fatal("timed out waiting for UI condition")
	}
}

func TestLoginPageBackdropMotionAndSpotlight(t *testing.T) {
	app := NewApp(fakeService{})
	app.signedIn.Set(false)
	app.serviceStatus.Set("服务已接入")

	tester := mygoui.NewTesterWith(app.View, 1280, 820, mygoui.TesterOptions{Dark: true})
	defer tester.Close()
	tester.SetTitleBar(mygoui.TitleBar{Height: 44, Left: 76})
	tester.Frame()

	if !tester.Animating() {
		t.Fatal("expected login backdrop marquee and ambient pulse animations to be active")
	}

	// Move cursor to upper-left region and let spotlight spring settle.
	tester.MoveTo(mygoui.Point{X: 260, Y: 230})
	tester.Advance(600 * time.Millisecond)
	leftShot := tester.Image()

	leftLuma := regionAverageLuma(leftShot, 210, 180, 100, 100)
	farRightLuma := regionAverageLuma(leftShot, 970, 180, 100, 100)
	if leftLuma <= farRightLuma+8 {
		t.Fatalf("expected mouse spotlight to brighten area under cursor: cursorLuma=%.2f oppositeLuma=%.2f", leftLuma, farRightLuma)
	}

	// Advance marquee time and move cursor to lower-right region.
	tester.MoveTo(mygoui.Point{X: 980, Y: 540})
	tester.Advance(3 * time.Second)
	rightShot := tester.Image()

	rightLuma := regionAverageLuma(rightShot, 930, 490, 100, 100)
	farLeftLuma := regionAverageLuma(rightShot, 210, 490, 100, 100)
	if rightLuma <= farLeftLuma+8 {
		t.Fatalf("expected mouse spotlight to follow cursor to lower-right: cursorLuma=%.2f oppositeLuma=%.2f", rightLuma, farLeftLuma)
	}
}

func regionAverageLuma(img *image.RGBA, x0, y0, w, h int) float64 {
	var sum float64
	var count float64
	bounds := img.Bounds()
	for y := y0; y < y0+h && y < bounds.Max.Y; y++ {
		if y < bounds.Min.Y {
			continue
		}
		for x := x0; x < x0+w && x < bounds.Max.X; x++ {
			if x < bounds.Min.X {
				continue
			}
			c := img.RGBAAt(x, y)
			sum += 0.2126*float64(c.R) + 0.7152*float64(c.G) + 0.0722*float64(c.B)
			count++
		}
	}
	if count == 0 {
		return 0
	}
	return sum / count
}

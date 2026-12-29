package appui

import (
	"testing"
	"time"

	"deepmac/internal/i18n"
	"deepmac/internal/model"
	"deepmac/internal/service"
	"deepmac/internal/transport"

	"github.com/egoist/mygo/ui"
)

func testDeviceApp() *App {
	return &App{
		svc:        service.New(nil, nil),
		thinkOpen:  map[string]bool{},
		statAnim:   map[string]*statAnimState{},
		statStart:  map[string]time.Time{},
		statTokens: map[string]statTokenCache{},
		genStats:   map[string]model.GenerationStat{},
		fbPending:  map[string]string{},
		fbAt:       map[string]time.Time{},
		mdSrcCache: map[string]mdSrcEntry{},
	}
}

func TestLoginDevicesPageRendersRowsAndRevokeConfirm(t *testing.T) {
	p := paletteFor(false)
	app := testDeviceApp()
	app.devicesOpen = true
	app.devicesLoaded = true
	created := float64(1766383200)
	app.devices = []transport.LoginDevice{
		{
			TokenID: "t-cur", IsCurrent: true, DeviceName: "Mac", OS: "macOS", CreatedAt: created,
			Label: &transport.LoginDeviceLabel{Style: "primary", Text: "Harness"},
		},
		{
			TokenID: "t-other", DeviceName: "工作站", OS: "Linux", CreatedAt: created,
			Label: &transport.LoginDeviceLabel{Style: "secondary", Text: "开放平台"},
		},
		{TokenID: "t-unknown", DeviceName: "", OS: "iOS", CreatedAt: 0},
	}
	tt := ui.NewTester(func(c *ui.Context) {
		app.loginDevicesPage(c, p)
		app.deviceRevokeConfirmOverlay(c, p)
	}, 720, 560)
	tt.Frame()
	tt.Advance(320 * time.Millisecond)
	tt.Frame()
	for _, want := range []string{
		"登录设备管理", "Mac", "macOS", "Harness", "当前设备",
		"工作站", "Linux", "开放平台", "未知设备", "登录时间：未知",
	} {
		if !tt.HasText(want) {
			t.Fatalf("missing %q; texts = %v", want, tt.Texts())
		}
	}
	ts := time.Unix(int64(created), 0).In(time.Local).Format("2006/01/02 15:04:05")
	if want := "登录时间：" + ts; !tt.HasText(want) {
		t.Fatalf("missing login time %q; texts = %v", want, tt.Texts())
	}
	// The current device has no sign-out action; other devices do.
	if tt.HasText("device-revoke:t-cur") {
		t.Fatalf("unexpected key label: %v", tt.Texts())
	}
	// Click the first 退出登录 action (t-other row; the current device has none).
	if err := tt.Click("退出登录"); err != nil {
		t.Fatalf("click revoke: %v", err)
	}
	tt.Frame()
	if app.deviceConfirm != "t-other" {
		t.Fatalf("deviceConfirm = %q, want t-other", app.deviceConfirm)
	}
	if !tt.HasText("是否在该设备上退出登录？") {
		t.Fatalf("confirm dialog missing; texts = %v", tt.Texts())
	}
	if _, ok := tt.Find("取消"); !ok {
		t.Fatalf("cancel button missing; texts = %v", tt.Texts())
	}
	// Cancel closes the confirmation without queueing anything.
	if err := tt.Click("取消"); err != nil {
		t.Fatalf("click cancel: %v", err)
	}
	tt.Frame()
	if app.deviceConfirm != "" || len(app.deviceQueue) != 0 {
		t.Fatalf("cancel left state: confirm=%q queue=%v", app.deviceConfirm, app.deviceQueue)
	}
	// Confirm queues the device (svc is present; no window means the worker
	// goroutine does not touch UI state).
	if err := tt.Click("退出登录"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("退出登录"); err != nil {
		t.Fatalf("click confirm: %v", err)
	}
	tt.Frame()
	if app.deviceConfirm != "" || len(app.deviceQueue) != 1 || app.deviceQueue[0] != "t-other" {
		t.Fatalf("after confirm: confirm=%q queue=%v", app.deviceConfirm, app.deviceQueue)
	}
}

func TestLoginDevicesPageSkeletonAndErrorStates(t *testing.T) {
	p := paletteFor(false)
	app := testDeviceApp()
	app.devicesOpen = true
	app.devicesLoading = true
	var cur *ui.Tester
	cur = ui.NewTester(func(c *ui.Context) {
		app.loginDevicesPage(c, p)
	}, 720, 560)
	cur.Frame()
	cur.Advance(320 * time.Millisecond)
	cur.Frame()
	if _, ok := cur.Find("登录设备管理"); !ok {
		t.Fatalf("title missing in loading state: %v", cur.Texts())
	}
	if cur.HasText("获取登录设备失败") {
		t.Fatalf("error shown while loading: %v", cur.Texts())
	}
	app.devicesLoading = false
	app.devicesErr = true
	cur.Frame()
	if !cur.HasText("获取登录设备失败，") || !cur.HasText("重试加载") {
		t.Fatalf("error state missing copy: %v", cur.Texts())
	}
}

func TestLoginDevicesLabelLocalizedInEnglish(t *testing.T) {
	prev := i18n.English()
	i18n.SetEnglish(true)
	defer i18n.SetEnglish(prev)
	p := paletteFor(false)
	app := testDeviceApp()
	app.devicesOpen = true
	app.devicesLoaded = true
	app.devices = []transport.LoginDevice{
		{TokenID: "t-edge", DeviceName: "Edge", OS: "macOS", CreatedAt: 1766383200,
			Label: &transport.LoginDeviceLabel{Style: "secondary", Text: "开放平台"}},
	}
	tt := ui.NewTester(func(c *ui.Context) { app.loginDevicesPage(c, p) }, 720, 400)
	tt.Frame()
	tt.Advance(320 * time.Millisecond)
	tt.Frame()
	if !tt.HasText("Open Platform") {
		t.Fatalf("label not localized: %v", tt.Texts())
	}
	if tt.HasText("开放平台") {
		t.Fatalf("raw Chinese label leaked into English UI: %v", tt.Texts())
	}
	if !tt.HasText("Login time:") {
		t.Fatalf("login time label not localized: %v", tt.Texts())
	}
}

func TestDeviceLoginTimeFormatting(t *testing.T) {
	if got := deviceLoginTime(0); got != "" {
		t.Fatalf("zero created_at = %q, want empty", got)
	}
	sec := float64(1766383200)
	want := time.Unix(int64(sec), 0).In(time.Local).Format("2006/01/02 15:04:05")
	if got := deviceLoginTime(sec); got != want {
		t.Fatalf("login time = %q, want %q", got, want)
	}
	if got := deviceTimeLabel(0); got != "登录时间：未知" {
		t.Fatalf("unknown time label = %q", got)
	}
	if got := deviceTimeLabel(sec); got != "登录时间："+want {
		t.Fatalf("time label = %q", got)
	}
}

func TestPreservePreviousStatsCopiesToArchivedSnapshot(t *testing.T) {
	now := time.Now().UnixMilli()
	app := testDeviceApp()
	app.genStats["30"] = model.GenerationStat{
		MessageID: "30", SessionID: "s1", CreatedAt: now, Speed: 42.5, Tokens: 900, Elapsed: 21.2,
	}
	m := msgWithText("30", "")
	m.Status = model.StatusStream
	m.Previous = []*model.Message{ptrMsg(msgWithText("30:v1", "旧回答"))}
	app.preservePreviousStats(m)
	g, ok := app.genStats["30:v1"]
	if !ok || g.MessageID != "30:v1" || g.Speed != 42.5 || g.Tokens != 900 || g.Elapsed != 21.2 || g.CreatedAt != now {
		t.Fatalf("copied stat = %+v", g)
	}
	// Server-side sibling snapshots (no :vN suffix) are not touched.
	serverMsg := msgWithText("30", "")
	serverMsg.Status = model.StatusStream
	serverMsg.Previous = []*model.Message{ptrMsg(msgWithText("sibling-id", "别的分支"))}
	app.preservePreviousStats(serverMsg)
	if _, ok := app.genStats["sibling-id"]; ok {
		t.Fatal("copied stats onto a server snapshot")
	}
	// Existing snapshot stats are never overwritten.
	app.genStats["30:v2"] = model.GenerationStat{MessageID: "30:v2", Speed: 1, Tokens: 2, Elapsed: 3}
	m2 := msgWithText("30", "")
	m2.Status = model.StatusStream
	m2.Previous = []*model.Message{ptrMsg(msgWithText("30:v1", "旧回答")), ptrMsg(msgWithText("30:v2", "第二版"))}
	app.preservePreviousStats(m2)
	if g := app.genStats["30:v2"]; g.Speed != 1 || g.Tokens != 2 {
		t.Fatalf("existing snapshot overwritten: %+v", g)
	}
}

func TestPreviousVersionStatsRehydrateAndRender(t *testing.T) {
	p := paletteFor(false)
	app := testDeviceApp()
	app.genStats["30:v1"] = model.GenerationStat{
		MessageID: "30:v1", SessionID: "s1", CreatedAt: time.Now().UnixMilli(),
		Speed: 55.5, Tokens: 1234, Elapsed: 22.2,
	}
	live := msgWithText("30", "新的回答正文")
	live.Completed = true
	live.Previous = []*model.Message{ptrMsg(msgWithText("30:v1", "旧版的回答正文"))}
	snap := service.Snapshot{CurrentID: "s1", Messages: []model.Message{live}, Settings: app.svc.Settings()}
	snap.Settings.ShowStats = true
	app.answerVer = map[string]int{"30": 0}
	app.answerVerTotal = map[string]int{"30": 2}
	tt := ui.NewTester(func(c *ui.Context) {
		app.renderAssistant(c, p, snap, live, 0)
	}, 640, 420)
	tt.Frame()
	if !tt.HasText("旧版的回答正文") {
		t.Fatalf("previous version not rendered: %v", tt.Texts())
	}
	if !tt.HasText("55.50 tok/s") {
		t.Fatalf("previous version speed missing: %v", tt.Texts())
	}
	if !tt.HasText(" tokens") {
		t.Fatalf("previous version token total missing: %v", tt.Texts())
	}
	if !tt.HasText("22.20 秒") {
		t.Fatalf("previous version elapsed missing: %v", tt.Texts())
	}
	// The archived snapshot keeps its own stat slot; the live id's sample is
	// not shown on the old version.
	app.answerVer["30"] = 1
	tt.Frame()
	tt.Advance(400 * time.Millisecond)
	tt.Frame()
	if tt.HasText("55.50 tok/s") {
		t.Fatalf("old version stat leaked onto newest answer: %v", tt.Texts())
	}
}

func TestRegenerationResetsLiveStatAfterArchiving(t *testing.T) {
	now := time.Now().UnixMilli()
	app := testDeviceApp()
	app.genStats["30"] = model.GenerationStat{
		MessageID: "30", SessionID: "s1", CreatedAt: now, Speed: 40, Tokens: 800, Elapsed: 20,
	}
	app.statAnim["30"] = &statAnimState{
		tokens: 800, speed: 40, elapsed: 20, hasRate: true, saved: true,
		finalSpeed: 40, finalElapsed: 20, rateEMA: 40,
	}
	live := msgWithText("30", "")
	live.Status = model.StatusStream
	live.Previous = []*model.Message{ptrMsg(msgWithText("30:v1", "旧回答"))}
	snap := service.Snapshot{CurrentID: "s1", Streaming: true, Messages: []model.Message{live}}
	p := paletteFor(false)
	tt := ui.NewTester(func(c *ui.Context) {
		app.preservePreviousStats(live)
		app.renderStats(c, p, snap, live, true)
	}, 520, 60)
	tt.Frame()
	if g, ok := app.genStats["30:v1"]; !ok || g.Speed != 40 || g.Tokens != 800 {
		t.Fatalf("archived stat = %+v (ok=%v)", g, ok)
	}
	st := app.statAnim["30"]
	if st.saved {
		t.Fatal("live stat state kept saved=true after regeneration started")
	}
	if st.tokens >= 800 {
		t.Fatalf("live token counter not reset: %v", st.tokens)
	}
}

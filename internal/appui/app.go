package appui

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"deepmac/internal/i18n"
	"deepmac/internal/model"
	"deepmac/internal/service"
	"deepmac/internal/store"
	"deepmac/internal/transport"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// Version is DeepMac's build version.
const Version = "0.6.83"

// App owns the native UI state and the WebKit login/bridge window.
type App struct {
	win    *mygo.Window
	store  *store.Store
	svc    *service.Service
	bridge *transport.BridgeTransport

	themes [3]*ui.Theme // [0] light, [1] dark, [2] paper
	pals   [3]palette

	// UI-thread state (only touched while building frames or in OnClick /
	// OnTextKey handlers on the main thread).
	input       string
	list        ui.ListState
	listScroll  ui.ScrollState // drives animated scroll-to-bottom on the transcript
	listSession string
	listStates  map[string]ui.ListState // per-conversation virtual list height cache
	// listNoGlideUntil is the short window after a conversation switch in
	// which the transcript lands at its reading position directly, without
	// the streaming glide (which read as a jump-and-settle refresh while the
	// new rows were first measured).
	listNoGlideUntil time.Time
	// Composer history browsing (Up recalls the previous user question, Down
	// returns toward the draft).
	histIndex      int
	histDraft      string
	histSession    string
	rend           *rendererRuntime
	promptDraft    string
	md             markdown.Options
	mdThink        markdown.Options
	mdTypeKey      string
	mdLight        *markdown.Theme
	mdDark         *markdown.Theme
	mdPaper        *markdown.Theme
	mdThinkLight   *markdown.Theme
	mdThinkDark    *markdown.Theme
	mdThinkPaper   *markdown.Theme
	paperActive    bool
	winBG          string
	followupPick   string
	followupPickAt time.Time

	// Card favorites collection (persisted to card-favorites.json).
	favorites           []cardFavorite
	favoritesLoaded     bool
	favoritesOpen       bool
	favoritesQuery      string
	favoritesLastQuery  string
	favoritesFilter     string
	favoritesScroll     ui.ScrollState
	favoritesFocus      bool
	favoritesRemoving   string
	favoritesRemovingAt time.Time
	favoritesPulseID    string
	favoritesPulseAt    time.Time
	mdSrcCache          map[string]mdSrcEntry
	// revealSessions holds the live streaming reveal frontier per answer in
	// this window, so remounting a row never replays revealed words.
	revealSessions map[string]*revealSession
	// thinkRevealSessions holds the independent reveal frontier of each
	// streamed reasoning fragment, so reasoning never shares a queue with
	// the answer body.
	thinkRevealSessions map[string]*revealSession
	mdRefMapCache       map[string]mdRefMapEntry
	settingsOpen        bool
	settingsScroll      ui.ScrollState
	settingsRight       ui.ScrollState
	settingsTab         string // active settings section id
	// bootFrame is true until the first frame has been built; bootPaint is
	// true while that first frame is being built. Entry animations are
	// skipped for that frame so launch paints the UI at rest instead of
	// churning offscreen surfaces through a 60 fps entrance, which keeps
	// the startup memory peak low.
	bootFrame             bool
	bootPaint             bool
	settingsQuery         string // settings search keyword
	settingsSearchFocus   bool   // keep keyboard focus in the settings search field while typing
	settingsHighlight     string // setting row title to emphasize after jumping
	settingsLineIdx       int    // line-height preset index
	settingsSpaceIdx      int    // letter-spacing preset index
	settingsSpeedIdx      int    // read-aloud speed preset index
	settingsWidthIdx      int    // content width preset index
	settingsSendAnimIdx   int    // send-message animation preset index
	settingsOutputAnimIdx int    // streamed-reply output animation preset index
	sidebarOpen           bool
	// Responsive shell state: below collapseWidth the sidebar retracts on its
	// own (and comes back above expandWidth unless the user changed it);
	// mainW is the current conversation pane width for adaptive spacing.
	narrowLayout      bool
	sidebarAutoHidden bool
	mainW             float32
	// contentPaneW is the stable conversation-pane width the transcript and
	// composer lay out against while the sidebar animates. Keyboard-free
	// resize would otherwise reflow every message at every animation frame.
	contentPaneW float32
	sessScroll   ui.ScrollState // sidebar session list scroll position
	sessMoreAt   time.Time      // last lazy-load request (throttles retries)
	// Sliding selection indicators. The bounds measured during a frame feed
	// the spring target of the next frame, so the highlight glides between
	// rows instead of cross-fading in place.
	sessIndY     float32
	sessIndH     float32
	sessIndCur   float32
	sessIndVel   float32
	sessIndAlpha float32
	sessIndAt    time.Time
	sessIndInit  bool
	sessIndValid bool
	sessIndSnap  bool
	sessSelPrev  ui.Rect
	// Sidebar session-list windowing: only the entries near the viewport are
	// built each frame; full-height spacers keep the scroll range, the
	// scrollbar and the selection pill's content coordinates exact.
	sideEntries     []sideEntry
	sideSeen        map[string]struct{} // row keys present in the previous frame's data
	sideSeenNext    map[string]struct{} // scratch set swapped in at the end of each sidebar build
	sideHidden      bool                // the sidebar was not built last frame
	sideListH       float32             // measured viewport height of the session list
	sessScrollPrevY float32
	sideScrolling   bool
	// Session-switch enter pose tracking: new transcript nodes first show at
	// the offset/fade start, then the next build animates them home in
	// paint-only frames via AnimatePose.
	transcriptPoseID    string
	transcriptPoseArmed bool
	// Search/find jump: after the virtual list lands on the target message,
	// the transcript fades/rises home in paint-only spring frames so the
	// jump never reads as a hard cut.
	jumpPoseStage int
	settingsIndY  float32
	settingsIndH  float32
	settingsValid bool
	settingsSnap  bool
	settingsPrev  ui.Rect
	thinkOpen     map[string]bool
	thinkAll      map[string]bool
	thinkH        map[string]float32 // measured natural height of each thinking body
	copiedID      string
	confirmDelete string
	confirmLogout bool
	focusInput    bool
	inputKickAt   time.Time // last typing instant; drives the composer spring micro-bounce
	// Freshly sent user bubble: only this row plays the Messages-style
	// fly-in so session switches and history loads stay calm.
	sendAnimAt      time.Time
	sendAnimRow     int
	sendAnimSession string
	sendAnimDraft   bool    // send started in a draft chat that may get a server id mid-animation
	sendAnimKind    string  // animation style captured when the message was sent
	sendAnimSrc     saPoint // send button centre when the message was sent
	sendBubbleRect  ui.Rect // last measured user-bubble rect for the send overlay
	sendBtnRect     ui.Rect // last measured send-button rect (composer)
	sidebarAnimW    float32 // sidebar width measured during the last shell build
	sidebarMoving   bool    // sidebar is mid-slide: use a flat fill instead of live glass blur
	toneSel         string  // live dropdown value for Settings → 回答语气
	settingsTheme   int     // 0 system, 1 light, 2 dark
	settingsLang    int     // 0 中文, 1 English
	settingsStartup int     // 0 new chat, 1 last page
	accentID        string  // current theme accent id (also read by markdown paint callbacks)

	// Settings → Appearance popovers, local font catalogue and About updates.
	accentPopOpen      bool
	accentPopKey       string
	accentPopRect      ui.Rect
	accentHex          string
	accentHexErr       bool
	accentScroll       ui.ScrollState
	fontMenuOpen       string // "", "ui", "ui-weight", "code", "code-weight"
	fontMenuKey        string // stays set through the close animation
	fontMenuRect       ui.Rect
	fontQuery          string
	fontScroll         ui.ScrollState
	fontFocus          bool
	fontsLoaded        bool
	fonts              []ui.FontFamily
	updatesOpen        bool
	updateDotDismissed string // release version whose sidebar/About dot was dismissed
	updatesRange       string // "all", "5", "3"
	updatesRangeIdx    int
	updatesScroll      ui.ScrollState
	updatesShown       int             // versions lazily built so far
	updatesExpanded    map[string]bool // version -> show every item
	redrawPending      atomic.Bool

	// Live generation stats (ShowStats): smoothed animated numbers per message.
	statAnim    map[string]*statAnimState
	statTokens  map[string]statTokenCache
	genStats    map[string]model.GenerationStat
	statStart   map[string]time.Time
	statsTickAt time.Time

	// Answer version pager: which regenerated version each message shows,
	// how many versions existed when it was last rendered (a new version
	// snaps the pager back to the newest answer), and which way the last
	// switch moved so the crossfade slides in the matching direction.
	answerVer      map[string]int
	answerVerTotal map[string]int
	answerVerDir   map[string]int
	// verFades tracks an in-flight sequential fade between answer versions:
	// the old page fades out first, then the new page fades in.
	verFades   map[string]*versionFade
	verFadeSeq int
	// verHoldMsg names the message whose older version is being viewed.
	// While set, the transcript holds its exact place: it does not follow
	// the end and does not re-align to the bottom when the older answer is
	// shorter, so switching versions never moves the content.
	verHoldMsg string

	// Session activity orb: the ring tint eases from its previous colour to
	// the new phase's colour instead of snapping when the turn moves from
	// thinking to writing to code.
	actTintFrom ui.Color
	actTintTo   ui.Color
	actTintAt   time.Time
	actTintSet  bool

	// Settings → Data management: live server state for the privacy toggle,
	// the shared-link manager and history export.
	svcs            ui.Services // captured during frame builds for opening URLs later
	dataOptLoaded   bool
	dataOptLoading  bool
	dataOptBusy     bool
	dataOptValue    bool
	dataOptErr      bool
	dataNeedInit    bool
	shares          []transport.ShareLinkItem
	sharesOpen      bool
	sharesLoading   bool
	sharesLoaded    bool
	sharesErr       bool
	sharesSeq       int
	shareListScroll ui.ScrollState
	shareConfirm    string
	shareDeleting   string
	// Settings → Account → 登录设备管理: signed-in devices listed by the
	// server, the row awaiting a sign-out confirmation, and the queue of
	// revokes processed one after another like the web client.
	devices          []transport.LoginDevice
	devicesOpen      bool
	devicesLoading   bool
	devicesLoaded    bool
	devicesErr       bool
	devicesSeq       int
	deviceQueueGen   int
	deviceListScroll ui.ScrollState
	deviceConfirm    string
	deviceQueue      []string
	deviceBusy       bool
	exportInfo       transport.ExportInfo
	exportLoaded     bool
	exportLoading    bool
	exportBusy       bool
	exportErr        bool
	exportGen        int
	exportPoll       bool

	// Session row "..." menu, inline rename and delete confirmation.
	menuSession     string
	menuAnimSession string // keeps menu contents mounted through the exit animation
	menuRect        ui.Rect
	renameID        string
	renameText      string
	renameFocus     bool
	deleteTarget    string
	deleteTitle     string
	deleteBatch     []string // multi-select delete confirmation targets

	// Sidebar multi-select mode.
	selectMode bool
	selectIDs  map[string]bool

	// Full-text conversation search modal.
	searchOpen     bool
	searchQuery    string
	searchLast     string
	searchLoading  bool
	searchError    string
	searchResults  []transport.SearchItem
	searchSeq      int
	searchFocus    bool
	searchKickAt   time.Time // last search keystroke; drives the field spring micro-bounce
	searchScroll   ui.ScrollState
	pendingJumpMsg string
	flashMsgID     string
	flashToken     int

	// In-conversation find (⌘F): matches across the current transcript,
	// clicking a result jumps to and briefly highlights that message.
	findOpen        bool
	findQuery       string
	findLast        string
	findLastSession string
	findLastCount   int
	findFocus       bool
	findMatches     []chatFindMatch
	findIdx         int
	findListHidden  bool
	findScroll      ui.ScrollState
	findFlashToken  int

	// Batch export (Markdown / JSON / PDF) sheet.
	batchExportOpen   bool
	batchExportIDs    []string
	batchExportBusy   bool
	batchExportFormat string
	batchExportErr    string
	batchExportPath   string
	batchExportScroll ui.ScrollState
	batchExportStatus string

	// Mini always-on-top reader mode (same window morphs between the full
	// chat and the compact 420×620 reader).
	miniMode        bool
	miniPinned      bool
	miniTransition  bool // lightweight shell while the window frame morphs
	miniMorphGen    atomic.Int64
	morphing        atomic.Bool
	mainWinBounds   mygo.Rectangle
	miniList        ui.ListState
	miniListSession string
	miniFocus       bool
	miniNotice      string

	// Settings → 快捷键: recording state, overview sheet and global hotkey.
	keysEditID             string
	keysEditFocus          bool
	keysEditErr            string
	keysCapture            string
	keysScroll             ui.ScrollState
	shortcutOverviewOpen   bool
	shortcutOverviewScroll ui.ScrollState
	globalReg              string
	globalShortcutErr      string

	// Software update check / download.
	updateChecking         bool
	updateCheckedAt        time.Time
	updateRelease          *updateInfo
	updateErr              string
	updateCurrent          bool
	updateApplying         bool
	updateStage            string
	updateNotesOpen        bool
	updateNotesScroll      ui.ScrollState
	updateDownloadProgress float64
	updateDownloadSpeed    float64
	updateDownloadedBytes  int64
	updateTotalBytes       int64
	updateDownloadErr      string
	// Background update job: state shared with the download/install
	// goroutine. updateJob survives closing the update sheet and the main
	// window; updateReady means the new bundle is installed and only needs
	// a relaunch.
	updateJob              *updateJob
	updateReady            bool
	updateRestarting       bool
	updateHiddenByClose    bool
	appQuitting            bool
	winVisible             atomic.Bool
	updateCheckInFlight    atomic.Bool
	updateDownloadInFlight atomic.Bool

	// Message actions & overlays (UI thread).
	usageOpenID string
	usageMsg    model.Message
	usageScroll ui.ScrollState
	fbPending   map[string]string    // message ID -> feedback awaiting server
	fbAt        map[string]time.Time // when the pending feedback was sent
	shareBusy   string
	shareCopied string
	toastMsg    string
	toastAt     time.Time
	toastToken  int

	// Server read-aloud (TTS) state. ttsMu guards readState, which goroutines
	// touch when the stream ends or fails.
	ttsMu          sync.Mutex
	tts            readState
	readScroll     ui.ScrollState
	readSegY       map[int]float32
	readActiveSeg  int
	readActiveTok  int
	readActiveFrac float32
	readSegMsg     string
	readTickAt     time.Time
	readSegCache   map[string]readSegCacheEntry
	readMonotonic  float32 // ever-increasing progress within one read, immune to total-length shifts
	readSmooth     float64 // predicted source-time position (seconds) that keeps the highlight on the voice
	readSmoothAt   time.Time
	readLastAudio  float64 // last observed audio position in seconds
	readSpeed      float64 // playback rate used for the active read
	readWeightRate float64 // spoken weight per second, calibrated from completed reads (0 → 4.3)
	readCalibMsg   string  // message whose completed read already calibrated readWeightRate
	readThinkID    string
	readThinkWasOp bool
	readDemoMsg    string
	readDemoAt     time.Time
	voices         []transport.VoiceInfo
	voicesLoaded   bool
	voicesLoading  bool
	voicesAt       time.Time
	voiceDefaultID string
	voiceMenuOpen  bool
	voiceMenuKey   string
	voiceMenuRect  ui.Rect

	// Per-session composer drafts (text + pending attachments).
	drafts       map[string]*draftState
	draftSession string
	draftLoaded  bool

	// Local usage ledger shown in Settings → Account.
	usageDays     []model.UsageDay
	usageOpenDays map[string]bool
	usageLoadedAt time.Time

	// Favicon cache for web-search results.
	siteIconMu sync.Mutex
	siteIcons  map[string]*siteIconEntry

	// Idle hidden-WebView recycling prevents long-running WebKit JSC heap
	// growth from crashing the app.
	bridgeLastRecycle time.Time
	lastPruneAt       time.Time
	lastScavengeAt    time.Time
	scavengeGap       time.Duration

	// Right-side search results panel.
	panelOpen     bool
	panelItems    []model.SearchResult
	panelRefs     map[string]int
	panelFocusURL string
	panelScroll   ui.ScrollState
	panelSeq      int // bumped on every open so result rows replay their stagger

	// Composer attachments and inline user-message editing.
	attachments []*attachment
	attachSeq   int
	// pendingSend / pendingMiniSend remember that the user pressed send while
	// an attachment was still finishing its upload; the send fires as soon as
	// every attachment is ready instead of showing a blocking toast.
	pendingSend     bool
	pendingMiniSend bool
	editID          string
	editText        string
	editFocus       bool
	previews        map[string]ui.ImageSource
	editPreviews    map[string]ui.ImageSource
	// History image loading: every render miss queues one serialized fetch
	// through the logged-in page's own network stack. Serializing protects
	// WebKit and keeps memory flat when a conversation has many pictures.
	imgLoading  map[string]bool
	imgTries    map[string]int
	imgFailedAt map[string]time.Time
	imgQueueMu  sync.Mutex
	imgQueue    []model.FileInfo
	imgWorking  bool

	// Settings → 记忆: library editor state.
	memNewOpen      bool
	memNewText      string
	memNewFocus     bool
	memEditID       string
	memEditText     string
	memEditFocus    bool
	memListEdit     bool
	memErr          string
	memConfirmClear bool

	// Composer @-mention and /-command panels.
	mentionOpen         bool
	mentionQuery        string
	mentionAnchor       int
	mentionCaret        int
	mentionIdx          int
	mentionRefs         []model.RefSession
	composerChips       []composerChip
	composerCardRect    ui.Rect
	composerPanelKind   string // "mention" | "slash", kept through the close animation
	composerPanelScroll ui.ScrollState
	slashOpen           bool
	slashQuery          string
	slashAnchor         int
	slashCaret          int
	slashIdx            int
	pendingEdit         composerEdit
	triggerSuppress     string
	triggerDismiss      bool
	triggerDismissStart int
	shortcutEditOpen    bool
	shortcutOrig        string
	shortcutName        string
	shortcutTitle       string
	shortcutBody        string
	shortcutNew         bool
	shortcutFocus       bool
	shortcutErr         string
	shortcutDel         string
	panelScrollSC       ui.ScrollState

	// Temporary full-window viewer (memory only): images, diagrams and charts
	// share one zoomable, pannable overlay. Nothing is written to disk.
	lightboxOpen      bool
	lightboxKey       string
	lightboxSrc       ui.ImageSource
	lightboxKind      string // "image" (incl. diagrams) or "chart"
	lightboxChart     *chartSpec
	lightboxChartType string
	lightboxMermSrc   string
	lightboxMermDark  bool
	lightboxMenu      bool
	lightboxLegendOff map[int]bool
	lightboxZoom      float32
	lightboxPanX      float32
	lightboxPanY      float32
	lightboxDragOn    bool
	lightboxDragMoved bool
	lightboxDragX     float32
	lightboxDragY     float32

	// Right-side message navigator.
	navHover   bool
	navWasOpen bool
	navScroll  ui.ScrollState

	// Composer tone preset dropdown.

	// mdRefMsg is the message whose citations the markdown callbacks resolve;
	// mdCtx is the view context of the current frame for opening links.
	mdRefMsg model.Message
	mdCtx    *ui.Context

	// Avatar cache (memory only, never persisted or logged).
	avatarMu       sync.Mutex
	avatarKey      string
	avatarSrc      ui.ImageSource
	avatarLoading  bool
	avatarFailedAt time.Time

	// Throttles automatic repaint after a recovered render panic.
	recoverMu   sync.Mutex
	lastRecover time.Time
	// perfRec is set only while the -perf frame-time harness runs.
	perfRec *perfRecorder
	// suppressLoginPrompt keeps the login window hidden during the perf
	// harness so a popup cannot steal focus mid-measurement.
	suppressLoginPrompt bool
	// perfMode skips the bridge WebView and background auth probe entirely
	// so the frame-time harness measures only the native UI.
	perfMode bool

	// Login/bridge state shared with watcher goroutines. The bridge page is a
	// WebView embedded in the single main window, not a second window.
	lmu            sync.Mutex
	createMu       sync.Mutex
	loginWeb       *mygo.WebView
	loginRequested bool
	loginSkipped   bool
	loginAuthed    bool
	bridgeReady    bool
	bridgeOnShell  bool
	watcherGen     int
	loginStarted   time.Time
	// verifyOpen shows the in-app safety verification pane (captcha page).
	verifyOpen bool
	// verifyAutoArmed / verifyPrompting coordinate the automatic verification
	// pane opening on a new server refusal (protected by lmu).
	verifyAutoArmed bool
	verifyPrompting bool
	verifyGen       int
	// Risk-control captcha modal (Shumei widget in its own sandboxed WebView).
	capMu        sync.Mutex
	capOpen      bool
	capGen       int
	capChallenge transport.Challenge
	capDoc       string
	capBg        string
	capWeb       *mygo.WebView
	capCreating  bool
	capErr       string
	capStatus    string
	capToken     string
	// bridgeSilentReauth is set while a recycled bridge page signs back in:
	// the account is already authenticated, so the probe only confirms the
	// page is ready and skips the session/history resync (which would redraw
	// the interface right after an idle recycle).
	bridgeSilentReauth bool

	// Diagnostics (no secrets): timestamps and counters used for the stage 1
	// evidence report.
	diagMu      sync.Mutex
	diagEvents  []diagEvent
	loginAt     time.Time
	lastProbeAt time.Time
}

type diagEvent struct {
	At   time.Time
	Kind string
	Note string
}

func (a *App) diag(kind, note string) {
	log.Printf("[diag] %s | %s", kind, note)
	a.diagMu.Lock()
	if len(a.diagEvents) < 400 {
		a.diagEvents = append(a.diagEvents, diagEvent{At: time.Now(), Kind: kind, Note: note})
	}
	a.diagMu.Unlock()
}

// DataDir returns DeepMac's local application-support directory.
func DataDir() string {
	if d := os.Getenv("DEEPMAC_HOME"); d != "" {
		return d
	}
	base, err := os.UserConfigDir()
	if err != nil || base == "" {
		base = os.TempDir()
	}
	return filepath.Join(base, "DeepMac")
}

// NewApp constructs the app, opens the local cache and wires the state layer.
// It does not create windows yet; call Start inside mygo.App.WhenReady.
func NewApp() (*App, error) {
	dir := DataDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	st, err := store.Open(filepath.Join(dir, "cache.db"))
	if err != nil {
		return nil, err
	}
	br := transport.NewBridge()
	svc := service.New(st, br)
	a := &App{
		store:              st,
		svc:                svc,
		bridge:             br,
		thinkOpen:          map[string]bool{},
		thinkAll:           map[string]bool{},
		thinkH:             map[string]float32{},
		readSegY:           map[int]float32{},
		readActiveSeg:      -1,
		readSegCache:       map[string]readSegCacheEntry{},
		statAnim:           map[string]*statAnimState{},
		statTokens:         map[string]statTokenCache{},
		statStart:          map[string]time.Time{},
		sidebarOpen:        true,
		fbPending:          map[string]string{},
		fbAt:               map[string]time.Time{},
		previews:           map[string]ui.ImageSource{},
		editPreviews:       map[string]ui.ImageSource{},
		imgLoading:         map[string]bool{},
		imgTries:           map[string]int{},
		imgFailedAt:        map[string]time.Time{},
		panelRefs:          map[string]int{},
		mdSrcCache:         map[string]mdSrcEntry{},
		mdRefMapCache:      map[string]mdRefMapEntry{},
		settingsTab:        "account",
		updateDotDismissed: st.GetMeta("update_dot_dismissed"),
		bootFrame:          true,
		rend:               newRendererRuntime(dir),
		drafts:             map[string]*draftState{},
		usageOpenDays:      map[string]bool{},
		siteIcons:          map[string]*siteIconEntry{},
	}
	a.genStats = map[string]model.GenerationStat{}
	if stats, err := st.LoadGenerationStats(); err == nil {
		for id, g := range stats {
			// Ignore samples written by the old inflated-speed calculation
			// (total prompt+output tokens divided by stream time).
			if g.Speed > 400 || g.Elapsed <= 0 {
				continue
			}
			a.genStats[id] = g
			a.statAnim[id] = &statAnimState{
				tokens: float32(g.Tokens), speed: float32(g.Speed), elapsed: float32(g.Elapsed),
				hasRate: true, finalSpeed: g.Speed, finalElapsed: g.Elapsed, rateEMA: g.Speed, saved: true,
			}
		}
	}
	a.rend.app = a
	go a.rend.mermaidWorker()
	a.themes[0] = makeTheme(false)
	a.themes[1] = makeTheme(true)
	a.pals[0] = lightPalette()
	a.pals[1] = darkPalette()
	a.themes[2] = makeThemeFromPalette(paperPalette())
	a.pals[2] = paperPalette()
	initMarkdownOptions(&a.md)
	initMarkdownOptions(&a.mdThink)
	a.md.CodeBlock = func(c *ui.Context, b *markdown.CodeBlockView) { deepmacCodeBlock(c, b, true) }
	a.mdThink.CodeBlock = func(c *ui.Context, b *markdown.CodeBlockView) { deepmacCodeBlock(c, b, false) }
	a.registerRendererCode()
	a.svc.SetRendererPromptProvider(a.currentRendererPrompt)
	// Rebuild typography-derived markdown themes on first frame.
	a.mdTypeKey = "\x00"
	a.syncSettingsIndices(svc.Settings())
	switch svc.Settings().Theme {
	case model.ThemeLight:
		a.settingsTheme = 1
	case model.ThemeDark:
		a.settingsTheme = 2
	case model.ThemeHand:
		a.settingsTheme = 3
	default:
		a.settingsTheme = 0
	}
	return a, nil
}

// Start creates the main window and kicks off the login/bridge window and the
// silent cached-state verification. It must run inside WhenReady.
// updateDotVisible reports whether the unread update hint should be shown on
// the sidebar gear and About tab. Dismissing it stores the current release
// version, so a newer release brings the hint back.
func (a *App) updateDotVisible() bool {
	return a.updateRelease != nil && a.updateDotDismissed != a.updateRelease.Version
}

// markUpdateDotDismissed clears the update hint for the offered release
// without forcing a redraw (callers redraw themselves).
func (a *App) markUpdateDotDismissed() {
	if a.updateRelease == nil {
		return
	}
	v := a.updateRelease.Version
	if a.updateDotDismissed == v {
		return
	}
	a.updateDotDismissed = v
	if a.store != nil {
		_ = a.store.SetMeta("update_dot_dismissed", v)
	}
}

func (a *App) Start() {
	a.cleanupUpdateArtifacts()
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:                "DeepMac",
		Width:                1120,
		Height:               780,
		MinWidth:             780,
		MinHeight:            560,
		TitleBarStyle:        mygo.TitleBarHidden,
		TrafficLightPosition: &mygo.Point{X: 14, Y: 14},
		BackgroundColor:      "light-dark(#ffffff, #0b0b0d)",
		StateKey:             "deepmac-main",
		Content:              ui.View(a.view),
	})
	a.win = win
	current = a
	a.setupUpdateWindowHooks()
	a.svc.SetOnChange(func() {
		// While the window is morphing into/out of the mini reader, the
		// native resize already drives a frame at display refresh rate; skip
		// stream-driven rebuilds so token bursts never collide with it.
		if a.morphing.Load() {
			return
		}
		// Coalesce token bursts into at most one view rebuild per ~6 ms so
		// fast streams never queue redundant frames on the main thread.
		if a.redrawPending.Swap(true) {
			return
		}
		time.AfterFunc(6*time.Millisecond, func() {
			a.redrawPending.Store(false)
			if a.morphing.Load() {
				return
			}
			if w := a.win; w != nil && !w.IsDestroyed() {
				w.Update(func() {})
			}
		})
	})
	i18n.SetEnglish(a.svc.Settings().Language == "en")
	a.miniPinned = true
	a.applyShortcuts(false)
	a.wireFileDrop(win)
	win.Focus()
	if !a.perfMode {
		time.AfterFunc(1800*time.Millisecond, func() { a.checkUpdates(false) })
	}
	// Give back transient startup/stream heap even while no frames are being
	// built (an idle window does not rebuild on its own).
	go a.idleReclaimLoop()

	if a.perfMode {
		// Offline frame-time harness: no WebKit, no network, only the cached
		// conversation and local synthetic stream.
		return
	}
	// Background: create the embedded WebKit page inside this same window;
	// it is painted as the login screen while needed, and stays hidden (but
	// alive, keeping its session) as the in-page BridgeTransport host once
	// the native chat is showing. The native UI is already on screen.
	go a.ensureBridgeView()
	// Auth is probed by watchLogin as soon as the embedded page reports its
	// local token state. Starting an unconditional /users/current check here
	// raced the page load and flashed a false "network unavailable" banner
	// even when the cached login was healthy; MarkAuthenticated() syncs the
	// session list and history once the probe succeeds.
}

var current *App

// scheduleRecoveredRedraw repaints once after a recovered render panic,
// throttled so a persistent bug cannot spin the main thread.
func (a *App) scheduleRecoveredRedraw() {
	now := time.Now()
	a.recoverMu.Lock()
	if !a.lastRecover.IsZero() && now.Sub(a.lastRecover) < 600*time.Millisecond {
		a.recoverMu.Unlock()
		return
	}
	a.lastRecover = now
	a.recoverMu.Unlock()
	time.AfterFunc(220*time.Millisecond, func() {
		if w := a.win; w != nil && !w.IsDestroyed() {
			w.Update(func() {})
		}
	})
}

// Window returns the main native window (nil before Start).
func (a *App) Window() *mygo.Window { return a.win }

// FocusExisting brings the running instance's window to the front. It is the
// OnSecondInstance callback installed by main.
func FocusExisting() {
	if current != nil && current.win != nil && !current.win.IsDestroyed() {
		current.win.Show()
		current.win.Focus()
	}
}

func (a *App) redraw() {
	if w := a.win; w != nil && !w.IsDestroyed() {
		w.Update(func() {})
	}
}

// resetInputFocus schedules the composer to take keyboard focus next frame.
func (a *App) resetInputFocus() {
	a.focusInput = true
	a.redraw()
}

// markSendAnimation records the newest user row so renderUser can give that
// one bubble the Messages-style send entrance. It is cleared naturally by the
// short freshness window, so switching conversations or scrolling a row back
// into view never replays it.
func (a *App) markSendAnimation(snap service.Snapshot) {
	for i := len(snap.Messages) - 1; i >= 0; i-- {
		if snap.Messages[i].Role == model.RoleUser {
			a.sendAnimAt = time.Now()
			a.sendAnimRow = i
			a.sendAnimSession = snap.CurrentID
			a.sendAnimDraft = snap.CurrentID == ""
			a.sendAnimKind = resolveSendAnim(a.svc.Settings().SendAnim)
			a.sendAnimSrc = saPoint{}
			if c, ok := a.sendButtonCenter(); ok {
				a.sendAnimSrc = c
			}
			a.sendBubbleRect = ui.Rect{}
			return
		}
	}
	a.sendAnimAt = time.Time{}
}

// submit sends text (plus any ready attachments) if allowed and clears the
// composer draft and attachment queue on success.
func (a *App) submit(text string) bool {
	text = strings.TrimSpace(text)
	visible := strings.TrimSpace(model.StripToneBlocks(text))
	chipPrompt := a.composerChipPrompt()
	atts, ok := a.readyAttachments()
	if !ok {
		if a.hasUploadingAttachment() {
			// Finish the upload in the background and send automatically;
			// a fast send right after pasting an image feels instant.
			a.pendingSend = true
			a.pendingMiniSend = false
			return false
		}
		a.showToast(T("附件仍在上传或上传失败，请稍候再发送"))
		return false
	}
	if visible == "" && chipPrompt == "" && len(atts) == 0 {
		return false
	}
	// A referenced conversation still being read would silently be dropped from
	// the request; wait for it to finish first.
	for _, ref := range a.mentionRefs {
		if strings.TrimSpace(ref.Text) == "" {
			a.showToast(T("引用会话仍在读取中，请稍候再发送"))
			return false
		}
	}
	// Chips chosen with "/" contribute their instructions ahead of the text.
	// "/" command bodies travel inside a tagged template block with a hidden
	// policy note, so the model still follows them as instructions while the
	// memory protocol knows they are not facts about the user.
	combined := text
	if chipPrompt != "" {
		combined = model.WithShortcutPrompt(model.ShortcutPromptBlock(chipPrompt), combined)
	}
	// Attach the excerpts of the conversations referenced by @ chips.
	sendText := combined
	if refs := a.activeMentionRefs(); len(refs) > 0 {
		if block := model.RefBlock(refs); block != "" {
			sendText = model.WithHiddenBlocks(block, combined)
		}
	}
	if a.svc.SendWithAttachments(sendText, atts) {
		a.markSendAnimation(a.svc.Snapshot())
		a.mentionRefs = nil
		a.composerChips = nil
		a.mentionOpen = false
		a.slashOpen = false
		if len(atts) > 0 {
			for _, att := range a.attachments {
				if att.Preview != nil && att.FileID != "" {
					a.previews[att.FileID] = att.Preview
				}
			}
			a.attachments = nil
		}
		a.input = ""
		a.histIndex = -1
		a.histDraft = ""
		a.histSession = ""
		a.saveDraft(a.draftSession)
		// Sending always brings the newest message into view: restart the list
		// follow state and glide to the bottom even if the user had scrolled up.
		// Only the ListState drives the transcript: a ScrollState.ScrollTo on a
		// List fights its row anchoring and pulls the view back to the old offset.
		a.verHoldMsg = ""
		a.list.HoldTail = false
		a.list.FollowEnd = true
		a.list.ScrollToEndAnimated()
		return true
	}
	return false
}

func (a *App) settingsShowThink() bool {
	return a.svc.Settings().ShowThink
}

// CaptureLogin captures the bridge/login WebView contents as PNG.
func (a *App) CaptureLogin() ([]byte, error) {
	a.lmu.Lock()
	web := a.loginWeb
	a.lmu.Unlock()
	if web == nil {
		return nil, fmt.Errorf("login window not ready")
	}
	return web.CapturePage()
}

// Shutdown closes the bridge page and the cache. Called after the mygo event
// loop returns.
func (a *App) Shutdown() {
	a.lmu.Lock()
	web := a.loginWeb
	a.loginWeb = nil
	a.lmu.Unlock()
	a.stopRead()
	a.svc.CancelMemoryAnalysis()
	resetShellRuns()
	a.clearLightbox()
	a.destroyCaptchaWeb()
	if a.rend != nil {
		a.rend.shutdown()
	}
	// Release per-message UI caches so a long session does not retain
	// token samples, highlight segments and markdown rewrites at exit.
	a.statAnim = map[string]*statAnimState{}
	a.statTokens = map[string]statTokenCache{}
	a.statStart = map[string]time.Time{}
	a.readSegCache = map[string]readSegCacheEntry{}
	a.mdSrcCache = map[string]mdSrcEntry{}
	a.mdRefMapCache = map[string]mdRefMapEntry{}
	a.thinkH = map[string]float32{}
	a.previews = map[string]ui.ImageSource{}
	a.editPreviews = map[string]ui.ImageSource{}
	a.imgLoading = map[string]bool{}
	a.imgTries = map[string]int{}
	a.imgFailedAt = map[string]time.Time{}
	if a.miniMode {
		if w := a.win; w != nil && !w.IsDestroyed() {
			if a.mainWinBounds.Width > 0 && a.mainWinBounds.Height > 0 {
				w.SetMinimumSize(780, 560)
				w.SetBounds(a.mainWinBounds)
			}
			w.SetAlwaysOnTop(false)
		}
		a.miniMode = false
	}
	if a.globalReg != "" {
		mygo.GlobalShortcut.Unregister(a.globalReg)
		a.globalReg = ""
	}
	if web != nil && !web.IsDestroyed() {
		web.Destroy()
	}
	if a.store != nil {
		_ = a.store.Close()
	}
}

// OverrideLanguageDev switches the persisted interface language (dev preview flag).
func (a *App) OverrideLanguageDev(lang string) {
	a.svc.PatchSettings(func(s *model.Settings) {
		if lang == "en" {
			s.Language = "en"
		} else {
			s.Language = ""
		}
	})
	a.applyUILanguage(a.svc.Settings())
	a.redraw()
}

// OverrideThemeDev switches the persisted appearance (dev preview flag).
func (a *App) OverrideThemeDev(mode string) {
	a.svc.PatchSettings(func(s *model.Settings) { s.Theme = model.ThemeMode(mode) })
	a.redraw()
}

// SetWindowSizeDev resizes the main window to the given content size for
// responsive visual checks (dev preview flag).
func (a *App) SetWindowSizeDev(w, h int) {
	if a.win == nil || w <= 0 || h <= 0 {
		return
	}
	r := a.win.ContentBounds()
	a.win.SetContentBounds(mygo.Rectangle{X: r.X, Y: r.Y, Width: w, Height: h})
	a.redraw()
}

// NewChatDev opens the empty composer state (dev preview flag).
func (a *App) NewChatDev() {
	a.svc.NewChat()
	a.redraw()
}

// SetSidebarOpenDev sets the sidebar state at launch (dev preview flag).
func (a *App) SetSidebarOpenDev(open bool) {
	a.sidebarOpen = open
	a.redraw()
}

// SetSuppressLoginPromptDev keeps the login pane out of the way during perf
// runs so the native chat is what gets sampled.
func (a *App) SetSuppressLoginPromptDev(v bool) {
	a.suppressLoginPrompt = v
}

// SetSkipLoginDev starts directly on the native chat UI (dev preview only),
// as if the user had chosen "稍后进入" on the login pane.
func (a *App) SetSkipLoginDev(v bool) {
	a.lmu.Lock()
	a.loginSkipped = v
	a.loginRequested = false
	a.lmu.Unlock()
	if v {
		a.redraw()
	}
}

// SkipLoginDev is the exported preview hook for the "稍后进入" action.
func (a *App) SkipLoginDev() { a.skipLogin() }

// SetPerfModeDev makes Start build only the native UI (no WebKit/bridge),
// which the offline frame-time harness uses. Must be called before Start.
func (a *App) SetPerfModeDev(v bool) {
	a.perfMode = v
	if v {
		a.suppressLoginPrompt = true
	}
}

// OpenSettingsDev opens the settings panel at launch (dev preview flag).
func (a *App) OpenSettingsDev() {
	a.openSettings()
	a.redraw()
}

// OpenFavoritesDev opens the card favorites dialog at launch (dev preview flag).
func (a *App) OpenFavoritesDev() {
	a.openFavorites()
}

// SettingsPopDev opens one of the appearance popovers or the updates sheet
// at launch (dev preview flag).
func (a *App) SettingsPopDev(kind string) {
	switch kind {
	case "accent":
		a.accentPopOpen = true
		a.accentPopKey = "accent"
		if hex, ok := model.NormalizeAccentHex(a.svc.Settings().Accent); ok {
			a.accentHex = hex
		} else {
			a.accentHex = uiColorHex(accentFor(a.svc.Settings().Accent, false))
		}
	case "font":
		a.fontMenuOpen, a.fontMenuKey = "ui", "ui"
		a.fontFocus = true
	case "weight":
		a.fontMenuOpen, a.fontMenuKey = "ui-weight", "ui-weight"
	case "codeweight":
		a.fontMenuOpen, a.fontMenuKey = "code-weight", "code-weight"
	case "updates":
		a.updatesOpen = true
		a.updatesRange = "all"
		a.updatesRangeIdx = 0
		a.resetUpdatesSheet()
	}
	a.redraw()
}

// OpenSearchPanelDev opens the right-hand web-search results panel for the
// latest assistant message that has search results (dev preview flag).
func (a *App) OpenSearchPanelDev() {
	snap := a.svc.Snapshot()
	for i := len(snap.Messages) - 1; i >= 0; i-- {
		m := snap.Messages[i]
		if m.Role == model.RoleAssistant && len(allSearchResults(m)) > 0 {
			a.openMsgSearchPanel(m)
			return
		}
	}
}

// OpenVoiceMenuDev opens Settings → Voice with the floating voice popover
// expanded (dev preview flag).
func (a *App) OpenVoiceMenuDev() {
	a.openSettings()
	a.settingsTab = "voice"
	a.voiceMenuOpen = true
	a.voiceMenuKey = "voice"
	a.loadVoices()
	a.redraw()
}

// StartReadDemoDev simulates read-aloud progress for offline previews of the
// word-by-word highlight (dev preview flag).
func (a *App) StartReadDemoDev() {
	snap := a.svc.Snapshot()
	for i := len(snap.Messages) - 1; i >= 0; i-- {
		m := snap.Messages[i]
		if m.Role == model.RoleAssistant && strings.TrimSpace(m.Text()) != "" {
			a.readDemoMsg = m.ID
			a.readDemoAt = time.Now()
			a.readSegMsg = ""
			a.readActiveSeg = -1
			a.list.FollowEnd = false
			a.list.ScrollIntoView(i)
			a.redraw()
			return
		}
	}
}

// SettingsQueryDev prefills the settings search box (dev preview flag).
func (a *App) SettingsQueryDev(query string) {
	a.settingsQuery = query
	a.redraw()
}

// SettingsTabDev selects a settings section (dev preview flag).
func (a *App) SettingsTabDev(tab string) {
	a.settingsTab = tab
	if tab == "data" {
		a.dataNeedInit = true
	}
	a.redraw()
}

// ComposerPanelDev opens a composer overlay or seeds shortcut chips so the
// @ and / panels and the chip row can be previewed offline (dev preview flag).
func (a *App) ComposerPanelDev(kind string) {
	switch kind {
	case "mention":
		a.queueComposerEdit(0, 0, "@")
	case "slash":
		a.queueComposerEdit(0, 0, "/")
	case "chips":
		for _, sc := range a.svc.Shortcuts() {
			a.composerChips = append(a.composerChips, composerChip{
				Name: sc.Name, Title: sc.Title, Body: sc.Body, Icon: shortcutIcon(sc),
			})
		}
		a.queueComposerEdit(0, 0, T("帮我看看这段代码"))
	case "tags":
		if scs := a.svc.Shortcuts(); len(scs) > 0 {
			sc := scs[0]
			a.composerChips = append(a.composerChips, composerChip{
				Name: sc.Name, Title: sc.Title, Body: sc.Body, Icon: shortcutIcon(sc),
			})
		}
		title := T("示例会话")
		text := T("这是一段被引用的会话内容")
		for _, s := range a.svc.Snapshot().Sessions {
			if !s.Draft && s.ID != "" {
				title = s.DisplayTitle()
				if ref, ok := a.svc.SessionRef(s.ID); ok && strings.TrimSpace(ref.Text) != "" {
					text = ref.Text
				}
				break
			}
		}
		a.mentionRefs = append(a.mentionRefs, model.RefSession{Title: title, Text: text})
		a.queueComposerEdit(0, 0, T("结合引用的会话帮我梳理一下"))
	}
}

// SelectSessionDev selects a cached session before Start (dev preview flag).
// PlaySendAnimDev replays a send animation on the newest user bubble for
// offline visual verification of the five send styles.
// OpenMiniDev opens the mini reader window for visual previews.
func (a *App) OpenMiniDev() { a.toggleMiniMode() }

func (a *App) PlaySendAnimDev(style string) {
	snap := a.svc.Snapshot()
	for i := len(snap.Messages) - 1; i >= 0; i-- {
		if snap.Messages[i].Role == model.RoleUser {
			a.sendAnimAt = time.Now()
			a.sendAnimRow = i
			a.sendAnimSession = snap.CurrentID
			a.sendAnimDraft = snap.CurrentID == ""
			a.sendAnimKind = resolveSendAnim(style)
			a.sendAnimSrc = saPoint{}
			if c, ok := a.sendButtonCenter(); ok {
				a.sendAnimSrc = c
			}
			a.sendBubbleRect = ui.Rect{}
			a.redraw()
			return
		}
	}
}

func (a *App) SelectSessionDev(id string) {
	a.svc.SelectSession(id)
}

// SetAnswerVersionDev moves every multi-version answer to pager index idx
// (-1 = newest) for layout and action-bar previews (dev preview flag).
func (a *App) SetAnswerVersionDev(idx int) {
	snap := a.svc.Snapshot()
	for _, m := range snap.Messages {
		n := len(answerVersions(m))
		if n < 2 {
			continue
		}
		sel := idx
		if sel < 0 || sel >= n {
			sel = n - 1
		}
		if a.answerVer == nil {
			a.answerVer = map[string]int{}
		}
		if a.answerVerTotal == nil {
			a.answerVerTotal = map[string]int{}
		}
		a.answerVer[m.ID] = sel
		a.answerVerTotal[m.ID] = n
	}
	a.redraw()
}

// EnterSelectModeDev opens sidebar multi-select before the UI starts (dev preview).
func (a *App) EnterSelectModeDev(seed string) {
	a.selectMode = true
	a.selectIDs = map[string]bool{}
	if seed != "" {
		a.selectIDs[seed] = true
	}
}

// OpenUsageDev opens the usage modal for the latest assistant message that has
// usage data (dev preview flag).
func (a *App) OpenUsageDev() {
	snap := a.svc.Snapshot()
	for i := len(snap.Messages) - 1; i >= 0; i-- {
		m := snap.Messages[i]
		if m.Role == model.RoleAssistant && (len(m.UsageBreakdown) > 0 || m.AccumulatedTokenUsage > 0) {
			a.toggleUsage(m)
			return
		}
	}
}

// StartDemoStream plays the synthetic offline answer (demo/perf only).
func (a *App) StartDemoStream() bool {
	return a.svc.DemoStream(demoAnswer)
}

// StartIssueDemo appends a sample unfinished answer so the problem banner and
// 继续生成 button can be previewed offline (dev preview).
func (a *App) StartIssueDemo() bool {
	return a.svc.DemoIncomplete(demoIncompleteAnswer, T("服务器繁忙，请稍后再试，本次回答被中断。"), "insufficient_system_resource")
}

const demoIncompleteAnswer = "下面是一段逐帧动画的核心代码：\n\n```js\nfor (let i = 0; i < cols; i++) {\n  const fade = 1 - i / cols;\n  fireCol[i3 + 2] = Math.max(0, 0"

func (a *App) logf(format string, args ...any) {
	log.Printf("[deepmac] "+format, args...)
}

var _ = time.Now

// wireFileDrop listens for files dropped from Finder onto the window.
func (a *App) wireFileDrop(win *mygo.Window) {
	win.OnFileDrop(func(e *mygo.FileDropEvent) {
		if e == nil || len(e.Paths) == 0 {
			return
		}
		a.handleFileDrop(e.Paths)
	})
}

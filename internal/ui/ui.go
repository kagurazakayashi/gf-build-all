// Package ui 提供 GF Build All 的 Fyne 視窗外殼：應用與視窗建立、頂部欄、
// 左側導覽、頁面容器、底部控制台 dock、狀態列、主題與語言熱切換、快捷鍵、
// 視窗狀態保存，以及 app 事件到 UI 的轉接。
//
// 依賴方向：ui → app（單向）。ui 只透過 AppHost 介面呼叫 app 門面的動作
// 方法，不直接持有 runner/build 管理器，也不在 Fyne 回呼內做阻塞 I/O。
//
// 執行緒規則（docs/architecture.md §6.2）：
//   - 所有 Fyne 物件操作都在 Fyne 主 goroutine；背景事件一律經 fyne.Do 排入。
//   - app.Bus 的回呼只更新快照並排入一次刷新，不做 I/O。
//   - 關閉視窗前先存視窗狀態、停止全部任務，再非同步 Shutdown 後 Quit。
package ui

import (
	"context"
	_ "embed"
	"strings"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	fyneapp "fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/kagurazakayashi/gf-build-all/internal/app"
	"github.com/kagurazakayashi/gf-build-all/internal/config"
	"github.com/kagurazakayashi/gf-build-all/internal/i18n"
)

//go:embed assets/icon.png
var iconPNG []byte

// AppHost 是 UI 需要的 app 門面契約子集（docs/architecture.md §2.9）。
//
// 以介面而非具體 *app.App 宣告的原因：internal/app 落地時間晚於外殼，介面
// 讓外殼可先獨立編譯與測試；app.App 只要實作下列同名方法（皆為 §2.9 已
// 凍結的簽名）即可直接傳入 ui.New，main.go 不需轉接層。
type AppHost interface {
	// Snapshot 回傳目前應用狀態快照（UI 以事件觸發或定時重新取得）。
	Snapshot() app.Snapshot
	// Bus 回傳事件匯流排。
	Bus() *app.Bus
	// OpenProject 開啟（並探測）指定專案目錄。
	OpenProject(root string) app.Result
	// RemoveRecent 移除一筆最近專案。
	RemoveRecent(path string) app.Result
	// RefreshTools 重新探測工具鏈（完成後發 EvTools）。
	RefreshTools() app.Result
	// SetLanguage 切換介面語言並持久化。
	SetLanguage(lang string) app.Result
	// SetTheme 切換主題模式並持久化。
	SetTheme(mode string) app.Result
	// SaveWindowState 保存視窗尺寸、位置與最大化狀態。
	SaveWindowState(ws config.WindowState) app.Result
	// StopAll 停止所有執行中的任務與子程序樹。
	StopAll() app.Result
	// Shutdown 釋放 app 資源（停止背景 goroutine、關閉 Bus）。
	Shutdown(ctx context.Context) error
}

// PageFactory 是頁面註冊契約，由 main.go 提供。
//
// Key 是穩定識別（如 "backend"），TitleKey 是 i18n 標題鍵（通常與導覽共用），
// New 建立頁面內容；NeedsProject 為 true 時，未開啟專案的狀態會顯示提示
// （提示由頁面自行處理，shell 僅提供 needsProject 資訊供頁面查詢）。
type PageFactory struct {
	Key          string
	TitleKey     string
	New          func(AppHost) fyne.CanvasObject
	NeedsProject bool
}

// Page 是頁面可選擇實作的介面（比照 docs/architecture.md §6.1）。
//
// 頁面工廠回傳的 CanvasObject 若同時實作本介面，shell 會在頁面顯示、事件
// 到來與語言切換時呼叫對應方法；未實作時 shell 僅做顯示/隱藏。
type Page interface {
	Title() string
	Content() fyne.CanvasObject
	Refresh()
	OnShow()
	OnHide()
}

// ConsoleView 是底部控制台 dock 對 internal/ui/console 的消費側介面。
//
// 只宣告 shell 真正會呼叫的方法，避免 shell 依賴 console 套件的完整 API。
type ConsoleView interface {
	CanvasObject() fyne.CanvasObject
	Refresh()
	Clear()
	SetLang(i18n.Lang)
	SetVariant(fyne.ThemeVariant)
}

// Option 是 ui.New 的選擇性設定。
type Option func(*UI)

// WithVersion 設定狀態列／關於頁顯示的版本字串（由 main.go 以 ldflags 注入）。
func WithVersion(version string) Option {
	return func(u *UI) {
		if version != "" {
			u.version = version
		}
	}
}

// UI 是應用主視窗外殼。
type UI struct {
	host   AppHost
	bundle *i18n.Bundle

	fyneApp fyne.App
	window  fyne.Window

	lang      i18n.Lang
	themeMode string
	theme     *Theme
	version   string

	pages []PageFactory
	shell *shell

	console ConsoleView // 由 main.go 以 SetConsoleView 注入（可為 nil）

	snapMu sync.Mutex
	snap   app.Snapshot

	cancelBus func()
	stop      chan struct{}
	closeOnce sync.Once

	// consoleVariant 記錄控制台已同步的主題變體（避免重複重建樣式）；
	// 初值用「跟隨系統」標記，確保第一次同步一定會設定。
	consoleVariant fyne.ThemeVariant
	updating       bool // 語言/主題選單回填時抑制回呼

	initialWidth float32
}

// New 建立 Fyne 應用、主視窗與外殼。
//
// pages 由 main.go 註冊；本函式不建立業務頁面實作。「控制台」一級頁面由
// shell 提供（內容為底部 dock 使用的同一個檢視）；main.go 不需另行註冊，
// 若仍註冊則以 main.go 的頁面為準。
func New(a AppHost, pages []PageFactory, opts ...Option) (*UI, error) {
	bundle, err := i18n.New()
	if err != nil {
		return nil, err
	}
	snap := a.Snapshot()

	u := &UI{
		host:           a,
		bundle:         bundle,
		lang:           i18n.ParseLang(snap.Lang),
		themeMode:      resolveInitialThemeMode(snap.Theme, a),
		pages:          pages,
		version:        "1.0.0",
		stop:           make(chan struct{}),
		consoleVariant: ThemeVariantSystem,
		initialWidth:   config.DefaultWindowWidth,
		snap:           snap,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(u)
		}
	}

	u.fyneApp = fyneapp.NewWithID("io.github.kagurazakayashi.gf-build-all")
	icon := fyne.NewStaticResource("icon.png", iconPNG)
	u.fyneApp.SetIcon(icon)
	u.theme = NewTheme(u.themeMode)
	u.fyneApp.Settings().SetTheme(u.theme)

	u.window = u.fyneApp.NewWindow(u.windowTitle())
	u.window.SetIcon(icon)
	u.window.SetPadded(false)

	u.shell = newShell(u)
	u.window.SetContent(u.shell.root)

	u.restoreWindowState()
	u.window.SetCloseIntercept(u.onCloseRequested)
	u.registerShortcuts()

	if bus := a.Bus(); bus != nil {
		u.cancelBus = bus.Subscribe(u.onEvent)
	}

	// 啟動後重新探測工具鏈（架構 §2.9.2 生命週期要求）。
	a.RefreshTools()
	return u, nil
}

// Run 顯示視窗並進入 Fyne 事件迴圈（阻塞直到 Quit）。
func (u *UI) Run() {
	// 先同步刷新一次，確保第一帧就是最新快照與正確標題；再啟動定時器
	// （fyne.Do 需要事件迴圈已存在，因此不在 New 內啟動）。
	u.refresh()
	if title := u.windowTitle(); u.window.Title() != title {
		u.window.SetTitle(title)
	}
	go u.loop()
	u.window.ShowAndRun()
}

// Window 回傳主視窗（供 main.go 建立檔案對話框等）。
func (u *UI) Window() fyne.Window { return u.window }

// App 回傳 Fyne 應用實例。
func (u *UI) App() fyne.App { return u.fyneApp }

// Bundle 回傳 i18n 訊息包。
func (u *UI) Bundle() *i18n.Bundle { return u.bundle }

// Lang 回傳目前介面語言。
func (u *UI) Lang() i18n.Lang { return u.lang }

// Host 回傳 app 門面。
func (u *UI) Host() AppHost { return u.host }

// SetConsoleView 注入底部控制台檢視。
//
// main.go 建立 console.New(...) 後呼叫本方法；shell 會把檢視放進底部 dock，
// 並在進入「控制台」頁時把它移到頁面內容區（同一物件不在兩處同時顯示）。
// 必須在 ui.Run 之前（Fyne 事件迴圈啟動前）於主 goroutine 呼叫。
func (u *UI) SetConsoleView(v ConsoleView) {
	if v == nil {
		return
	}
	u.console = v
	// 立即以實際套用的變體設定控制台配色：main.go 之後可能仍以
	// Settings().ThemeVariant()（系統偏好）覆寫，因此 UI 會用 u.consoleVariant
	// 記錄並在定時器中自動校正（見 syncConsoleVariant）。
	v.SetVariant(CurrentVariant())
	u.consoleVariant = CurrentVariant()
	if u.shell != nil {
		u.shell.attachConsole(v)
	}
}

// syncConsoleVariant 讓控制台配色與目前實際套用的主題變體保持一致。
//
// 外部（main.go）以系統偏好設定控制台變體時，在「系統深色 + 應用淺色」的
// 組合下會與實際主題相反；這裡以實際變體為準並記住已同步值，避免每次
// 定時器都重建樣式。
func (u *UI) syncConsoleVariant() {
	if u.console == nil {
		return
	}
	want := CurrentVariant()
	if want == u.consoleVariant {
		return
	}
	u.consoleVariant = want
	u.console.SetVariant(want)
}

// NavigateTo 切換到指定 Key 的一級頁面（例如 main.go 的快捷入口）。
func (u *UI) NavigateTo(key string) {
	if u.shell == nil {
		return
	}
	u.shell.selectByKey(key)
}

// Refresh 立即依目前 app 快照刷新外殼。
func (u *UI) Refresh() { fyne.Do(func() { u.refresh() }) }

// Notify 在頁面標題下方顯示非阻塞資訊條。
func (u *UI) Notify(sev Severity, text string) {
	if u.shell != nil {
		u.shell.infoBar.Show(sev, text, 0)
	}
}

// tr 以目前語言查詢文案。
func (u *UI) tr(key string, args ...any) string {
	if u.bundle == nil {
		return key
	}
	return u.bundle.T(u.lang, key, args...)
}

// palette 回傳目前主題的語意色。
func (u *UI) palette() Palette {
	v := fyne.ThemeVariant(theme.VariantDark)
	if u.fyneApp != nil && u.fyneApp.Settings() != nil {
		v = u.fyneApp.Settings().ThemeVariant()
	}
	return u.theme.Palette(v)
}

// onEvent 是 app.Bus 的回呼：只排入一次刷新，不做 I/O、不阻塞。
func (u *UI) onEvent(ev app.Event) {
	if ev.Type == app.EvJobLine {
		// 逐行事件只用於「有新輸出」指示；實際渲染由控制台 50ms 輪詢完成。
		return
	}
	fyne.Do(func() { u.refresh() })
}

// refresh 重新取得 app 快照並更新受影響控件（必須在 Fyne 主 goroutine）。
func (u *UI) refresh() {
	snap := u.host.Snapshot()
	u.snapMu.Lock()
	u.snap = snap
	u.snapMu.Unlock()

	if lang := i18n.ParseLang(snap.Lang); lang != u.lang {
		u.applyLanguage(lang)
	}
	if snap.Theme != "" && snap.Theme != u.themeMode {
		u.applyThemeMode(snap.Theme)
	}
	// 視窗標題依「語言 + 目前專案」即時更新（--project 開啟或切換專案後）。
	if u.window != nil {
		if title := u.windowTitle(); u.window.Title() != title {
			u.window.SetTitle(title)
		}
	}
	if u.shell != nil {
		u.shell.applySnapshot(snap)
	}
}

// snapshot 回傳最近一次快照。
func (u *UI) snapshot() app.Snapshot {
	u.snapMu.Lock()
	defer u.snapMu.Unlock()
	return u.snap
}

// applyLanguage 套用介面語言（不重啟 Fyne app、不重建視窗）。
func (u *UI) applyLanguage(lang i18n.Lang) {
	u.lang = lang
	if u.window != nil {
		u.window.SetTitle(u.windowTitle())
	}
	if u.shell != nil {
		u.shell.applyLang()
	}
	if u.console != nil {
		u.console.SetLang(lang)
	}
}

// applyThemeMode 立即套用主題模式並重繪自繪顏色。
func (u *UI) applyThemeMode(mode string) {
	if mode == "" {
		return
	}
	u.themeMode = mode
	u.theme = ApplyTheme(u.fyneApp, mode)
	if u.shell != nil {
		u.shell.refreshColors()
		// 已建立的頁面控件多半在構造期就套用了舊變體的顏色（PageHeader 標題、
		// InfoBar 背景、徽章…），換主題後必須重建，否則會出現深色字畫在淺色底
		// 之類的低對比組合。頁面表單狀態在換主題時重建，屬可接受的取捨。
		u.shell.rebuildPagesForTheme()
	}
	if u.console != nil {
		// 控制台取色需用實際套用的變體，不能用系統偏好（Linux 深色桌面 +
		// 應用淺色時兩者相反）。
		u.consoleVariant = CurrentVariant()
		u.console.SetVariant(u.consoleVariant)
	}
}

// setLanguage 由頂部欄語言選單呼叫。
func (u *UI) setLanguage(code string) {
	res := u.host.SetLanguage(code)
	if !res.Succeeded() {
		u.showResultError(res)
		return
	}
	u.applyLanguage(i18n.ParseLang(code))
	if u.shell != nil {
		u.shell.infoBar.Show(SevInfo, u.tr("language.changed"), 6*time.Second)
	}
}

// setTheme 由頂部欄主題選單與設定頁呼叫。
func (u *UI) setTheme(mode string) {
	res := u.host.SetTheme(mode)
	if !res.Succeeded() {
		u.showResultError(res)
		return
	}
	u.applyThemeMode(mode)
	if u.shell != nil {
		name := u.tr(themeLabelKey(mode))
		u.shell.infoBar.Show(SevInfo, u.tr("theme.changed", "theme", name), 6*time.Second)
	}
}

// themeLabelKey 回傳主題模式的 i18n 鍵。
func themeLabelKey(mode string) string {
	switch mode {
	case config.ThemeLight:
		return "theme.light"
	case config.ThemeDark:
		return "theme.dark"
	default:
		return "theme.system"
	}
}

// langLabelKey 回傳語言的 i18n 鍵（語言名稱固定顯示本名）。
func langLabelKey(lang i18n.Lang) string {
	switch lang {
	case i18n.ZhHant:
		return "language.zhHant"
	case i18n.En:
		return "language.en"
	case i18n.Ja:
		return "language.ja"
	default:
		return "language.zhHans"
	}
}

// showResultError 以資訊條顯示 app.Result 的錯誤（含「查看詳情」入口）。
func (u *UI) showResultError(res app.Result) {
	text := u.tr("error.unknown")
	key := "error.unknown"
	if u.shell == nil {
		return
	}
	if res.Err != nil && res.Err.Key != "" {
		key = res.Err.Key
		text = u.tr(key)
	} else if res.Err != nil && res.Err.Detail != "" {
		text = res.Err.Detail
	}
	u.shell.infoBar.ShowError(text, u.tr("action.viewDetails"), func() {
		u.shell.selectByKey("console")
	})
}

// windowTitle 依目前語言與專案計算視窗標題。
func (u *UI) windowTitle() string {
	snap := u.snapshot()
	projectName := ""
	if snap.Project != nil {
		projectName = snap.Project.Name
		if projectName == "" {
			projectName = snap.Project.Root
		}
	}
	if projectName == "" {
		return u.tr("app.windowTitle.noProject")
	}
	return u.tr("app.windowTitle.withProject", "projectName", projectName)
}

// loop 是外殼的定時器：50ms 推進控制台輪詢、500ms 更新狀態列與窄窗判斷。
func (u *UI) loop() {
	consoleTick := time.NewTicker(50 * time.Millisecond)
	statusTick := time.NewTicker(500 * time.Millisecond)
	defer consoleTick.Stop()
	defer statusTick.Stop()
	for {
		select {
		case <-u.stop:
			return
		case <-consoleTick.C:
			if u.console != nil {
				// console.View.Refresh 內部自行以 fyne.Do 更新，可從背景呼叫。
				u.console.Refresh()
			}
		case <-statusTick.C:
			fyne.Do(func() {
				u.syncConsoleVariant()
				u.shell.applyResponsive()
				u.shell.status.refreshDurations()
			})
		}
	}
}

// onCloseRequested 是關閉視窗的攔截點。
//
// 順序：確認（有執行中任務時）→ 存視窗狀態 → StopAll → 非同步 Shutdown
// → Quit。Shutdown 完成前不關閉視窗，避免子程序樹殘留。
func (u *UI) onCloseRequested() {
	u.closeOnce.Do(func() {
		snap := u.snapshot()
		running := 0
		for _, j := range snap.Jobs {
			if j.Running() {
				running++
			}
		}
		if running > 0 {
			msg := u.tr("dialog.closeRunning.message", "count", running)
			d := dialog.NewConfirm(
				u.tr("dialog.closeRunning.title"),
				msg,
				func(ok bool) {
					if ok {
						u.shutdownAndQuit()
						return
					}
					u.closeOnce = sync.Once{}
				},
				u.window,
			)
			d.SetConfirmText(u.tr("dialog.closeRunning.confirm"))
			d.SetDismissText(u.tr("dialog.closeRunning.cancel"))
			d.Show()
			return
		}
		u.shutdownAndQuit()
	})
}

// shutdownAndQuit 保存視窗狀態、停止任務、非同步關閉 app 後結束。
func (u *UI) shutdownAndQuit() {
	ws := u.windowState()
	u.host.SaveWindowState(ws)
	u.host.StopAll()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if err := u.host.Shutdown(ctx); err != nil {
			fyne.LogError("應用程式關閉時回報錯誤", err)
		}
		fyne.Do(func() {
			if u.cancelBus != nil {
				u.cancelBus()
			}
			close(u.stop)
			u.fyneApp.Quit()
		})
	}()
}

// windowState 讀取目前視窗尺寸與平台位置／最大化狀態。
func (u *UI) windowState() config.WindowState {
	size := u.window.Canvas().Size()
	ws := config.WindowState{Width: int(size.Width), Height: int(size.Height)}
	if size.Width < 640 || size.Height < 480 {
		ws.Width = config.DefaultWindowWidth
		ws.Height = config.DefaultWindowHeight
	}
	x, y, max, ok := platformWindowPlacement(u.window.Title())
	if ok {
		ws.X, ws.Y = x, y
		ws.Maximized = max
	}
	return ws
}

// restoreWindowState 依 app 快照中的設定恢復視窗尺寸與位置。
//
// 位置與最大化由平台層盡力而為（Windows 以 Win32 API 實作；其他平台只恢復
// 尺寸並置中）。尺寸先做可見性檢查，避免恢復到已拔除的螢幕。
func (u *UI) restoreWindowState() {
	ws := config.Default().Window
	if cfg := configOf(u.host); cfg != nil {
		ws = cfg.Window
	}
	w, h := float32(ws.Width), float32(ws.Height)
	if w < 640 || h < 480 {
		w, h = config.DefaultWindowWidth, config.DefaultWindowHeight
	}
	if !screenContains(ws.X, ws.Y, int(w), int(h)) {
		ws.X, ws.Y = 0, 0
	}
	u.window.Resize(fyne.NewSize(w, h))
	u.window.CenterOnScreen()
	applyWindowPlacement(u.window, ws)
}

// resolveInitialThemeMode 決定啟動時要套用的主題模式。
//
// 順序：app 快照 → app 設定（若宿主提供 Config）→ 跟隨系統。必須在建立
// shell 與頁面之前決定並套用，否則頁面會在錯誤的變體下取色（例如 Linux
// 系統深色 + 應用淺色時，頁面標題會拿到深色文字畫在淺色底上）。
func resolveInitialThemeMode(snapshotMode string, host AppHost) string {
	if mode := canonicalThemeMode(snapshotMode); mode != "" {
		return mode
	}
	if cfg := configOf(host); cfg != nil {
		if mode := canonicalThemeMode(cfg.Theme); mode != "" {
			return mode
		}
	}
	return config.ThemeSystem
}

// canonicalThemeMode 把字串正規化為三種合法主題模式；無法辨識回傳空字串。
func canonicalThemeMode(mode string) string {
	switch mode {
	case config.ThemeLight:
		return config.ThemeLight
	case config.ThemeDark:
		return config.ThemeDark
	case config.ThemeSystem:
		return config.ThemeSystem
	default:
		return ""
	}
}

// configOf 取得 app 目前設定（用於視窗狀態恢復）。
//
// AppHost 契約未包含 Config()（§2.9 有，但非 UI 必要），若宿主提供則使用；
// 否則回退 config.Default()。以選擇性型別斷言避免擴大必要介面。
func configOf(host AppHost) *config.Config {
	type configProvider interface {
		Config() *config.Config
	}
	if provider, ok := host.(configProvider); ok {
		if cfg := provider.Config(); cfg != nil {
			return cfg
		}
	}
	return nil
}

// registerShortcuts 在視窗 Canvas 註冊應用內快捷鍵（docs/ui-design.md §9.1）。
//
// 全部為應用內快捷鍵，不註冊系統全域熱鍵；部分動作（Ctrl+B、Ctrl+Shift+B、
// F5）在第一版只導覽到對應頁面，頁面內的主操作仍由頁面按鈕執行，避免與
// Entry 的輸入行為衝突。
func (u *UI) registerShortcuts() {
	c := u.window.Canvas()
	if c == nil {
		return
	}
	add := func(key fyne.KeyName, mod fyne.KeyModifier, fn func()) {
		c.AddShortcut(&desktop.CustomShortcut{KeyName: key, Modifier: mod}, func(fyne.Shortcut) { fn() })
	}
	// Ctrl+O：選擇專案。
	add(fyne.KeyO, fyne.KeyModifierControl, func() { u.shell.top.openProjectDialog() })
	// Ctrl+1..8：切換八個一級頁面。
	numberKeys := []fyne.KeyName{
		fyne.Key1, fyne.Key2, fyne.Key3, fyne.Key4,
		fyne.Key5, fyne.Key6, fyne.Key7, fyne.Key8,
	}
	for i, key := range numberKeys {
		index := i
		add(key, fyne.KeyModifierControl, func() { u.shell.selectIndex(index) })
	}
	// F5：重新探測工具鏈並刷新目前頁面。
	add(fyne.KeyF5, fyne.KeyModifier(0), func() {
		u.host.RefreshTools()
		u.refresh()
	})
	// Ctrl+L：清空控制台檢視（不刪除落盤日誌）。
	add(fyne.KeyL, fyne.KeyModifierControl, func() {
		if u.console != nil {
			u.console.Clear()
		}
	})
	// Ctrl+反引號：展開／折疊底部控制台；窄窗開啟控制台頁。
	add(fyne.KeyBackTick, fyne.KeyModifierControl, func() { u.shell.toggleConsole() })
	// Ctrl+B／Ctrl+Shift+B：導覽到後端頁（不直接啟動建置）。
	add(fyne.KeyB, fyne.KeyModifierControl, func() { u.shell.selectByKey("backend") })
	add(fyne.KeyB, fyne.KeyModifierControl|fyne.KeyModifierShift, func() { u.shell.selectByKey("backend") })
	// F1：快捷鍵說明。
	add(fyne.KeyF1, fyne.KeyModifier(0), func() { u.showShortcutsHelp() })
	// Esc：關閉資訊條（不停止任何任務）。
	add(fyne.KeyEscape, fyne.KeyModifier(0), func() { u.shell.infoBar.Hide() })
}

// showShortcutsHelp 顯示快捷鍵說明對話框。
func (u *UI) showShortcutsHelp() {
	sections := []string{
		"Ctrl+O\t" + u.tr("shortcuts.description.openProject"),
		"Ctrl+1…8\t" + u.tr("shortcuts.description.pages"),
		"Ctrl+B\t" + u.tr("shortcuts.description.build"),
		"Ctrl+Shift+B\t" + u.tr("shortcuts.description.release"),
		"F5\t" + u.tr("shortcuts.description.run"),
		"Shift+F5\t" + u.tr("shortcuts.description.stop"),
		"Ctrl+`\t" + u.tr("shortcuts.description.consoleToggle"),
		"Ctrl+L\t" + u.tr("shortcuts.description.escape"),
		"Esc\t" + u.tr("shortcuts.description.escape"),
		"F1\t" + u.tr("shortcuts.description.help"),
	}
	content := widget.NewLabel(strings.Join(sections, "\n"))
	content.Selectable = true
	d := dialog.NewCustom(u.tr("shortcuts.title"), u.tr("action.close"), content, u.window)
	d.Resize(fyne.NewSize(560, 420))
	d.Show()
}

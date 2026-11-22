package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/kagurazakayashi/gf-build-all/internal/build"
	"github.com/kagurazakayashi/gf-build-all/internal/config"
	"github.com/kagurazakayashi/gf-build-all/internal/env"
	"github.com/kagurazakayashi/gf-build-all/internal/i18n"
	"github.com/kagurazakayashi/gf-build-all/internal/project"
	"github.com/kagurazakayashi/gf-build-all/internal/runner"
)

// Options 是 App 的建構參數（與 docs/architecture.md §2.9 一致）。
type Options struct {
	// ConfigPath 是 config.json 路徑；空表示使用預設決策（§5.1）。
	ConfigPath string
	// LogDir 是日誌目錄；空表示依 §5.1 決策。
	LogDir string
	// Lang 是初始語言覆寫；空表示取 config。
	Lang string
	// Headless 為 true 時不啟動 UI（測試/CLI 模式），且工具鏈同步探測。
	Headless bool
	// Build 是注入的版本資訊（由 main 以 ldflags 值填入）。
	Build BuildInfo
	// TermRunner 是可選的外部終端窗口管理器（由 main 注入 *termrun.Manager 的
	// adapter；為 nil 時所有命令降級為內建輸出捕獲）。
	TermRunner any
	// OnEvent 是可選事件回呼，等價於 Bus.Subscribe。
	OnEvent func(Event)
}

// Preferences 是跨專案的應用偏好（存於 options.json 的 preferences 節點）。
type Preferences struct {
	// ConfirmOnExit 表示有活動任務時退出前確認。
	ConfirmOnExit bool `json:"confirmOnExit"`
	// KeepTerminalWindow 表示任務完成後保留外部終端視窗等待使用者關閉。
	// false（預設）時腳本結束即自動關閉視窗，不留「按任意鍵」窗口；
	// true 時維持舊行為（Windows pause、Unix read/--hold）。
	KeepTerminalWindow bool `json:"keepTerminalWindow"`
	// RecentLimit 是最近專案數量上限。
	RecentLimit int `json:"recentLimit"`
	// TabLimit 是控制台進程標籤上限。
	TabLimit int `json:"tabLimit"`
	// SuccessLogKeep 是成功任務日誌保留數量。
	SuccessLogKeep int `json:"successLogKeep"`
	// DefaultSoftWrap 是控制台預設軟換行。
	DefaultSoftWrap bool `json:"defaultSoftWrap"`
	// DefaultAutoScroll 是控制台預設自動滾動。
	DefaultAutoScroll bool `json:"defaultAutoScroll"`
	// ExtraPath 是附加 PATH 目錄（僅對子行程生效）。
	ExtraPath []string `json:"extraPath,omitempty"`
	// ExtraEnv 是附加環境變數（"K=V"，僅對子行程生效）。
	ExtraEnv []string `json:"extraEnv,omitempty"`
}

// defaultPreferences 回傳偏好預設值。
func defaultPreferences() Preferences {
	return Preferences{
		ConfirmOnExit:      true,
		KeepTerminalWindow: false,
		RecentLimit:        config.DefaultRecentProjects,
		TabLimit:           8,
		SuccessLogKeep:     50,
		DefaultSoftWrap:    false,
		DefaultAutoScroll:  true,
	}
}

// BackendMode 區分後端建構模式（快速/發佈）。
type BackendMode string

// 後端建構模式列舉。
const (
	// ModeQuick 是快速建構（單平台、debug、帶 tags）。
	ModeQuick BackendMode = "quick"
	// ModeRelease 是發佈建構（go-build-all 多平台）。
	ModeRelease BackendMode = "release"
)

// BuildBackendOptions 以後端模式複用單一入口（§2.9）。
type BuildBackendOptions struct {
	// Mode 是快速/發佈模式。
	Mode BackendMode
	// Quick 是快速建構參數。
	Quick build.BackendQuickOptions
	// Release 是發佈建構參數。
	Release build.BackendReleaseOptions
}

// RunBackendOptions 是啟動後端服務的參數。
type RunBackendOptions struct {
	// ExePath 是後端可執行檔；空表示 <repo>/build/<DebugExeName><ext>。
	ExePath string
	// Dir 是工作目錄；空表示 <repo>/build。
	Dir string
	// Args 是啟動參數。
	Args []string
	// Env 是附加環境變數（"K=V"）。
	Env []string
	// StopGraceSeconds 是停止寬限秒數；0 表示預設 5 秒。
	StopGraceSeconds int
}

// App 是無 UI 依賴的應用門面。
type App struct {
	opts Options

	mu                sync.RWMutex
	cfg               *config.Config
	cfgPath           string
	dirs              DirInfo
	bundle            *i18n.Bundle
	lang              i18n.Lang
	proj              *project.Project
	projAt            time.Time
	tools             env.Tools
	toolsOK           bool
	health            []Problem
	cfgErr            error
	prefs             Preferences
	optsStore         *OptionsStore
	activeMissingPath string
	buildInfo         BuildInfo

	bus    *Bus
	runner *runner.Manager
	jobs   *jobManager

	buildMu    sync.Mutex
	buildBusy  bool
	buildOwner string

	backendJobID string
	flutterJobID string

	ctx       context.Context
	cancel    context.CancelFunc
	closed    atomic.Bool
	closeOnce sync.Once
	detectWG  sync.WaitGroup
	detecting atomic.Bool

	onEventCancel func()
}

// New 建構應用門面：載入設定、探測目錄、初始化 i18n/runner/JobManager，
// 並依 §5.2 執行啟動自檢。
func New(opts Options) (*App, error) {
	dirs, err := resolveDirs(opts.ConfigPath, opts.LogDir)
	if err != nil {
		return nil, err
	}
	cfgPath := opts.ConfigPath
	if strings.TrimSpace(cfgPath) == "" {
		cfgPath = filepath.Join(dirs.ConfigDir, "config.json")
	} else if abs, absErr := filepath.Abs(cfgPath); absErr == nil {
		cfgPath = abs
	}

	cfg, cfgErr := config.Load(cfgPath)
	if cfg == nil {
		fallback := config.Default()
		cfg = &fallback
	}
	cfg.Normalize()

	bundle, err := i18n.New()
	if err != nil {
		return nil, fmt.Errorf("載入 i18n 訊息失敗：%w", err)
	}
	langValue := opts.Lang
	if strings.TrimSpace(langValue) == "" {
		langValue = cfg.Language
	}
	lang := i18n.ParseLang(langValue)
	cfg.Language = string(lang)

	store := newOptionsStore(filepath.Join(dirs.ConfigDir, "options.json"))
	prefs := store.preferences()

	ctx, cancel := context.WithCancel(context.Background())
	a := &App{
		opts:      opts,
		cfg:       cfg,
		cfgPath:   cfgPath,
		dirs:      dirs,
		bundle:    bundle,
		lang:      lang,
		prefs:     prefs,
		optsStore: store,
		cfgErr:    cfgErr,
		buildInfo: opts.Build,
		ctx:       ctx,
		cancel:    cancel,
	}
	a.bus = newBus()

	mgr := runner.NewManager(runner.Options{
		// Job 級日誌由 app 自己落盤（見 jobmanager.go），runner 不再重複寫檔。
		LogDir:       "",
		DefaultRing:  cfg.Limits.LogLines,
		KeepLogFiles: cfg.Limits.KeepLogFiles,
		MaxLogFiles:  prefs.SuccessLogKeep,
	})
	a.runner = mgr
	term, _ := normalizeTermRunner(opts.TermRunner)
	a.jobs = newJobManager(jobConfig{
		Runner:      mgr,
		Term:        term,
		Bus:         a.bus,
		Bundle:      bundle,
		Lang:        func() i18n.Lang { return a.Lang() },
		Dirs:        dirs,
		LogKeep:     cfg.Limits.KeepLogFiles,
		MaxLogFiles: prefs.SuccessLogKeep,
		RingSize:    cfg.Limits.LogLines,
		OnDone:      a.onJobDone,
		ExtraEnv:    a.extraEnvEntries,
		KeepOpen:    func() bool { return a.Preferences().KeepTerminalWindow },
	})

	a.applyConfigExtras(cfg)

	// 上次專案探測（§5.2：路徑不存在 → 警告 + 清空 Active）。
	a.restoreActiveProject(cfg)

	// 啟動自動選擇：exe 位於專案（或其子目錄）內時，自動選中「當前所在專案」。
	// 優先序：--project（main.go 於 New 之後 OpenProject 覆蓋）> containing > Active。
	// 偵測失敗時靜默保持原狀（不阻斷啟動、不 panic）。
	a.applyContainingProject(dirs.ExeDir)

	// 工具鏈：headless（--selftest/測試）同步探測；GUI 非同步以避免啟動卡頓。
	if opts.Headless {
		tools := env.DetectContext(ctx)
		a.mu.Lock()
		a.tools = tools
		a.toolsOK = true
		a.mu.Unlock()
	} else {
		a.detectWG.Add(1)
		go func() {
			defer a.detectWG.Done()
			tools := env.DetectContext(ctx)
			a.mu.Lock()
			a.tools = tools
			a.toolsOK = true
			a.mu.Unlock()
			a.refreshHealth()
			a.publishTools()
		}()
	}

	a.refreshHealth()
	if opts.OnEvent != nil {
		a.onEventCancel = a.bus.Subscribe(opts.OnEvent)
	}
	// 啟動時清理舊日誌（§5.2：失敗忽略）。
	a.jobs.pruneLogs()
	return a, nil
}

// restoreActiveProject 依設定還原上次專案。
func (a *App) restoreActiveProject(cfg *config.Config) {
	active := strings.TrimSpace(cfg.Active)
	if active == "" {
		return
	}
	if info, err := os.Stat(active); err != nil || !info.IsDir() {
		// 路徑不存在：保留最近清單、清空 Active，並記錄啟動警告（§5.2）。
		cfg.Active = ""
		a.mu.Lock()
		a.activeMissingPath = active
		a.mu.Unlock()
		a.cfgErr = firstError(a.cfgErr, nil)
		return
	}
	proj, err := project.Detect(active)
	if err != nil {
		a.mu.Lock()
		a.activeMissingPath = active
		a.mu.Unlock()
		return
	}
	a.mu.Lock()
	a.proj = proj
	a.projAt = time.Now()
	a.mu.Unlock()
}

// firstError 回傳第一個非 nil 的錯誤（輔助函式）。
func firstError(errs ...error) error {
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

// applyConfigExtras 從 options.json 還原附加 PATH/環境（僅子行程使用，暫存於偏好）。
func (a *App) applyConfigExtras(cfg *config.Config) {
	if cfg.Theme == "" {
		cfg.Theme = config.ThemeSystem
	}
	if cfg.Limits.LogLines <= 0 {
		cfg.Limits.LogLines = config.DefaultLogLines
	}
}

// onJobDone 是 JobManager 的完成回呼：釋放構建鎖與服務單例。
func (a *App) onJobDone(info JobInfo) {
	a.buildMu.Lock()
	if a.buildOwner == info.ID {
		a.buildBusy = false
		a.buildOwner = ""
	}
	a.buildMu.Unlock()
	// 刻意保留 a.backendJobID / a.flutterJobID：Services() 需要回報「最後一個
	// 服務 Job」的終態（done/failed/canceled）供 UI 徽章刷新；是否仍在執行由
	// JobInfo.Running() 判斷，重複啟動也會以 Running() 檢查而非 ID 是否為空。
}

// refreshHealth 重新彙整自檢問題並推送 EvHealth。
func (a *App) refreshHealth() {
	a.mu.Lock()
	active := strings.TrimSpace(a.cfg.Active)
	activeMissing := false
	if active != "" {
		if info, err := os.Stat(active); err != nil || !info.IsDir() {
			activeMissing = true
		}
	}
	tools := a.tools
	toolsOK := a.toolsOK
	dirs := a.dirs
	cfgErr := a.cfgErr
	optsErr := a.optsStore.LoadError()
	// 保留 restoreActiveProject 加入的專案警告，避免重複累積。
	base := make([]Problem, 0, len(a.health))
	for _, p := range a.health {
		if p.Key != "settings.startup.previousProjectMissing" {
			base = append(base, p)
		}
	}
	a.mu.Unlock()

	problems := buildHealthProblems(healthInput{
		ConfigErr:     cfgErr,
		OptionsErr:    optsErr,
		Dirs:          dirs,
		ActiveMissing: activeMissing,
		ActivePath:    active,
		Tools:         &tools,
		ToolsChecked:  toolsOK,
	})
	problems = append(base, problems...)

	a.mu.Lock()
	a.health = problems
	a.mu.Unlock()
	a.bus.Publish(Event{Type: EvHealth})
}

// publishTools 推送工具鏈探測結果。
func (a *App) publishTools() {
	a.mu.RLock()
	tools := a.tools
	a.mu.RUnlock()
	a.bus.Publish(Event{Type: EvTools, Tools: &tools})
}

// Config 回傳設定值複本（呼叫端不得修改後期望生效）。
func (a *App) Config() *config.Config {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.cfg == nil {
		return nil
	}
	cp := *a.cfg
	if len(a.cfg.Projects) > 0 {
		cp.Projects = append([]config.ProjectRef(nil), a.cfg.Projects...)
	}
	return &cp
}

// Tools 回傳工具鏈探測結果複本。
func (a *App) Tools() env.Tools {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.tools
}

// Project 回傳目前專案複本（未開啟時為 nil）。
func (a *App) Project() *project.Project {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return cloneProject(a.proj)
}

// ProjectDetectedAt 回傳目前專案的探測時間。
func (a *App) ProjectDetectedAt() time.Time {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.projAt
}

// cloneProject 深拷貝專案結構（指標與切片）。
func cloneProject(p *project.Project) *project.Project {
	if p == nil {
		return nil
	}
	cp := *p
	if p.Backend != nil {
		b := *p.Backend
		cp.Backend = &b
	}
	if p.Frontend != nil {
		f := *p.Frontend
		cp.Frontend = &f
	}
	if len(p.Scripts) > 0 {
		cp.Scripts = append([]project.Script(nil), p.Scripts...)
	}
	if len(p.Errors) > 0 {
		cp.Errors = append([]string(nil), p.Errors...)
	}
	return &cp
}

// Bus 回傳事件匯流排。
func (a *App) Bus() *Bus { return a.bus }

// SetTermRunner 注入外部終端窗口管理器（v2）。
//
// main.go 在建立 *termrun.Manager 後以 adapter 形式注入（value 必須實作
// app 的 termRunner 介面）；注入前所有命令以內建輸出捕獲降級執行。
func (a *App) SetTermRunner(tr any) Result {
	return a.action("set-term-runner", func() Result {
		runner, ok := normalizeTermRunner(tr)
		if !ok || runner == nil {
			return fail(ErrPreflight, "error.featureUnavailable", "termRunner 未實作必要介面")
		}
		if a.jobs != nil {
			a.jobs.setTermRunner(runner)
		}
		return okResult("", nil)
	})
}

// BuildInfo 回傳注入的版本資訊（關於頁使用）。
func (a *App) BuildInfo() BuildInfo { return a.buildInfo }

// Bundle 回傳 i18n 訊息包（UI 取文案用）。
func (a *App) Bundle() *i18n.Bundle { return a.bundle }

// Lang 回傳目前語言。
func (a *App) Lang() i18n.Lang {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.lang
}

// T 以目前語言取文案（args 為成對 name/value 或單一 map）。
func (a *App) T(key string, args ...any) string {
	if a.bundle == nil {
		return key
	}
	return a.bundle.T(a.Lang(), key, args...)
}

// TF 以目前語言取文案（單一 map 參數）。
func (a *App) TF(key string, values map[string]any) string {
	if a.bundle == nil {
		return key
	}
	return a.bundle.TF(a.Lang(), key, values)
}

// ErrorText 將 AppError 轉為可顯示文字（優先使用 i18n key）。
func (a *App) ErrorText(err *AppError) string {
	if err == nil {
		return ""
	}
	text := ""
	if err.Key != "" {
		if err.Detail != "" {
			text = a.T(err.Key, "reason", err.Detail, "error", err.Detail)
		} else {
			text = a.T(err.Key)
		}
	}
	if text == "" || (text == err.Key && err.Detail != "") {
		if err.Detail != "" {
			return err.Detail
		}
	}
	return text
}

// DirInfo 回傳目錄決策結果。
func (a *App) DirInfo() DirInfo {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.dirs
}

// Health 回傳啟動自檢問題清單。
func (a *App) Health() []Problem {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return cloneProblems(a.health)
}

// cloneProblems 深拷貝問題清單（永遠回傳非 nil 切片，JSON 輸出為 []）。
func cloneProblems(problems []Problem) []Problem {
	out := make([]Problem, len(problems))
	copy(out, problems)
	return out
}

// Preferences 回傳應用偏好複本。
func (a *App) Preferences() Preferences {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return clonePreferences(a.prefs)
}

// clonePreferences 深拷貝偏好（切片）。
func clonePreferences(p Preferences) Preferences {
	if len(p.ExtraPath) > 0 {
		p.ExtraPath = append([]string(nil), p.ExtraPath...)
	}
	if len(p.ExtraEnv) > 0 {
		p.ExtraEnv = append([]string(nil), p.ExtraEnv...)
	}
	return p
}

// SavePreferences 保存應用偏好並套用可即時生效的項目。
func (a *App) SavePreferences(p Preferences) Result {
	return a.action("save-preferences", func() Result {
		if p.RecentLimit <= 0 {
			p.RecentLimit = defaultPreferences().RecentLimit
		}
		if p.TabLimit <= 0 {
			p.TabLimit = defaultPreferences().TabLimit
		}
		if p.SuccessLogKeep <= 0 {
			p.SuccessLogKeep = defaultPreferences().SuccessLogKeep
		}
		a.mu.Lock()
		a.prefs = p
		a.mu.Unlock()
		if err := a.optsStore.PutPreferences(p); err != nil {
			return failErr(ErrConfig, "error.preferences", err)
		}
		a.bus.Publish(Event{Type: EvPrefs})
		return okResult("", p)
	})
}

// BusyJobID 回傳目前佔用構建鎖的 Job ID。
func (a *App) BusyJobID() string {
	a.buildMu.Lock()
	defer a.buildMu.Unlock()
	return a.buildOwner
}

// BuildBusy 回傳是否有構建正在執行。
func (a *App) BuildBusy() bool {
	a.buildMu.Lock()
	defer a.buildMu.Unlock()
	return a.buildBusy
}

// Snapshot 回傳 UI 使用的全域狀態快照。
func (a *App) Snapshot() Snapshot {
	a.mu.RLock()
	cfg := a.cfg
	snap := Snapshot{
		Lang:         string(a.lang),
		Theme:        cfg.Theme,
		Tools:        a.tools,
		Project:      cloneProject(a.proj),
		DirInfo:      a.dirs,
		Health:       cloneProblems(a.health),
		BackendJobID: a.backendJobID,
		FlutterJobID: a.flutterJobID,
	}
	a.mu.RUnlock()
	snap.Jobs = a.jobs.Jobs()
	if a.runner != nil {
		for _, info := range a.runner.List() {
			if info.Kind == runner.KindService || info.Kind == runner.KindInteractive {
				snap.Services = append(snap.Services, info)
			}
		}
	}
	snap.BuildBusy = a.BuildBusy()
	return snap
}

// acquireBuild 取得全域構建鎖；已被佔用時回傳占用者 Job ID。
func (a *App) acquireBuild() (owner string, ok bool) {
	a.buildMu.Lock()
	defer a.buildMu.Unlock()
	if a.buildBusy {
		return a.buildOwner, false
	}
	a.buildBusy = true
	a.buildOwner = ""
	return "", true
}

// bindBuildOwner 將構建鎖綁定到實際 Job ID。
func (a *App) bindBuildOwner(jobID string) {
	a.buildMu.Lock()
	a.buildOwner = jobID
	a.buildMu.Unlock()
}

// releaseBuild 釋放構建鎖（啟動失敗時使用）。
func (a *App) releaseBuild() {
	a.buildMu.Lock()
	a.buildBusy = false
	a.buildOwner = ""
	a.buildMu.Unlock()
}

// action 統一包裝動作方法：recover panic 轉 ErrInternal，保證不 panic。
func (a *App) action(name string, fn func() Result) (res Result) {
	defer func() {
		if r := recover(); r != nil {
			res = fail(ErrInternal, "error.unknown", fmt.Sprintf("%s: %v", name, r))
		}
	}()
	if a.closed.Load() {
		return fail(ErrCanceled, "error.operationInProgress", "應用已關閉")
	}
	return fn()
}

// expandEnvPath 將偏好中的附加 PATH 套用到子行程環境變數（僅本行程子程序）。
func (a *App) expandEnvPath(base []string) []string {
	return mergeEnvList(append([]string(nil), base...), a.extraEnvEntries())
}

// extraEnvEntries 回傳偏好中的附加環境變數（PATH 前置 + 額外鍵值）。
func (a *App) extraEnvEntries() []string {
	prefs := a.Preferences()
	if len(prefs.ExtraPath) == 0 && len(prefs.ExtraEnv) == 0 {
		return nil
	}
	entries := make([]string, 0, 1+len(prefs.ExtraEnv))
	if len(prefs.ExtraPath) > 0 {
		sep := string(os.PathListSeparator)
		extra := strings.Join(prefs.ExtraPath, sep)
		if current := os.Getenv("PATH"); current != "" {
			extra = extra + sep + current
		}
		entries = append(entries, "PATH="+extra)
	}
	entries = append(entries, prefs.ExtraEnv...)
	return entries
}

// mergeEnvList 追加 "K=V"（同名以新值覆蓋，保留原順序）。
func mergeEnvList(base, add []string) []string {
	if len(add) == 0 {
		return base
	}
	out := append([]string(nil), base...)
	index := make(map[string]int, len(out))
	for i, item := range out {
		if k, _, ok := strings.Cut(item, "="); ok {
			key := k
			if runtime.GOOS == "windows" {
				key = strings.ToUpper(key)
			}
			index[key] = i
		}
	}
	for _, item := range add {
		k, _, ok := strings.Cut(item, "=")
		if !ok || strings.TrimSpace(k) == "" {
			continue
		}
		key := k
		if runtime.GOOS == "windows" {
			key = strings.ToUpper(key)
		}
		if pos, exists := index[key]; exists {
			out[pos] = item
			continue
		}
		index[key] = len(out)
		out = append(out, item)
	}
	return out
}

// Shutdown 停止所有任務並釋放資源（§2.9.2 生命週期步驟）。
func (a *App) Shutdown(ctx context.Context) error {
	var errs []error
	a.closeOnce.Do(func() {
		a.closed.Store(true)
		if a.onEventCancel != nil {
			a.onEventCancel()
		}
		grace := 3 * time.Second
		if ctx != nil {
			if deadline, ok := ctx.Deadline(); ok {
				if remaining := time.Until(deadline); remaining > 0 && remaining < grace {
					grace = remaining
				}
			}
		}
		if a.jobs != nil {
			if err := a.jobs.StopAll(grace); err != nil {
				errs = append(errs, err)
			}
			// 停止並釋放外部終端窗口管理器（v2：構建/服務都在獨立窗口中執行）。
			if tr := a.jobs.termRunner(); tr != nil {
				tr.StopAll(true)
				if err := tr.Close(); err != nil {
					errs = append(errs, err)
				}
			}
		}
		if a.runner != nil {
			if err := a.runner.Close(); err != nil {
				errs = append(errs, err)
			}
		}
		if a.cancel != nil {
			a.cancel()
		}
		a.detectWG.Wait()
		a.bus.Close()
	})
	return errors.Join(errs...)
}

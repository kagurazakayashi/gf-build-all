package ui

// 本檔實作「操作面板」頁（dashboard/overview），並集中放置三個業務頁
// （dashboard/backend/frontend）共用的輔助型別與純函式：
//
//   - projectIniDefaults：從目標倉庫 build.ini 讀出的表單初始值（只讀，
//     絕不寫回目標倉庫；使用者修改存到 options.json）。
//   - taskSequencer：以 app.Bus 的 EvJobDone 事件串接多個非同步動作
//     （例如「前端 Web 建構 → 部署 → 後端發佈建構」）。
//   - 各頁共用的文案/狀態/路徑小工具。
//
// 執行緒規則：所有 Fyne 物件操作都在 Fyne 主 goroutine；app.Bus 回呼只
// 透過 fyne.Do 排入處理，與 page_maintenance.go 的模式一致。

import (
	"runtime"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/kagurazakayashi/gf-build-all/internal/app"
	"github.com/kagurazakayashi/gf-build-all/internal/build"
	"github.com/kagurazakayashi/gf-build-all/internal/env"
	"github.com/kagurazakayashi/gf-build-all/internal/ini"
	"github.com/kagurazakayashi/gf-build-all/internal/project"
)

// defaultQuickTags 是快速建構的預設 tags（與 run.bat 慣例、docs §4.2 一致）。
const defaultQuickTags = "lang_zh_cn,alert,alert_advanced,mqtt,mqttedit,modbus,http_recv,timedata"

// commonReleasePatterns 是發佈建構常見的 GOOS/GOARCH 目標（供平台勾選清單）。
var commonReleasePatterns = []string{
	"windows/amd64",
	"windows/arm64",
	"linux/amd64",
	"linux/arm64",
	"darwin/amd64",
	"darwin/arm64",
}

// currentHostTarget 回傳目前主機的 GOOS/GOARCH 目標字串。
func currentHostTarget() string {
	return runtime.GOOS + "/" + runtime.GOARCH
}

// projectIniDefaults 是 build.ini 的表單初始值（只讀）。
type projectIniDefaults struct {
	// 後端（<repo>/build.ini）
	backendName       string
	backendVersion    string
	backendTargets    []string
	backendJobs       int
	backendTags       string
	backendAnalyze    bool
	backendL10n       bool
	backendCGO        bool
	backendAppIcon    string
	backendIdentifier string

	// 前端（<repo>/frontend/build.ini）
	frontendTargets    []string
	frontendJobs       int
	frontendAnalyze    bool
	frontendL10n       bool
	frontendIcon       bool
	frontendBaseHref   string
	frontendEmbedFonts bool
	frontendProxy      string
}

// loadProjectIniDefaults 讀取目前專案的 build.ini 初始值。
//
// 解析失敗或檔案不存在時回落到內建預設；本函式只讀取檔案，不寫入。
func loadProjectIniDefaults(p *project.Project) projectIniDefaults {
	d := projectIniDefaults{
		backendJobs:      0,
		backendAnalyze:   true,
		backendL10n:      true,
		frontendJobs:     0,
		frontendAnalyze:  true,
		frontendL10n:     true,
		frontendIcon:     false, // 與 build_web.bat / build_all.bat 一致（腳本統一傳 off）
		frontendBaseHref: "/", frontendEmbedFonts: false,
	}
	if p == nil {
		return d
	}
	if p.Backend != nil && p.Backend.BuildINI != "" {
		if f, err := ini.Parse(p.Backend.BuildINI); err == nil {
			d.backendName = strings.TrimSpace(f.Get("project", "name"))
			d.backendVersion = strings.TrimSpace(f.Get("project", "appver"))
			d.backendTargets = splitCSV(f.Get("platform", "target"))
			d.backendJobs = f.Int("build", "jobs", 0)
			d.backendTags = strings.TrimSpace(f.Get("build", "tags"))
			d.backendAnalyze = f.OnOff("build", "analyze", true)
			d.backendL10n = f.OnOff("build", "l10n", true)
			d.backendCGO = f.OnOff("build", "cgo", false)
			d.backendAppIcon = strings.TrimSpace(f.Get("desktop", "appicon"))
			d.backendIdentifier = strings.TrimSpace(f.Get("desktop", "appidentifier"))
		}
	}
	if p.Frontend != nil && p.Frontend.BuildINI != "" {
		if f, err := ini.Parse(p.Frontend.BuildINI); err == nil {
			d.frontendTargets = splitCSV(f.Get("platform", "target"))
			d.frontendJobs = f.Int("build", "jobs", 0)
			d.frontendAnalyze = f.OnOff("build", "analyze", true)
			d.frontendL10n = f.OnOff("build", "l10n", true)
			d.frontendIcon = f.OnOff("build", "icon", false)
			d.frontendBaseHref = strings.TrimSpace(f.Get("web", "web-base-href"))
			if d.frontendBaseHref == "" {
				d.frontendBaseHref = "/"
			}
			d.frontendEmbedFonts = f.OnOff("web", "web-embed-fonts", false)
			d.frontendProxy = strings.TrimSpace(f.Get("web", "proxy"))
		}
	}
	return d
}

// splitCSV 依逗號切分並去除空白與空項目。
func splitCSV(raw string) []string {
	parts := make([]string, 0)
	for _, item := range strings.Split(raw, ",") {
		item = strings.TrimSpace(item)
		if item != "" {
			parts = append(parts, item)
		}
	}
	return parts
}

// hasSavedProjectOptions 判斷 options.json 是否已有此專案的保存值。
//
// bool 欄位無法區分「未設定」與「設為 false」，因此以整份設定是否為零值
// 判斷：有任一欄位有值時視為使用者保存過，全部以保存值為準；否則使用
// build.ini 與內建預設。
func hasSavedProjectOptions(po app.ProjectOptions) bool {
	return po.Backend.QuickTags != "" || po.Backend.OutputName != "" ||
		po.Backend.Targets != "" || po.Backend.Name != "" || po.Backend.Version != "" ||
		po.Backend.Tags != "" || po.Backend.Jobs != 0 || po.Backend.Analyze ||
		po.Backend.L10n || po.Backend.CGO || po.Backend.Debug || po.Backend.InjectTags ||
		len(po.Frontend.Targets) > 0 || po.Frontend.BaseHref != "" || po.Frontend.Version != "" ||
		po.Frontend.Name != "" || po.Frontend.Jobs != 0 || po.Frontend.Analyze ||
		po.Frontend.L10n || po.Frontend.Icon || po.Frontend.EmbedFonts ||
		po.Frontend.Proxy != "" || po.Frontend.SyncBeforeBuild || po.Frontend.DeployWebAfterBuild ||
		po.Run.Exe != "" || po.Run.Args != "" || len(po.Run.Env) > 0 || po.Debug.Device != "" ||
		po.Debug.ExtraArgs != ""
}

// quickOptionsFor 回傳此專案目前（保存值優先）的快速建構參數。
func quickOptionsFor(a *app.App) build.BackendQuickOptions {
	proj := a.Project()
	defaults := loadProjectIniDefaults(proj)
	opts := build.BackendQuickOptions{
		Tags:  splitCSV(defaultQuickTags),
		Debug: true,
	}
	if proj != nil {
		opts.Root = proj.Root
	}
	po := a.ProjectOptions()
	if hasSavedProjectOptions(po) {
		if tags := splitCSV(po.Backend.QuickTags); len(tags) > 0 {
			opts.Tags = tags
		}
		opts.Debug = po.Backend.Debug
		opts.ExeName = strings.TrimSpace(po.Backend.OutputName)
	}
	_ = defaults
	return opts
}

// releaseOptionsFor 回傳此專案目前（保存值優先）的發佈建構參數。
func releaseOptionsFor(a *app.App) build.BackendReleaseOptions {
	proj := a.Project()
	defaults := loadProjectIniDefaults(proj)
	jobs := defaults.backendJobs
	opts := build.BackendReleaseOptions{
		Targets: strings.Join(defaults.backendTargets, ","),
		Jobs:    &jobs,
		Analyze: boolPtrValue(defaults.backendAnalyze),
		L10n:    boolPtrValue(defaults.backendL10n),
		Cgo:     boolPtrValue(defaults.backendCGO),
		Version: defaults.backendVersion,
		Name:    defaults.backendName,
		Tags:    splitCSV(defaults.backendTags),
	}
	if opts.Targets == "" {
		// 一鍵全建置不應意外變成「全部平台」的長時間建置：預設只建目前主機。
		opts.Targets = currentHostTarget()
	}
	if proj != nil {
		opts.Root = proj.Root
	}
	po := a.ProjectOptions()
	if hasSavedProjectOptions(po) {
		if strings.TrimSpace(po.Backend.Targets) != "" {
			opts.Targets = po.Backend.Targets
		}
		savedJobs := po.Backend.Jobs
		opts.Jobs = &savedJobs
		opts.Analyze = boolPtrValue(po.Backend.Analyze)
		opts.L10n = boolPtrValue(po.Backend.L10n)
		opts.Cgo = boolPtrValue(po.Backend.CGO)
		opts.Version = po.Backend.Version
		opts.Name = po.Backend.Name
		opts.Tags = splitCSV(po.Backend.Tags)
		opts.InjectTags = po.Backend.InjectTags
	}
	return opts
}

// boolPtrValue 回傳 bool 指標（Options 指標欄位表示「有明確覆寫」）。
func boolPtrValue(v bool) *bool { return &v }

// backendBinDir 回傳後端發佈產物目錄（<repo>/bin）。
func backendBinDir(proj *project.Project) string {
	if proj == nil || proj.Backend == nil {
		return ""
	}
	return proj.Backend.BinDir
}

// seqStep 是組合任務中的一個步驟。
type seqStep struct {
	// run 送出動作並回傳 app.Result。
	run func() app.Result
	// noWait 為 true 時，動作送出即視為完成（例如啟動常駐後端）。
	noWait bool
}

// taskSequencer 以 EvJobDone 串接多個非同步 app 動作。
//
// 使用方式：頁面在按住事件處理常式中呼叫 start()；Bus 收到 EvJobDone 時
// 呼叫 handleDone()；全部步驟成功或任一步驟失敗時呼叫 onFinish。
// 所有方法都必須在 Fyne 主 goroutine 呼叫。
type taskSequencer struct {
	steps    []seqStep
	index    int
	jobID    string
	running  bool
	onFinish func(success bool, message string)
}

// start 開始執行一串步驟；onFinish 在全部完成或失敗時被呼叫。
func (s *taskSequencer) start(a *app.App, steps []seqStep, onFinish func(bool, string)) {
	if s.running {
		return
	}
	s.steps = steps
	s.index = -1
	s.jobID = ""
	s.running = true
	s.onFinish = onFinish
	s.next(a)
}

// active 回傳是否仍有組合任務在執行。
func (s *taskSequencer) active() bool { return s.running }

// next 執行下一個步驟；同步步驟會立即遞迴到再下一步（步驟數少，深度有限）。
func (s *taskSequencer) next(a *app.App) {
	s.jobID = ""
	s.index++
	if s.index >= len(s.steps) {
		s.finish(true, "")
		return
	}
	step := s.steps[s.index]
	if step.run == nil {
		s.finish(false, a.T("error.unknown"))
		return
	}
	res := step.run()
	if !res.OK {
		s.finish(false, a.ErrorText(res.Err))
		return
	}
	if step.noWait || strings.TrimSpace(res.JobID) == "" {
		s.next(a)
		return
	}
	s.jobID = res.JobID
}

// handleDone 處理 EvJobDone；回傳 true 表示此事件屬於本組合任務。
func (s *taskSequencer) handleDone(a *app.App, job app.JobInfo) bool {
	if !s.running || s.jobID == "" || job.ID != s.jobID {
		return false
	}
	s.jobID = ""
	if job.State == app.JobDone {
		s.next(a)
		return true
	}
	message := job.Err
	if message == "" {
		message = a.T("status.failed")
	}
	s.finish(false, message)
	return true
}

// finish 結束組合任務並回報結果。
func (s *taskSequencer) finish(success bool, message string) {
	s.running = false
	s.jobID = ""
	s.steps = nil
	s.index = -1
	if s.onFinish != nil {
		s.onFinish(success, message)
	}
}

// jobStateText 將 Job 狀態轉為在地化文字。
func jobStateText(a *app.App, state app.JobState) string {
	switch state {
	case app.JobRunning:
		return a.T("status.running")
	case app.JobStopping:
		return a.T("status.stopping")
	case app.JobDone:
		return a.T("status.succeeded")
	case app.JobFailed:
		return a.T("status.failed")
	case app.JobCanceled:
		return a.T("status.cancelled")
	default:
		return a.T("status.notStarted")
	}
}

// jobStateSeverity 將 Job 狀態轉為徽章等級。
func jobStateSeverity(state app.JobState) Severity {
	switch state {
	case app.JobRunning, app.JobStopping:
		return SevInfo
	case app.JobDone:
		return SevSuccess
	case app.JobFailed:
		return SevDanger
	case app.JobCanceled:
		return SevWarning
	default:
		return SevNeutral
	}
}

// tryNavigate 透過 shell 注入的導覽函式切換頁面。
//
// pageNavigator 由 page_maintenance.go 定義；main.go 需呼叫
// ui.SetPageNavigator(u.NavigateTo) 才會生效（未接線時回傳 false）。
func tryNavigate(key string) bool {
	if pageNavigator == nil {
		return false
	}
	pageNavigator(key)
	return true
}

// showResultDialog 以對話框顯示動作失敗原因（含「查看控制台」入口）。
func showResultDialog(a *app.App, titleKey string, res app.Result, openConsole func()) {
	if res.OK || res.Err == nil {
		return
	}
	detail := res.Err.Detail
	text := a.ErrorText(res.Err)
	body := container.NewVBox(wrappingLabel(text))
	if strings.TrimSpace(detail) != "" && detail != text {
		body.Add(widget.NewSeparator())
		body.Add(wrappingLabel(a.T("dialog.errorDetails.details")))
		entry := widget.NewMultiLineEntry()
		entry.SetText(detail)
		entry.Wrapping = fyne.TextWrapWord
		entry.SetMinRowsVisible(4)
		entry.Disable()
		body.Add(entry)
	}
	d := dialog.NewCustom(a.T(titleKey), a.T("action.close"), container.NewVScroll(body), currentWindow())
	d.Resize(fyne.NewSize(560, 360))
	if openConsole != nil {
		body.Add(widget.NewButtonWithIcon(a.T("action.viewConsole"), theme.ListIcon(), func() {
			d.Hide()
			openConsole()
		}))
	}
	d.Show()
}

// statusBadgeRow 建立「徽章 + 說明」的一列。
func statusBadgeRow(badge *Badge, label *widget.Label) fyne.CanvasObject {
	return container.NewHBox(badge.Object(), label)
}

// infoRow 建立「標籤: 值」的唯讀資訊列。
//
// 標籤與值之間使用半形冒號：i18n 沒有通用的「標籤: 值」模板鍵，而全形冒號
// 直接拼接在四語切換時會與其他語言的標點不一致，因此統一使用半形。
func infoRow(label, value string) fyne.CanvasObject {
	l := widget.NewLabel(label + ": ")
	l.Importance = widget.LowImportance
	v := widget.NewLabel(value)
	v.Selectable = true
	return container.NewBorder(nil, nil, l, nil, v)
}

// overviewPage 是操作面板頁的可變狀態。
type overviewPage struct {
	a  *app.App
	tr pageTr

	host *fyne.Container
	root fyne.CanvasObject

	infoBar *InfoBar

	projectName   *widget.Label
	projectPath   *widget.Label
	projectTime   *widget.Label
	toolsLabel    *widget.Label
	backendBadge  *Badge
	backendDesc   *widget.Label
	frontendBadge *Badge
	frontendDesc  *widget.Label
	scriptBadge   *Badge
	scriptDesc    *widget.Label
	buildBadge    *Badge
	buildDesc     *widget.Label
	healthBox     *fyne.Container
	healthHost    *fyne.Container
	tasksBox      *fyne.Container
	recentBox     *fyne.Container
	actionsBox    *fyne.Container

	lastLang  string
	seq       taskSequencer
	cancelSub func()
}

// NewDashboardPage 建立操作面板頁（與 ui.PageFactory.New 的用法相容）。
// NewDashboardPage 建立操作面板頁。
//
// 回傳實際的 *fyne.Container（Fyne v2.8 的渲染器只認具體 *fyne.Container 或
// fyne.Widget；嵌入包裝型別不會被渲染）。頁面自行訂閱 app.Bus 的事件，
// 語言變更時就地重建內容，不依賴外殼呼叫 Page.Refresh。
func NewDashboardPage(a *app.App) fyne.CanvasObject {
	p := &overviewPage{a: a, tr: pageTr{a: a}, lastLang: string(a.Lang())}
	p.host = container.NewStack()
	p.build()
	return p.host
}

// build 依目前語言組裝頁面。
func (p *overviewPage) build() {
	p.infoBar = newInfoBar(pagePalette)
	p.projectName = widget.NewLabel("")
	p.projectPath = widget.NewLabel("")
	p.projectPath.Selectable = true
	p.projectPath.Wrapping = fyne.TextWrapWord
	p.projectTime = widget.NewLabel("")
	p.toolsLabel = wrappingLabel("")
	p.backendBadge = newBadge(pagePalette)
	p.backendDesc = wrappingLabel("")
	p.frontendBadge = newBadge(pagePalette)
	p.frontendDesc = wrappingLabel("")
	p.scriptBadge = newBadge(pagePalette)
	p.scriptDesc = wrappingLabel("")
	p.buildBadge = newBadge(pagePalette)
	p.buildDesc = wrappingLabel("")
	p.healthBox = container.NewVBox()
	p.healthHost = container.NewVBox()
	p.tasksBox = container.NewVBox()
	p.recentBox = container.NewVBox()
	p.actionsBox = container.NewHBox()

	header := newPageHeader(pagePalette)
	header.SetTitle(p.tr.t("nav.overview"))
	header.SetSubtitle(p.tr.t("overview.subtitle"))
	// 頁頭不放右側操作按鈕：1280/1024 寬時容易被視窗右緣裁切，
	// 且「選擇項目」在頂部欄已有入口。只保留「重新檢測」並放到可換行的
	// 內容列（GridWrap 在窄窗自動換行）。
	recheckButton := widget.NewButtonWithIcon(p.tr.t("settings.tools.recheck"),
		theme.ViewRefreshIcon(), func() {
			res := p.a.RefreshTools()
			if !res.OK {
				showResultDialog(p.a, "dialog.title.error", res, navigateToConsole)
				return
			}
			p.infoBar.Show(SevInfo, p.tr.t("settings.tools.checking"), 0)
		})
	headerActions := container.NewGridWrap(fyne.NewSize(180, 36), recheckButton)

	projectCard := widget.NewCard("", "", container.NewVBox(
		container.NewHBox(
			mutedLabel(p.tr.t("project.current")),
			p.projectName,
			widget.NewButtonWithIcon(p.tr.t("project.redetect"), theme.ViewRefreshIcon(), func() {
				proj := p.a.Project()
				if proj == nil {
					p.infoBar.Show(SevWarning, p.tr.t("project.required"), 0)
					return
				}
				res := p.a.OpenProject(proj.Root)
				if !res.OK {
					showResultDialog(p.a, "project.detectFailed", res, nil)
					return
				}
				p.infoBar.ShowSuccess(p.tr.t("project.detectSucceeded"), "", nil)
			}),
		),
		infoRow(p.tr.t("project.path"), ""),
		p.projectPath,
		p.projectTime,
		p.toolsLabel,
	))

	backendCard := widget.NewCard(p.tr.t("nav.backend"), "", container.NewVBox(
		statusBadgeRow(p.backendBadge, p.backendDesc),
		newHint(pagePalette, p.tr.t("overview.backend.summary")),
		container.NewHBox(
			widget.NewButtonWithIcon(p.tr.t("overview.openBackend"), theme.ListIcon(), func() {
				tryNavigate("backend")
			}),
			widget.NewButton(p.tr.t("build.start"), func() {
				p.startQuickBuildAndRestart()
			}),
		),
	))
	frontendCard := widget.NewCard(p.tr.t("nav.frontend"), "", container.NewVBox(
		statusBadgeRow(p.frontendBadge, p.frontendDesc),
		newHint(pagePalette, p.tr.t("overview.frontend.summary")),
		container.NewHBox(
			widget.NewButtonWithIcon(p.tr.t("overview.openFrontend"), theme.ListIcon(), func() {
				tryNavigate("frontend")
			}),
			widget.NewButton(p.tr.t("frontend.build.buildWeb"), p.startWebBuild),
		),
	))
	scriptCard := widget.NewCard(p.tr.t("nav.scripts"), "", container.NewVBox(
		statusBadgeRow(p.scriptBadge, p.scriptDesc),
		newHint(pagePalette, p.tr.t("build.extraArgs")),
		container.NewHBox(
			widget.NewButtonWithIcon(p.tr.t("overview.viewScripts"), theme.ListIcon(), func() {
				tryNavigate("scripts")
			}),
		),
	))

	cards := container.NewGridWrap(fyne.NewSize(340, 250), backendCard, frontendCard, scriptCard)

	tasksCard := widget.NewCard(p.tr.t("overview.currentTasks"), "", container.NewVBox(
		p.tasksBox,
		container.NewHBox(
			widget.NewButtonWithIcon(p.tr.t("action.viewAll"), theme.ListIcon(), func() {
				navigateToConsole()
			}),
		),
	))

	p.actionsBox.Objects = []fyne.CanvasObject{
		widget.NewButtonWithIcon(p.tr.t("build.start"), theme.MediaPlayIcon(), p.startFullBuild),
		widget.NewButtonWithIcon(p.tr.t("backend.quick.buildAndRestart"), theme.ViewRefreshIcon(), p.startQuickBuildAndRestart),
		widget.NewButtonWithIcon(p.tr.t("action.viewConsole"), theme.ListIcon(), func() {
			navigateToConsole()
		}),
		widget.NewButtonWithIcon(p.tr.t("nav.settings"), theme.SettingsIcon(), func() {
			tryNavigate("settings")
		}),
	}
	p.actionsBox.Refresh()
	actionsCard := widget.NewCard("", "", container.NewVBox(
		statusBadgeRow(p.buildBadge, p.buildDesc),
		newHint(pagePalette, strings.Join([]string{
			p.tr.t("frontend.build.buildWeb"),
			p.tr.t("frontend.build.deployWeb"),
			p.tr.t("backend.release.tab"),
		}, " → ")),
		container.NewHBox(p.actionsBox.Objects...),
	))

	recentCard := widget.NewCard(p.tr.t("project.recent"), "", p.recentBox)

	p.root = container.NewVScroll(container.NewVBox(
		header.Object(),
		p.infoBar.Object(),
		headerActions,
		p.healthHost,
		projectCard,
		cards,
		actionsCard,
		tasksCard,
		recentCard,
	))
	if p.host == nil {
		p.host = container.NewStack()
	}
	p.host.Objects = []fyne.CanvasObject{p.root}
	p.host.Refresh()

	p.subscribe()
	p.refresh()
}

// severity 依主題變體回傳資訊條等級（用於「偵測中」等中性提示）。
func (p *overviewPage) severity(kind string) Severity {
	switch kind {
	case "status.detecting":
		return SevInfo
	default:
		return SevInfo
	}
}

// subscribe 訂閱 app 事件（單實例頁面存活期間有效）。
func (p *overviewPage) subscribe() {
	if p.cancelSub != nil {
		return
	}
	p.cancelSub = p.a.Bus().Subscribe(func(ev app.Event) {
		switch ev.Type {
		case app.EvJobStarted, app.EvJobStep, app.EvJobDone:
			if ev.Job == nil {
				return
			}
			job := *ev.Job
			fyne.Do(func() { p.handleJobEvent(ev.Type, job) })
		case app.EvPrefs:
			fyne.Do(p.handlePrefs)
		case app.EvProject, app.EvTools, app.EvHealth:
			fyne.Do(p.refresh)
		}
	})
}

// handlePrefs 處理偏好事件：語言變更時重建整頁，其餘只刷新狀態。
func (p *overviewPage) handlePrefs() {
	if lang := string(p.a.Lang()); lang != p.lastLang {
		p.lastLang = lang
		p.build()
		return
	}
	p.refresh()
}

// handleJobEvent 處理任務事件：推進組合任務並更新徽章。
func (p *overviewPage) handleJobEvent(t app.EventType, job app.JobInfo) {
	if p.seq.active() && p.seq.handleDone(p.a, job) {
		// 組合任務已處理；繼續刷新下方摘要。
	}
	p.refreshBuildStatus()
	if t == app.EvJobDone && p.seq.active() && job.ID == p.seq.jobID {
		// 由 handleDone 處理；理論上不會走到這裡。
	}
}

// refresh 更新所有動態資訊。
func (p *overviewPage) refresh() {
	if p.root == nil {
		return
	}
	snap := p.a.Snapshot()
	proj := snap.Project

	// 專案資訊。
	if proj != nil {
		p.projectName.SetText(proj.Name)
		p.projectPath.SetText(proj.Root)
		p.projectTime.SetText(p.tr.t("project.detectedAt",
			"time", p.a.ProjectDetectedAt().Format("15:04:05")))
	} else {
		p.projectName.SetText(p.tr.t("project.none"))
		p.projectPath.SetText("")
		p.projectTime.SetText(p.tr.t("project.empty.description"))
	}
	p.toolsLabel.SetText(p.toolsSummary(snap.Tools))

	// 能力卡片。
	if proj != nil && proj.Backend != nil {
		p.backendBadge.Set(SevSuccess, p.tr.t("status.available"))
		p.backendDesc.SetText(p.backendShortSummary(proj))
	} else {
		p.backendBadge.Set(SevNeutral, p.tr.t("status.unavailable"))
		p.backendDesc.SetText(p.tr.t("overview.capabilityMissing", "name", "go.mod"))
	}
	if proj != nil && proj.Frontend != nil {
		p.frontendBadge.Set(SevSuccess, p.tr.t("status.available"))
		p.frontendDesc.SetText(p.frontendShortSummary(proj))
	} else {
		p.frontendBadge.Set(SevNeutral, p.tr.t("status.unavailable"))
		p.frontendDesc.SetText(p.tr.t("overview.capabilityMissing", "name", "frontend/pubspec.yaml"))
	}
	if proj != nil {
		p.scriptBadge.Set(SevInfo, p.tr.t("overview.scriptCount", "count", len(proj.Scripts)))
		if len(proj.Scripts) > 0 {
			p.scriptDesc.SetText(p.tr.t("overview.recentScript", "name", proj.Scripts[0].Name))
		} else {
			p.scriptDesc.SetText(p.tr.t("build.noArtifacts"))
		}
	} else {
		p.scriptBadge.Set(SevNeutral, p.tr.t("status.unavailable"))
		p.scriptDesc.SetText(p.tr.t("project.required"))
	}

	p.refreshBuildStatus()
	p.refreshHealth(snap.Health)
	p.refreshTasks(snap)
	p.refreshRecent()
}

// toolsSummary 產生必要工具鏈的狀態摘要（名稱與版本為技術資訊）。
func (p *overviewPage) toolsSummary(tools env.Tools) string {
	items := []env.Tool{tools.Go, tools.Dart, tools.Flutter, tools.Git}
	parts := make([]string, 0, len(items))
	for _, tool := range items {
		name := tool.Name
		if name == "" {
			continue
		}
		version := tool.Version
		if version == "" {
			version = p.tr.t("status.unknown")
		}
		state := p.tr.t("status.notFound")
		if tool.Found {
			state = p.tr.t("status.found")
		}
		// 名稱與版本是技術資訊；狀態用在地化文字，括號統一用半形以配合
		// 四語切換（全形括號在日文/英文語境會顯得不一致）。
		parts = append(parts, name+" "+version+" ("+state+")")
	}
	if len(parts) == 0 {
		return p.tr.t("settings.tools.checking")
	}
	return p.tr.t("settings.tools") + ": " + strings.Join(parts, " · ")
}

// backendShortSummary 產生後端能力摘要（技術名稱不翻譯）。
func (p *overviewPage) backendShortSummary(proj *project.Project) string {
	parts := []string{proj.Backend.Module}
	if proj.Backend.GoBuildAllDir != "" {
		parts = append(parts, "go-build-all")
	}
	if proj.Backend.BuildINI != "" {
		parts = append(parts, "build.ini")
	}
	return joinNonEmpty(" · ", parts)
}

// frontendShortSummary 產生前端能力摘要。
func (p *overviewPage) frontendShortSummary(proj *project.Project) string {
	parts := []string{"Flutter"}
	if proj.Frontend.FlutterBuildAllDir != "" {
		parts = append(parts, "flutter-build-all")
	}
	if proj.Frontend.BuildINI != "" {
		parts = append(parts, "build.ini")
	}
	return joinNonEmpty(" · ", parts)
}

// refreshBuildStatus 更新「目前任務」徽章與摘要。
func (p *overviewPage) refreshBuildStatus() {
	snap := p.a.Snapshot()
	running := 0
	for _, job := range snap.Jobs {
		if job.Running() {
			running++
		}
	}
	if p.seq.active() {
		p.buildBadge.Set(SevInfo, p.tr.t("status.running"))
		p.buildDesc.SetText(p.tr.t("build.stepProgress",
			"current", p.seq.index+1, "total", len(p.seq.steps), "name", ""))
		return
	}
	if snap.BuildBusy {
		p.buildBadge.Set(SevInfo, p.tr.t("status.running"))
		p.buildDesc.SetText(p.tr.t("status.runningCount", "count", running))
		return
	}
	p.buildBadge.Set(SevNeutral, p.tr.t("status.ready"))
	p.buildDesc.SetText(p.tr.t("overview.subtitle"))
}

// refreshHealth 更新健康問題橫幅；沒有任何問題時整張卡片不渲染（避免空標題）。
func (p *overviewPage) refreshHealth(problems []app.Problem) {
	if p.healthHost == nil {
		return
	}
	if len(problems) == 0 {
		p.healthBox.Objects = nil
		p.healthBox.Refresh()
		p.healthHost.Objects = nil
		p.healthHost.Refresh()
		return
	}
	rows := make([]fyne.CanvasObject, 0, len(problems))
	for _, problem := range problems {
		text := p.a.T(problem.Key, "tool", problem.Detail, "path", problem.Detail,
			"reason", problem.Detail, "error", problem.Detail, "projectName", problem.Detail)
		// 徽章放左側、說明文字放中央並允許換行（HBox 會讓長文字撐出視窗。
		row := container.NewBorder(nil, nil,
			newBadgeSeverity(pagePalette, problem.Sev).Object(),
			nil,
			wrappingLabel(text),
		)
		rows = append(rows, row)
	}
	p.healthBox.Objects = rows
	p.healthBox.Refresh()
	p.healthHost.Objects = []fyne.CanvasObject{
		widget.NewCard(p.tr.t("dialog.title.warning"), "", p.healthBox),
	}
	p.healthHost.Refresh()
}

// refreshTasks 更新目前任務摘要（最多 3 條）。
func (p *overviewPage) refreshTasks(snap app.Snapshot) {
	running := make([]app.JobInfo, 0, len(snap.Jobs))
	for _, job := range snap.Jobs {
		if job.Running() {
			running = append(running, job)
		}
	}
	if len(running) == 0 {
		p.tasksBox.Objects = []fyne.CanvasObject{
			newHint(pagePalette, p.tr.t("overview.noTasks")),
		}
		p.tasksBox.Refresh()
		return
	}
	limit := len(running)
	if limit > 3 {
		limit = 3
	}
	rows := make([]fyne.CanvasObject, 0, limit)
	for i := 0; i < limit; i++ {
		job := running[i]
		duration := time.Since(job.StartedAt)
		if job.StartedAt.IsZero() {
			duration = 0
		}
		badge := newBadge(pagePalette)
		badge.Set(jobStateSeverity(job.State), jobStateText(p.a, job.State))
		rows = append(rows, container.NewBorder(nil, nil,
			badge.Object(),
			widget.NewButtonWithIcon("", theme.ListIcon(), func() {
				navigateToConsole()
			}),
			wrappingLabel(p.tr.t("overview.taskDuration",
				"taskName", job.Title, "duration", shortDuration(duration))),
		))
	}
	p.tasksBox.Objects = rows
	p.tasksBox.Refresh()
}

// refreshRecent 更新最近專案清單（最多 5 筆）。
func (p *overviewPage) refreshRecent() {
	cfg := p.a.Config()
	rows := make([]fyne.CanvasObject, 0, 5)
	if cfg != nil {
		for i, ref := range cfg.Projects {
			if i >= 5 {
				break
			}
			ref := ref
			label := ref.Name
			if label == "" {
				label = ref.Path
			}
			btn := widget.NewButtonWithIcon(label, theme.FolderIcon(), func() {
				p.openProject(ref.Path)
			})
			btn.Alignment = widget.ButtonAlignLeading
			rows = append(rows, btn)
		}
	}
	if len(rows) == 0 {
		rows = append(rows, newHint(pagePalette, p.tr.t("project.noRecent")))
	}
	p.recentBox.Objects = rows
	p.recentBox.Refresh()
}

// openProjectDialog 讓使用者選擇專案目錄並開啟。
func (p *overviewPage) openProjectDialog() {
	d := dialog.NewFolderOpen(func(uri fyne.ListableURI, err error) {
		if err != nil || uri == nil {
			return
		}
		p.openProject(uri.Path())
	}, currentWindow())
	d.Resize(fyne.NewSize(760, 520))
	d.Show()
}

// openProject 開啟指定專案並回報結果。
func (p *overviewPage) openProject(root string) {
	res := p.a.OpenProject(root)
	if !res.OK {
		showResultDialog(p.a, "project.detectFailed", res, nil)
		return
	}
	p.infoBar.ShowSuccess(p.tr.t("project.detectSucceeded"), "", nil)
	p.refresh()
}

// startFullBuild 執行「一鍵全建置」：前端 Web → 部署 → 後端發佈。
func (p *overviewPage) startFullBuild() {
	if p.seq.active() {
		return
	}
	proj := p.a.Project()
	if proj == nil || proj.Frontend == nil || proj.Backend == nil {
		p.infoBar.Show(SevWarning, p.tr.t("project.required"), 0)
		return
	}
	deployTarget := proj.Frontend.WebDistDeployDir
	sourceHint := p.tr.t("frontend.build.deployTargetValue")
	body := container.NewVBox(
		wrappingLabel(p.tr.t("frontend.deploy.confirm.message",
			"source", sourceHint, "target", deployTarget)),
		wrappingLabel(p.tr.t("backend.release.clearWarning", "path", backendBinDir(proj))),
	)
	d := dialog.NewCustomConfirm(
		p.tr.t("backend.release.clearConfirm.title"),
		p.tr.t("backend.release.clearConfirm.confirm"),
		p.tr.t("action.cancel"),
		body,
		func(ok bool) {
			if ok {
				p.runFullBuild()
			}
		},
		currentWindow(),
	)
	d.SetConfirmImportance(widget.DangerImportance)
	d.Show()
}

// runFullBuild 送出完整建置序列。
func (p *overviewPage) runFullBuild() {
	proj := p.a.Project()
	if proj == nil {
		return
	}
	steps := []seqStep{
		{run: func() app.Result {
			return p.a.FrontendBuild(build.FrontendOptions{
				Root:    proj.Root,
				Targets: []string{"web"},
				Icon:    boolPtrValue(false),
			})
		}},
		{run: func() app.Result {
			return p.a.DeployWeb(build.WebDeployOptions{Root: proj.Root})
		}},
		{run: func() app.Result {
			return p.a.ReleaseBuild(releaseOptionsFor(p.a))
		}},
	}
	p.seq.start(p.a, steps, func(success bool, message string) {
		if success {
			p.infoBar.ShowSuccess(p.tr.t("backend.release.succeeded"), "", nil)
			p.refresh()
			return
		}
		p.infoBar.ShowError(message, p.tr.t("action.viewConsole"), navigateToConsole)
		p.refresh()
	})
	p.infoBar.Show(SevInfo, p.tr.t("build.started", "target", p.tr.t("backend.release.tab")), 0)
}

// startWebBuild 只執行前端 Web 建置。
func (p *overviewPage) startWebBuild() {
	proj := p.a.Project()
	if proj == nil || proj.Frontend == nil {
		p.infoBar.Show(SevWarning, p.tr.t("project.required"), 0)
		return
	}
	res := p.a.FrontendBuild(build.FrontendOptions{
		Root:    proj.Root,
		Targets: []string{"web"},
		Icon:    boolPtrValue(false),
	})
	if !res.OK {
		showResultDialog(p.a, "frontend.build.description", res, navigateToConsole)
		return
	}
	p.infoBar.Show(SevInfo, p.tr.t("build.started", "target", p.tr.t("platform.web")), 0)
}

// startQuickBuildAndRestart 執行「快速建置並重啟」序列。
func (p *overviewPage) startQuickBuildAndRestart() {
	if p.seq.active() {
		return
	}
	proj := p.a.Project()
	if proj == nil || proj.Backend == nil {
		p.infoBar.Show(SevWarning, p.tr.t("project.required"), 0)
		return
	}
	steps := []seqStep{
		{run: func() app.Result {
			return p.a.QuickBuild(quickOptionsFor(p.a))
		}},
		{run: func() app.Result {
			// 停止舊實例：未執行時的回報可忽略，不視為失敗。
			_ = p.a.StopBackend()
			return p.a.RunBackend(app.RunBackendOptions{})
		}, noWait: true},
	}
	p.seq.start(p.a, steps, func(success bool, message string) {
		if success {
			p.infoBar.ShowSuccess(p.tr.t("backend.run.restartSucceeded"), "", nil)
		} else {
			p.infoBar.ShowError(message, p.tr.t("action.viewConsole"), navigateToConsole)
		}
		p.refresh()
	})
	p.infoBar.Show(SevInfo, p.tr.t("backend.run.restart"), 0)
}

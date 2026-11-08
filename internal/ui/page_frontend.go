package ui

// 本檔實作「前端」頁：建構與除錯兩個子頁籤。
//
// 對齊 docs/ui-design.md §5.6–§5.7 與 docs/architecture.md §4.3：
//   - 建構目標以目前作業系統可用者為準，不可用的平台仍顯示但停用並說明。
//   - analyze/l10n/icon 等初值讀 frontend/build.ini（經 options.json 保存值優先）。
//   - 「建構＋自動部署」在送出前一次確認整個序列（不在流程中途彈窗）。
//   - 除錯使用行式 stdin（r/R/q 與自訂一行），非完整終端模擬。

import (
	"context"
	"runtime"
	"strconv"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/kagurazakayashi/gf-build-all/internal/app"
	"github.com/kagurazakayashi/gf-build-all/internal/build"
)

// frontendTargetOrder 是前端頁顯示的目標平台順序。
var frontendTargetOrder = []string{"web", "windows", "linux", "android", "macos", "ios"}

// frontendTargetAvailable 回傳目標平台是否可在目前主機建構。
func frontendTargetAvailable(target string) bool {
	switch runtime.GOOS {
	case "windows":
		return target == "web" || target == "windows" || target == "android"
	case "linux":
		return target == "web" || target == "linux" || target == "android"
	case "darwin":
		return target == "web" || target == "macos" || target == "ios" || target == "android"
	default:
		return target == "web"
	}
}

// frontendForm 是前端頁的表單模型。
type frontendForm struct {
	targets     map[string]bool
	analyze     bool
	l10n        bool
	icon        bool
	embedFonts  bool
	jobs        string
	version     string
	baseHref    string
	proxy       string
	proxySet    bool
	syncBefore  bool
	deployAfter bool

	debugDevice    string
	debugExtraArgs string
	devices        []build.Device
	devicesRaw     string
}

// frontendPage 是前端頁的可變狀態。
type frontendPage struct {
	a  *app.App
	tr pageTr

	host    *fyne.Container
	root    fyne.CanvasObject
	infoBar *InfoBar
	tabs    *container.AppTabs

	statusBadge *Badge
	statusLabel *widget.Label

	targetChecks  map[string]*widget.Check
	analyzeCheck  *widget.Check
	l10nCheck     *widget.Check
	iconCheck     *widget.Check
	embedCheck    *widget.Check
	syncCheck     *widget.Check
	deployCheck   *widget.Check
	jobsEntry     *widget.Entry
	versionEntry  *widget.Entry
	baseHrefEntry *widget.Entry
	proxyEntry    *widget.Entry
	proxyHint     *widget.Label
	buildButtons  []*widget.Button

	deviceSelect *widget.Select
	deviceHint   *widget.Label
	deviceRaw    *widget.Entry
	deviceRawRow *fyne.Container
	debugArgs    *widget.Entry
	debugBadge   *Badge
	debugInfo    *widget.Label
	debugButtons []*widget.Button
	stdinEntry   *widget.Entry
	stdinButtons []*widget.Button

	form        frontendForm
	lastLang    string
	seq         taskSequencer
	cancelSub   func()
	devicesDone bool
	devicesBusy bool
	debugJobID  string
}

// NewFrontendPage 建立前端頁（與 ui.PageFactory.New 的用法相容）。
// NewFrontendPage 建立前端頁。
//
// 回傳實際的 *fyne.Container（Fyne v2.8 渲染器不渲染嵌入包裝型別）；頁面
// 自行訂閱 app.Bus，語言變更時就地重建內容。頁面在建立時（第一次被切換到）
// 觸發一次裝置偵測，之後由「刷新設備」按鈕或事件驅動。
func NewFrontendPage(a *app.App) fyne.CanvasObject {
	p := &frontendPage{a: a, tr: pageTr{a: a}, form: frontendFormFromApp(a), lastLang: string(a.Lang())}
	p.host = container.NewStack()
	p.build()
	p.refreshDevices()
	return p.host
}

// frontendFormFromApp 依保存值 → build.ini → 內建預設組出表單模型。
func frontendFormFromApp(a *app.App) frontendForm {
	proj := a.Project()
	d := loadProjectIniDefaults(proj)
	f := frontendForm{
		targets:     map[string]bool{},
		analyze:     d.frontendAnalyze,
		l10n:        d.frontendL10n,
		icon:        d.frontendIcon,
		embedFonts:  d.frontendEmbedFonts,
		jobs:        "0",
		baseHref:    d.frontendBaseHref,
		proxy:       d.frontendProxy,
		proxySet:    d.frontendProxy != "",
		syncBefore:  true,
		deployAfter: true,
	}
	if d.frontendJobs != 0 {
		f.jobs = itoa(d.frontendJobs)
	}
	for _, target := range d.frontendTargets {
		if frontendTargetAvailable(target) {
			f.targets[target] = true
		}
	}
	if len(f.targets) == 0 {
		f.targets["web"] = true
	}
	po := a.ProjectOptions()
	if hasSavedProjectOptions(po) {
		f.targets = map[string]bool{}
		for _, target := range po.Frontend.Targets {
			if frontendTargetAvailable(target) {
				f.targets[target] = true
			}
		}
		if len(f.targets) == 0 {
			f.targets["web"] = true
		}
		f.analyze = po.Frontend.Analyze
		f.l10n = po.Frontend.L10n
		f.icon = po.Frontend.Icon
		f.embedFonts = po.Frontend.EmbedFonts
		if po.Frontend.Jobs != 0 {
			f.jobs = itoa(po.Frontend.Jobs)
		}
		f.version = po.Frontend.Version
		if strings.TrimSpace(po.Frontend.BaseHref) != "" {
			f.baseHref = po.Frontend.BaseHref
		}
		if po.Frontend.Proxy != "" {
			f.proxy = po.Frontend.Proxy
			f.proxySet = true
		}
		f.syncBefore = po.Frontend.SyncBeforeBuild
		f.deployAfter = po.Frontend.DeployWebAfterBuild
		f.debugDevice = po.Debug.Device
		f.debugExtraArgs = po.Debug.ExtraArgs
	}
	if strings.TrimSpace(f.debugDevice) == "" {
		f.debugDevice = "windows"
	}
	return f
}

// itoa 是整數轉字串的小工具。
func itoa(value int) string {
	return strconv.Itoa(value)
}

// build 依目前語言組裝頁面。
func (p *frontendPage) build() {
	p.infoBar = newInfoBar(pagePalette)
	p.statusBadge = newBadge(pagePalette)
	p.statusLabel = wrappingLabel("")
	p.statusBadge.Set(SevNeutral, p.tr.t("status.ready"))
	p.statusLabel.SetText(p.tr.t("status.notStarted"))

	header := newPageHeader(pagePalette)
	header.SetTitle(p.tr.t("nav.frontend"))
	header.SetSubtitle(p.tr.t("frontend.build.description"))

	// 語言切換重建時保留目前頁籤。
	previousTab := 0
	if p.tabs != nil {
		previousTab = p.tabs.SelectedIndex()
	}
	statusRow := container.NewHBox(p.statusBadge.Object(), p.statusLabel)
	p.tabs = container.NewAppTabs(
		container.NewTabItem(p.tr.t("frontend.build.tab"), p.buildBuildTab()),
		container.NewTabItem(p.tr.t("frontend.debug.tab"), p.buildDebugTab()),
	)
	p.tabs.SetTabLocation(container.TabLocationTop)
	if previousTab > 0 && previousTab < len(p.tabs.Items) {
		p.tabs.SelectIndex(previousTab)
	}
	p.root = container.NewBorder(
		container.NewVBox(header.Object(), p.infoBar.Object(), statusRow),
		nil, nil, nil,
		p.tabs,
	)
	if p.host == nil {
		p.host = container.NewStack()
	}
	p.host.Objects = []fyne.CanvasObject{p.root}
	p.host.Refresh()
	p.subscribe()
	p.refresh()
}

// buildBuildTab 建立建構子頁。
func (p *frontendPage) buildBuildTab() fyne.CanvasObject {
	p.targetChecks = make(map[string]*widget.Check)
	targetsBox := container.NewVBox()
	disabledHints := container.NewVBox()
	for _, target := range frontendTargetOrder {
		target := target
		label := p.tr.t("platform." + target)
		check := widget.NewCheck(label, func(checked bool) {
			p.form.targets[target] = checked
		})
		check.SetChecked(p.form.targets[target])
		if !frontendTargetAvailable(target) {
			check.Disable()
			disabledHints.Add(newHint(pagePalette,
				p.tr.t("build.targetUnavailable", "target", label,
					"reason", p.tr.t("error.featureUnavailable"))))
		}
		p.targetChecks[target] = check
		targetsBox.Add(check)
	}
	targetCard := widget.NewCard(p.tr.t("build.targetPlatform"), "", container.NewVBox(
		targetsBox,
		disabledHints,
		newHint(pagePalette, p.tr.t("build.currentHostOnly")),
	))

	p.analyzeCheck = widget.NewCheck(p.tr.t("build.analyze"), func(v bool) { p.form.analyze = v })
	p.analyzeCheck.SetChecked(p.form.analyze)
	p.l10nCheck = widget.NewCheck(p.tr.t("build.l10n"), func(v bool) { p.form.l10n = v })
	p.l10nCheck.SetChecked(p.form.l10n)
	p.iconCheck = widget.NewCheck(p.tr.t("frontend.build.iconOption"), func(v bool) { p.form.icon = v })
	p.iconCheck.SetChecked(p.form.icon)
	p.embedCheck = widget.NewCheck(p.tr.t("frontend.build.webEmbedFonts"), func(v bool) {
		p.form.embedFonts = v
	})
	p.embedCheck.SetChecked(p.form.embedFonts)
	p.syncCheck = widget.NewCheck(p.tr.t("frontend.assets.syncBeforeBuild"), func(v bool) {
		p.form.syncBefore = v
	})
	p.syncCheck.SetChecked(p.form.syncBefore)
	p.deployCheck = widget.NewCheck(p.tr.t("frontend.build.deployWeb"), func(v bool) {
		p.form.deployAfter = v
	})
	p.deployCheck.SetChecked(p.form.deployAfter)

	p.jobsEntry = widget.NewEntry()
	p.jobsEntry.SetText(p.form.jobs)
	p.jobsEntry.SetPlaceHolder(p.tr.t("build.jobs.placeholder"))
	p.jobsEntry.OnChanged = func(text string) { p.form.jobs = text }
	p.versionEntry = widget.NewEntry()
	p.versionEntry.SetText(p.form.version)
	p.versionEntry.SetPlaceHolder(p.tr.t("build.version.placeholder"))
	p.versionEntry.OnChanged = func(text string) { p.form.version = text }
	p.baseHrefEntry = widget.NewEntry()
	p.baseHrefEntry.SetText(p.form.baseHref)
	p.baseHrefEntry.SetPlaceHolder(p.tr.t("frontend.build.webBaseHref.placeholder"))
	p.baseHrefEntry.OnChanged = func(text string) { p.form.baseHref = text }
	p.proxyEntry = widget.NewEntry()
	p.proxyEntry.SetPlaceHolder(p.tr.t("frontend.build.proxyMasked"))
	p.proxyEntry.OnChanged = func(text string) {
		text = strings.TrimSpace(text)
		if text == "" {
			return
		}
		p.form.proxy = text
		p.form.proxySet = true
	}
	p.proxyHint = newHint(pagePalette, p.tr.t("frontend.build.proxyHelp"))

	deployTarget := ""
	if proj := p.a.Project(); proj != nil && proj.Frontend != nil {
		deployTarget = proj.Frontend.WebDistDeployDir
	}
	optionsCard := widget.NewCard(p.tr.t("build.options"), "", container.NewVBox(
		container.NewGridWrap(fyne.NewSize(240, 40),
			p.analyzeCheck, p.l10nCheck, p.iconCheck, p.embedCheck, p.syncCheck, p.deployCheck),
		container.NewGridWithColumns(2,
			labeledField(p.tr.t("build.jobs"), p.jobsEntry),
			labeledField(p.tr.t("build.version"), p.versionEntry),
		),
		container.NewGridWithColumns(2,
			labeledField(p.tr.t("frontend.build.webBaseHref"), p.baseHrefEntry),
			labeledField(p.tr.t("frontend.build.proxy"), p.proxyEntry),
		),
		p.proxyHint,
		widget.NewSeparator(),
		infoRow(p.tr.t("frontend.build.deployTarget"), deployTarget),
		newHint(pagePalette, p.tr.t("frontend.build.deployHelp")),
		newHint(pagePalette, p.tr.t("build.noWriteBack")),
	))

	p.buildButtons = []*widget.Button{
		widget.NewButtonWithIcon(p.tr.t("frontend.build.buildWeb"), theme.MediaPlayIcon(), func() {
			p.startBuild([]string{"web"}, p.form.deployAfter)
		}),
		widget.NewButtonWithIcon(p.tr.t("frontend.build.buildSelected"), theme.MediaPlayIcon(), func() {
			p.startBuild(p.selectedTargets(), p.form.deployAfter)
		}),
		widget.NewButtonWithIcon(p.tr.t("frontend.build.buildAll"), theme.MediaPlayIcon(), func() {
			p.startBuild(availableTargets(), p.form.deployAfter)
		}),
		widget.NewButtonWithIcon(p.tr.t("frontend.icon.generate"), theme.ColorChromaticIcon(), p.startGenerateIcons),
		widget.NewButtonWithIcon(p.tr.t("frontend.assets.sync"), theme.DownloadIcon(), p.startSyncAssets),
		widget.NewButtonWithIcon(p.tr.t("action.resetParameters"), theme.ContentUndoIcon(), p.resetBuildForm),
		widget.NewButtonWithIcon(p.tr.t("project.openDirectory"), theme.FolderOpenIcon(), p.openFrontendBinDir),
		widget.NewButtonWithIcon(p.tr.t("action.viewConsole"), theme.ListIcon(), func() { navigateToConsole() }),
	}
	actionCard := widget.NewCard("", "", container.NewVBox(
		container.NewGridWrap(fyne.NewSize(220, 40), p.buildButtons[0], p.buildButtons[1], p.buildButtons[2]),
		container.NewHBox(p.buildButtons[3], p.buildButtons[4], p.buildButtons[5], p.buildButtons[6], p.buildButtons[7]),
	))
	return container.NewVScroll(container.NewVBox(targetCard, optionsCard, actionCard))
}

// openFrontendBinDir 以系統檔案總管開啟 frontend/bin。
func (p *frontendPage) openFrontendBinDir() {
	proj := p.a.Project()
	if proj == nil || proj.Frontend == nil {
		p.showStatus(SevWarning, p.tr.t("project.required"))
		return
	}
	if res := p.a.OpenExternal(proj.Frontend.BinDir); !res.OK {
		showResultDialog(p.a, "error.fileOpen", res, nil)
	}
}

// buildDebugTab 建立除錯子頁。
func (p *frontendPage) buildDebugTab() fyne.CanvasObject {
	p.deviceSelect = widget.NewSelect(nil, func(value string) {
		if id := deviceIDFromLabel(p.form.devices, value); id != "" {
			p.form.debugDevice = id
		}
	})
	p.deviceSelect.PlaceHolder = p.tr.t("frontend.debug.device.placeholder")
	p.deviceHint = newHint(pagePalette, "")
	p.deviceRaw = widget.NewMultiLineEntry()
	p.deviceRaw.SetMinRowsVisible(5)
	p.deviceRaw.Wrapping = fyne.TextWrapWord
	p.deviceRaw.Disable()
	p.deviceRawRow = container.NewVBox(
		wrappingLabel(p.tr.t("frontend.debug.devicesOutput")),
		p.deviceRaw,
	)
	p.deviceRawRow.Hide()

	p.debugArgs = widget.NewEntry()
	p.debugArgs.SetText(p.form.debugExtraArgs)
	p.debugArgs.SetPlaceHolder(p.tr.t("build.extraArgs.placeholder"))
	p.debugArgs.OnChanged = func(text string) { p.form.debugExtraArgs = text }

	p.debugBadge = newBadge(pagePalette)
	p.debugInfo = wrappingLabel(p.tr.t("status.notStarted"))
	p.debugButtons = []*widget.Button{
		widget.NewButtonWithIcon(p.tr.t("frontend.debug.refreshDevices"), theme.ViewRefreshIcon(), p.refreshDevices),
		widget.NewButtonWithIcon(p.tr.t("frontend.debug.start"), theme.MediaPlayIcon(), p.startDebug),
		widget.NewButtonWithIcon(p.tr.t("frontend.debug.stop"), theme.MediaStopIcon(), p.stopDebug),
		widget.NewButtonWithIcon(p.tr.t("action.viewConsole"), theme.ListIcon(), func() { navigateToConsole() }),
	}

	configCard := widget.NewCard(p.tr.t("frontend.debug.config"), "", container.NewVBox(
		labeledField(p.tr.t("frontend.debug.device"), p.deviceSelect),
		p.deviceHint,
		p.deviceRawRow,
		labeledField(p.tr.t("build.extraArgs"), p.debugArgs),
	))

	p.stdinEntry = widget.NewEntry()
	p.stdinEntry.SetPlaceHolder(p.tr.t("frontend.debug.stdinPlaceholder"))
	p.stdinEntry.OnSubmitted = func(text string) { p.sendStdin(text) }
	p.stdinButtons = []*widget.Button{
		widget.NewButton(p.tr.t("frontend.debug.hotReload"), func() { p.sendStdin("r") }),
		widget.NewButton(p.tr.t("frontend.debug.hotRestart"), func() { p.sendStdin("R") }),
		widget.NewButton(p.tr.t("frontend.debug.quit"), func() { p.sendStdin("q") }),
		widget.NewButton(p.tr.t("frontend.debug.sendInput"), func() { p.sendStdin(p.stdinEntry.Text) }),
	}
	interactionCard := widget.NewCard(p.tr.t("frontend.debug.interaction"), "", container.NewVBox(
		newHint(pagePalette, p.tr.t("frontend.debug.interactionHelp")),
		container.NewHBox(p.stdinButtons[0], p.stdinButtons[1], p.stdinButtons[2]),
		container.NewBorder(nil, nil, nil, p.stdinButtons[3], p.stdinEntry),
	))

	statusCard := widget.NewCard("", "", container.NewVBox(
		container.NewHBox(p.debugBadge.Object(), p.debugInfo),
		container.NewGridWrap(fyne.NewSize(200, 40),
			p.debugButtons[0], p.debugButtons[1], p.debugButtons[2], p.debugButtons[3]),
	))
	return container.NewVScroll(container.NewVBox(configCard, statusCard, interactionCard))
}

// selectedTargets 回傳使用者勾選且可用的目標。
func (p *frontendPage) selectedTargets() []string {
	out := make([]string, 0, len(p.form.targets))
	for _, target := range frontendTargetOrder {
		if p.form.targets[target] && frontendTargetAvailable(target) {
			out = append(out, target)
		}
	}
	return out
}

// availableTargets 回傳目前主機全部可用目標。
func availableTargets() []string {
	out := make([]string, 0, len(frontendTargetOrder))
	for _, target := range frontendTargetOrder {
		if frontendTargetAvailable(target) {
			out = append(out, target)
		}
	}
	return out
}

// deviceIDFromLabel 依 Select 顯示文字找回裝置 ID。
func deviceIDFromLabel(devices []build.Device, label string) string {
	for _, device := range devices {
		if deviceLabel(device) == label {
			return device.ID
		}
	}
	return ""
}

// deviceLabel 依 frontend.debug.deviceLabel 格式產生裝置顯示文字。
func deviceLabel(device build.Device) string {
	name := device.Name
	if name == "" {
		name = device.ID
	}
	platform := device.Platform
	if platform == "" {
		platform = "-"
	}
	id := device.ID
	if id == "" {
		id = "-"
	}
	return strings.Join([]string{name, platform, id}, " · ")
}

// formFrontendOptions 由表單組出前端建構參數。
func (p *frontendPage) formFrontendOptions(targets []string) build.FrontendOptions {
	jobs := 0
	if value, err := parseIntStrict(p.form.jobs); err == nil {
		jobs = value
	}
	opts := build.FrontendOptions{
		Targets:     targets,
		Analyze:     boolPtrValue(p.form.analyze),
		L10n:        boolPtrValue(p.form.l10n),
		Icon:        boolPtrValue(p.form.icon),
		EmbedFonts:  boolPtrValue(p.form.embedFonts),
		Jobs:        &jobs,
		WebBaseHref: strings.TrimSpace(p.form.baseHref),
		Version:     strings.TrimSpace(p.form.version),
	}
	if p.form.proxySet {
		opts.Proxy = p.form.proxy
	}
	if proj := p.a.Project(); proj != nil {
		opts.Root = proj.Root
	}
	return opts
}

// saveForm 將目前表單寫入 options.json。
func (p *frontendPage) saveForm() {
	po := p.a.ProjectOptions()
	po.Frontend.Targets = p.selectedTargets()
	po.Frontend.Analyze = p.form.analyze
	po.Frontend.L10n = p.form.l10n
	po.Frontend.Icon = p.form.icon
	po.Frontend.EmbedFonts = p.form.embedFonts
	po.Frontend.BaseHref = strings.TrimSpace(p.form.baseHref)
	po.Frontend.Version = strings.TrimSpace(p.form.version)
	po.Frontend.Proxy = p.form.proxy
	if jobs, err := parseIntStrict(p.form.jobs); err == nil {
		po.Frontend.Jobs = jobs
	}
	po.Frontend.SyncBeforeBuild = p.form.syncBefore
	po.Frontend.DeployWebAfterBuild = p.form.deployAfter
	po.Debug.Device = p.form.debugDevice
	po.Debug.ExtraArgs = strings.TrimSpace(p.form.debugExtraArgs)
	if res := p.a.SaveProjectOptions(po); !res.OK {
		p.infoBar.ShowWarning(p.a.ErrorText(res.Err), "", nil)
	}
}

// startBuild 送出前端建構序列（必要時含同步與部署）。
func (p *frontendPage) startBuild(targets []string, withDeploy bool) {
	if p.seq.active() || p.a.BuildBusy() {
		p.showStatus(SevWarning, p.tr.t("build.globalBusy", "task", p.tr.t("nav.frontend")))
		return
	}
	proj := p.a.Project()
	if proj == nil {
		p.showStatus(SevWarning, p.tr.t("project.required"))
		return
	}
	if len(targets) == 0 {
		p.showStatus(SevWarning, p.tr.t("build.targetRequired"))
		return
	}
	p.saveForm()
	webSelected := false
	for _, target := range targets {
		if target == "web" {
			webSelected = true
		}
	}
	doDeploy := withDeploy && webSelected && p.form.deployAfter

	run := func() { p.runBuildSequence(targets, doDeploy) }
	if doDeploy {
		deployTarget := proj.Frontend.WebDistDeployDir
		body := container.NewVBox(
			wrappingLabel(p.tr.t("frontend.deploy.confirm.message",
				"source", p.tr.t("frontend.build.deployTargetValue"),
				"target", deployTarget)),
			wrappingLabel(p.tr.t("frontend.deploy.confirm.cleanMessage")),
		)
		d := dialog.NewCustomConfirm(
			p.tr.t("frontend.deploy.confirm.title"),
			p.tr.t("frontend.deploy.confirm.confirm"),
			p.tr.t("action.cancel"),
			body,
			func(ok bool) {
				if ok {
					run()
				}
			},
			currentWindow(),
		)
		d.SetConfirmImportance(widget.DangerImportance)
		d.Show()
		return
	}
	run()
}

// runBuildSequence 依選項串接「同步資源 → 建構 → 部署」。
func (p *frontendPage) runBuildSequence(targets []string, doDeploy bool) {
	steps := make([]seqStep, 0, 3)
	if p.form.syncBefore {
		steps = append(steps, seqStep{run: func() app.Result {
			p.showStatus(SevInfo, p.tr.t("frontend.assets.syncStarted"))
			return p.a.SyncAssets()
		}})
	}
	steps = append(steps, seqStep{run: func() app.Result {
		return p.a.FrontendBuild(p.formFrontendOptions(targets))
	}})
	if doDeploy {
		steps = append(steps, seqStep{run: func() app.Result {
			p.showStatus(SevInfo, p.tr.t("frontend.deploy.started"))
			return p.a.DeployWeb(build.WebDeployOptions{})
		}})
	}
	p.seq.start(p.a, steps, func(success bool, message string) {
		if success {
			if doDeploy {
				p.showStatus(SevSuccess, p.tr.t("frontend.deploy.succeeded",
					"target", p.tr.t("frontend.build.deployTargetValue")))
			} else {
				p.showStatus(SevSuccess, p.tr.t("build.succeeded",
					"target", strings.Join(targets, ",")))
			}
			return
		}
		p.showStatus(SevDanger, message)
	})
	p.showStatus(SevInfo, p.tr.t("build.started", "target", strings.Join(targets, ",")))
}

// startSyncAssets 只同步共享資源。
func (p *frontendPage) startSyncAssets() {
	p.showStatus(SevInfo, p.tr.t("frontend.assets.syncStarted"))
	res := p.a.SyncAssets()
	if !res.OK {
		showResultDialog(p.a, "frontend.assets.syncFailed", res, navigateToConsole)
		return
	}
	p.showStatus(SevInfo, p.tr.t("frontend.assets.syncStarted"))
}

// startGenerateIcons 生成圖示。
func (p *frontendPage) startGenerateIcons() {
	proj := p.a.Project()
	if proj == nil || proj.Frontend == nil {
		p.showStatus(SevWarning, p.tr.t("project.required"))
		return
	}
	p.showStatus(SevInfo, p.tr.t("frontend.icon.started"))
	res := p.a.GenerateIcons(build.IconOptions{Root: proj.Root})
	if !res.OK {
		showResultDialog(p.a, "frontend.icon.failed", res, navigateToConsole)
	}
}

// resetBuildForm 重置建構表單為 build.ini 預設。
func (p *frontendPage) resetBuildForm() {
	d := loadProjectIniDefaults(p.a.Project())
	p.form.targets = map[string]bool{}
	for _, target := range d.frontendTargets {
		if frontendTargetAvailable(target) {
			p.form.targets[target] = true
		}
	}
	if len(p.form.targets) == 0 {
		p.form.targets["web"] = true
	}
	p.form.analyze = d.frontendAnalyze
	p.form.l10n = d.frontendL10n
	p.form.icon = d.frontendIcon
	p.form.embedFonts = d.frontendEmbedFonts
	p.form.baseHref = d.frontendBaseHref
	p.form.proxy = d.frontendProxy
	p.form.proxySet = d.frontendProxy != ""
	p.form.jobs = "0"
	p.form.version = ""
	p.form.syncBefore = true
	p.form.deployAfter = true
	for target, check := range p.targetChecks {
		check.SetChecked(p.form.targets[target])
	}
	p.analyzeCheck.SetChecked(p.form.analyze)
	p.l10nCheck.SetChecked(p.form.l10n)
	p.iconCheck.SetChecked(p.form.icon)
	p.embedCheck.SetChecked(p.form.embedFonts)
	p.syncCheck.SetChecked(p.form.syncBefore)
	p.deployCheck.SetChecked(p.form.deployAfter)
	p.jobsEntry.SetText(p.form.jobs)
	p.versionEntry.SetText("")
	p.baseHrefEntry.SetText(p.form.baseHref)
	p.proxyEntry.SetText("")
	p.showStatus(SevInfo, p.tr.t("status.ready"))
}

// refreshDevices 非同步偵測 Flutter 裝置。
func (p *frontendPage) refreshDevices() {
	if p.devicesBusy {
		return
	}
	p.devicesBusy = true
	p.deviceHint.SetText(p.tr.t("frontend.debug.refreshingDevices"))
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		devices, raw, err := p.a.ListFlutterDevices(ctx)
		fyne.Do(func() {
			p.devicesBusy = false
			p.devicesDone = true
			p.form.devices = devices
			p.form.devicesRaw = raw
			p.applyDevices(err)
		})
	}()
}

// applyDevices 更新裝置下拉與提示（必須在 Fyne 主 goroutine）。
func (p *frontendPage) applyDevices(err error) {
	labels := make([]string, 0, len(p.form.devices))
	selected := ""
	for _, device := range p.form.devices {
		label := deviceLabel(device)
		labels = append(labels, label)
		if device.ID == p.form.debugDevice {
			selected = label
		}
	}
	p.deviceSelect.Options = labels
	if selected == "" && len(labels) > 0 {
		selected = labels[0]
		p.form.debugDevice = p.form.devices[0].ID
	}
	p.deviceSelect.SetSelected(selected)
	p.deviceSelect.Refresh()

	switch {
	case err != nil:
		p.deviceHint.SetText(p.tr.t("error.commandStart", "reason", err.Error()))
		p.deviceRaw.SetText(strings.TrimSpace(p.form.devicesRaw))
		p.deviceRawRow.Show()
	case len(p.form.devices) == 0:
		p.deviceHint.SetText(p.tr.t("frontend.debug.noDevices") + " · " + p.tr.t("frontend.debug.noDevicesHelp"))
		p.deviceRaw.SetText(strings.TrimSpace(p.form.devicesRaw))
		p.deviceRawRow.Show()
	default:
		p.deviceHint.SetText(p.tr.t("frontend.debug.deviceLabel",
			"name", p.form.devices[0].Name,
			"platform", p.form.devices[0].Platform,
			"id", p.form.devices[0].ID))
		p.deviceRawRow.Hide()
	}
	p.refresh()
}

// startDebug 啟動 flutter run 除錯。
func (p *frontendPage) startDebug() {
	if p.form.debugDevice == "" {
		p.showStatus(SevWarning, p.tr.t("frontend.debug.deviceRequired"))
		return
	}
	p.saveForm()
	res := p.a.RunFlutter(build.FlutterRunOptions{
		Device:    p.form.debugDevice,
		Debug:     true,
		ExtraArgs: splitArgsField(p.form.debugExtraArgs),
	})
	if !res.OK {
		showResultDialog(p.a, "frontend.debug.startFailed", res, navigateToConsole)
		return
	}
	p.debugJobID = res.JobID
	p.showStatus(SevInfo, p.tr.t("frontend.debug.started"))
	p.refresh()
}

// stopDebug 停止目前除錯行程。
func (p *frontendPage) stopDebug() {
	jobID := p.debugJobID
	if jobID == "" {
		if snap := p.a.Snapshot(); snap.FlutterJobID != "" {
			jobID = snap.FlutterJobID
		}
	}
	if jobID == "" {
		p.showStatus(SevWarning, p.tr.t("error.processNotFound"))
		return
	}
	res := p.a.StopJob(jobID)
	if !res.OK {
		showResultDialog(p.a, "frontend.debug.stopFailed", res, navigateToConsole)
		return
	}
	p.showStatus(SevInfo, p.tr.t("frontend.debug.stopped"))
}

// sendStdin 傳送一行輸入到除錯行程（行式 stdin，非完整終端）。
func (p *frontendPage) sendStdin(text string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	jobID := p.debugJobID
	if jobID == "" {
		if snap := p.a.Snapshot(); snap.FlutterJobID != "" {
			jobID = snap.FlutterJobID
		}
	}
	if jobID == "" {
		p.showStatus(SevWarning, p.tr.t("frontend.debug.interactionUnavailable"))
		return
	}
	res := p.a.SendStdin(jobID, text+"\n")
	if !res.OK {
		if res.Err != nil && res.Err.Code == app.ErrNotSupported {
			p.showStatus(SevWarning, p.tr.t("frontend.debug.interactionUnavailable"))
			return
		}
		showResultDialog(p.a, "frontend.debug.inputFailed", res, navigateToConsole)
		return
	}
	p.stdinEntry.SetText("")
	p.showStatus(SevSuccess, p.tr.t("frontend.debug.inputSucceeded"))
}

// showStatus 更新頁面狀態列。
func (p *frontendPage) showStatus(sev Severity, text string) {
	if p.statusBadge == nil {
		return
	}
	key := "status.ready"
	switch sev {
	case SevSuccess:
		key = "status.succeeded"
	case SevDanger:
		key = "status.failed"
	case SevWarning:
		key = "status.warning"
	case SevInfo:
		key = "status.running"
	}
	p.statusBadge.Set(sev, p.tr.t(key))
	p.statusLabel.SetText(text)
}

// subscribe 訂閱 app 事件。
func (p *frontendPage) subscribe() {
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
		case app.EvService, app.EvProject:
			fyne.Do(p.refresh)
		case app.EvPrefs:
			fyne.Do(p.handlePrefs)
		}
	})
}

// handlePrefs 處理偏好事件：語言變更時重建整頁，其餘只刷新狀態。
func (p *frontendPage) handlePrefs() {
	if lang := string(p.a.Lang()); lang != p.lastLang {
		p.lastLang = lang
		p.build()
		return
	}
	p.refresh()
}

// handleJobEvent 處理任務事件。
func (p *frontendPage) handleJobEvent(t app.EventType, job app.JobInfo) {
	if p.seq.active() && p.seq.handleDone(p.a, job) {
		return
	}
	if job.Kind == build.KindFlutterRun {
		if t == app.EvJobStarted {
			p.debugJobID = job.ID
			p.showStatus(SevInfo, p.tr.t("frontend.debug.started"))
		}
		if t == app.EvJobDone {
			p.debugJobID = ""
			if job.State == app.JobDone || job.State == app.JobCanceled {
				p.showStatus(SevSuccess, p.tr.t("frontend.debug.stopped"))
			} else {
				p.showStatus(SevDanger, p.tr.t("frontend.debug.startFailed"))
			}
		}
		p.refresh()
		return
	}
	if t == app.EvJobDone && job.Kind == build.KindFrontend {
		switch job.State {
		case app.JobDone:
			p.showStatus(SevSuccess, p.tr.t("build.succeeded", "target", job.Title))
		case app.JobCanceled:
			p.showStatus(SevWarning, p.tr.t("build.cancelled"))
		default:
			p.showStatus(SevDanger, p.tr.t("build.failed", "target", job.Title))
		}
	}
	if t == app.EvJobDone && job.Kind == build.KindIcon {
		if job.State == app.JobDone {
			p.showStatus(SevSuccess, p.tr.t("frontend.icon.succeeded"))
		} else {
			p.showStatus(SevDanger, p.tr.t("frontend.icon.failed"))
		}
	}
	p.refresh()
}

// refresh 更新頁面狀態。
func (p *frontendPage) refresh() {
	snap := p.a.Snapshot()
	proj := snap.Project
	hasFrontend := proj != nil && proj.Frontend != nil
	busy := snap.BuildBusy || p.seq.active()
	for _, btn := range p.buildButtons {
		setEnabled(btn, hasFrontend && !busy)
	}
	debugRunning := snap.FlutterJobID != ""
	if debugRunning {
		p.debugJobID = snap.FlutterJobID
	}
	if p.debugBadge != nil {
		if debugRunning {
			p.debugBadge.Set(SevSuccess, p.tr.t("status.running"))
			p.debugInfo.SetText(p.tr.t("frontend.debug.started"))
		} else {
			p.debugBadge.Set(SevNeutral, p.tr.t("status.notStarted"))
			p.debugInfo.SetText(p.tr.t("frontend.debug.interactionHelp"))
		}
		setEnabled(p.debugButtons[1], hasFrontend && !debugRunning)
		setEnabled(p.debugButtons[2], debugRunning)
		setEnabled(p.debugButtons[3], true)
		for _, btn := range p.stdinButtons {
			setEnabled(btn, debugRunning)
		}
		if p.stdinEntry != nil {
			setEnabled(p.stdinEntry, debugRunning)
		}
	}
	if p.deployCheck != nil {
		webSelected := false
		for _, target := range p.selectedTargets() {
			if target == "web" {
				webSelected = true
			}
		}
		if !webSelected {
			p.deployCheck.Disable()
		} else {
			p.deployCheck.Enable()
		}
	}
}

// splitArgsField 以空白切分參數輸入（不使用 shell 字串）。
func splitArgsField(raw string) []string {
	fields := strings.Fields(raw)
	out := make([]string, 0, len(fields))
	for _, field := range fields {
		if strings.TrimSpace(field) != "" {
			out = append(out, field)
		}
	}
	return out
}

// parseIntStrict 解析非負整數；空字串視為 0。
func parseIntStrict(raw string) (int, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < 0 {
		return 0, errInvalidNumber
	}
	return value, nil
}

// errInvalidNumber 是整數解析錯誤。
var errInvalidNumber = &numberError{}

// numberError 是整數解析錯誤型別。
type numberError struct{}

// Error 實作 error。
func (e *numberError) Error() string { return "invalid number" }

// setEnabled 依條件啟用/停用可停用控件。
func setEnabled(target fyne.Disableable, enabled bool) {
	if target == nil {
		return
	}
	if enabled {
		target.Enable()
	} else {
		target.Disable()
	}
}

// labeledField 建立「標籤在上、控件在下」的表單欄位。
func labeledField(label string, control fyne.CanvasObject) fyne.CanvasObject {
	text := widget.NewLabel(label)
	text.Importance = widget.LowImportance
	wrapped := container.NewVBox(text, control)
	return padded(0, 0, 6, 0, wrapped)
}

// mutedLabel 建立次要色文字標籤。
func mutedLabel(text string) *widget.Label {
	label := widget.NewLabel(text)
	label.Importance = widget.LowImportance
	return label
}

// newBadgeSeverity 依自檢問題嚴重度建立徽章。
func newBadgeSeverity(palette func() Palette, severity string) *Badge {
	badge := newBadge(palette)
	switch severity {
	case app.SevError:
		badge.Set(SevDanger, "!")
	case app.SevWarn:
		badge.Set(SevWarning, "⚠")
	default:
		badge.Set(SevInfo, "i")
	}
	return badge
}

// timeSince 回傳從指定時間到現在的長度（保護零值）。
func timeSince(start time.Time) time.Duration {
	if start.IsZero() {
		return 0
	}
	return time.Since(start)
}

// timeZero 是零值時間常數（避免到處 import time 的零值比較）。
var timeZero = time.Time{}

package ui

// 本檔實作「後端」頁：快速建構、發佈建構與執行三個子頁籤。
//
// 設計要點（docs/ui-design.md §5.3–§5.5、docs/architecture.md §4.2）：
//   - 表單初值依序為 options.json 保存值 → 目標倉庫 build.ini → 內建預設；
//     GUI 永不寫回目標倉庫 build.ini。
//   - 所有動作經 app 門面的非同步 API（回傳 JobID），狀態與結果由 Bus 事件
//     更新；UI 更新一律在 Fyne 主 goroutine。
//   - 發佈建構前必須確認 go-build-all 會清空 bin/；tags 注入為實驗性、
//     預設關閉並持續顯示風險說明。

import (
	"strconv"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/kagurazakayashi/gf-build-all/internal/app"
	"github.com/kagurazakayashi/gf-build-all/internal/build"
)

// envPair 是後端啟動環境變數的一列。
type envPair struct {
	name  string
	value string
}

// backendForm 是後端頁的表單模型（與控件分離，語言切換重建時可保留）。
type backendForm struct {
	quickName  string
	quickTags  string
	quickDebug bool

	releaseTargets map[string]bool
	releaseName    string
	releaseVersion string
	releaseJobs    string
	releaseTags    string
	releaseAnalyze bool
	releaseL10n    bool
	releaseCGO     bool
	releaseInject  bool

	runExe  string
	runDir  string
	runArgs string
	runEnv  []envPair
}

// backendPage 是後端頁的可變狀態。
type backendPage struct {
	a  *app.App
	tr pageTr

	host    *fyne.Container
	root    fyne.CanvasObject
	infoBar *InfoBar
	tabs    *container.AppTabs

	statusBadge *Badge
	statusLabel *widget.Label

	// 快速建構
	quickNameEntry *widget.Entry
	quickTagsEntry *widget.Entry
	quickDebug     *widget.Check
	quickOutput    *widget.Label
	quickButtons   []*widget.Button

	// 發佈建構
	releaseChecks  map[string]*widget.Check
	releaseName    *widget.Entry
	releaseVersion *widget.Entry
	releaseJobs    *widget.Entry
	releaseTags    *widget.Entry
	releaseAnalyze *widget.Check
	releaseL10n    *widget.Check
	releaseCGO     *widget.Check
	releaseInject  *widget.Check
	releaseCount   *widget.Label
	releaseButtons []*widget.Button
	releaseSource  *widget.Label

	// 執行
	runExeEntry  *widget.Entry
	runDirEntry  *widget.Entry
	runArgsEntry *widget.Entry
	runEnvBox    *fyne.Container
	runBadge     *Badge
	runInfo      *widget.Label
	runButtons   []*widget.Button
	runBusy      bool
	wizardCard   *widget.Card
	wizardURL    *widget.Label

	form      backendForm
	lastLang  string
	seq       taskSequencer
	cancelSub func()
}

// NewBackendPage 建立後端頁（與 ui.PageFactory.New 的用法相容）。
// NewBackendPage 建立後端頁。
//
// 回傳實際的 *fyne.Container（Fyne v2.8 渲染器不渲染嵌入包裝型別）；頁面
// 自行訂閱 app.Bus，語言變更時就地重建內容。
func NewBackendPage(a *app.App) fyne.CanvasObject {
	p := &backendPage{a: a, tr: pageTr{a: a}, form: backendFormFromApp(a), lastLang: string(a.Lang())}
	p.host = container.NewStack()
	p.build()
	return p.host
}

// defaultQuickExeName 回傳快速建構的預設 exe 名稱（module 末段 + _build）。
func defaultQuickExeName(a *app.App) string {
	proj := a.Project()
	if proj == nil || proj.Backend == nil {
		return ""
	}
	return build.BackendDebugExeName(proj.Backend)
}

// backendFormFromApp 依保存值 → build.ini → 內建預設組出表單模型。
func backendFormFromApp(a *app.App) backendForm {
	proj := a.Project()
	d := loadProjectIniDefaults(proj)
	f := backendForm{
		quickName:      defaultQuickExeName(a),
		quickTags:      defaultQuickTags,
		quickDebug:     true,
		releaseTargets: map[string]bool{},
		releaseName:    d.backendName,
		releaseVersion: d.backendVersion,
		releaseJobs:    strconv.Itoa(d.backendJobs),
		releaseTags:    d.backendTags,
		releaseAnalyze: d.backendAnalyze,
		releaseL10n:    d.backendL10n,
		releaseCGO:     d.backendCGO,
	}
	for _, target := range d.backendTargets {
		f.releaseTargets[target] = true
	}
	if len(f.releaseTargets) == 0 {
		f.releaseTargets[currentHostTarget()] = true
	}
	po := a.ProjectOptions()
	if hasSavedProjectOptions(po) {
		if strings.TrimSpace(po.Backend.QuickTags) != "" {
			f.quickTags = po.Backend.QuickTags
		}
		f.quickDebug = po.Backend.Debug
		if strings.TrimSpace(po.Backend.OutputName) != "" {
			f.quickName = po.Backend.OutputName
		}
		if strings.TrimSpace(po.Backend.Targets) != "" {
			f.releaseTargets = map[string]bool{}
			for _, target := range splitCSV(po.Backend.Targets) {
				f.releaseTargets[target] = true
			}
		}
		if strings.TrimSpace(po.Backend.Name) != "" {
			f.releaseName = po.Backend.Name
		}
		if strings.TrimSpace(po.Backend.Version) != "" {
			f.releaseVersion = po.Backend.Version
		}
		if strings.TrimSpace(po.Backend.Tags) != "" {
			f.releaseTags = po.Backend.Tags
		}
		f.releaseAnalyze = po.Backend.Analyze
		f.releaseL10n = po.Backend.L10n
		f.releaseCGO = po.Backend.CGO
		f.releaseInject = po.Backend.InjectTags
		f.releaseJobs = strconv.Itoa(po.Backend.Jobs)
		f.runExe = po.Run.Exe
		f.runDir = po.Run.Dir
		f.runArgs = po.Run.Args
		for _, item := range po.Run.Env {
			if name, value, ok := strings.Cut(item, "="); ok {
				f.runEnv = append(f.runEnv, envPair{name: name, value: value})
			}
		}
	}
	if f.runDir == "" {
		f.runDir = a.BackendBuildDir()
	}
	return f
}

// build 依目前語言組裝頁面。
func (p *backendPage) build() {
	p.infoBar = newInfoBar(pagePalette)
	p.statusBadge = newBadge(pagePalette)
	p.statusLabel = wrappingLabel("")
	p.statusBadge.Set(SevNeutral, p.tr.t("status.ready"))
	p.statusLabel.SetText(p.tr.t("status.notStarted"))

	header := newPageHeader(pagePalette)
	header.SetTitle(p.tr.t("nav.backend"))
	header.SetSubtitle(p.tr.t("backend.quick.description"))

	statusRow := container.NewHBox(p.statusBadge.Object(), p.statusLabel)

	// 語言切換重建時保留目前頁籤。
	previousTab := 0
	if p.tabs != nil {
		previousTab = p.tabs.SelectedIndex()
	}
	p.tabs = container.NewAppTabs(
		container.NewTabItem(p.tr.t("backend.quick.tab"), p.buildQuickTab()),
		container.NewTabItem(p.tr.t("backend.release.tab"), p.buildReleaseTab()),
		container.NewTabItem(p.tr.t("backend.run.tab"), p.buildRunTab()),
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

// buildQuickTab 建立快速建構子頁。
func (p *backendPage) buildQuickTab() fyne.CanvasObject {
	quick := &p.form

	p.quickNameEntry = widget.NewEntry()
	p.quickNameEntry.SetText(quick.quickName)
	p.quickNameEntry.OnChanged = func(text string) { quick.quickName = text }

	p.quickTagsEntry = widget.NewEntry()
	p.quickTagsEntry.SetText(quick.quickTags)
	p.quickTagsEntry.SetPlaceHolder(p.tr.t("build.tags.placeholder"))
	p.quickTagsEntry.OnChanged = func(text string) { quick.quickTags = text }

	p.quickDebug = widget.NewCheck(p.tr.t("build.debugOptimization"), func(checked bool) {
		quick.quickDebug = checked
	})
	p.quickDebug.SetChecked(quick.quickDebug)

	p.quickOutput = wrappingLabel("")

	configCard := widget.NewCard(p.tr.t("build.config"), "", container.NewVBox(
		infoRow(p.tr.t("build.targetPlatform"), currentHostTarget()),
		newHint(pagePalette, p.tr.t("build.currentHostOnly")),
		labeledField(p.tr.t("build.outputName"), p.quickNameEntry),
		labeledField(p.tr.t("build.tags"), p.quickTagsEntry),
		newHint(pagePalette, p.tr.t("build.tags.help")),
		p.quickDebug,
		newHint(pagePalette, p.tr.t("build.debugOptimization.help")),
		newHint(pagePalette, p.tr.t("build.noWriteBack")),
		p.quickOutput,
	))

	p.quickButtons = []*widget.Button{
		widget.NewButtonWithIcon(p.tr.t("build.start"), theme.MediaPlayIcon(), p.startQuickBuild),
		widget.NewButtonWithIcon(p.tr.t("backend.quick.buildAndRestart"), theme.ViewRefreshIcon(), p.startQuickBuildAndRestart),
		widget.NewButtonWithIcon(p.tr.t("backend.quick.buildWebAndRestart"), theme.UploadIcon(), p.startQuickBuildWebAndRestart),
		widget.NewButtonWithIcon(p.tr.t("action.resetParameters"), theme.ContentUndoIcon(), p.resetQuickForm),
	}
	execCard := widget.NewCard(p.tr.t("build.parameters"), "", container.NewVBox(
		container.NewGridWrap(fyne.NewSize(260, 40), p.quickButtons[0], p.quickButtons[1], p.quickButtons[2]),
		container.NewHBox(p.quickButtons[3]),
		newHint(pagePalette, p.tr.t("overview.quick.buildHint")),
	))

	return container.NewVScroll(container.NewVBox(configCard, execCard))
}

// buildReleaseTab 建立發佈子頁。
func (p *backendPage) buildReleaseTab() fyne.CanvasObject {
	p.releaseChecks = make(map[string]*widget.Check)
	checksBox := container.NewVBox()
	candidates := releasePlatformCandidates(loadProjectIniDefaults(p.a.Project()), p.form)
	for _, target := range candidates {
		target := target
		check := widget.NewCheck(target, func(checked bool) {
			p.form.releaseTargets[target] = checked
			p.updateReleaseCount()
		})
		check.SetChecked(p.form.releaseTargets[target])
		p.releaseChecks[target] = check
		checksBox.Add(check)
	}

	p.releaseCount = widget.NewLabel("")
	p.releaseSource = newHint(pagePalette, p.tr.t("backend.release.description"))

	toolbar := container.NewHBox(
		widget.NewButton(p.tr.t("action.selectAll"), func() { p.setAllReleaseTargets(true) }),
		widget.NewButton(p.tr.t("action.selectNone"), func() { p.setAllReleaseTargets(false) }),
		widget.NewButton(p.tr.t("action.selectCurrentPlatform"), func() {
			p.form.releaseTargets = map[string]bool{currentHostTarget(): true}
			p.syncReleaseChecks()
		}),
	)
	platformsCard := widget.NewCard(p.tr.t("backend.release.platforms"), "", container.NewVBox(
		toolbar,
		newHint(pagePalette, p.tr.t("build.parameters")),
		checksBox,
	))

	p.releaseName = widget.NewEntry()
	p.releaseName.SetText(p.form.releaseName)
	p.releaseName.OnChanged = func(text string) { p.form.releaseName = text }
	p.releaseVersion = widget.NewEntry()
	p.releaseVersion.SetText(p.form.releaseVersion)
	p.releaseVersion.SetPlaceHolder(p.tr.t("build.version.placeholder"))
	p.releaseVersion.OnChanged = func(text string) { p.form.releaseVersion = text }
	p.releaseJobs = widget.NewEntry()
	p.releaseJobs.SetText(p.form.releaseJobs)
	p.releaseJobs.SetPlaceHolder(p.tr.t("build.jobs.placeholder"))
	p.releaseJobs.OnChanged = func(text string) { p.form.releaseJobs = text }
	p.releaseTags = widget.NewEntry()
	p.releaseTags.SetText(p.form.releaseTags)
	p.releaseTags.SetPlaceHolder(p.tr.t("build.tags.placeholder"))
	p.releaseTags.OnChanged = func(text string) { p.form.releaseTags = text }

	p.releaseAnalyze = widget.NewCheck(p.tr.t("build.analyze"), func(v bool) { p.form.releaseAnalyze = v })
	p.releaseAnalyze.SetChecked(p.form.releaseAnalyze)
	p.releaseL10n = widget.NewCheck(p.tr.t("build.l10n"), func(v bool) { p.form.releaseL10n = v })
	p.releaseL10n.SetChecked(p.form.releaseL10n)
	p.releaseCGO = widget.NewCheck(p.tr.t("build.cgo"), func(v bool) { p.form.releaseCGO = v })
	p.releaseCGO.SetChecked(p.form.releaseCGO)
	p.releaseInject = widget.NewCheck(p.tr.t("backend.release.experimentalTags"), func(v bool) {
		p.form.releaseInject = v
	})
	p.releaseInject.SetChecked(p.form.releaseInject)

	clearWarning := wrappingLabel(p.tr.t("backend.release.clearWarning",
		"path", backendBinDir(p.a.Project())))
	paramsCard := widget.NewCard(p.tr.t("backend.release.parameters"), "", container.NewVBox(
		container.NewGridWrap(fyne.NewSize(300, 40), p.releaseAnalyze, p.releaseL10n, p.releaseCGO, p.releaseInject),
		labeledField(p.tr.t("build.outputName"), p.releaseName),
		labeledField(p.tr.t("build.version"), p.releaseVersion),
		labeledField(p.tr.t("build.jobs"), p.releaseJobs),
		labeledField(p.tr.t("build.tags"), p.releaseTags),
		newHint(pagePalette, p.tr.t("build.noWriteBack")),
		widget.NewSeparator(),
		clearWarning,
	))

	limitsCard := widget.NewCard(p.tr.t("backend.release.tagsUnsupported"), "", container.NewVBox(
		wrappingLabel(p.tr.t("backend.release.tagsUnsupported")),
		wrappingLabel(p.tr.t("backend.release.experimentalHelp")),
	))

	p.releaseButtons = []*widget.Button{
		widget.NewButtonWithIcon(p.tr.t("backend.release.start"), theme.MediaPlayIcon(), p.startReleaseBuild),
		widget.NewButtonWithIcon(p.tr.t("action.resetParameters"), theme.ContentUndoIcon(), p.resetReleaseForm),
	}
	actionCard := widget.NewCard("", "", container.NewVBox(
		container.NewHBox(p.releaseCount, layout.NewSpacer()),
		container.NewHBox(p.releaseButtons[0], p.releaseButtons[1]),
		newHint(pagePalette, p.tr.t("overview.quick.buildHint")),
		newHint(pagePalette, p.tr.t("backend.release.description")),
	))

	p.updateReleaseCount()
	return container.NewVScroll(container.NewVBox(platformsCard, paramsCard, limitsCard, actionCard))
}

// buildRunTab 建立執行子頁。
func (p *backendPage) buildRunTab() fyne.CanvasObject {
	p.runExeEntry = widget.NewEntry()
	p.runExeEntry.SetText(p.form.runExe)
	p.runExeEntry.SetPlaceHolder(p.tr.t("backend.run.executable.placeholder"))
	p.runExeEntry.OnChanged = func(text string) { p.form.runExe = text }
	p.runDirEntry = widget.NewEntry()
	p.runDirEntry.SetText(p.form.runDir)
	p.runDirEntry.SetPlaceHolder(p.tr.t("backend.run.defaultWorkingDirectory"))
	p.runDirEntry.OnChanged = func(text string) { p.form.runDir = text }
	p.runArgsEntry = widget.NewEntry()
	p.runArgsEntry.SetText(p.form.runArgs)
	p.runArgsEntry.SetPlaceHolder(p.tr.t("backend.run.args.placeholder"))
	p.runArgsEntry.OnChanged = func(text string) { p.form.runArgs = text }

	p.runEnvBox = container.NewVBox()
	p.rebuildEnvRows()

	configCard := widget.NewCard(p.tr.t("backend.run.config"), "", container.NewVBox(
		labeledField(p.tr.t("backend.run.executable"), p.runExeEntry),
		labeledField(p.tr.t("backend.run.workingDirectory"), p.runDirEntry),
		labeledField(p.tr.t("backend.run.args"), p.runArgsEntry),
		newHint(pagePalette, p.tr.t("backend.run.args.help")),
		widget.NewButtonWithIcon(p.tr.t("backend.run.env.add"), theme.ContentAddIcon(), func() {
			p.form.runEnv = append(p.form.runEnv, envPair{})
			p.rebuildEnvRows()
		}),
		p.runEnvBox,
		newHint(pagePalette, p.tr.t("backend.run.sensitiveValueHidden")),
	))

	p.runBadge = newBadge(pagePalette)
	p.runInfo = wrappingLabel(p.tr.t("backend.run.notRunning"))
	p.runButtons = []*widget.Button{
		widget.NewButtonWithIcon(p.tr.t("backend.run.start"), theme.MediaPlayIcon(), p.startBackend),
		widget.NewButtonWithIcon(p.tr.t("backend.run.stop"), theme.MediaStopIcon(), p.confirmStopBackend),
		widget.NewButtonWithIcon(p.tr.t("backend.run.restart"), theme.ViewRefreshIcon(), p.restartBackend),
		widget.NewButtonWithIcon(p.tr.t("project.openDirectory"), theme.FolderOpenIcon(), func() {
			dir := p.a.BackendBuildDir()
			if dir == "" {
				if proj := p.a.Project(); proj != nil {
					dir = proj.Root
				}
			}
			p.openDirectory(dir)
		}),
		widget.NewButtonWithIcon(p.tr.t("build.artifacts"), theme.StorageIcon(), func() {
			proj := p.a.Project()
			if proj == nil || proj.Backend == nil {
				p.showStatus(SevWarning, p.tr.t("project.required"))
				return
			}
			p.openDirectory(proj.Backend.BinDir)
		}),
	}
	p.wizardURL = wrappingLabel("")
	p.wizardCard = widget.NewCard(p.tr.t("backend.run.configWizard.title"), "", container.NewVBox(
		wrappingLabel(p.tr.t("backend.run.configWizard.message")),
		p.wizardURL,
	))
	p.wizardCard.Hide()

	statusCard := widget.NewCard("", "", container.NewVBox(
		container.NewHBox(p.runBadge.Object(), p.runInfo),
		newHint(pagePalette, p.tr.t("backend.run.externalHint")),
		container.NewGridWrap(fyne.NewSize(200, 40),
			p.runButtons[0], p.runButtons[1], p.runButtons[2], p.runButtons[3], p.runButtons[4]),
		p.wizardCard,
	))
	return container.NewVScroll(container.NewVBox(configCard, statusCard))
}

// rebuildEnvRows 重建環境變數列表（僅在新增/移除時呼叫）。
func (p *backendPage) rebuildEnvRows() {
	if p.runEnvBox == nil {
		return
	}
	rows := make([]fyne.CanvasObject, 0, len(p.form.runEnv)+1)
	if len(p.form.runEnv) == 0 {
		rows = append(rows, newHint(pagePalette, p.tr.t("backend.run.env.empty")))
	}
	for i := range p.form.runEnv {
		i := i
		name := widget.NewEntry()
		name.SetText(p.form.runEnv[i].name)
		name.SetPlaceHolder(p.tr.t("backend.run.env.name.placeholder"))
		name.OnChanged = func(text string) { p.form.runEnv[i].name = text }
		value := widget.NewEntry()
		value.SetText(p.form.runEnv[i].value)
		value.SetPlaceHolder(p.tr.t("backend.run.env.value.placeholder"))
		value.OnChanged = func(text string) { p.form.runEnv[i].value = text }
		remove := widget.NewButtonWithIcon(p.tr.t("action.remove"), theme.ContentRemoveIcon(), func() {
			if i < len(p.form.runEnv) {
				p.form.runEnv = append(p.form.runEnv[:i], p.form.runEnv[i+1:]...)
			}
			p.rebuildEnvRows()
		})
		rows = append(rows, container.NewBorder(nil, nil, nil, remove,
			container.NewGridWithColumns(2, name, value)))
	}
	p.runEnvBox.Objects = rows
	p.runEnvBox.Refresh()
}

// releasePlatformCandidates 回傳發佈平台勾選清單（ini 目標優先，其次常見目標）。
func releasePlatformCandidates(d projectIniDefaults, form backendForm) []string {
	seen := make(map[string]bool)
	out := make([]string, 0, len(commonReleasePatterns)+4)
	add := func(target string) {
		target = strings.TrimSpace(target)
		if target == "" || seen[target] {
			return
		}
		seen[target] = true
		out = append(out, target)
	}
	for _, target := range d.backendTargets {
		add(target)
	}
	for _, target := range form.releaseTargets {
		_ = target
	}
	for target := range form.releaseTargets {
		add(target)
	}
	for _, target := range commonReleasePatterns {
		add(target)
	}
	add("windows/*")
	add("linux/*")
	add(currentHostTarget())
	return out
}

// setAllReleaseTargets 勾選/取消全部平台。
func (p *backendPage) setAllReleaseTargets(selected bool) {
	for target, check := range p.releaseChecks {
		check.SetChecked(selected)
		p.form.releaseTargets[target] = selected
	}
	p.updateReleaseCount()
}

// syncReleaseChecks 依模型同步勾選狀態。
func (p *backendPage) syncReleaseChecks() {
	for target, check := range p.releaseChecks {
		check.SetChecked(p.form.releaseTargets[target])
	}
	p.updateReleaseCount()
}

// updateReleaseCount 更新已選平台數。
func (p *backendPage) updateReleaseCount() {
	if p.releaseCount == nil {
		return
	}
	count := 0
	for _, selected := range p.form.releaseTargets {
		if selected {
			count++
		}
	}
	p.releaseCount.SetText(p.tr.t("build.selectedTargets", "count", count))
}

// selectedReleaseTargets 回傳已選平台字串（逗號分隔）。
func (p *backendPage) selectedReleaseTargets() string {
	targets := make([]string, 0, len(p.form.releaseTargets))
	for target, selected := range p.form.releaseTargets {
		if selected {
			targets = append(targets, target)
		}
	}
	// 排序讓輸出穩定（以 ini 候選順序優先）。
	ordered := make([]string, 0, len(targets))
	known := make(map[string]bool, len(targets))
	for _, target := range releasePlatformCandidates(loadProjectIniDefaults(p.a.Project()), p.form) {
		for _, selected := range targets {
			if selected == target && !known[target] {
				known[target] = true
				ordered = append(ordered, target)
			}
		}
	}
	for _, target := range targets {
		if !known[target] {
			ordered = append(ordered, target)
		}
	}
	return strings.Join(ordered, ",")
}

// saveForm 將目前表單寫入 options.json（失敗只提示，不阻擋動作）。
func (p *backendPage) saveForm() {
	po := p.a.ProjectOptions()
	po.Backend.QuickTags = p.form.quickTags
	po.Backend.Debug = p.form.quickDebug
	po.Backend.OutputName = strings.TrimSpace(p.form.quickName)
	po.Backend.Targets = p.selectedReleaseTargets()
	jobs, _ := strconv.Atoi(strings.TrimSpace(p.form.releaseJobs))
	po.Backend.Jobs = jobs
	po.Backend.Analyze = p.form.releaseAnalyze
	po.Backend.L10n = p.form.releaseL10n
	po.Backend.CGO = p.form.releaseCGO
	po.Backend.Version = strings.TrimSpace(p.form.releaseVersion)
	po.Backend.Name = strings.TrimSpace(p.form.releaseName)
	po.Backend.Tags = p.form.releaseTags
	po.Backend.InjectTags = p.form.releaseInject
	po.Run.Exe = strings.TrimSpace(p.form.runExe)
	po.Run.Dir = strings.TrimSpace(p.form.runDir)
	po.Run.Args = strings.TrimSpace(p.form.runArgs)
	po.Run.Env = p.envList()
	if res := p.a.SaveProjectOptions(po); !res.OK {
		p.infoBar.ShowWarning(p.a.ErrorText(res.Err), "", nil)
	}
}

// envList 將環境變數列轉為 "K=V" 清單（忽略空名稱）。
func (p *backendPage) envList() []string {
	out := make([]string, 0, len(p.form.runEnv))
	for _, pair := range p.form.runEnv {
		name := strings.TrimSpace(pair.name)
		if name == "" {
			continue
		}
		out = append(out, name+"="+pair.value)
	}
	return out
}

// quickBuildOptions 由表單組出快速建構參數。
func (p *backendPage) quickBuildOptions() build.BackendQuickOptions {
	opts := build.BackendQuickOptions{
		Tags:  splitCSV(p.form.quickTags),
		Debug: p.form.quickDebug,
	}
	if proj := p.a.Project(); proj != nil {
		opts.Root = proj.Root
	}
	opts.ExeName = strings.TrimSpace(p.form.quickName)
	return opts
}

// releaseBuildOptions 由表單組出發佈建構參數。
func (p *backendPage) releaseBuildOptions() build.BackendReleaseOptions {
	jobs, err := strconv.Atoi(strings.TrimSpace(p.form.releaseJobs))
	if err != nil {
		jobs = 0
	}
	opts := build.BackendReleaseOptions{
		Targets:    p.selectedReleaseTargets(),
		Jobs:       &jobs,
		Analyze:    boolPtrValue(p.form.releaseAnalyze),
		L10n:       boolPtrValue(p.form.releaseL10n),
		Cgo:        boolPtrValue(p.form.releaseCGO),
		Version:    strings.TrimSpace(p.form.releaseVersion),
		Name:       strings.TrimSpace(p.form.releaseName),
		Tags:       splitCSV(p.form.releaseTags),
		InjectTags: p.form.releaseInject,
	}
	if proj := p.a.Project(); proj != nil {
		opts.Root = proj.Root
	}
	return opts
}

// startQuickBuild 只執行快速建構。
func (p *backendPage) startQuickBuild() {
	if p.seq.active() || p.a.BuildBusy() {
		p.showStatus(SevWarning, p.tr.t("build.globalBusy", "task", p.tr.t("nav.backend")))
		return
	}
	p.saveForm()
	res := p.a.QuickBuild(p.quickBuildOptions())
	if !res.OK {
		showResultDialog(p.a, "backend.quick.description", res)
		return
	}
	p.showStatus(SevInfo, p.tr.t("build.started", "target", currentHostTarget()))
}

// startQuickBuildAndRestart 快速建構後重啟後端。
func (p *backendPage) startQuickBuildAndRestart() {
	if p.seq.active() || p.a.BuildBusy() {
		p.showStatus(SevWarning, p.tr.t("build.globalBusy", "task", p.tr.t("nav.backend")))
		return
	}
	p.saveForm()
	steps := []seqStep{
		{run: func() app.Result { return p.a.QuickBuild(p.quickBuildOptions()) }},
		{run: func() app.Result {
			_ = p.a.StopBackend()
			return p.a.RunBackend(app.RunBackendOptions{
				ExePath: strings.TrimSpace(p.form.runExe),
				Dir:     strings.TrimSpace(p.form.runDir),
				Args:    splitArgsField(p.form.runArgs),
				Env:     p.envList(),
			})
		}, noWait: true},
	}
	p.seq.start(p.a, steps, func(success bool, message string) {
		if success {
			p.showStatus(SevSuccess, p.tr.t("backend.run.restartSucceeded"))
			return
		}
		p.showStatus(SevDanger, message)
	})
	p.showStatus(SevInfo, p.tr.t("status.running"))
}

// startQuickBuildWebAndRestart 快速建構 + 前端 Web + 部署 + 重啟。
func (p *backendPage) startQuickBuildWebAndRestart() {
	if p.seq.active() || p.a.BuildBusy() {
		p.showStatus(SevWarning, p.tr.t("build.globalBusy", "task", p.tr.t("nav.backend")))
		return
	}
	proj := p.a.Project()
	if proj == nil || proj.Frontend == nil {
		p.showStatus(SevWarning, p.tr.t("error.featureUnavailable"))
		return
	}
	p.saveForm()
	steps := []seqStep{
		{run: func() app.Result { return p.a.QuickBuild(p.quickBuildOptions()) }},
		{run: func() app.Result {
			return p.a.FrontendBuild(build.FrontendOptions{
				Root:    proj.Root,
				Targets: []string{"web"},
				Icon:    boolPtrValue(false),
			})
		}},
		{run: func() app.Result { return p.a.DeployWeb(build.WebDeployOptions{Root: proj.Root}) }},
		{run: func() app.Result {
			_ = p.a.StopBackend()
			return p.a.RunBackend(app.RunBackendOptions{})
		}, noWait: true},
	}
	p.seq.start(p.a, steps, func(success bool, message string) {
		if success {
			p.showStatus(SevSuccess, p.tr.t("backend.run.restartSucceeded"))
			return
		}
		p.showStatus(SevDanger, message)
	})
	p.showStatus(SevInfo, p.tr.t("status.running"))
}

// startReleaseBuild 發佈建構（先做清空 bin 的危險確認）。
func (p *backendPage) startReleaseBuild() {
	if p.seq.active() || p.a.BuildBusy() {
		p.showStatus(SevWarning, p.tr.t("build.globalBusy", "task", p.tr.t("nav.backend")))
		return
	}
	if p.selectedReleaseTargets() == "" {
		p.showStatus(SevWarning, p.tr.t("build.targetRequired"))
		return
	}
	binDir := backendBinDir(p.a.Project())
	d := dialog.NewCustomConfirm(
		p.tr.t("backend.release.clearConfirm.title"),
		p.tr.t("backend.release.clearConfirm.confirm"),
		p.tr.t("action.cancel"),
		container.NewVBox(wrappingLabel(p.tr.t("backend.release.clearConfirm.message", "path", binDir))),
		func(ok bool) {
			if !ok {
				return
			}
			p.saveForm()
			res := p.a.ReleaseBuild(p.releaseBuildOptions())
			if !res.OK {
				showResultDialog(p.a, "backend.release.failed", res)
				return
			}
			p.showStatus(SevInfo, p.tr.t("backend.release.started"))
		},
		currentWindow(),
	)
	d.SetConfirmImportance(widget.DangerImportance)
	d.Show()
}

// resetQuickForm 重置快速建構表單。
func (p *backendPage) resetQuickForm() {
	proj := p.a.Project()
	d := loadProjectIniDefaults(proj)
	p.form.quickName = defaultQuickExeName(p.a)
	p.form.quickTags = defaultQuickTags
	p.form.quickDebug = true
	if proj != nil && proj.Backend != nil && d.backendName != "" {
		p.form.quickName = defaultQuickExeName(p.a)
	}
	p.quickNameEntry.SetText(p.form.quickName)
	p.quickTagsEntry.SetText(p.form.quickTags)
	p.quickDebug.SetChecked(true)
	p.showStatus(SevInfo, p.tr.t("status.ready"))
}

// resetReleaseForm 重置發佈表單（回到 build.ini 預設）。
func (p *backendPage) resetReleaseForm() {
	d := loadProjectIniDefaults(p.a.Project())
	p.form.releaseTargets = map[string]bool{}
	for _, target := range d.backendTargets {
		p.form.releaseTargets[target] = true
	}
	if len(p.form.releaseTargets) == 0 {
		p.form.releaseTargets[currentHostTarget()] = true
	}
	p.form.releaseName = d.backendName
	p.form.releaseVersion = d.backendVersion
	p.form.releaseJobs = strconv.Itoa(d.backendJobs)
	p.form.releaseTags = d.backendTags
	p.form.releaseAnalyze = d.backendAnalyze
	p.form.releaseL10n = d.backendL10n
	p.form.releaseCGO = d.backendCGO
	p.form.releaseInject = false
	p.syncReleaseChecks()
	p.releaseName.SetText(p.form.releaseName)
	p.releaseVersion.SetText(p.form.releaseVersion)
	p.releaseJobs.SetText(p.form.releaseJobs)
	p.releaseTags.SetText(p.form.releaseTags)
	p.releaseAnalyze.SetChecked(p.form.releaseAnalyze)
	p.releaseL10n.SetChecked(p.form.releaseL10n)
	p.releaseCGO.SetChecked(p.form.releaseCGO)
	p.releaseInject.SetChecked(false)
	p.showStatus(SevInfo, p.tr.t("status.ready"))
}

// startBackend 啟動後端服務（外部命令窗口）。
//
// app 的 Start/Run 雖立即回傳，但窗口建立與後續失敗可能稍後才發生；因此
// 在 goroutine 呼叫、以 Services()/事件更新狀態，並在呼叫期間禁用按鈕。
func (p *backendPage) startBackend() {
	if p.runBusy {
		return
	}
	p.saveForm()
	opts := app.RunBackendOptions{
		ExePath: strings.TrimSpace(p.form.runExe),
		Dir:     strings.TrimSpace(p.form.runDir),
		Args:    splitArgsField(p.form.runArgs),
		Env:     p.envList(),
	}
	p.runBusy = true
	p.refresh()
	go func() {
		res := p.a.RunBackend(opts)
		fyne.Do(func() {
			p.runBusy = false
			if !res.OK {
				if res.Err != nil && res.Err.Code == app.ErrBusy {
					p.showStatus(SevWarning, p.tr.t("backend.run.alreadyRunning"))
				} else {
					showResultDialog(p.a, "backend.run.startFailed", res)
					p.showStatus(SevDanger, p.tr.t("backend.run.startFailed"))
				}
			} else {
				p.showStatus(SevInfo, p.tr.t("backend.run.startSucceeded"))
			}
			p.refresh()
		})
	}()
}

// confirmStopBackend 確認後停止後端。
//
// 未執行時只給輕提示，不彈確認框也不呼叫 Stop（避免「找不到進程」錯誤）。
func (p *backendPage) confirmStopBackend() {
	if !p.a.Services().BackendRunning {
		if p.infoBar != nil {
			p.infoBar.ShowWarning(p.tr.t("backend.run.notRunning"), "", nil)
		}
		p.refresh()
		return
	}
	d := dialog.NewConfirm(
		p.tr.t("backend.run.stopConfirm.title"),
		p.tr.t("backend.run.stopConfirm.message"),
		func(ok bool) {
			if !ok {
				return
			}
			// Stop 會等待進程樹終止（最長約 3 秒），不可阻塞 Fyne 主執行緒。
			p.runBusy = true
			p.refresh()
			go func() {
				res := p.a.StopBackend()
				fyne.Do(func() {
					p.runBusy = false
					if !res.OK {
						showResultDialog(p.a, "backend.run.stopFailed", res)
					} else {
						p.showStatus(SevInfo, p.tr.t("backend.run.stopSucceeded"))
					}
					p.refresh()
				})
			}()
		},
		currentWindow(),
	)
	d.SetConfirmText(p.tr.t("backend.run.stop"))
	d.SetDismissText(p.tr.t("action.cancel"))
	d.Show()
}

// restartBackend 停止後重新啟動後端（外部命令窗口，非同步）。
func (p *backendPage) restartBackend() {
	if p.runBusy {
		return
	}
	p.saveForm()
	opts := app.RunBackendOptions{
		ExePath: strings.TrimSpace(p.form.runExe),
		Dir:     strings.TrimSpace(p.form.runDir),
		Args:    splitArgsField(p.form.runArgs),
		Env:     p.envList(),
	}
	p.runBusy = true
	p.refresh()
	go func() {
		// 舊實例未執行時 StopBackend 的回報可忽略。
		_ = p.a.StopBackend()
		res := p.a.RunBackend(opts)
		fyne.Do(func() {
			p.runBusy = false
			if !res.OK {
				showResultDialog(p.a, "backend.run.restartFailed", res)
				p.showStatus(SevDanger, p.tr.t("backend.run.restartFailed"))
			} else {
				p.showStatus(SevSuccess, p.tr.t("backend.run.restartSucceeded"))
			}
			p.refresh()
		})
	}()
}

// openDirectory 以系統檔案總管開啟目錄。
func (p *backendPage) openDirectory(dir string) {
	if strings.TrimSpace(dir) == "" {
		p.showStatus(SevWarning, p.tr.t("validation.pathRequired"))
		return
	}
	if res := p.a.OpenExternal(dir); !res.OK {
		showResultDialog(p.a, "error.fileOpen", res)
	}
}

// showStatus 更新頁面狀態列。
func (p *backendPage) showStatus(sev Severity, text string) {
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
func (p *backendPage) subscribe() {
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
		case app.EvService:
			fyne.Do(p.refresh)
		case app.EvHealth:
			problem := ev.Problem
			fyne.Do(func() {
				p.handleProblem(problem)
				p.refresh()
			})
		case app.EvPrefs:
			fyne.Do(p.handlePrefs)
		case app.EvProject, app.EvTools:
			fyne.Do(p.refresh)
		}
	})
}

// handlePrefs 處理偏好事件：語言變更時重建整頁，其餘只刷新狀態。
func (p *backendPage) handlePrefs() {
	if lang := string(p.a.Lang()); lang != p.lastLang {
		p.lastLang = lang
		p.build()
		return
	}
	p.refresh()
}

// handleJobEvent 處理任務事件。
func (p *backendPage) handleJobEvent(t app.EventType, job app.JobInfo) {
	if p.seq.active() && p.seq.handleDone(p.a, job) {
		return
	}
	if t != app.EvJobDone {
		if job.Kind == build.KindBackendQuick || job.Kind == build.KindBackendRelease {
			p.showStatus(SevInfo, p.tr.t("build.running", "target", job.Title))
		}
		return
	}
	switch job.Kind {
	case build.KindBackendQuick:
		if job.State == app.JobDone {
			p.showStatus(SevSuccess, p.tr.t("build.succeeded", "target", job.Title))
		} else if job.State == app.JobCanceled {
			p.showStatus(SevWarning, p.tr.t("status.cancelled"))
		} else {
			p.showStatus(SevDanger, p.tr.t("build.failed", "target", job.Title))
		}
	case build.KindBackendRelease:
		if job.State == app.JobDone {
			p.showStatus(SevSuccess, p.tr.t("backend.release.succeeded"))
		} else {
			p.showStatus(SevDanger, p.tr.t("backend.release.failed"))
		}
	}
	p.refresh()
}

// refresh 更新頁面狀態（事件驅動與切頁時呼叫）。
func (p *backendPage) refresh() {
	snap := p.a.Snapshot()
	proj := snap.Project
	hasBackend := proj != nil && proj.Backend != nil
	busy := snap.BuildBusy || p.seq.active()

	for _, btn := range p.quickButtons {
		setEnabled(btn, hasBackend && !busy)
	}
	for _, btn := range p.releaseButtons {
		setEnabled(btn, hasBackend && !busy)
	}
	if p.releaseCount != nil {
		p.updateReleaseCount()
	}
	if p.quickOutput != nil {
		if exe, err := p.a.DefaultBackendExe(); err == nil {
			p.quickOutput.SetText(p.tr.t("backend.quick.outputPath", "path", exe))
		} else {
			p.quickOutput.SetText("")
		}
	}

	// 執行狀態：以 Services() 的執行旗標為準（停止後 JobInfo.State 是
	// canceled，不是字面 stopped），PID/時間取自 Service JobInfo。
	svc := p.a.Services()
	running := svc.BackendRunning
	pid := svc.Backend.PID
	startedAt := svc.Backend.StartedAt
	if p.runBadge != nil {
		if running {
			p.runBadge.Set(SevSuccess, p.tr.t("backend.run.running"))
			text := p.tr.t("status.pid", "pid", pid)
			if !startedAt.IsZero() {
				text += " · " + p.tr.t("status.elapsed",
					"duration", shortDuration(timeSince(startedAt)))
			}
			p.runInfo.SetText(text)
		} else {
			p.runBadge.Set(SevNeutral, p.tr.t("backend.run.notRunning"))
			p.runInfo.SetText(p.tr.t("backend.run.notRunning"))
		}
		hasExe := p.a.Project() != nil && p.a.Project().Backend != nil
		setEnabled(p.runButtons[0], hasExe && !running && !p.runBusy)
		setEnabled(p.runButtons[1], running && !p.runBusy)
		setEnabled(p.runButtons[2], hasExe && !p.runBusy)
		setEnabled(p.runButtons[3], !p.runBusy)
		setEnabled(p.runButtons[4], hasExe)
	}
	// 配置向導（偵測到本機 URL 時顯示）。
	if p.wizardCard != nil {
		url := svc.Backend.URL
		if url != "" {
			p.wizardURL.SetText(p.tr.t("backend.run.configWizard.url", "url", url))
			p.wizardCard.Show()
		} else {
			p.wizardCard.Hide()
		}
	}
}

// handleProblem 以資訊條呈現 app 推送的健康/降級警告（例如外部窗口開窗失敗）。
func (p *backendPage) handleProblem(problem *app.Problem) {
	if problem == nil || p.infoBar == nil {
		return
	}
	text := p.a.T(problem.Key, "tool", problem.Detail, "path", problem.Detail,
		"reason", problem.Detail, "error", problem.Detail, "projectName", problem.Detail)
	if problem.Sev == app.SevError {
		p.infoBar.ShowError(text, "", nil)
		return
	}
	p.infoBar.ShowWarning(text, "", nil)
}

package ui

import (
	"path/filepath"
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/kagurazakayashi/gf-build-all/internal/app"
	"github.com/kagurazakayashi/gf-build-all/internal/build"
	"github.com/kagurazakayashi/gf-build-all/internal/project"
)

// 本檔實作「腳本」頁：專案內 bat/sh/ps1 腳本列表、搜尋/類型篩選、可運行性、
// 參數輸入、命令預覽與執行前確認、輸出進入控制台、停止。
//
// 與 app 門面的接線（簽名以 internal/app 實際程式碼為準）：
//
//	app.T / app.Lang               → 頁面文案（語言切換由 Page.Refresh 重建）
//	app.Project()                  → 腳本清單（project.Scripts）
//	app.OpenProject(root)          → 重新掃描（重新 Detect）
//	app.RunScript / app.StopJob    → 執行與停止（JobID 對應控制台頁籤）
//	app.OpenExternal               → 開啟腳本所在目錄
//	app.Bus().Subscribe            → EvJobStarted/EvJobDone（Kind=build.KindScript）
//
// 契約缺口（已回報 Lead）：app 尚未公開腳本危險判定、解釋器可用性與精確 argv
// 預覽；本頁以可選介面探測以下能力，未實作時用保守預設（見 platformScriptRunnable
// 與 localCommandPreview）：
//
//	app.ScriptRisk(project.Script) (bool, string)
//	app.ScriptRunnable(project.Script) (bool, string, string)
//	app.ScriptCommandPreview(project.Script, []string) (string, string)

// scriptsPage 是腳本頁的可變狀態。
type scriptsPage struct {
	a  *app.App
	tr pageTr

	host     *fyne.Container
	search   *widget.Entry
	typeSel  *widget.Select
	countLbl *widget.Label
	list     *widget.List
	rows     map[fyne.CanvasObject]*scriptRow
	emptyBox *fyne.Container
	empty    bool
	detail   *fyne.Container
	selected *widget.Label
	args     *widget.Entry
	runnable *widget.Label
	preview  *widget.Label
	runBtn   *widget.Button
	stopBtn  *widget.Button
	status   *widget.Label

	all         []project.Script
	filtered    []project.Script
	selectedIdx int
	jobID       string
	running     bool
	cancelSub   func()
}

// scriptRow 是列表中的一列（名稱/類型/相對路徑/狀態/動作）。
type scriptRow struct {
	root     *fyne.Container
	nameBtn  *widget.Button
	typeLbl  *widget.Label
	pathLbl  *widget.Label
	stateLbl *widget.Label
	runBtn   *widget.Button
	idx      int
}

// NewScriptsPage 建立腳本頁。簽名與 ui.PageFactory.New(AppHost) 相容。
//
// 回傳值刻意是 *fyne.Container：Fyne 畫布只認得 *fyne.Container 具體型別或
// fyne.Widget，用「嵌入 *fyne.Container 的自訂型別」包裝會整片空白（已煙測重現）。
// 語言/專案切換改由 app.Bus 的 EvPrefs/EvProject 事件驅動刷新。
func NewScriptsPage(host AppHost) fyne.CanvasObject {
	a, ok := host.(*app.App)
	if !ok {
		return container.NewVScroll(container.NewVBox(widget.NewLabel("scripts: app facade unavailable")))
	}
	p := &scriptsPage{a: a, tr: pageTr{a: a}, rows: map[fyne.CanvasObject]*scriptRow{}, selectedIdx: -1}
	p.build()
	p.subscribe()
	p.reload()
	return p.host
}

// build 依目前語言組裝頁面（工具列 + 列表 + 詳情）。
func (p *scriptsPage) build() {
	p.search = widget.NewEntry()
	p.search.SetPlaceHolder(p.tr.t("scripts.search.placeholder"))
	p.search.OnChanged = func(string) { p.applyFilter() }

	typeLabels := []string{
		p.tr.t("scripts.type.all"),
		p.tr.t("scripts.type.bat"),
		p.tr.t("scripts.type.sh"),
		p.tr.t("scripts.type.ps1"),
	}
	p.typeSel = widget.NewSelect(typeLabels, nil)
	p.typeSel.SetSelectedIndex(0)
	// OnChanged 在列表/計數/空狀態建立後才接上：SetSelectedIndex 會立即觸發回呼，
	// 太早接上會存取尚未初始化的控件。
	p.typeSel.OnChanged = func(string) { p.applyFilter() }

	p.countLbl = widget.NewLabel(p.tr.t("scripts.count", "count", 0))
	rescanBtn := widget.NewButtonWithIcon(p.tr.t("scripts.rescan"), theme.ViewRefreshIcon(), p.rescan)

	toolbar := container.NewVBox(
		newPageTitle(p.tr.t("nav.scripts")),
		container.NewBorder(nil, nil, nil, rescanBtn,
			container.NewBorder(nil, nil, nil, p.typeSel, p.search)),
		p.countLbl,
		widget.NewSeparator(),
	)

	p.list = widget.NewList(
		func() int { return len(p.filtered) },
		func() fyne.CanvasObject {
			row := newScriptRow(p)
			p.rows[row.root] = row
			return row.root
		},
		func(id widget.ListItemID, obj fyne.CanvasObject) {
			if row, ok := p.rows[obj]; ok {
				row.update(p, int(id))
			}
		},
	)

	p.emptyBox = container.NewVBox(
		wrappingLabel(p.tr.t("scripts.empty.title")),
		hintLabel(p.tr.t("scripts.empty.description")),
	)
	p.emptyBox.Hide()
	listArea := container.NewStack(p.list, container.NewVBox(layout.NewSpacer(), container.NewCenter(p.emptyBox), layout.NewSpacer()))

	p.selected = widget.NewLabel("")
	p.selected.Wrapping = fyne.TextWrapWord
	p.args = widget.NewEntry()
	p.args.SetPlaceHolder(p.tr.t("scripts.args.placeholder"))
	p.args.OnChanged = func(string) { p.updateDetail() }
	p.runnable = widget.NewLabel("")
	p.runnable.Wrapping = fyne.TextWrapWord
	p.preview = widget.NewLabel("")
	p.preview.Wrapping = fyne.TextWrapWord
	p.preview.TextStyle = fyne.TextStyle{Monospace: true}

	p.runBtn = widget.NewButtonWithIcon(p.tr.t("scripts.run"), theme.MediaPlayIcon(), p.runSelected)
	p.runBtn.Importance = widget.HighImportance
	p.stopBtn = widget.NewButtonWithIcon(p.tr.t("scripts.stop"), theme.MediaStopIcon(), p.stopSelected)
	p.stopBtn.Disable()
	consoleBtn := widget.NewButtonWithIcon(p.tr.t("action.viewConsole"), theme.ListIcon(), navigateToConsole)
	openDirBtn := widget.NewButton(p.tr.t("action.open"), p.openScriptDir)
	p.status = widget.NewLabel("")
	p.status.Wrapping = fyne.TextWrapWord

	p.detail = container.NewVBox(
		widget.NewSeparator(),
		p.selected,
		container.NewBorder(nil, nil, widget.NewLabel(p.tr.t("scripts.args")), nil, p.args),
		p.runnable,
		p.preview,
		container.NewHBox(p.runBtn, p.stopBtn, consoleBtn, openDirBtn),
		p.status,
	)
	p.detail.Hide()

	root := container.NewBorder(toolbar, p.detail, nil, nil, listArea)
	if p.host != nil {
		p.host.Objects = []fyne.CanvasObject{root}
		p.host.Refresh()
	} else {
		p.host = container.NewStack(root)
	}
}

// rebuild 在語言切換後重建整頁（保留目前選中項）。
func (p *scriptsPage) rebuild() {
	p.build()
	p.reload()
}

// subscribe 訂閱任務與偏好/專案事件（語言切換重建、專案變更重新掃描）。
func (p *scriptsPage) subscribe() {
	if p.cancelSub != nil {
		return
	}
	p.cancelSub = p.a.Bus().Subscribe(func(ev app.Event) {
		switch ev.Type {
		case app.EvPrefs:
			fyne.Do(p.rebuild)
			return
		case app.EvProject:
			fyne.Do(p.reload)
			return
		}
		if ev.Job == nil || ev.Job.Kind != build.KindScript {
			return
		}
		if ev.Type != app.EvJobStarted && ev.Type != app.EvJobDone {
			return
		}
		job := *ev.Job
		fyne.Do(func() { p.handleJobEvent(ev.Type, job) })
	})
}

// handleJobEvent 處理腳本任務開始/結束。
func (p *scriptsPage) handleJobEvent(t app.EventType, job app.JobInfo) {
	switch t {
	case app.EvJobStarted:
		// 只認本頁發起的任務，避免外部啟動（例如快捷腳本）造成頁面誤判。
		if p.jobID == "" {
			return
		}
		p.running = true
		p.runBtn.Disable()
		p.stopBtn.Enable()
		p.showStatus(true, p.tr.t("scripts.running"))
	case app.EvJobDone:
		if p.jobID != "" && job.ID != p.jobID {
			return
		}
		p.running = false
		p.jobID = ""
		p.runBtn.Enable()
		p.stopBtn.Disable()
		if job.State == app.JobDone {
			p.showStatus(true, p.tr.t("scripts.runSucceeded"))
		} else if job.Err != "" {
			p.showStatus(false, job.Err)
		} else {
			p.showStatus(false, p.tr.t("scripts.runFailed"))
		}
	}
}

// reload 重新讀取目前專案的腳本清單。
func (p *scriptsPage) reload() {
	if proj := p.a.Project(); proj != nil {
		p.all = proj.Scripts
	} else {
		p.all = nil
	}
	p.applyFilter()
}

// rescan 觸發專案重新掃描（app.OpenProject 會重新 Detect 並掃描腳本）。
func (p *scriptsPage) rescan() {
	proj := p.a.Project()
	if proj == nil {
		return
	}
	if res := p.a.OpenProject(proj.Root); !res.OK {
		p.showStatus(false, p.a.ErrorText(res.Err))
		return
	}
	p.reload()
}

// applyFilter 依搜尋字串與類型篩選重建 filtered，並刷新列表與空狀態。
func (p *scriptsPage) applyFilter() {
	query := strings.ToLower(strings.TrimSpace(p.search.Text))
	typeWant := ""
	if p.typeSel != nil && p.typeSel.SelectedIndex() > 0 {
		switch p.typeSel.SelectedIndex() {
		case 1:
			typeWant = project.ScriptKindBat
		case 2:
			typeWant = project.ScriptKindSh
		case 3:
			typeWant = project.ScriptKindPS1
		}
	}

	p.filtered = p.filtered[:0]
	root := ""
	if proj := p.a.Project(); proj != nil {
		root = proj.Root
	}
	for _, s := range p.all {
		if typeWant != "" && s.Kind != typeWant {
			continue
		}
		if query != "" {
			hay := strings.ToLower(s.Name + " " + scriptRelativePath(root, s.Path))
			if !strings.Contains(hay, query) {
				continue
			}
		}
		p.filtered = append(p.filtered, s)
	}

	p.countLbl.SetText(p.tr.t("scripts.count", "count", len(p.filtered)))
	if p.list != nil {
		p.list.Refresh()
	}
	if p.emptyBox == nil {
		return
	}

	if len(p.filtered) == 0 {
		p.emptyBox.Show()
		if len(p.all) == 0 {
			p.setEmptyText(p.tr.t("scripts.empty.title"), p.tr.t("scripts.empty.description"))
		} else {
			p.setEmptyText(p.tr.t("scripts.noMatch.title"), p.tr.t("scripts.noMatch.description"))
		}
	} else {
		p.emptyBox.Hide()
	}

	if p.selectedIdx >= len(p.filtered) {
		p.selectedIdx = -1
	}
	p.updateDetail()
}

// setEmptyText 更新空狀態標題與說明。
func (p *scriptsPage) setEmptyText(title, desc string) {
	if len(p.emptyBox.Objects) >= 2 {
		if l, ok := p.emptyBox.Objects[0].(*widget.Label); ok {
			l.SetText(title)
		}
		if l, ok := p.emptyBox.Objects[1].(*widget.Label); ok {
			l.SetText(desc)
		}
	}
}

// selectIndex 選中 filtered 中第 i 個腳本。
func (p *scriptsPage) selectIndex(i int) {
	if i < 0 || i >= len(p.filtered) {
		return
	}
	p.selectedIdx = i
	p.updateDetail()
}

// updateDetail 依目前選中腳本刷新底部詳情（命令預覽、可運行性）。
func (p *scriptsPage) updateDetail() {
	s := p.selectedScript()
	if s == nil {
		p.detail.Hide()
		return
	}
	p.detail.Show()
	root := ""
	if proj := p.a.Project(); proj != nil {
		root = proj.Root
	}
	p.selected.SetText(p.tr.t("scripts.selected", "path", scriptRelativePath(root, s.Path)))

	ok, reasonKey, reasonArg := p.runnability(*s)
	if ok {
		p.runnable.SetText(p.tr.t("scripts.runnable"))
	} else if reasonArg != "" {
		p.runnable.SetText(p.tr.t(reasonKey, "name", reasonArg))
	} else if p.tr.has(reasonKey) {
		p.runnable.SetText(p.tr.t(reasonKey))
	} else {
		p.runnable.SetText(reasonKey)
	}

	cmd, dir := p.commandPreview(*s, splitArgs(p.args.Text))
	p.preview.SetText(p.tr.t("scripts.commandPreview", "command", cmd) + "\n" +
		p.tr.t("scripts.workingDirectory", "path", dir))
}

// selectedScript 取得目前選中的腳本（nil 表示未選擇）。
func (p *scriptsPage) selectedScript() *project.Script {
	if p.selectedIdx < 0 || p.selectedIdx >= len(p.filtered) {
		return nil
	}
	return &p.filtered[p.selectedIdx]
}

// openScriptDir 用系統檔案總管開啟腳本所在目錄。
func (p *scriptsPage) openScriptDir() {
	s := p.selectedScript()
	if s == nil {
		return
	}
	if res := p.a.OpenExternal(filepath.Dir(s.Path)); !res.OK {
		p.showStatus(false, p.a.ErrorText(res.Err))
	}
}

// runSelected 執行選中腳本：先顯示命令預覽確認（危險腳本用危險文案）。
func (p *scriptsPage) runSelected() {
	if p.running {
		p.showStatus(false, p.tr.t("scripts.alreadyRunning"))
		return
	}
	s := p.selectedScript()
	if s == nil {
		return
	}
	if !scriptExists(s.Path) {
		p.showStatus(false, p.tr.t("scripts.fileMissing", "path", s.Path))
		return
	}
	if ok, _, _ := p.runnability(*s); !ok {
		return
	}

	extra := splitArgs(p.args.Text)
	cmd, dir := p.commandPreview(*s, extra)
	danger, reason := p.risk(*s)

	title := p.tr.t("scripts.confirm.title", "name", s.Name)
	message := p.tr.t("scripts.confirm.message")
	confirmText := p.tr.t("scripts.run")
	if danger {
		title = p.tr.t("scripts.confirm.dangerTitle", "name", s.Name)
		message = p.tr.t("scripts.confirm.dangerMessage", "path", s.Path)
		confirmText = p.tr.t("scripts.confirm.dangerConfirm")
	}

	body := container.NewVBox(wrappingLabel(message))
	if danger && reason != "" {
		body.Add(wrappingLabel(reason))
	}
	body.Add(widget.NewSeparator())
	body.Add(wrappingLabel(p.tr.t("scripts.commandPreview", "command", cmd)))
	body.Add(wrappingLabel(p.tr.t("scripts.workingDirectory", "path", dir)))

	script := *s
	dialog.ShowCustomConfirm(title, confirmText, p.tr.t("action.cancel"), body, func(ok bool) {
		if !ok {
			return
		}
		res := p.a.RunScript(script, extra)
		if !res.OK {
			p.showStatus(false, p.a.ErrorText(res.Err))
			return
		}
		p.jobID = res.JobID
		p.running = true
		p.runBtn.Disable()
		p.stopBtn.Enable()
		p.showStatus(true, p.tr.t("scripts.running"))
		if res.JobID != "" {
			navigateToConsole()
		}
	}, currentWindow())
}

// stopSelected 停止目前執行中的腳本（app 負責終止進程樹）。
func (p *scriptsPage) stopSelected() {
	if !p.running || p.jobID == "" {
		return
	}
	if res := p.a.StopJob(p.jobID); !res.OK {
		p.showStatus(false, p.a.ErrorText(res.Err))
		return
	}
	p.running = false
	p.jobID = ""
	p.runBtn.Enable()
	p.stopBtn.Disable()
	p.showStatus(true, p.tr.t("scripts.stopSucceeded"))
}

// scriptRiskProvider 是 app 的選購能力：危險腳本判定（§2.9.2 Q-3）。
type scriptRiskProvider interface {
	ScriptRisk(project.Script) (bool, string)
}

// scriptRunnableProvider 是 app 的選購能力：解釋器可用性判定。
type scriptRunnableProvider interface {
	ScriptRunnable(project.Script) (bool, string, string)
}

// scriptPreviewProvider 是 app 的選購能力：精確 argv 命令預覽。
type scriptPreviewProvider interface {
	ScriptCommandPreview(project.Script, []string) (string, string)
}

// risk 取得腳本危險判定；app 未提供時不臆測，一律按普通腳本處理。
func (p *scriptsPage) risk(s project.Script) (danger bool, reason string) {
	if provider, ok := any(p.a).(scriptRiskProvider); ok {
		return provider.ScriptRisk(s)
	}
	return false, ""
}

// runnability 取得可運行性；app 未提供時用平台保守規則。
func (p *scriptsPage) runnability(s project.Script) (ok bool, reasonKey, reasonArg string) {
	if provider, ok := any(p.a).(scriptRunnableProvider); ok {
		return provider.ScriptRunnable(s)
	}
	ok, reasonKey = platformScriptRunnable(s.Kind)
	if reasonKey == "scripts.interpreterMissing" {
		switch s.Kind {
		case project.ScriptKindBat:
			reasonArg = "cmd"
		case project.ScriptKindSh:
			reasonArg = "bash"
		case project.ScriptKindPS1:
			reasonArg = "powershell"
		}
	}
	return ok, reasonKey, reasonArg
}

// commandPreview 產生命令預覽；app 未提供精確預覽時用平台慣例推測（僅顯示用途）。
func (p *scriptsPage) commandPreview(s project.Script, extra []string) (command, dir string) {
	if provider, ok := any(p.a).(scriptPreviewProvider); ok {
		return provider.ScriptCommandPreview(s, extra)
	}
	dir = filepath.Dir(s.Path)
	quotedExtra := ""
	if len(extra) > 0 {
		quotedExtra = " " + strings.Join(extra, " ")
	}
	quotedPath := quoteArg(s.Path)
	switch s.Kind {
	case project.ScriptKindBat:
		return `cmd.exe /d /c "` + s.Path + `"` + quotedExtra, dir
	case project.ScriptKindSh:
		return "bash " + quotedPath + quotedExtra, dir
	case project.ScriptKindPS1:
		return "powershell -NoProfile -ExecutionPolicy Bypass -File " + quotedPath + quotedExtra, dir
	default:
		return quotedPath + quotedExtra, dir
	}
}

// showStatus 更新頁內狀態列。
func (p *scriptsPage) showStatus(success bool, text string) {
	glyph := "✔"
	if !success {
		glyph = "✖"
	}
	p.status.SetText(glyph + " " + text)
}

// ---------------------------------------------------------------------------
// 列表列與參數解析小工具
// ---------------------------------------------------------------------------

// newScriptRow 建立列表列物件。
func newScriptRow(p *scriptsPage) *scriptRow {
	r := &scriptRow{idx: -1}
	r.nameBtn = widget.NewButton("", func() { p.selectIndex(r.idx) })
	r.nameBtn.Importance = widget.LowImportance
	r.nameBtn.Alignment = widget.ButtonAlignLeading
	r.typeLbl = widget.NewLabel("")
	r.pathLbl = widget.NewLabel("")
	r.pathLbl.Wrapping = fyne.TextTruncate
	r.stateLbl = widget.NewLabel("")
	r.runBtn = widget.NewButtonWithIcon("", theme.MediaPlayIcon(), p.runSelected)
	r.runBtn.Importance = widget.LowImportance

	r.root = container.NewGridWithColumns(5,
		r.nameBtn,
		container.NewGridWrap(fyne.NewSize(90, 36), r.typeLbl),
		r.pathLbl,
		container.NewGridWrap(fyne.NewSize(90, 36), r.stateLbl),
		container.NewGridWrap(fyne.NewSize(44, 36), r.runBtn),
	)
	return r
}

// update 以 filtered 第 i 項刷新列內容。
func (r *scriptRow) update(p *scriptsPage, i int) {
	if i < 0 || i >= len(p.filtered) {
		return
	}
	r.idx = i
	s := p.filtered[i]
	root := ""
	if proj := p.a.Project(); proj != nil {
		root = proj.Root
	}
	r.nameBtn.SetText(s.Name)
	r.typeLbl.SetText(scriptKindLabel(p.tr, s.Kind))
	r.pathLbl.SetText(scriptTruncate(scriptRelativePath(root, s.Path), 48))

	ok, reasonKey, _ := p.runnability(s)
	danger, _ := p.risk(s)
	switch {
	case p.running && p.selectedIdx == i:
		r.stateLbl.SetText(p.tr.t("status.running"))
	case !ok:
		r.stateLbl.SetText(p.tr.t("status.unavailable"))
	case danger:
		r.stateLbl.SetText(p.tr.t("status.dangerous"))
	default:
		r.stateLbl.SetText(p.tr.t("status.ready"))
	}
	if ok && !p.running {
		r.runBtn.Enable()
	} else {
		r.runBtn.Disable()
	}
	_ = reasonKey
}

// scriptTruncate 以省略號截斷過長路徑（保留檔名尾部）。
func scriptTruncate(s string, maxRunes int) string {
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	keep := maxRunes - 1
	return "…" + string(runes[len(runes)-keep:])
}

// quoteArg 以雙引號包住含空白的參數（僅用於命令預覽顯示，不用於實際執行）。
func quoteArg(s string) string {
	if strings.ContainsAny(s, " \t\"") {
		return `"` + strings.ReplaceAll(s, `"`, `\"`) + `"`
	}
	return s
}

// splitArgs 將使用者輸入的附加參數切成 argv（支援雙引號分組；不支援 shell 運算子）。
func splitArgs(s string) []string {
	var out []string
	var cur strings.Builder
	inQuote := false
	flush := func() {
		if cur.Len() > 0 {
			out = append(out, cur.String())
			cur.Reset()
		}
	}
	for _, r := range s {
		switch {
		case r == '"':
			inQuote = !inQuote
		case (r == ' ' || r == '\t') && !inQuote:
			flush()
		default:
			cur.WriteRune(r)
		}
	}
	flush()
	return out
}

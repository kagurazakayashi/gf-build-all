package ui

import (
	"fmt"
	"os"
	"strings"
	"sync"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/kagurazakayashi/gf-build-all/internal/app"
	"github.com/kagurazakayashi/gf-build-all/internal/build"
	"github.com/kagurazakayashi/gf-build-all/internal/runner"
)

// 本檔實作「維護」頁（子模組更新），並提供兩個業務頁共用的注入/小工具。
//
// 與 app 門面的接線（internal/app 已落地，簽名以實際程式碼為準）：
//
//	app.T / app.TF / app.Lang      → 頁面文案（語言切換後由 Page.Refresh 重建）
//	app.Project()                  → 專案與腳本清單
//	app.Bus().Subscribe            → EvJobStarted/EvJobStep/EvJobDone（轉成頁面步驟狀態）
//	app.UpdateSubmodules           → 子模組更新（回傳 JobID）
//	app.OpenExternal               → 開啟目錄
//
// 契約缺口（已回報 Lead）：app 目前沒有公開的 `git submodule status` 查詢方法，
// 本頁以可選介面 submoduleStatusProvider 探測；未實作時顯示「功能不可用」並提示
// 到外部命令窗口看更新日誌。建議 app 補：
//
//	func (a *App) SubmoduleStatus(root string) (string, error)

// TaskStepState 是頁面顯示用的步驟狀態（由 app.StepStatus/runner.State 轉換）。
type TaskStepState int

const (
	// TaskStepNotStarted 表示步驟尚未開始。
	TaskStepNotStarted TaskStepState = iota
	// TaskStepRunning 表示步驟正在執行。
	TaskStepRunning
	// TaskStepSucceeded 表示步驟成功。
	TaskStepSucceeded
	// TaskStepFailed 表示步驟失敗。
	TaskStepFailed
	// TaskStepSkipped 表示步驟因選項關閉或資源缺失而跳過。
	TaskStepSkipped
	// TaskStepWarning 表示失敗但屬可忽略警告（字型解壓、Web 初始化）。
	TaskStepWarning
)

// stepSlot 是維護頁固定顯示的五個步驟之一。
type stepSlot struct {
	labelKey string
	skipped  bool
	label    *widget.Label
}

// maintenancePage 是維護頁的可變狀態。
type maintenancePage struct {
	a  *app.App
	tr pageTr

	host        *fyne.Container // 包住內容，rebuildUI 時替換 Objects[0]
	root        fyne.CanvasObject
	remote      *widget.Check
	extractFont *widget.Check
	webInit     *widget.Check
	pubGet      *widget.Check
	updateBtn   *widget.Button
	slots       []*stepSlot
	statusLabel *widget.Label
	statusBox   *fyne.Container
	emptyHint   *widget.Label
	statusEntry *widget.Entry
	copyBtn     *widget.Button
	cancelSub   func()

	// 建置快取清理與主密鑰權限修復按鈕。
	cleanFrontendBtn *widget.Button
	cleanBackendBtn  *widget.Button
	cleanAllBtn      *widget.Button
	fixPermBtn       *widget.Button

	mu             sync.Mutex
	jobID          string
	running        bool
	cleanupJobID   string
	cleanupRunning bool
	options        maintenanceOptions
}

// maintenanceOptions 是使用者勾選的子模組更新選項。
type maintenanceOptions struct {
	Remote           bool
	ExtractFont      bool
	FlutterCreateWeb bool
	PubGet           bool
}

// NewMaintenancePage 建立維護頁。簽名與 ui.PageFactory.New(AppHost) 相容。
//
// 回傳值刻意是 *fyne.Container（不是自訂型別）：Fyne 的畫布走訪器只認得
// *fyne.Container 這個具體型別與 fyne.Widget，若用「嵌入 *fyne.Container 的
// 自訂型別」包裝，頁面會整片空白（已於煙測重現）。語言/專案切換改由
// app.Bus 的 EvPrefs/EvProject 事件驅動重建，不需要 ui.Page 介面。
func NewMaintenancePage(host AppHost) fyne.CanvasObject {
	a, ok := host.(*app.App)
	if !ok {
		return container.NewVScroll(container.NewVBox(widget.NewLabel("maintenance: app facade unavailable")))
	}
	p := &maintenancePage{a: a, tr: pageTr{a: a}}
	p.build()
	return p.host
}

// maintenancePage 的 host 是回傳給 shell 的根容器；重建時替換其 Objects。

// build 依目前語言組裝完整頁面內容。
func (p *maintenancePage) build() {
	p.remote = widget.NewCheck(p.tr.t("maintenance.remote"), nil)
	p.remote.SetChecked(true)
	p.extractFont = widget.NewCheck(p.tr.t("maintenance.fontExtraction"), nil)
	p.extractFont.SetChecked(true)
	p.webInit = widget.NewCheck(p.tr.t("maintenance.webInit"), nil)
	p.webInit.SetChecked(true)
	p.pubGet = widget.NewCheck(p.tr.t("maintenance.pubGet"), nil)
	p.pubGet.SetChecked(true)

	p.updateBtn = widget.NewButtonWithIcon(p.tr.t("maintenance.update"), theme.DownloadIcon(), p.onUpdateTapped)
	p.updateBtn.Importance = widget.HighImportance

	options := widget.NewCard(p.tr.t("maintenance.submodules"), "", container.NewVBox(
		wrappingLabel(p.tr.t("maintenance.remote.help")),
		p.remote,
		p.extractFont,
		p.webInit,
		p.pubGet,
		widget.NewSeparator(),
		newHint(pagePalette, p.tr.t("maintenance.externalHint")),
		container.NewHBox(p.updateBtn),
	))

	// 建置快取清理與主密鑰權限修復（維護頁的一次性動作）。
	p.cleanFrontendBtn = widget.NewButtonWithIcon(p.tr.t("cleanup.button.frontend"),
		theme.DeleteIcon(), func() { p.confirmClean(app.CleanFrontend) })
	p.cleanBackendBtn = widget.NewButtonWithIcon(p.tr.t("cleanup.button.backend"),
		theme.DeleteIcon(), func() { p.confirmClean(app.CleanBackend) })
	p.cleanAllBtn = widget.NewButtonWithIcon(p.tr.t("cleanup.button.all"),
		theme.DeleteIcon(), func() { p.confirmClean(app.CleanAll) })
	p.cleanAllBtn.Importance = widget.MediumImportance
	p.fixPermBtn = widget.NewButtonWithIcon(p.tr.t("cleanup.button.permission"),
		theme.SettingsIcon(), p.confirmFixPermissions)
	p.fixPermBtn.Importance = widget.MediumImportance

	cleanupCard := widget.NewCard(p.tr.t("cleanup.card.title"), "", container.NewVBox(
		wrappingLabel(p.tr.t("cleanup.description")),
		widget.NewSeparator(),
		container.NewHBox(p.cleanFrontendBtn, p.cleanBackendBtn, p.cleanAllBtn),
		widget.NewSeparator(),
		wrappingLabel(p.tr.t("cleanup.permission.help")),
		container.NewHBox(p.fixPermBtn),
	))

	// 五個固定步驟列：左側「序號 + 名稱」，右側狀態。
	p.slots = nil
	stepsBox := container.NewVBox()
	for i, labelKey := range []string{
		"maintenance.step.sync",
		"maintenance.step.update",
		"maintenance.step.font",
		"maintenance.step.web",
		"maintenance.step.pubGet",
	} {
		stateLabel := widget.NewLabel(p.stepStateText(TaskStepNotStarted))
		slot := &stepSlot{labelKey: labelKey, label: stateLabel}
		p.slots = append(p.slots, slot)
		left := container.NewHBox(widget.NewLabel(fmt.Sprintf("%d", i+1)), widget.NewLabel(p.tr.t(labelKey)))
		stepsBox.Add(container.NewBorder(nil, nil, left, stateLabel, layout.NewSpacer()))
	}
	stepsCard := widget.NewCard(p.tr.t("maintenance.steps"), "", stepsBox)

	p.statusLabel = widget.NewLabel("")
	p.statusLabel.Wrapping = fyne.TextWrapWord
	p.statusBox = container.NewVBox(p.statusLabel)
	p.statusBox.Hide()

	p.emptyHint = widget.NewLabel(p.tr.t("maintenance.noRepository"))
	p.emptyHint.Wrapping = fyne.TextWrapWord
	p.emptyHint.Hide()

	notes := widget.NewCard("", "", container.NewVBox(
		wrappingLabel(p.tr.t("maintenance.noDestructiveReset")),
		wrappingLabel(p.tr.t("maintenance.networkNote")),
	))

	p.statusEntry = widget.NewMultiLineEntry()
	p.statusEntry.Wrapping = fyne.TextWrapWord
	p.statusEntry.SetMinRowsVisible(8)
	p.statusEntry.SetPlaceHolder(p.tr.t("maintenance.submoduleStatus"))
	p.statusEntry.Disable()

	p.copyBtn = widget.NewButtonWithIcon(p.tr.t("maintenance.copyStatus"), theme.ContentCopyIcon(), func() {
		if cb := fyne.CurrentApp().Clipboard(); cb != nil {
			cb.SetContent(p.statusEntry.Text)
		}
		p.showStatus(TaskStepSucceeded, p.tr.t("maintenance.copyStatusSucceeded"))
	})
	p.copyBtn.Disable()

	results := widget.NewCard(p.tr.t("maintenance.results"), "", container.NewVBox(
		wrappingLabel(p.tr.t("maintenance.submoduleStatus.help")),
		p.statusEntry,
		p.copyBtn,
	))

	p.root = container.NewVScroll(container.NewVBox(
		newPageTitle(p.tr.t("nav.maintenance")),
		hintLabel(p.tr.t("maintenance.description")),
		p.emptyHint,
		options,
		cleanupCard,
		stepsCard,
		p.statusBox,
		results,
		notes,
	))

	if p.host != nil {
		p.host.Objects = []fyne.CanvasObject{p.root}
		p.host.Refresh()
	} else {
		p.host = container.NewStack(p.root)
	}

	p.subscribe()
	p.refreshAvailability()
	p.refreshStatusSummary()
}

// subscribe 訂閱任務與偏好/專案事件（語言切換時重建頁面、專案變更時刷新可用性）。
func (p *maintenancePage) subscribe() {
	if p.cancelSub != nil {
		return
	}
	p.cancelSub = p.a.Bus().Subscribe(func(ev app.Event) {
		switch ev.Type {
		case app.EvPrefs:
			fyne.Do(p.build)
			return
		case app.EvProject:
			fyne.Do(func() {
				p.refreshAvailability()
				p.refreshStatusSummary()
			})
			return
		}
		if ev.Job == nil {
			return
		}
		switch ev.Type {
		case app.EvJobStarted, app.EvJobStep, app.EvJobDone:
		default:
			return
		}
		if ev.Job.Kind != build.KindSubmodule && ev.Job.Kind != build.KindCleanup {
			return
		}
		job := *ev.Job
		fyne.Do(func() { p.handleEvent(ev.Type, job) })
	})
}

// handleEvent 在 UI 執行緒處理任務事件。
func (p *maintenancePage) handleEvent(t app.EventType, job app.JobInfo) {
	// 快取清理/權限修復使用獨立的 Job，不映射到子模組更新的五個步驟列。
	if job.Kind == build.KindCleanup {
		p.handleCleanupEvent(t, job)
		return
	}
	p.mu.Lock()
	if p.jobID == "" && t == app.EvJobStarted {
		p.jobID = job.ID
		p.running = true
	}
	mine := p.jobID != "" && job.ID == p.jobID
	if mine && len(job.Steps) > 0 {
		p.applySteps(job.Steps, job.State == app.JobDone)
	}
	if mine && t == app.EvJobDone {
		p.running = false
	}
	p.mu.Unlock()

	if !mine {
		return
	}
	if t != app.EvJobDone {
		return
	}

	p.setRunning(false)
	if job.State == app.JobDone {
		p.showStatus(TaskStepSucceeded, p.tr.t("maintenance.succeeded"))
	} else if job.Err != "" {
		p.showStatus(TaskStepFailed, job.Err)
	} else if job.State == app.JobCanceled {
		p.showStatus(TaskStepWarning, p.tr.t("status.cancelled"))
	} else {
		p.showStatus(TaskStepFailed, p.tr.t("maintenance.failed"))
	}
	p.refreshStatusSummary()
}

// applySteps 把 app 回報的步驟狀態映射到五個固定列。
// 選項關閉的步驟標為「已跳過」，app 回報的實際步驟依序填入未跳過的列。
func (p *maintenancePage) applySteps(steps []app.StepStatus, jobDone bool) {
	si := 0
	success := jobDone
	for _, slot := range p.slots {
		if slot.skipped {
			slot.label.SetText(p.stepStateText(TaskStepSkipped))
			continue
		}
		if si >= len(steps) {
			slot.label.SetText(p.stepStateText(TaskStepNotStarted))
			continue
		}
		state := stepStateFromRunner(steps[si].State)
		// 可選步驟（字型解壓/Web 初始化）失敗但任務整體成功時，顯示警告而非失敗。
		if success && state == TaskStepFailed && isOptionalStep(slot.labelKey) {
			state = TaskStepWarning
		}
		slot.label.SetText(p.stepStateText(state))
		si++
	}
}

// isOptionalStep 回報該步驟失敗是否只算警告（與 build 子模組計畫一致）。
func isOptionalStep(labelKey string) bool {
	return labelKey == "maintenance.step.font" || labelKey == "maintenance.step.web"
}

// stepStateFromRunner 將 runner.State 轉成頁面步驟狀態。
func stepStateFromRunner(s runner.State) TaskStepState {
	switch s {
	case runner.StateRunning, runner.StateStarting, runner.StateStopping:
		return TaskStepRunning
	case runner.StateExited:
		return TaskStepSucceeded
	case runner.StateFailed:
		return TaskStepFailed
	default:
		return TaskStepNotStarted
	}
}

// onUpdateTapped 處理主按鈕：檢查前提，--remote 時先做危險確認。
func (p *maintenancePage) onUpdateTapped() {
	p.mu.Lock()
	running := p.running
	p.mu.Unlock()
	if running {
		return
	}
	proj := p.a.Project()
	if proj == nil || !proj.Git {
		p.showStatus(TaskStepFailed, p.tr.t("maintenance.noRepository"))
		return
	}

	opts := maintenanceOptions{
		Remote:           p.remote.Checked,
		ExtractFont:      p.extractFont.Checked,
		FlutterCreateWeb: p.webInit.Checked,
		PubGet:           p.pubGet.Checked,
	}
	if !opts.Remote {
		p.startUpdate(opts)
		return
	}

	body := container.NewVBox(
		wrappingLabel(p.tr.t("maintenance.confirm.message")),
		wrappingLabel(p.tr.t("maintenance.remote.help")),
		widget.NewSeparator(),
		wrappingLabel(p.tr.t("maintenance.noDestructiveReset")),
	)
	dialog.ShowCustomConfirm(
		p.tr.t("maintenance.confirm.title"),
		p.tr.t("maintenance.update"),
		p.tr.t("action.cancel"),
		body,
		func(ok bool) {
			if ok {
				p.startUpdate(opts)
			}
		},
		currentWindow(),
	)
}

// startUpdate 送出更新請求並切換到執行中狀態。
func (p *maintenancePage) startUpdate(opts maintenanceOptions) {
	proj := p.a.Project()
	if proj == nil {
		return
	}
	res := p.a.UpdateSubmodules(build.SubmoduleOptions{
		Root:             proj.Root,
		Remote:           opts.Remote,
		ExtractFont:      opts.ExtractFont,
		FlutterCreateWeb: opts.FlutterCreateWeb,
		PubGet:           opts.PubGet,
	})
	if !res.OK {
		p.showStatus(TaskStepFailed, p.a.ErrorText(res.Err))
		return
	}

	p.mu.Lock()
	p.jobID = res.JobID
	p.running = true
	p.options = opts
	p.mu.Unlock()

	// 標記已跳過的步驟，並把所有列重設為未開始。
	for _, slot := range p.slots {
		switch slot.labelKey {
		case "maintenance.step.font":
			slot.skipped = !opts.ExtractFont
		case "maintenance.step.web":
			slot.skipped = !opts.FlutterCreateWeb
		case "maintenance.step.pubGet":
			slot.skipped = !opts.PubGet
		default:
			slot.skipped = false
		}
		if slot.skipped {
			slot.label.SetText(p.stepStateText(TaskStepSkipped))
		} else {
			slot.label.SetText(p.stepStateText(TaskStepNotStarted))
		}
	}
	p.setRunning(true)
	p.showStatus(TaskStepRunning, p.tr.t("maintenance.running"))
}

// setRunning 切換主按鈕與選項的可編輯性，避免重入。
func (p *maintenancePage) setRunning(running bool) {
	for _, c := range []*widget.Check{p.remote, p.extractFont, p.webInit, p.pubGet} {
		if running {
			c.Disable()
		} else {
			c.Enable()
		}
	}
	if running {
		p.updateBtn.Disable()
	} else {
		p.updateBtn.Enable()
	}
}

// refreshAvailability 依目前專案狀態顯示空狀態並啟用/停用主按鈕。
func (p *maintenancePage) refreshAvailability() {
	proj := p.a.Project()
	available := proj != nil && proj.Git
	if available {
		p.emptyHint.Hide()
		p.mu.Lock()
		running := p.running
		p.mu.Unlock()
		if !running {
			p.updateBtn.Enable()
		}
	} else {
		p.emptyHint.Show()
		p.updateBtn.Disable()
	}

	// 快取清理/權限修復：需已開啟專案且對應的一端存在；任務執行中全部禁用。
	p.mu.Lock()
	cleanupBusy := p.cleanupRunning
	p.mu.Unlock()
	hasFrontend := proj != nil && proj.Frontend != nil
	hasBackend := proj != nil && proj.Backend != nil
	setEnabled := func(btn *widget.Button, enabled bool) {
		if btn == nil {
			return
		}
		if enabled && !cleanupBusy {
			btn.Enable()
		} else {
			btn.Disable()
		}
	}
	setEnabled(p.cleanFrontendBtn, hasFrontend)
	setEnabled(p.cleanBackendBtn, hasBackend)
	setEnabled(p.cleanAllBtn, hasFrontend || hasBackend)
	setEnabled(p.fixPermBtn, hasBackend)
}

// handleCleanupEvent 處理快取清理/權限修復任務的生命週期（UI 執行緒）。
func (p *maintenancePage) handleCleanupEvent(t app.EventType, job app.JobInfo) {
	p.mu.Lock()
	if t == app.EvJobStarted && p.cleanupJobID == "" {
		p.cleanupJobID = job.ID
		p.cleanupRunning = true
	}
	mine := p.cleanupJobID != "" && job.ID == p.cleanupJobID
	if mine && t == app.EvJobDone {
		p.cleanupRunning = false
		p.cleanupJobID = ""
	}
	p.mu.Unlock()
	if !mine {
		return
	}
	if t == app.EvJobStarted {
		p.showStatus(TaskStepRunning, p.tr.t("cleanup.running"))
		p.refreshAvailability()
		return
	}
	if t != app.EvJobDone {
		return
	}
	p.refreshAvailability()
	switch {
	case job.State == app.JobDone:
		p.showStatus(TaskStepSucceeded, p.tr.t("cleanup.succeeded"))
	case job.Err != "":
		p.showStatus(TaskStepFailed, job.Err)
	case job.State == app.JobCanceled:
		p.showStatus(TaskStepWarning, p.tr.t("status.cancelled"))
	default:
		p.showStatus(TaskStepFailed, p.tr.t("cleanup.failed"))
	}
}

// confirmClean 確認後啟動指定範圍的快取清理。
func (p *maintenancePage) confirmClean(scope app.CleanScope) {
	if p.a.Project() == nil {
		p.showStatus(TaskStepFailed, p.tr.t("maintenance.noRepository"))
		return
	}
	p.mu.Lock()
	busy := p.cleanupRunning
	p.mu.Unlock()
	if busy {
		return
	}
	d := dialog.NewConfirm(
		p.tr.t("cleanup.confirm.title"),
		p.tr.t("cleanup.confirm.message."+string(scope)),
		func(ok bool) {
			if !ok {
				return
			}
			res := p.a.CleanCaches(scope)
			if !res.OK {
				showResultDialog(p.a, "cleanup.failed", res)
				return
			}
			p.showStatus(TaskStepRunning, p.tr.t("cleanup.running"))
		},
		currentWindow(),
	)
	d.SetConfirmText(p.tr.t("cleanup.confirm.action"))
	d.SetDismissText(p.tr.t("action.cancel"))
	d.Show()
}

// confirmFixPermissions 確認後修復 Evernight 主密鑰檔案的權限。
func (p *maintenancePage) confirmFixPermissions() {
	if p.a.Project() == nil {
		p.showStatus(TaskStepFailed, p.tr.t("maintenance.noRepository"))
		return
	}
	p.mu.Lock()
	busy := p.cleanupRunning
	p.mu.Unlock()
	if busy {
		return
	}
	d := dialog.NewConfirm(
		p.tr.t("cleanup.confirm.title"),
		p.tr.t("cleanup.confirm.message.permission"),
		func(ok bool) {
			if !ok {
				return
			}
			res := p.a.FixPermissions()
			if !res.OK {
				showResultDialog(p.a, "cleanup.failed", res)
				return
			}
			p.showStatus(TaskStepRunning, p.tr.t("cleanup.running"))
		},
		currentWindow(),
	)
	d.SetConfirmText(p.tr.t("cleanup.confirm.action"))
	d.SetDismissText(p.tr.t("action.cancel"))
	d.Show()
}

// submoduleStatusProvider 是 app 的選購能力：同步查詢 git submodule status。
//
// 建議 app 實作；未實作時本頁降級顯示「功能不可用」，不會自行執行 git。
type submoduleStatusProvider interface {
	SubmoduleStatus(root string) (string, error)
}

// refreshStatusSummary 查詢並顯示 git submodule status 原文摘要。
func (p *maintenancePage) refreshStatusSummary() {
	provider, ok := any(p.a).(submoduleStatusProvider)
	if !ok {
		p.statusEntry.SetText(p.tr.t("error.featureUnavailable"))
		p.copyBtn.Disable()
		return
	}
	proj := p.a.Project()
	if proj == nil {
		p.statusEntry.SetText("")
		p.copyBtn.Disable()
		return
	}
	root := proj.Root
	go func() {
		out, err := provider.SubmoduleStatus(root)
		fyne.Do(func() {
			if err != nil {
				p.statusEntry.SetText(fmt.Sprintf("%v", err))
				p.copyBtn.Disable()
				return
			}
			p.statusEntry.SetText(strings.TrimRight(out, "\r\n"))
			p.copyBtn.Enable()
		})
	}()
}

// showStatus 更新頁內狀態列。
func (p *maintenancePage) showStatus(state TaskStepState, text string) {
	if p.statusBox == nil {
		return
	}
	p.statusBox.Show()
	p.statusLabel.SetText(stepGlyph(state) + " " + text)
}

// stepStateText 把步驟狀態轉成在地化文字。
func (p *maintenancePage) stepStateText(s TaskStepState) string {
	switch s {
	case TaskStepRunning:
		return stepGlyph(s) + " " + p.tr.t("status.running")
	case TaskStepSucceeded:
		return stepGlyph(s) + " " + p.tr.t("status.succeeded")
	case TaskStepFailed:
		return stepGlyph(s) + " " + p.tr.t("status.failed")
	case TaskStepSkipped:
		return stepGlyph(s) + " " + p.tr.t("status.skipped")
	case TaskStepWarning:
		return stepGlyph(s) + " " + p.tr.t("status.warning")
	default:
		return stepGlyph(TaskStepNotStarted) + " " + p.tr.t("status.notStarted")
	}
}

// ---------------------------------------------------------------------------
// 兩個業務頁共用的 UI 小工具
// ---------------------------------------------------------------------------

// pageTr 以 app.T 取得在地化文字。
type pageTr struct {
	a *app.App
}

// t 取得目前語言文案；args 為成對的 key/value 佔位符參數。
func (t pageTr) t(key string, args ...any) string {
	if t.a == nil {
		return key
	}
	return t.a.T(key, args...)
}

// has 判斷訊息包是否有指定 key（避免在 UI 顯示原始 key）。
func (t pageTr) has(key string) bool {
	if t.a == nil || t.a.Bundle() == nil {
		return false
	}
	return t.a.Bundle().Has(key)
}

// stepGlyph 回傳步驟狀態的純文字圖示（不依賴顏色，利於色盲與截圖可讀性）。
func stepGlyph(s TaskStepState) string {
	switch s {
	case TaskStepRunning:
		return "▶"
	case TaskStepSucceeded:
		return "✔"
	case TaskStepFailed:
		return "✖"
	case TaskStepSkipped:
		return "—"
	case TaskStepWarning:
		return "⚠"
	default:
		return "○"
	}
}

// newPageTitle 建立頁面標題（20px 粗體，使用主題前景色）。
func newPageTitle(title string) *canvas.Text {
	t := canvas.NewText(title, theme.Color(theme.ColorNameForeground))
	t.TextSize = 20
	t.TextStyle = fyne.TextStyle{Bold: true}
	return t
}

// hintLabel 建立次要說明文字。
func hintLabel(text string) fyne.CanvasObject {
	lbl := widget.NewLabel(text)
	lbl.Wrapping = fyne.TextWrapWord
	return lbl
}

// wrappingLabel 建立自動換行的說明標籤。
func wrappingLabel(text string) *widget.Label {
	lbl := widget.NewLabel(text)
	lbl.Wrapping = fyne.TextWrapWord
	return lbl
}

// pageNavigator 是 shell 提供的頁面導覽函式（供「查看控制台」使用）。
var pageNavigator func(key string)

// SetPageNavigator 由 shell 注入頁面切換函式（例如 shell.selectByKey）。
func SetPageNavigator(fn func(key string)) { pageNavigator = fn }

// currentWindow 取得目前主視窗（頁面不持有視窗參照時使用）。
func currentWindow() fyne.Window {
	app := fyne.CurrentApp()
	if app == nil {
		return nil
	}
	drv := app.Driver()
	if drv == nil {
		return nil
	}
	wins := drv.AllWindows()
	if len(wins) == 0 {
		return nil
	}
	return wins[0]
}

// scriptExists 檢查腳本檔案是否存在（執行前的基本防護）。
func scriptExists(path string) bool {
	st, err := os.Stat(path)
	return err == nil && !st.IsDir()
}

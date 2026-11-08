package ui

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/kagurazakayashi/gf-build-all/internal/app"
	"github.com/kagurazakayashi/gf-build-all/internal/config"
	"github.com/kagurazakayashi/gf-build-all/internal/deploy"
	"github.com/kagurazakayashi/gf-build-all/internal/env"
	"github.com/kagurazakayashi/gf-build-all/internal/i18n"
)

// 本檔實作「設定」頁：外觀、專案、控制台與日誌、工具鏈、子行程環境、
// 儲存位置與安裝自身。
//
// 與外殼的接線：main.go 以 PageFactory 註冊
//
//	PageFactory{Key: "settings", TitleKey: "nav.settings", New: NewSettingsPage}
//
// 資料來源與寫入：
//   - 語言/主題：app.SetLanguage／app.SetTheme（app 負責持久化並發 EvPrefs，
//     外殼收到後會呼叫本頁 Refresh 重建文案與顏色）；
//   - 全域偏好（退出確認、最近上限、標籤上限、成功日誌保留數、軟換行、
//     自動捲動、附加 PATH/環境變數）：app.Preferences／app.SavePreferences
//     （存於 options.json 的 preferences 節點）；
//   - 日誌上限、保留失敗日誌、安裝目標：config.json（app.SetLimits／
//     app.SetInstallTarget，app 內部持鎖修改並存檔）；
//   - 工具鏈：app.Tools ＋ app.RefreshTools（完成後由 Bus 的 EvTools 通知）。
//
// 執行緒規則：所有控件操作都在 Fyne 主 goroutine；Bus 回呼只切到 fyne.Do。

// 設定頁數值欄位的合法範圍（與 docs/ui-design.md §5.10 及 config.Normalize 對齊）。
const (
	settingsRecentLimitMin = 1
	settingsRecentLimitMax = 50
	settingsTabLimitMin    = 2
	settingsTabLimitMax    = 50
	settingsLogLinesMin    = 1000
	settingsLogLinesMax    = 200000
	settingsSuccessKeepMin = 1
	settingsSuccessKeepMax = 1000
)

// settingsPage 是設定頁的可變狀態。
//
// 本型別嵌入 widget.BaseWidget，因此外殼可直接把頁面放進畫布；內容由
// root 容器承載，Refresh 會在語言/主題變化時重建整頁（外殼對非 Page
// 的頁面物件會呼叫 Refresh）。
type settingsPage struct {
	widget.BaseWidget

	root    *fyne.Container
	a       *app.App
	infoBar *InfoBar

	// 建置狀態：語言或深淺主題改變時重建整頁文案與自繪顏色。
	builtLang i18n.Lang
	builtDark bool

	// 全域偏好的頁內工作副本（控制項變更後寫回）。
	prefs app.Preferences

	// config 的頁內工作副本（日誌上限、保留失敗日誌、安裝目標）。
	limitsLogLines   int
	limitsKeepFailed bool
	installTarget    string

	// 一般與控制台控件。
	langSelect       *widget.Select
	themeSelect      *widget.Select
	confirmOnExit    *widget.Check
	recentLimitEntry *widget.Entry
	logLinesEntry    *widget.Entry
	logDirLabel      *widget.Label
	tabLimitEntry    *widget.Entry
	successKeepEntry *widget.Entry
	keepFailedCheck  *widget.Check
	softWrapCheck    *widget.Check
	autoScrollCheck  *widget.Check

	// 工具鏈。
	toolsBox      *fyne.Container
	recheckBtn    *widget.Button
	checkingLabel *widget.Label

	// 自檢問題。
	healthBox  *fyne.Container
	healthCard *widget.Card

	// 專案區塊。
	projectBox *fyne.Container

	// 儲存位置區塊。
	storageBox *fyne.Container

	// 安裝區塊。
	installCurrentLabel *widget.Label
	installTargetEntry  *widget.Entry
	installStatus       *widget.Label
	installBtn          *widget.Button
	gitWarning          *canvas.Text
	gitSuggestionBox    *fyne.Container
	gitSuggestionEntry  *widget.Entry
	installJobID        string
	installTargetValue  string // 目前安裝目標（Job 完成訊息用）
	gitCheckSeq         int    // 非同步 git 檢查序號，避免舊結果覆蓋新結果

	// 子行程環境區塊。
	extraPathBox  *fyne.Container
	extraPathRows []*widget.Entry
	extraEnvBox   *fyne.Container
	extraEnvRows  []*widget.Entry

	// 待顯示提示（語言/主題切換會重建頁面，提示在重建後才顯示）。
	pendingSev  Severity
	pendingText string
	pendingDur  time.Duration

	cancelBus func()
}

// NewSettingsPage 建立設定頁。外殼以 PageFactory.New(AppHost) 呼叫。
//
// 本頁需要 app.App 的完整門面（Config/Preferences/InstallSelf 等），
// 因此在此斷言為 *app.App。
func NewSettingsPage(host AppHost) fyne.CanvasObject {
	a, ok := host.(*app.App)
	if !ok {
		return container.NewVScroll(container.NewVBox(widget.NewLabel("settings: app facade unavailable")))
	}
	p := &settingsPage{a: a}
	p.ExtendBaseWidget(p)
	p.prefs = a.Preferences()
	cfg := a.Config()
	if cfg != nil {
		p.limitsLogLines = cfg.Limits.LogLines
		p.limitsKeepFailed = cfg.Limits.KeepLogFiles
		p.installTarget = cfg.InstallTarget
	}
	if p.limitsLogLines <= 0 {
		p.limitsLogLines = config.DefaultLogLines
	}
	p.infoBar = newInfoBar(pagePalette)
	p.builtLang = a.Lang()
	p.builtDark = isDarkTheme()
	p.root = container.NewStack(container.NewVScroll(p.buildContent()))
	if p.pendingText != "" {
		p.flushPendingNotice()
	}
	p.subscribe()
	return p
}

// CreateRenderer 讓 root 容器成為設定頁唯一繪製內容（fyne.Widget 介面）。
func (p *settingsPage) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(p.root)
}

// Refresh 在 app 事件或語言/主題變化時由外殼與本頁事件處理呼叫。
//
// 語言或深淺主題改變時重建整頁文案與自繪顏色；其餘事件只更新動態區塊
// （工具鏈、自檢、專案、儲存位置）。
func (p *settingsPage) Refresh() {
	lang, dark := p.a.Lang(), isDarkTheme()
	if lang != p.builtLang || dark != p.builtDark {
		p.builtLang, p.builtDark = lang, dark
		p.rebuild()
		return
	}
	p.refreshDynamic()
}

// rebuild 依目前語言/主題重建整頁內容（保留 pending 提示）。
func (p *settingsPage) rebuild() {
	p.root.Objects = []fyne.CanvasObject{container.NewVScroll(p.buildContent())}
	p.root.Refresh()
	p.flushPendingNotice()
}

// showNotice 顯示非阻塞提示（duration 為 0 時依等級使用預設時長）。
func (p *settingsPage) showNotice(sev Severity, text string, duration time.Duration) {
	p.pendingSev, p.pendingText, p.pendingDur = sev, text, duration
	p.flushPendingNotice()
}

// flushPendingNotice 顯示待顯示提示。
func (p *settingsPage) flushPendingNotice() {
	if p.pendingText == "" || p.infoBar == nil {
		return
	}
	sev, text, duration := p.pendingSev, p.pendingText, p.pendingDur
	p.pendingSev, p.pendingText, p.pendingDur = SevNeutral, "", 0
	switch sev {
	case SevSuccess:
		p.infoBar.ShowSuccess(text, "", nil)
	case SevWarning:
		p.infoBar.ShowWarning(text, "", nil)
	case SevDanger:
		p.infoBar.ShowError(text, "", nil)
	default:
		p.infoBar.Show(sev, text, duration)
	}
}

// notifyLater 在頁面重建後顯示提示（語言/主題切換用）。
func (p *settingsPage) notifyLater(sev Severity, text string) {
	p.pendingSev, p.pendingText, p.pendingDur = sev, text, 6*time.Second
}

// tr 以目前語言取文案。
func (p *settingsPage) tr(key string, args ...any) string { return p.a.T(key, args...) }

// buildContent 依目前狀態組裝整頁內容。
func (p *settingsPage) buildContent() fyne.CanvasObject {
	title := newPageTitle(p.tr("nav.settings"))
	return container.NewVBox(
		title,
		p.infoBar.Object(),
		p.buildHealthSection(),
		p.buildGeneralCard(),
		p.buildProjectCard(),
		p.buildConsoleCard(),
		p.buildToolsCard(),
		p.buildAdvancedCard(),
		p.buildStorageCard(),
		p.buildInstallCard(),
	)
}

// buildHealthSection 建立啟動自檢問題區塊（無問題時隱藏）。
func (p *settingsPage) buildHealthSection() fyne.CanvasObject {
	p.healthBox = container.NewVBox()
	p.healthCard = widget.NewCard(p.tr("status.warning"), "", p.healthBox)
	problems := p.a.Health()
	if len(problems) == 0 {
		p.healthCard.Hide()
		return p.healthCard
	}
	p.fillHealthRows(problems)
	return p.healthCard
}

// fillHealthRows 以自檢問題填入列。
func (p *settingsPage) fillHealthRows(problems []app.Problem) {
	if p.healthBox == nil {
		return
	}
	rows := make([]fyne.CanvasObject, 0, len(problems))
	for _, problem := range problems {
		// 同一個 key 可能帶不同佔位符（{path}/{tool}/{reason}），全部帶入
		// 目前問題的 Detail，由訊息包忽略用不到的參數。
		message := p.tr(problem.Key, "path", problem.Detail, "tool", problem.Detail,
			"reason", problem.Detail, "error", problem.Detail, "name", problem.Detail)
		rows = append(rows, widget.NewLabel(message))
		if strings.TrimSpace(problem.Detail) != "" {
			rows = append(rows, newHint(pagePalette, problem.Detail))
		}
	}
	p.healthBox.Objects = rows
	p.healthBox.Refresh()
}

// refreshHealthSection 重新讀取自檢問題並更新區塊。
func (p *settingsPage) refreshHealthSection() {
	if p.healthBox == nil || p.healthCard == nil {
		return
	}
	problems := p.a.Health()
	if len(problems) == 0 {
		p.healthCard.Hide()
		return
	}
	p.fillHealthRows(problems)
	p.healthCard.Show()
}

// buildGeneralCard 建立「一般」區塊：語言、主題、退出確認、最近專案上限。
func (p *settingsPage) buildGeneralCard() fyne.CanvasObject {
	cfg := p.a.Config()
	langLabels, langCodes := p.languageOptions()
	currentLang := config.LanguageZhHans
	if cfg != nil {
		currentLang = cfg.Language
	}
	p.langSelect = widget.NewSelect(langLabels, func(label string) {
		code := langCodeOfLabel(label, langCodes, langLabels)
		if code == "" || p.a.Lang() == i18n.ParseLang(code) {
			return
		}
		res := p.a.SetLanguage(code)
		if !res.Succeeded() {
			p.showResultError(res)
			p.langSelect.SetSelected(p.languageLabelOf(p.a.Lang()))
			return
		}
		p.notifyLater(SevInfo, p.tr("language.changed"))
	})
	p.langSelect.SetSelected(p.languageLabelOf(i18n.ParseLang(currentLang)))

	themeModes := []string{config.ThemeLight, config.ThemeDark, config.ThemeSystem}
	themeLabels := make([]string, 0, len(themeModes))
	for _, mode := range themeModes {
		themeLabels = append(themeLabels, p.tr(themeLabelKey(mode)))
	}
	currentTheme := config.ThemeSystem
	if cfg != nil && cfg.Theme != "" {
		currentTheme = cfg.Theme
	}
	p.themeSelect = widget.NewSelect(themeLabels, func(label string) {
		mode := themeModeOfLabel(label, themeModes, themeLabels)
		if mode == "" || mode == p.a.Snapshot().Theme {
			return
		}
		res := p.a.SetTheme(mode)
		if !res.Succeeded() {
			p.showResultError(res)
			p.themeSelect.SetSelected(p.tr(themeLabelKey(p.a.Snapshot().Theme)))
			return
		}
		p.notifyLater(SevInfo, p.tr("theme.changed", "theme", p.tr(themeLabelKey(mode))))
	})
	p.themeSelect.SetSelected(p.tr(themeLabelKey(currentTheme)))

	p.confirmOnExit = widget.NewCheck(p.tr("settings.confirmOnExit"), func(checked bool) {
		p.prefs.ConfirmOnExit = checked
		p.savePrefs()
	})
	p.confirmOnExit.SetChecked(p.prefs.ConfirmOnExit)

	form := container.NewVBox(
		container.NewBorder(nil, nil, widget.NewLabel(p.tr("settings.language")), nil, p.langSelect),
		container.NewBorder(nil, nil, widget.NewLabel(p.tr("settings.theme")), nil, p.themeSelect),
		p.confirmOnExit,
	)
	p.recentLimitEntry = p.newIntEntry(p.prefs.RecentLimit, settingsRecentLimitMin, settingsRecentLimitMax, func(value int) {
		if value == p.prefs.RecentLimit {
			return
		}
		p.prefs.RecentLimit = value
		p.savePrefs()
	})
	limitRow := container.NewBorder(nil, nil,
		widget.NewLabel(p.tr("settings.recentProjectLimit")), nil, p.recentLimitEntry)
	return widget.NewCard(p.tr("settings.general"), "", container.NewVBox(form, limitRow))
}

// languageOptions 回傳語言下拉的顯示文字與對應代碼（固定順序）。
func (p *settingsPage) languageOptions() (labels, codes []string) {
	codes = []string{config.LanguageZhHans, config.LanguageZhHant, config.LanguageEn, config.LanguageJa}
	labels = make([]string, 0, len(codes))
	for _, code := range codes {
		labels = append(labels, p.tr(langLabelKey(i18n.ParseLang(code))))
	}
	return labels, codes
}

// languageLabelOf 回傳指定語言目前的顯示文字。
func (p *settingsPage) languageLabelOf(lang i18n.Lang) string {
	return p.tr(langLabelKey(lang))
}

// langCodeOfLabel 依顯示文字反查語言代碼（找不到回傳空字串）。
func langCodeOfLabel(label string, codes, labels []string) string {
	for i, text := range labels {
		if text == label && i < len(codes) {
			return codes[i]
		}
	}
	return ""
}

// themeModeOfLabel 依顯示文字反查主題模式（找不到回傳空字串）。
func themeModeOfLabel(label string, modes, labels []string) string {
	for i, text := range labels {
		if text == label && i < len(modes) {
			return modes[i]
		}
	}
	return ""
}

// buildProjectCard 建立「最近项目」，顯示目前專案並允許移除最近紀錄。
func (p *settingsPage) buildProjectCard() fyne.CanvasObject {
	p.projectBox = container.NewVBox()
	card := widget.NewCard(p.tr("project.recent"), "", p.projectBox)
	p.refreshProjectSection()
	return card
}

// refreshProjectSection 依目前專案與最近清單重建內容。
func (p *settingsPage) refreshProjectSection() {
	if p.projectBox == nil {
		return
	}
	rows := make([]fyne.CanvasObject, 0, 8)
	project := p.a.Project()
	cfg := p.a.Config()
	if project != nil {
		rows = append(rows, widget.NewLabel(p.tr("project.current")+"："+project.Root))
	}
	if cfg != nil && strings.TrimSpace(cfg.Active) != "" && project == nil {
		rows = append(rows, newHint(pagePalette, p.tr("project.pathUnavailable")))
	}
	if cfg == nil || len(cfg.Projects) == 0 {
		rows = append(rows, newHint(pagePalette, p.tr("project.noRecent")))
	} else {
		for _, ref := range cfg.Projects {
			ref := ref
			name := ref.Name
			if strings.TrimSpace(name) == "" {
				name = filepath.Base(ref.Path)
			}
			label := widget.NewLabel(name + "  " + ref.Path)
			remove := newIconButton(theme.DeleteIcon(), p.tr("project.removeRecent"), func() {
				res := p.a.RemoveRecent(ref.Path)
				if !res.Succeeded() {
					p.showResultError(res)
					return
				}
				p.refreshProjectSection()
			})
			rows = append(rows, container.NewBorder(nil, nil, nil, remove, label))
		}
	}
	p.projectBox.Objects = rows
	p.projectBox.Refresh()
}

// buildConsoleCard 建立「控制台与日志」區塊。
func (p *settingsPage) buildConsoleCard() fyne.CanvasObject {
	p.logLinesEntry = p.newIntEntry(p.limitsLogLines, settingsLogLinesMin, settingsLogLinesMax, func(value int) {
		if value == p.limitsLogLines {
			return
		}
		p.limitsLogLines = value
		p.applyLimits()
	})
	p.tabLimitEntry = p.newIntEntry(p.prefs.TabLimit, settingsTabLimitMin, settingsTabLimitMax, func(value int) {
		if value == p.prefs.TabLimit {
			return
		}
		p.prefs.TabLimit = value
		p.savePrefs()
	})
	p.successKeepEntry = p.newIntEntry(p.prefs.SuccessLogKeep, settingsSuccessKeepMin, settingsSuccessKeepMax, func(value int) {
		if value == p.prefs.SuccessLogKeep {
			return
		}
		p.prefs.SuccessLogKeep = value
		p.savePrefs()
	})
	p.keepFailedCheck = widget.NewCheck(p.tr("settings.keepFailedLogs"), func(checked bool) {
		if checked == p.limitsKeepFailed {
			return
		}
		p.limitsKeepFailed = checked
		p.applyLimits()
	})
	p.keepFailedCheck.SetChecked(p.limitsKeepFailed)
	p.softWrapCheck = widget.NewCheck(p.tr("settings.defaultSoftWrap"), func(checked bool) {
		p.prefs.DefaultSoftWrap = checked
		p.savePrefs()
	})
	p.softWrapCheck.SetChecked(p.prefs.DefaultSoftWrap)
	p.autoScrollCheck = widget.NewCheck(p.tr("settings.defaultAutoScroll"), func(checked bool) {
		p.prefs.DefaultAutoScroll = checked
		p.savePrefs()
	})
	p.autoScrollCheck.SetChecked(p.prefs.DefaultAutoScroll)

	logLinesRow := container.NewBorder(nil, nil,
		widget.NewLabel(p.tr("settings.logLimit")), widget.NewLabel(p.tr("settings.logLimit.unit")), p.logLinesEntry)
	tabLimitRow := container.NewBorder(nil, nil,
		widget.NewLabel(p.tr("settings.tabLimit")), nil, p.tabLimitEntry)
	successKeepRow := container.NewBorder(nil, nil,
		widget.NewLabel(p.tr("settings.logRetention")), widget.NewLabel(p.tr("settings.logRetention.unit")), p.successKeepEntry)

	p.logDirLabel = widget.NewLabel(p.a.DirInfo().LogDir)
	p.logDirLabel.Wrapping = fyne.TextWrapBreak
	openLogDir := widget.NewButtonWithIcon(p.tr("action.open"), theme.FolderOpenIcon(), func() {
		p.openExternal(p.a.DirInfo().LogDir)
	})
	logDirRow := container.NewBorder(nil, nil,
		widget.NewLabel(p.tr("settings.logDirectory")), openLogDir, p.logDirLabel)

	body := container.NewVBox(
		logLinesRow,
		newHint(pagePalette, p.tr("settings.logLimit.help")),
		newHint(pagePalette, p.tr("settings.logLimit.nextRun")),
		widget.NewSeparator(),
		tabLimitRow,
		newHint(pagePalette, p.tr("settings.tabLimit.help")),
		widget.NewSeparator(),
		successKeepRow,
		newHint(pagePalette, p.tr("settings.logRetention.help")),
		p.keepFailedCheck,
		widget.NewSeparator(),
		p.softWrapCheck,
		p.autoScrollCheck,
		widget.NewSeparator(),
		logDirRow,
	)
	return widget.NewCard(p.tr("settings.console"), "", body)
}

// applyLimits 把日誌上限與保留失敗日誌寫回 config。
func (p *settingsPage) applyLimits() {
	res := p.a.SetLimits(p.limitsLogLines, p.limitsKeepFailed)
	if !res.Succeeded() {
		p.showResultError(res)
		return
	}
	p.showNotice(SevSuccess, p.tr("settings.saved"), 3*time.Second)
}

// buildToolsCard 建立「工具链」區塊（含重新檢測按鈕）。
func (p *settingsPage) buildToolsCard() fyne.CanvasObject {
	p.checkingLabel = widget.NewLabel(p.tr("settings.tools.checking"))
	p.checkingLabel.Hide()
	p.recheckBtn = widget.NewButtonWithIcon(p.tr("settings.tools.recheck"), theme.ViewRefreshIcon(), p.recheckTools)
	header := container.NewBorder(nil, nil, nil, container.NewHBox(p.checkingLabel, p.recheckBtn))

	p.toolsBox = container.NewVBox()
	p.fillToolRows(p.a.Tools())
	body := container.NewVBox(header, widget.NewSeparator(), p.toolsBox)
	return widget.NewCard(p.tr("settings.tools"), "", body)
}

// toolNames 是工具鏈表格的固定順序。
var toolNames = []string{"go", "dart", "flutter", "git"}

// toolByName 依名稱取出 env.Tools 中的工具狀態。
func toolByName(tools env.Tools, name string) env.Tool {
	switch name {
	case "go":
		return tools.Go
	case "dart":
		return tools.Dart
	case "flutter":
		return tools.Flutter
	case "git":
		return tools.Git
	default:
		return env.Tool{Name: name}
	}
}

// fillToolRows 以工具鏈探測結果填入表格列。
func (p *settingsPage) fillToolRows(tools env.Tools) {
	if p.toolsBox == nil {
		return
	}
	rows := make([]fyne.CanvasObject, 0, len(toolNames)*2)
	for i, name := range toolNames {
		if i > 0 {
			rows = append(rows, widget.NewSeparator())
		}
		rows = append(rows, p.buildToolRow(name, toolByName(tools, name)))
	}
	p.toolsBox.Objects = rows
	p.toolsBox.Refresh()
}

// buildToolRow 建立單一工具列：名稱、狀態徽章、版本與路徑、缺少時說明。
func (p *settingsPage) buildToolRow(name string, tool env.Tool) fyne.CanvasObject {
	title := p.tr("tool." + name)
	badge := newBadge(pagePalette)
	details := container.NewVBox()

	if !tool.Found {
		badge.Set(SevDanger, p.tr("status.notFound"))
		details.Add(newHint(pagePalette, p.tr("settings.tools.notFoundHelp", "tool", title)))
	} else {
		badge.Set(SevSuccess, p.tr("status.found"))
		if strings.TrimSpace(tool.Version) != "" {
			details.Add(widget.NewLabel(p.tr("settings.tools.versionValue", "version", tool.Version)))
		}
		if strings.TrimSpace(tool.Path) != "" {
			pathLabel := widget.NewLabel(p.tr("settings.tools.pathValue", "path", tool.Path))
			pathLabel.Wrapping = fyne.TextWrapBreak
			details.Add(pathLabel)
		}
		if strings.TrimSpace(tool.Version) == "" {
			badge.Set(SevWarning, p.tr("status.warning"))
			if strings.Contains(strings.ToLower(tool.Err), "timeout") {
				details.Add(newHint(pagePalette, p.tr("settings.tools.timeout", "tool", title)))
			} else {
				details.Add(newHint(pagePalette, p.tr("settings.tools.versionFailed", "tool", title)))
			}
		}
	}

	nameLabel := widget.NewLabel(title)
	nameLabel.TextStyle = fyne.TextStyle{Bold: true}
	left := newMinSizeBox(container.NewHBox(nameLabel, badge.Object()), 200, 0)
	return container.NewBorder(nil, nil, left, nil, details)
}

// recheckTools 觸發非同步重新檢測；完成由 Bus 的 EvTools 通知。
func (p *settingsPage) recheckTools() {
	res := p.a.RefreshTools()
	if !res.Succeeded() {
		p.showResultError(res)
		return
	}
	p.setChecking(true)
}

// setChecking 切換工具鏈檢測中的介面狀態。
func (p *settingsPage) setChecking(checking bool) {
	if p.checkingLabel == nil || p.recheckBtn == nil {
		return
	}
	if checking {
		p.checkingLabel.Show()
		p.recheckBtn.Disable()
	} else {
		p.checkingLabel.Hide()
		p.recheckBtn.Enable()
	}
}

// buildAdvancedCard 建立「高级：子行程环境」摺疊區塊。
func (p *settingsPage) buildAdvancedCard() fyne.CanvasObject {
	p.extraPathBox = container.NewVBox()
	p.extraPathRows = nil
	for _, value := range p.prefs.ExtraPath {
		p.addExtraPathRow(value)
	}
	p.extraEnvBox = container.NewVBox()
	p.extraEnvRows = nil
	for _, value := range p.prefs.ExtraEnv {
		p.addExtraEnvRow(value)
	}

	addPath := widget.NewButtonWithIcon(p.tr("settings.extraPath.add"), theme.ContentAddIcon(), func() {
		p.addExtraPathRow("")
	})
	addEnv := widget.NewButtonWithIcon(p.tr("settings.extraEnv.add"), theme.ContentAddIcon(), func() {
		p.addExtraEnvRow("")
	})
	saveBtn := widget.NewButtonWithIcon(p.tr("action.save"), theme.DocumentSaveIcon(), p.saveChildEnvironment)

	body := container.NewVBox(
		newHint(pagePalette, p.tr("settings.childEnvironment.help")),
		widget.NewLabel(p.tr("settings.extraPath")),
		p.extraPathBox,
		addPath,
		widget.NewSeparator(),
		widget.NewLabel(p.tr("settings.extraEnv")),
		p.extraEnvBox,
		addEnv,
		widget.NewSeparator(),
		saveBtn,
	)
	item := widget.NewAccordionItem(p.tr("settings.advanced"),
		widget.NewCard(p.tr("settings.childEnvironment"), "", body))
	return widget.NewAccordion(item)
}

// addExtraPathRow 新增一列附加 PATH 目錄。
func (p *settingsPage) addExtraPathRow(value string) {
	entry := widget.NewEntry()
	entry.SetPlaceHolder(p.tr("settings.extraPath.add"))
	entry.SetText(value)
	row := container.NewBorder(nil, nil, nil,
		newIconButton(theme.DeleteIcon(), p.tr("action.remove"), func() {
			p.removeRow(&p.extraPathRows, p.extraPathBox, entry)
		}),
		entry)
	p.extraPathRows = append(p.extraPathRows, entry)
	p.extraPathBox.Add(row)
}

// addExtraEnvRow 新增一列附加環境變數（格式 K=V）。
func (p *settingsPage) addExtraEnvRow(value string) {
	entry := widget.NewEntry()
	entry.SetPlaceHolder("K=V")
	entry.SetText(value)
	row := container.NewBorder(nil, nil, nil,
		newIconButton(theme.DeleteIcon(), p.tr("action.remove"), func() {
			p.removeRow(&p.extraEnvRows, p.extraEnvBox, entry)
		}),
		entry)
	p.extraEnvRows = append(p.extraEnvRows, entry)
	p.extraEnvBox.Add(row)
}

// removeRow 從清單移除指定輸入列（含容器中的列）。
func (p *settingsPage) removeRow(rows *[]*widget.Entry, box *fyne.Container, target *widget.Entry) {
	index := -1
	for i, entry := range *rows {
		if entry == target {
			index = i
			break
		}
	}
	if index < 0 {
		return
	}
	*rows = append((*rows)[:index], (*rows)[index+1:]...)
	if box == nil {
		return
	}
	// 容器列結構為 [entry]、[separator?]；重建整個容器最簡單且不易錯位。
	box.Objects = nil
	for _, entry := range *rows {
		row := container.NewBorder(nil, nil, nil,
			newIconButton(theme.DeleteIcon(), p.tr("action.remove"), func(entry *widget.Entry) func() {
				return func() { p.removeRow(rows, box, entry) }
			}(entry)),
			entry)
		box.Add(row)
	}
	box.Refresh()
}

// saveChildEnvironment 驗證並保存附加 PATH 與環境變數。
func (p *settingsPage) saveChildEnvironment() {
	paths := make([]string, 0, len(p.extraPathRows))
	for _, entry := range p.extraPathRows {
		value := strings.TrimSpace(entry.Text)
		if value == "" {
			continue
		}
		if info, err := os.Stat(value); err != nil || !info.IsDir() {
			p.infoBar.ShowError(p.tr("validation.notDirectory", "path", value), "", nil)
			return
		}
		paths = append(paths, value)
	}
	envs := make([]string, 0, len(p.extraEnvRows))
	seen := make(map[string]bool, len(p.extraEnvRows))
	for _, entry := range p.extraEnvRows {
		value := strings.TrimSpace(entry.Text)
		if value == "" {
			continue
		}
		name, _, ok := strings.Cut(value, "=")
		name = strings.TrimSpace(name)
		if !ok || name == "" {
			p.infoBar.ShowError(p.tr("validation.envNameRequired"), "", nil)
			return
		}
		if !validEnvName(name) {
			p.infoBar.ShowError(p.tr("validation.envNameInvalid"), "", nil)
			return
		}
		key := name
		seen[key] = true
		envs = append(envs, value)
	}
	p.prefs.ExtraPath = paths
	p.prefs.ExtraEnv = envs
	p.savePrefs()
}

// validEnvName 檢查環境變數名稱是否只含 ASCII 字母、數字與底線。
func validEnvName(name string) bool {
	if name == "" {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z':
		case i > 0 && c >= '0' && c <= '9':
		case i > 0 && c == '_':
		default:
			return false
		}
	}
	return true
}

// buildStorageCard 建立「存储位置」只讀區塊。
func (p *settingsPage) buildStorageCard() fyne.CanvasObject {
	p.storageBox = container.NewVBox()
	p.refreshStorageSection()
	return widget.NewCard(p.tr("settings.storage"), "", p.storageBox)
}

// refreshStorageSection 更新儲存位置與便携模式顯示。
func (p *settingsPage) refreshStorageSection() {
	if p.storageBox == nil {
		return
	}
	dirs := p.a.DirInfo()
	configPath := filepath.Join(dirs.ConfigDir, "config.json")
	optionsPath := filepath.Join(dirs.ConfigDir, "options.json")
	rows := []fyne.CanvasObject{
		p.buildPathRow(p.tr("settings.storage.config"), configPath),
		p.buildPathRow(p.tr("settings.storage.options"), optionsPath),
		p.buildPathRow(p.tr("settings.logDirectory"), dirs.LogDir),
	}
	if dirs.Portable {
		rows = append(rows, widget.NewLabel(p.tr("settings.storage.portableMode")))
	} else {
		rows = append(rows, widget.NewLabel(p.tr("settings.storage.fallbackMode")))
		if strings.TrimSpace(dirs.FallbackWhy) != "" {
			rows = append(rows, newHint(pagePalette, p.tr("settings.storage.fallbackReason", "reason", dirs.FallbackWhy)))
		}
	}
	p.storageBox.Objects = rows
	p.storageBox.Refresh()
}

// buildPathRow 建立一列「標籤 + 可複製路徑」。
func (p *settingsPage) buildPathRow(label, value string) fyne.CanvasObject {
	valueLabel := widget.NewLabel(value)
	valueLabel.Wrapping = fyne.TextWrapBreak
	copyBtn := newIconButton(theme.ContentCopyIcon(), p.tr("action.copy"), func() {
		if copyTextToClipboard(value) {
			p.infoBar.ShowSuccess(p.tr("about.copyVersionSucceeded"), "", nil)
		}
	})
	openBtn := newIconButton(theme.FolderOpenIcon(), p.tr("action.open"), func() {
		p.openExternal(value)
	})
	return container.NewBorder(nil, nil,
		nil, container.NewHBox(openBtn, copyBtn),
		container.NewVBox(widget.NewLabel(label), valueLabel))
}

// buildInstallCard 建立「安装到项目」區塊。
func (p *settingsPage) buildInstallCard() fyne.CanvasObject {
	exe := ""
	if path, err := os.Executable(); err == nil {
		exe = path
	}
	p.installCurrentLabel = widget.NewLabel(exe)
	p.installCurrentLabel.Wrapping = fyne.TextWrapBreak
	p.installStatus = widget.NewLabel("")
	p.installStatus.Wrapping = fyne.TextWrapWord

	p.installTargetEntry = widget.NewEntry()
	p.installTargetEntry.SetText(p.installTarget)
	p.installTargetEntry.SetPlaceHolder(p.defaultInstallTarget())
	p.installTargetEntry.OnChanged = func(text string) {
		p.scheduleInstallTargetSave(text)
	}

	p.gitWarning = canvas.NewText("", pagePalette().Warning)
	p.gitWarning.TextSize = 12
	p.gitWarning.Hide()
	p.gitSuggestionEntry = widget.NewEntry()
	p.gitSuggestionEntry.Disable()
	p.gitSuggestionBox = container.NewVBox()
	p.gitSuggestionBox.Hide()

	p.installBtn = widget.NewButtonWithIcon(p.tr("settings.install.action"), theme.ContentCopyIcon(), p.onInstallTapped)

	header := widget.NewLabel(p.tr("settings.install.description"))
	header.Wrapping = fyne.TextWrapWord
	body := container.NewVBox(
		header,
		container.NewBorder(nil, nil, widget.NewLabel(p.tr("settings.install.currentExecutable")), nil, p.installCurrentLabel),
		container.NewBorder(nil, nil, widget.NewLabel(p.tr("settings.install.target")), nil, p.installTargetEntry),
		p.gitWarning,
		p.gitSuggestionBox,
		container.NewHBox(p.installBtn, p.installStatus),
	)
	p.refreshGitStatus()
	return widget.NewCard(p.tr("settings.install"), "", body)
}

// defaultInstallTarget 依目前專案推導預設安裝目標；無專案時回傳空字串。
func (p *settingsPage) defaultInstallTarget() string {
	project := p.a.Project()
	if project == nil {
		return ""
	}
	target, err := deploy.DefaultTarget(project.Root)
	if err != nil {
		return ""
	}
	return target
}

// scheduleInstallTargetSave 在輸入安裝目標後延遲保存，避免逐字寫檔。
func (p *settingsPage) scheduleInstallTargetSave(text string) {
	p.installTarget = strings.TrimSpace(text)
	time.AfterFunc(600*time.Millisecond, func() {
		res := p.a.SetInstallTarget(p.installTarget)
		if !res.Succeeded() {
			fyne.Do(func() { p.showResultError(res) })
		}
	})
	p.refreshGitStatus()
}

// refreshGitStatus 非同步查詢安裝目標的 Git 忽略狀態並更新警告。
func (p *settingsPage) refreshGitStatus() {
	project := p.a.Project()
	if project == nil || p.gitSuggestionBox == nil {
		return
	}
	target := strings.TrimSpace(p.installTargetEntry.Text)
	if target == "" {
		target = p.defaultInstallTarget()
	}
	if strings.TrimSpace(target) == "" {
		return
	}
	root := project.Root
	p.gitCheckSeq++
	seq := p.gitCheckSeq
	go func() {
		ignored, known := deploy.IsGitIgnored(root, target)
		fyne.Do(func() {
			if seq != p.gitCheckSeq {
				return // 已有更新的查詢，丟棄舊結果
			}
			p.applyGitStatus(target, ignored, known)
		})
	}()
}

// applyGitStatus 依 git 檢查結果顯示黃色警告與建議 .gitignore 行。
func (p *settingsPage) applyGitStatus(target string, ignored, known bool) {
	if p.gitWarning == nil || p.gitSuggestionBox == nil || p.gitSuggestionEntry == nil {
		return
	}
	if !known || ignored {
		p.gitWarning.Hide()
		p.gitSuggestionBox.Hide()
		return
	}
	root := ""
	if project := p.a.Project(); project != nil {
		root = project.Root
	}
	rel := target
	if root != "" {
		if r, err := filepath.Rel(root, target); err == nil {
			rel = r
		}
	}
	rel = filepath.ToSlash(rel)
	p.gitWarning.Text = p.tr("settings.install.gitNotIgnored")
	p.gitWarning.Show()
	p.gitWarning.Refresh()
	p.gitSuggestionEntry.SetText(rel)
	copyBtn := widget.NewButtonWithIcon(p.tr("settings.install.copyIgnoreSuggestion"), theme.ContentCopyIcon(), func() {
		if copyTextToClipboard(rel) {
			p.infoBar.ShowSuccess(p.tr("about.copyVersionSucceeded"), "", nil)
		}
	})
	p.gitSuggestionBox.Objects = []fyne.CanvasObject{
		widget.NewLabel(p.tr("settings.install.gitIgnoreSuggestion")),
		p.gitSuggestionEntry,
		copyBtn,
	}
	p.gitSuggestionBox.Show()
	p.gitSuggestionBox.Refresh()
}

// onInstallTapped 是「复制到当前项目」按钮：先驗證，必要時確認覆寫。
func (p *settingsPage) onInstallTapped() {
	project := p.a.Project()
	if project == nil {
		p.infoBar.ShowError(p.tr("project.required"), "", nil)
		return
	}
	target := strings.TrimSpace(p.installTargetEntry.Text)
	if target == "" {
		target = p.defaultInstallTarget()
		p.installTargetEntry.SetText(target)
	}
	if target == "" {
		p.infoBar.ShowError(p.tr("settings.install.pathUnknown"), "", nil)
		return
	}
	absTarget, err := filepath.Abs(target)
	if err != nil || !pathWithinRoot(project.Root, absTarget) {
		p.infoBar.ShowError(p.tr("error.pathOutsideProject", "path", target), "", nil)
		return
	}
	exe, _ := os.Executable()
	if exe != "" && samePath(exe, absTarget) {
		p.infoBar.ShowError(p.tr("settings.install.sameFile"), "", nil)
		return
	}
	if _, statErr := os.Stat(absTarget); statErr == nil {
		// 目標已存在：確認覆寫（危險操作，使用設計稿的覆寫確認鍵）。
		source := exe
		if source == "" {
			source = p.tr("settings.install.currentExecutable")
		}
		message := p.tr("settings.install.confirm.message", "source", source, "target", absTarget)
		d := dialog.NewConfirm(p.tr("settings.install.confirm.title"), message, func(ok bool) {
			if ok {
				p.startInstall(absTarget, true)
			}
		}, currentWindow())
		d.SetConfirmText(p.tr("settings.install.confirm.confirm"))
		d.SetDismissText(p.tr("action.cancel"))
		d.Show()
		return
	}
	p.startInstall(absTarget, false)
}

// startInstall 呼叫 app.InstallSelf；完成由 Bus 的 EvJobDone 通知。
func (p *settingsPage) startInstall(target string, overwrite bool) {
	project := p.a.Project()
	if project == nil {
		p.infoBar.ShowError(p.tr("project.required"), "", nil)
		return
	}
	res := p.a.InstallSelf(deploy.Options{ProjectRoot: project.Root, Target: target, Overwrite: overwrite})
	if !res.Succeeded() {
		p.showResultError(res)
		return
	}
	p.installJobID = res.JobID
	p.installTargetValue = target
	if p.installBtn != nil {
		p.installBtn.Disable()
	}
	if p.installStatus != nil {
		p.installStatus.SetText(p.tr("settings.install.copying"))
	}
}

// handleJobDone 在安裝 Job 完成時更新狀態與提示。
func (p *settingsPage) handleJobDone(job *app.JobInfo) {
	if job == nil || p.installJobID == "" || job.ID != p.installJobID {
		return
	}
	p.installJobID = ""
	if p.installBtn != nil {
		p.installBtn.Enable()
	}
	if p.installStatus != nil {
		p.installStatus.SetText("")
	}
	if job.State == app.JobDone {
		p.infoBar.ShowSuccess(p.tr("settings.install.succeeded", "target", p.installTargetValue), "", nil)
	} else {
		detail := job.Err
		if detail == "" {
			detail = p.tr("settings.install.failed")
		}
		p.infoBar.ShowError(p.tr("settings.install.failed"), p.tr("action.viewDetails"), func() {
			p.showTextDialog(p.tr("dialog.errorDetails.title"), detail)
		})
	}
	p.refreshGitStatus()
}

// subscribe 訂閱 app 事件（工具鏈、自檢、專案、Job 完成）。
func (p *settingsPage) subscribe() {
	bus := p.a.Bus()
	if bus == nil {
		return
	}
	p.cancelBus = bus.Subscribe(func(ev app.Event) {
		// 回呼在 app 的 dispatch goroutine：只排入主執行緒，不做 I/O。
		switch ev.Type {
		case app.EvTools:
			fyne.Do(func() {
				p.setChecking(false)
				p.fillToolRows(p.a.Tools())
				p.infoBar.ShowSuccess(p.tr("settings.tools.checkSucceeded"), "", nil)
			})
		case app.EvHealth:
			fyne.Do(p.refreshHealthSection)
		case app.EvProject:
			fyne.Do(func() {
				p.refreshProjectSection()
				p.refreshGitStatus()
			})
		case app.EvPrefs:
			// 語言/主題或其他偏好變更：語言/主題差異由 Refresh 判斷重建，
			// 自身保存偏好造成的 EvPrefs 不會重建頁面（避免輸入焦點遺失）。
			fyne.Do(p.Refresh)
		case app.EvJobDone:
			job := ev.Job
			fyne.Do(func() { p.handleJobDone(job) })
		}
	})
}

// refreshDynamic 重新整理頁面中的動態區塊（工具鏈、自檢、專案、儲存位置）。
func (p *settingsPage) refreshDynamic() {
	p.fillToolRows(p.a.Tools())
	p.refreshHealthSection()
	p.refreshProjectSection()
	p.refreshStorageSection()
}

// openExternal 透過 app 開啟目錄或 URL，失敗以資訊條提示。
func (p *settingsPage) openExternal(target string) {
	if strings.TrimSpace(target) == "" {
		return
	}
	if res := p.a.OpenExternal(target); !res.Succeeded() {
		p.showResultError(res)
	}
}

// showResultError 以資訊條顯示 app.Result 的錯誤（含詳情入口）。
func (p *settingsPage) showResultError(res app.Result) {
	text := p.a.ErrorText(res.Err)
	if strings.TrimSpace(text) == "" {
		text = p.tr("error.unknown")
	}
	detail := ""
	if res.Err != nil {
		detail = res.Err.Detail
	}
	actionText := ""
	var action func()
	if strings.TrimSpace(detail) != "" || strings.TrimSpace(res.JobID) != "" {
		actionText = p.tr("action.viewDetails")
		action = func() {
			body := detail
			if strings.TrimSpace(body) == "" {
				body = res.JobID
			}
			p.showTextDialog(p.tr("dialog.errorDetails.title"), body)
		}
	}
	p.infoBar.ShowError(text, actionText, action)
}

// showTextDialog 以可捲動唯讀文字開啟對話框。
func (p *settingsPage) showTextDialog(title, text string) {
	label := widget.NewLabel(text)
	label.Wrapping = fyne.TextWrapWord
	body := container.NewVScroll(container.NewVBox(label))
	body.SetMinSize(fyne.NewSize(600, 360))
	win := currentWindow()
	if win == nil {
		fyne.LogError("無法顯示設定頁對話框：主視窗尚未就緒", nil)
		return
	}
	dialog.ShowCustom(title, p.tr("action.close"), body, win)
}

// newIntEntry 建立整數輸入欄位：即時驗證，合法時回呼 apply。
func (p *settingsPage) newIntEntry(value, min, max int, apply func(int)) *widget.Entry {
	entry := widget.NewEntry()
	entry.SetText(strconv.Itoa(value))
	entry.Validator = func(text string) error {
		number, err := strconv.Atoi(strings.TrimSpace(text))
		if err != nil {
			return errText(p.tr("validation.integer"))
		}
		if number < min || number > max {
			return errText(p.tr("validation.integerRange", "min", min, "max", max))
		}
		return nil
	}
	entry.OnChanged = func(text string) {
		number, err := strconv.Atoi(strings.TrimSpace(text))
		if err != nil || number < min || number > max {
			return // 非法值只顯示驗證回饋，不寫入
		}
		apply(number)
	}
	return entry
}

// errText 是輕量的驗證錯誤型別。
type errText string

// Error 實作 error 介面。
func (e errText) Error() string { return string(e) }

// savePrefs 保存全域偏好；成功時顯示輕量提示。
func (p *settingsPage) savePrefs() {
	res := p.a.SavePreferences(p.prefs)
	if !res.Succeeded() {
		p.showResultError(res)
		return
	}
	p.infoBar.Show(SevSuccess, p.tr("settings.saved"), 3*time.Second)
}

// copyTextToClipboard 把文字放入系統剪貼簿（失敗回傳 false）。
func copyTextToClipboard(text string) bool {
	app := fyne.CurrentApp()
	if app == nil {
		return false
	}
	clipboard := app.Clipboard()
	if clipboard == nil {
		return false
	}
	clipboard.SetContent(text)
	return true
}

// pathWithinRoot 回報 target 是否位於 root 內（含 root 本身）。
func pathWithinRoot(root, target string) bool {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return false
	}
	absTarget, err := filepath.Abs(target)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(absRoot, absTarget)
	if err != nil {
		return false
	}
	if rel == "." {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

// samePath 回報兩個路徑是否指向同一位置（Windows 大小寫不敏感）。
func samePath(a, b string) bool {
	left, err := filepath.Abs(a)
	if err != nil {
		left = filepath.Clean(a)
	}
	right, err := filepath.Abs(b)
	if err != nil {
		right = filepath.Clean(b)
	}
	if filepath.Separator == '\\' {
		left = strings.ToLower(left)
		right = strings.ToLower(right)
	}
	return left == right
}

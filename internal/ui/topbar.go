package ui

import (
	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/kagurazakayashi/gf-build-all/internal/app"
	"github.com/kagurazakayashi/gf-build-all/internal/config"
	"github.com/kagurazakayashi/gf-build-all/internal/i18n"
)

// topBar 是頂部全域資訊與偏好列（docs/ui-design.md §3.2，高度 56dp）。
type topBar struct {
	object   fyne.CanvasObject
	u        *UI
	appName  *widget.Label
	project  *widget.Button // 「選擇項目」按鈕
	name     *widget.Label  // 目前專案名稱
	nameBox  *minSizeBox    // 專案名稱固定最小寬度（避免 0 寬被畫成「…」）
	recent   *widget.Button // 最近專案下拉
	badge    *Badge
	langSel  *widget.Select
	themeSel *widget.Select
	settings *widget.Button
	about    *widget.Button
	compact  bool

	onNavigate func(string)
	// langCodes 與 themeCodes 記錄下拉選項索引對應的內部代碼。
	langCodes  []i18n.Lang
	themeCodes []string
}

// newTopBar 建立頂部欄。
func newTopBar(u *UI) *topBar {
	t := &topBar{u: u}
	t.appName = widget.NewLabel("")
	t.appName.TextStyle = fyne.TextStyle{Bold: true}
	// 專案名稱必須在建立時就有文字：空字串的 Label 先被排成 0 寬後，之後
	// SetText 不會讓父容器重排，截斷模式下會永遠顯示「…」。
	t.name = widget.NewLabel(u.tr("project.none"))
	t.name.Truncation = fyne.TextTruncateEllipsis
	t.nameBox = newMinSizeBox(t.name, 120, 0)
	t.project = widget.NewButtonWithIcon("", theme.FolderOpenIcon(), t.openProjectDialog)
	t.project.Importance = widget.LowImportance
	t.recent = widget.NewButtonWithIcon("", theme.HistoryIcon(), t.showRecentMenu)
	t.recent.Importance = widget.LowImportance
	t.badge = newBadge(u.palette)
	t.badge.Set(SevNeutral, u.tr("status.ready"))

	t.langCodes = i18n.Languages()
	langNames := make([]string, 0, len(t.langCodes))
	for _, lang := range t.langCodes {
		langNames = append(langNames, u.tr(langLabelKey(lang)))
	}
	t.langSel = widget.NewSelect(langNames, t.onLangChanged)

	t.themeCodes = []string{config.ThemeSystem, config.ThemeLight, config.ThemeDark}
	themeNames := make([]string, 0, len(t.themeCodes))
	for _, mode := range t.themeCodes {
		themeNames = append(themeNames, u.tr(themeLabelKey(mode)))
	}
	t.themeSel = widget.NewSelect(themeNames, t.onThemeChanged)

	t.settings = widget.NewButtonWithIcon("", theme.SettingsIcon(), func() { t.navigate("settings") })
	t.settings.Importance = widget.LowImportance
	t.about = widget.NewButtonWithIcon("", theme.InfoIcon(), func() { t.navigate("about") })
	t.about.Importance = widget.LowImportance

	left := container.NewHBox(
		// HBox 會把子物件拉滿高度；Label 需以 Center 包裝才能與同排按鈕
		// 的文字共用同一條垂直中線（專案名／應用名偏高問題）。
		vCenter(t.appName),
		widget.NewSeparator(),
		t.project,
		vCenter(t.nameBox),
		t.recent,
	)
	right := container.NewHBox(
		// HBox 會把子物件拉滿高度；徽章以 Center 包裝維持 24dp 高度。
		container.NewCenter(t.badge),
		widget.NewSeparator(),
		t.langSel,
		t.themeSel,
		t.settings,
		t.about,
	)
	row := container.NewBorder(nil, nil, left, right, hFill())
	t.object = newMinSizeBox(padded(0, Space4, 0, Space4, row), 0, TopBarHeight)
	return t
}

// Object 回傳頂部欄控件。
func (t *topBar) Object() fyne.CanvasObject { return t.object }

// navigate 切換一級頁面。
func (t *topBar) navigate(key string) {
	if t.onNavigate != nil {
		t.onNavigate(key)
	}
}

// setCompact 依寬窄窗隱藏應用名稱（窄窗只留導覽標題）。
func (t *topBar) setCompact(compact bool) {
	t.compact = compact
	if compact {
		t.appName.Hide()
	} else {
		t.appName.Show()
	}
	t.object.Refresh()
}

// applySnapshot 依快照更新專案名稱與聚合狀態徽章。
func (t *topBar) applySnapshot(snap app.Snapshot) {
	name := ""
	path := ""
	if snap.Project != nil {
		name = snap.Project.Name
		path = snap.Project.Root
	}
	if name == "" {
		name = t.u.tr("project.none")
	}
	display := truncateMiddle(name, 32)
	if t.name.Text != display {
		t.name.SetText(display)
	}
	t.name.Refresh()

	// 語言/主題下拉一律以 app 目前設定值同步（可能來自設定頁或事件），
	// 不能依賴使用者點選值或只在換語言時更新。
	t.syncPrefs(snap)

	running, failed := 0, 0
	for _, j := range snap.Jobs {
		if j.Running() {
			running++
		}
		if j.State == app.JobFailed {
			failed++
		}
	}
	switch {
	case failed > 0:
		t.badge.Set(SevDanger, t.u.tr("status.failedCount", "count", failed))
	case running > 0:
		t.badge.Set(SevInfo, t.u.tr("status.runningCount", "count", running))
	case snap.BuildBusy:
		t.badge.Set(SevInfo, t.u.tr("status.preparing"))
	default:
		t.badge.Set(SevNeutral, t.u.tr("status.ready"))
	}
	_ = path
}

// syncPrefs 依 app 快照同步頂部欄的語言/主題下拉顯示。
//
// 使用者在「設定頁」改主題/語言時，值由 app.SetTheme/SetLanguage 寫入並經
// EvPrefs → shell.applySnapshot 傳回；頂部欄若只顯示使用者在本下拉點選的值，
// 就會停留在舊值。這裡一律以快照（= app 目前設定）為準：
//   - SetSelected 前先比較目前顯示值，已同步就不動作；
//   - 以 u.updating 抑制 OnChanged，避免「設定下拉 → 回寫設定」的回環。
func (t *topBar) syncPrefs(snap app.Snapshot) {
	if t.u.updating {
		return
	}
	t.u.updating = true
	defer func() { t.u.updating = false }()

	if snap.Theme != "" {
		syncSelectByCode(t.themeSel, t.themeCodes, snap.Theme)
	}
	if snap.Lang != "" {
		langCodes := make([]string, len(t.langCodes))
		for i, lang := range t.langCodes {
			langCodes[i] = string(lang)
		}
		syncSelectByCode(t.langSel, langCodes, string(i18n.ParseLang(snap.Lang)))
	}
}

// syncSelectByCode 依代碼找到對應選項並同步 Select 顯示；已同步則不動作。
//
// Select 的 Selected 是「目前顯示文字」，Options 是顯示文字清單；codes 與
// Options 依索引一一對應。
func syncSelectByCode(sel *widget.Select, codes []string, want string) {
	if sel == nil || want == "" {
		return
	}
	for i, code := range codes {
		if code != want {
			continue
		}
		if i >= len(sel.Options) {
			return
		}
		if name := sel.Options[i]; sel.Selected != name {
			sel.SetSelected(name)
		}
		return
	}
}

// applyLang 重建頂部欄文案與下拉選項。
func (t *topBar) applyLang() {
	t.appName.SetText(t.u.tr("app.name"))
	t.project.SetText(t.u.tr("project.open"))
	t.project.SetIcon(theme.FolderOpenIcon())
	t.recent.SetIcon(theme.HistoryIcon())
	t.badge.Set(SevNeutral, t.u.tr("status.ready"))

	langNames := make([]string, 0, len(t.langCodes))
	for _, lang := range t.langCodes {
		langNames = append(langNames, t.u.tr(langLabelKey(lang)))
	}
	themeNames := make([]string, 0, len(t.themeCodes))
	for _, mode := range t.themeCodes {
		themeNames = append(themeNames, t.u.tr(themeLabelKey(mode)))
	}
	t.u.updating = true
	t.langSel.SetOptions(langNames)
	t.langSel.SetSelected(t.u.tr(langLabelKey(t.u.lang)))
	t.themeSel.SetOptions(themeNames)
	t.themeSel.SetSelected(t.u.tr(themeLabelKey(t.u.themeMode)))
	t.u.updating = false
	t.applySnapshot(t.u.snapshot())
}

// refreshColors 主題切換後重繪。
func (t *topBar) refreshColors() {
	t.badge.RefreshColors()
	t.appName.Refresh()
	t.name.Refresh()
	t.object.Refresh()
}

// onLangChanged 處理語言下拉變更。
func (t *topBar) onLangChanged(selected string) {
	if t.u.updating || selected == "" {
		return
	}
	for i, name := range t.langSel.Options {
		if name != selected || i >= len(t.langCodes) {
			continue
		}
		if t.langCodes[i] == t.u.lang {
			return
		}
		t.u.setLanguage(string(t.langCodes[i]))
		return
	}
}

// onThemeChanged 處理主題下拉變更。
func (t *topBar) onThemeChanged(selected string) {
	if t.u.updating || selected == "" {
		return
	}
	for i, name := range t.themeSel.Options {
		if name != selected || i >= len(t.themeCodes) {
			continue
		}
		if t.themeCodes[i] == t.u.themeMode {
			return
		}
		t.u.setTheme(t.themeCodes[i])
		return
	}
}

// openProjectDialog 開啟目錄選擇對話框並委由 app 探測專案。
func (t *topBar) openProjectDialog() {
	d := dialog.NewFolderOpen(func(uri fyne.ListableURI, err error) {
		if err != nil {
			t.u.shell.infoBar.ShowError(t.u.tr("error.projectDetection", "reason", err.Error()), "", nil)
			return
		}
		if uri == nil {
			return // 使用者取消
		}
		t.openProject(uri.Path())
	}, t.u.window)
	d.Resize(fyne.NewSize(900, 620))
	d.Show()
}

// openProject 呼叫 app.OpenProject 並在失敗時以資訊條顯示原因。
func (t *topBar) openProject(root string) {
	res := t.u.host.OpenProject(root)
	if !res.Succeeded() {
		t.u.showResultError(res)
		return
	}
	t.u.refresh()
}

// showRecentMenu 顯示最近專案下拉。
func (t *topBar) showRecentMenu() {
	items := make([]*fyne.MenuItem, 0, 8)
	if cfg := configOf(t.u.host); cfg != nil {
		for _, ref := range cfg.Projects {
			path := ref.Path
			label := ref.Name
			if label == "" {
				label = truncateMiddle(path, 48)
			}
			items = append(items, fyne.NewMenuItem(label, func() { t.openProject(path) }))
		}
	}
	if len(items) == 0 {
		empty := fyne.NewMenuItem(t.u.tr("project.noRecent"), nil)
		empty.Disabled = true
		items = append(items, empty)
	}
	menu := fyne.NewMenu("", items...)
	pop := widget.NewPopUpMenu(menu, t.u.window.Canvas())
	pop.ShowAtRelativePosition(fyne.NewPos(0, t.recent.MinSize().Height), t.recent)
}

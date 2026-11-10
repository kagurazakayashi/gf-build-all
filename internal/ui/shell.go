package ui

import (
	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/kagurazakayashi/gf-build-all/internal/app"
)

// shell 是主視窗版面的組裝與頁面切換邏輯。
//
// 版面（docs/ui-design.md §4.1）：
//
//	┌──────────────────────────────────────────────┐
//	│ 頂部欄 56dp                                   │
//	├────────┬─────────────────────────────────────┤
//	│ 導覽   │ 資訊條 / 頁面內容 / 底部控制台 dock   │
//	│ 184dp  │                                     │
//	├────────┴─────────────────────────────────────┤
//	│ 狀態列 28dp                                   │
//	└──────────────────────────────────────────────┘
type shell struct {
	u *UI

	root    fyne.CanvasObject
	top     *topBar
	infoBar *InfoBar
	nav     *navigation
	status  *statusBar
	dock    *consoleDock
	stack   *fyne.Container

	pages   []*pageSlot
	current int
	narrow  bool

	// lastProject 記錄上次套用的專案名稱，用於偵測需要強制重排的時機。
	lastProject string

	// consolePageHost 是「控制台」一級頁面的內容容器；底部 dock 與此頁
	// 共用同一個控制台檢視，依目前頁面移動，不在兩處同時顯示。
	consolePageHost *fyne.Container
	console         ConsoleView
}

// pageSlot 是一個一級頁面的執行期狀態（內容延遲建立）。
//
// render 是實際放進 Fyne 版面的物件；owner 是工廠回傳的原始物件，用於生命
// 週期（Refresh/OnShow/OnHide）。兩者不同是因為部分頁面回傳「嵌入
// *fyne.Container 的自訂型別」：該型別不是 *fyne.Container 本身，Fyne 找不到
// 對應渲染器會渲染成空白；只要它提供 Content() fyne.CanvasObject，外殼就改
// 用其回傳的真實容器渲染（見 normalizePage）。
type pageSlot struct {
	factory PageFactory
	render  fyne.CanvasObject
	owner   fyne.CanvasObject
	created bool
}

// pageContentProvider 是「內含真實容器」的頁面型別。
type pageContentProvider interface {
	Content() fyne.CanvasObject
}

// normalizePage 把頁面工廠的回傳值轉成可渲染物件與生命週期物件。
//
// 回傳值為 (render, owner)。owner 可能等於 render（一般情況）；若頁面以
// 自訂型別包裝內層容器，owner 是原始的自訂型別、render 是內層容器。
func normalizePage(obj fyne.CanvasObject) (render, owner fyne.CanvasObject) {
	if obj == nil {
		return nil, nil
	}
	if provider, ok := obj.(pageContentProvider); ok {
		if inner := provider.Content(); inner != nil {
			return inner, obj
		}
	}
	return obj, obj
}

// callPageRefresh 在頁面物件有 Refresh() 時呼叫（頁面生命週期可選實作）。
func callPageRefresh(obj fyne.CanvasObject) {
	if obj == nil {
		return
	}
	if p, ok := obj.(interface{ Refresh() }); ok {
		p.Refresh()
	}
}

// callPageOnShow 在頁面物件有 OnShow() 時呼叫。
func callPageOnShow(obj fyne.CanvasObject) {
	if obj == nil {
		return
	}
	if p, ok := obj.(interface{ OnShow() }); ok {
		p.OnShow()
	}
}

// callPageOnHide 在頁面物件有 OnHide() 時呼叫。
func callPageOnHide(obj fyne.CanvasObject) {
	if obj == nil {
		return
	}
	if p, ok := obj.(interface{ OnHide() }); ok {
		p.OnHide()
	}
}

// isConsolePage 回報此頁是否為控制台頁。
func (p *pageSlot) isConsolePage() bool { return p.factory.Key == "console" }

// newShell 組裝整個主視窗內容。
func newShell(u *UI) *shell {
	s := &shell{u: u, current: -1}
	s.infoBar = newInfoBar(u.palette)
	s.status = newStatusBar(u)
	s.top = newTopBar(u)
	s.top.onNavigate = func(key string) { s.selectByKey(key) }
	s.dock = newConsoleDock(u)
	s.stack = container.NewStack()

	for _, factory := range u.pages {
		s.pages = append(s.pages, &pageSlot{factory: factory})
	}
	// shell 提供「控制台」一級頁；main.go 未註冊時自動補上，註冊時以
	// main.go 的頁面為準（避免同一頁面兩個實作）。
	if !s.hasPage("console") {
		s.consolePageHost = container.NewStack()
		s.pages = append(s.pages, &pageSlot{
			factory: PageFactory{Key: "console", TitleKey: "nav.console"},
		})
	} else {
		s.consolePageHost = container.NewStack()
	}

	// 導覽文字必須在建立控件時就有值：Fyne 的 Label 若先建立空字串、之後才
	// SetText，父容器（HBox）不會依新的最小寬度重新排版，截斷模式會把整個
	// 標籤畫成「…」。因此先算好標題再建立導覽。
	titles := make([]string, 0, len(s.pages))
	for _, slot := range s.pages {
		titles = append(titles, u.tr(slot.factory.TitleKey))
	}
	s.nav = newNavigation(u, titles, func(i int) { s.selectIndex(i) })
	for i, slot := range s.pages {
		if i < len(s.nav.items) {
			s.nav.items[i].setIcon(navIcon(slot.factory.Key))
		}
	}

	contentArea := container.NewBorder(s.infoBar.Object(), s.dock.Object(), nil, nil, s.stack)
	s.root = container.NewBorder(
		s.top.Object(),
		s.status.Object(),
		s.nav.Object(),
		nil,
		contentArea,
	)

	s.applyLang()
	// 預設選第一個頁面。
	s.selectIndex(0)
	return s
}

// hasPage 回報是否已註冊指定 Key 的頁面。
func (s *shell) hasPage(key string) bool {
	for _, p := range s.pages {
		if p.factory.Key == key {
			return true
		}
	}
	return false
}

// pageIndex 回傳指定 Key 的頁面索引；找不到回傳 -1。
func (s *shell) pageIndex(key string) int {
	for i, p := range s.pages {
		if p.factory.Key == key {
			return i
		}
	}
	return -1
}

// selectByKey 切換到指定 Key 的頁面（供 main.go 與資訊條使用）。
func (s *shell) selectByKey(key string) {
	if s == nil {
		return
	}
	if i := s.pageIndex(key); i >= 0 {
		s.selectIndex(i)
	}
}

// selectIndex 切換頁面：延遲建立內容、更新導覽選中樣式與控制台歸屬。
func (s *shell) selectIndex(i int) {
	if i < 0 || i >= len(s.pages) {
		return
	}
	if s.current == i && s.pages[i].created {
		return
	}
	if s.current >= 0 && s.current < len(s.pages) {
		if old := s.pages[s.current]; old.created {
			callPageOnHide(old.owner)
		}
	}
	s.current = i
	slot := s.pages[i]
	if !slot.created {
		slot.render, slot.owner = s.createPage(slot)
		if slot.render == nil {
			slot.render = s.fallbackPage()
		}
		slot.created = true
	}

	// 控制台檢視在「控制台」頁顯示於頁面內，其餘頁面顯示於底部 dock。
	if slot.isConsolePage() {
		s.consoleIntoPage()
	} else {
		s.consoleIntoDock()
	}

	s.stack.Objects = []fyne.CanvasObject{slot.render}
	s.stack.Refresh()
	s.nav.setSelected(i)
	callPageOnShow(slot.owner)
	callPageRefresh(slot.owner)
	s.updateDockVisibility()
}

// rebuildPagesForTheme 使所有已建立頁面失效，並重建目前頁面。
//
// 主題切換（EvPrefs）後必須呼叫：頁面內的 PageHeader 標題、InfoBar 背景與
// 徽章顏色多在構造期套用；僅 refreshColors 只會更新外殼，頁面仍留舊變體
// 的顏色（Linux 深色桌面 + 應用淺色時會變成低對比）。其他頁面在此只標記為
// 未建立，下次切換時才重建，避免一次重建全部頁面的成本。
func (s *shell) rebuildPagesForTheme() {
	if s.current < 0 || s.current >= len(s.pages) {
		return
	}
	current := s.current
	if !s.pages[current].isConsolePage() {
		callPageOnHide(s.pages[current].owner)
	}
	for _, slot := range s.pages {
		if slot.isConsolePage() {
			// 控制台頁的內容是 shell 的共用容器，不需要重建。
			continue
		}
		slot.render = nil
		slot.owner = nil
		slot.created = false
	}
	s.stack.Objects = nil
	s.stack.Refresh()
	s.selectIndex(current)
}

// fallbackPage 回傳頁面建置失敗時的替代內容。
func (s *shell) fallbackPage() fyne.CanvasObject {
	return container.NewCenter(widget.NewLabel(s.u.tr("error.featureUnavailable")))
}

// createPage 建立頁面內容，回傳 (可渲染物件, 生命週期物件)。
func (s *shell) createPage(slot *pageSlot) (render, owner fyne.CanvasObject) {
	if slot.isConsolePage() && s.consolePageHost != nil {
		// shell 自建的控制台頁：內容為共用控制台檢視的容器。
		return s.consolePageHost, nil
	}
	if slot.factory.New == nil {
		return s.fallbackPage(), nil
	}
	defer func() {
		if r := recover(); r != nil {
			fyne.LogError("頁面建置失敗："+slot.factory.Key, nil)
			render, owner = s.fallbackPage(), nil
		}
	}()
	obj := slot.factory.New(s.u.host)
	if obj == nil {
		return s.fallbackPage(), nil
	}
	render, owner = normalizePage(obj)
	if render == nil {
		render = s.fallbackPage()
	}
	return render, owner
}

// attachConsole 注入控制台檢視並放到目前歸屬位置。
func (s *shell) attachConsole(v ConsoleView) {
	s.console = v
	obj := v.CanvasObject()
	if obj == nil {
		return
	}
	v.SetLang(s.u.lang)
	if s.current >= 0 && s.pages[s.current].isConsolePage() {
		s.consolePageHost.Objects = []fyne.CanvasObject{obj}
		s.consolePageHost.Refresh()
		s.dock.setView(nil)
		return
	}
	s.dock.setView(obj)
}

// consoleIntoPage 把控制台檢視移到控制台頁。
func (s *shell) consoleIntoPage() {
	if s.console == nil || s.consolePageHost == nil {
		return
	}
	obj := s.console.CanvasObject()
	if obj == nil {
		return
	}
	s.dock.setView(nil)
	s.consolePageHost.Objects = []fyne.CanvasObject{obj}
	s.consolePageHost.Refresh()
}

// consoleIntoDock 把控制台檢視移回底部 dock。
func (s *shell) consoleIntoDock() {
	if s.console == nil || s.consolePageHost == nil {
		return
	}
	obj := s.console.CanvasObject()
	if obj == nil {
		return
	}
	if len(s.consolePageHost.Objects) > 0 {
		s.consolePageHost.Objects = nil
		s.consolePageHost.Refresh()
	}
	s.dock.setView(obj)
}

// updateDockVisibility 依視窗寬度與目前頁面決定 dock 是否顯示。
func (s *shell) updateDockVisibility() {
	show := !s.narrow
	if s.current >= 0 && s.pages[s.current].isConsolePage() {
		show = false
	}
	if s.dock.SetVisible(show); !show {
		// 窄窗或控制台頁：維護控制台檢視的歸屬，避免物件掛在隱藏容器內。
		if s.current >= 0 && s.pages[s.current].isConsolePage() {
			s.consoleIntoPage()
		}
	}
}

// applyResponsive 依視窗寬度套用寬窗／窄窗方案（< 1100dp 為窄窗）。
func (s *shell) applyResponsive() {
	width := s.u.window.Canvas().Size().Width
	narrow := width < NarrowWindowWidth
	height := s.u.window.Canvas().Size().Height
	if narrow == s.narrow && s.top.compact == narrow {
		// 高度降級：< 760dp 時縮小頁面內距由各頁自行處理，這裡只調整
		// 控制台預設高度。
		if !narrow {
			s.dock.setDefaultHeight(height)
		}
		return
	}
	s.narrow = narrow
	s.top.setCompact(narrow)
	s.nav.setCompact(narrow)
	s.updateDockVisibility()
}

// applySnapshot 依 app 快照更新外殼可見狀態。
func (s *shell) applySnapshot(snap app.Snapshot) {
	s.top.applySnapshot(snap)
	s.status.applySnapshot(snap)
	s.dock.applySnapshot(snap)
	if s.current >= 0 {
		slot := s.pages[s.current]
		if slot.created {
			callPageRefresh(slot.owner)
		}
	}
	// 專案名稱長度變化會改變頂部欄的最小寬度；Fyne 不會自動重排父容器，
	// 因此在專案變更時強制重新排版一次。
	projectName := ""
	if snap.Project != nil {
		projectName = snap.Project.Name
	}
	if projectName != s.lastProject {
		s.lastProject = projectName
		s.relayout()
	}
}

// relayout 強制父容器依子控件最新的最小尺寸重新排版。
//
// Fyne 的 Label.SetText 只重繪自身，不會通知父容器（HBox/Border）重算版面；
// 專案名稱變長或語言切換後需要此補救。以 +1 再還原尺寸繞過 Resize 對等值
// 尺寸的早期返回。
func (s *shell) relayout() {
	if s.root == nil {
		return
	}
	size := s.root.Size()
	if size.Width <= 1 || size.Height <= 1 {
		return
	}
	s.root.Resize(fyne.NewSize(size.Width+1, size.Height+1))
	s.root.Resize(size)
}

// applyLang 重建所有外殼文案。
func (s *shell) applyLang() {
	titles := make([]string, 0, len(s.pages))
	for _, p := range s.pages {
		titles = append(titles, s.u.tr(p.factory.TitleKey))
	}
	s.nav.applyLang(titles)
	s.top.applyLang()
	s.status.applyLang()
	s.dock.applyLang()
	s.infoBar.RefreshColors()
	s.relayout()
}

// refreshColors 主題切換後重繪自繪顏色。
func (s *shell) refreshColors() {
	s.nav.refreshColors()
	s.top.refreshColors()
	s.status.refreshColors()
	s.dock.refreshColors()
	s.infoBar.RefreshColors()
}

// toggleConsole 展開／折疊底部控制台；窄窗時改為開啟控制台頁（快捷鍵用）。
func (s *shell) toggleConsole() {
	if s.narrow {
		s.selectByKey("console")
		return
	}
	if s.current >= 0 && s.pages[s.current].isConsolePage() {
		return
	}
	s.dock.toggle()
}

// navigation 是左側一級導覽（自訂清單以支援固定寬度與選中樣式）。
type navigation struct {
	object fyne.CanvasObject
	items  []*navItem
	u      *UI
}

// navItem 是單一導覽項目：3dp 左側指示條 + 圖示 + 文字。
type navItem struct {
	object   fyne.CanvasObject
	bg       *canvas.Rectangle
	bar      *canvas.Rectangle
	icon     *widget.Icon
	label    *widget.Label
	labelBox *minSizeBox
	selected bool
	palette  func() Palette
	compact  bool
}

// navIcon 回傳頁面 Key 對應的導覽圖示。
//
// 刻意不在套件層級用 var 預先呼叫 theme.*Icon()：那會在套件初始化時（早於
// Fyne app 建立）存取 theme.Current()，觸發
// 「Attempt to access current Fyne app when none is started」錯誤。
func navIcon(key string) fyne.Resource {
	switch key {
	case "overview":
		return theme.HomeIcon()
	case "backend":
		return theme.ComputerIcon()
	case "frontend":
		return theme.MediaPlayIcon()
	case "scripts":
		return theme.DocumentIcon()
	case "maintenance":
		return theme.DownloadIcon()
	case "console":
		return theme.ListIcon()
	case "settings":
		return theme.SettingsIcon()
	case "about":
		return theme.InfoIcon()
	default:
		return theme.DocumentIcon()
	}
}

// navLabelMinWidth 是導覽文字的固定最小寬度。
//
// 給 Label 明確的最小寬度，避免父容器在「文字尚未指派」的狀態下把它排成
// 0 寬（截斷模式下整項會只剩「…」）；四語最長標籤皆可完整顯示。
const navLabelMinWidth float32 = 104

// newNavigation 建立導覽欄；titles 必須在建立時就提供（長度同項目數）。
func newNavigation(u *UI, titles []string, onSelect func(int)) *navigation {
	n := &navigation{u: u}
	box := container.NewVBox()
	for i, title := range titles {
		item := newNavItem(u, title, onSelect, i)
		n.items = append(n.items, item)
		box.Add(item.object)
	}
	// 頂部留 8dp 間距，與設計稿的導覽起始位置一致。
	n.object = newMinSizeBox(padded(Space2, 0, 0, 0, box), NavWidth, 0)
	return n
}

// newNavItem 建立單一導覽項目。
func newNavItem(u *UI, title string, onSelect func(int), index int) *navItem {
	it := &navItem{palette: u.palette, selected: false}
	it.bg = canvas.NewRectangle(color.Transparent)
	it.bg.SetMinSize(fyne.NewSize(NavWidth, NavItemHeight))
	it.bar = canvas.NewRectangle(color.Transparent)
	it.bar.SetMinSize(fyne.NewSize(3, NavItemHeight))
	it.icon = widget.NewIcon(theme.HomeIcon())
	// 建立當下即帶文字，並以固定最小寬度包裝（原因見 navLabelMinWidth）。
	it.label = widget.NewLabel(title)
	it.labelBox = newMinSizeBox(it.label, navLabelMinWidth, 0)

	inner := container.NewHBox(
		it.bar,
		padded(0, 0, 0, Space3, container.NewStack(container.NewCenter(it.icon))),
		it.labelBox,
	)
	content := padded(0, 0, 0, 0, container.NewStack(it.bg, inner))
	tap := &tapBox{child: content, onTap: func() {
		if onSelect != nil {
			onSelect(index)
		}
	}}
	tap.ExtendBaseWidget(tap)
	it.object = tap
	return it
}

// applyLang 更新導覽文字。
func (n *navigation) applyLang(titles []string) {
	for i, item := range n.items {
		if i < len(titles) {
			item.label.SetText(titles[i])
			item.label.Refresh()
		}
	}
	n.object.Refresh()
}

// setSelected 更新選中樣式。
func (n *navigation) setSelected(index int) {
	for i, item := range n.items {
		item.setSelected(i == index)
	}
}

// setCompact 依寬窄窗調整導覽寬度。
func (n *navigation) setCompact(compact bool) {
	for _, item := range n.items {
		item.compact = compact
	}
	n.refreshColors()
}

// refreshColors 主題切換後重繪選中樣式。
func (n *navigation) refreshColors() {
	for _, item := range n.items {
		item.refreshColors()
	}
}

// Object 回傳導覽欄控件。
func (n *navigation) Object() fyne.CanvasObject { return n.object }

// setSelected 更新單一項目的選中樣式。
func (it *navItem) setSelected(selected bool) {
	it.selected = selected
	it.refreshColors()
}

// refreshColors 依選中狀態重繪背景、指示條與文字顏色。
func (it *navItem) refreshColors() {
	pal := it.palette()
	bg := color.NRGBA{A: 0}
	bar := color.NRGBA{A: 0}
	if it.selected {
		bg = pal.BGSubtle
		bar = pal.Primary
		it.label.Importance = widget.HighImportance
		it.label.TextStyle = fyne.TextStyle{Bold: true}
	} else {
		it.label.Importance = widget.MediumImportance
		it.label.TextStyle = fyne.TextStyle{}
	}
	it.bg.FillColor = bg
	it.bg.Refresh()
	it.bar.FillColor = bar
	it.bar.Refresh()
	it.label.Refresh()
	it.icon.Refresh()
}

// setIcon 設定導覽項目圖示（依頁面 Key）。
func (it *navItem) setIcon(res fyne.Resource) {
	if res == nil {
		return
	}
	it.icon.SetResource(res)
}

// tapBox 是加上點擊回呼的最小包裝（自訂導覽項目需要整列可點）。
type tapBox struct {
	widget.BaseWidget
	child fyne.CanvasObject
	onTap func()
}

// CreateRenderer 以子物件作為唯一繪製內容。
func (t *tapBox) CreateRenderer() fyne.WidgetRenderer { return widget.NewSimpleRenderer(t.child) }

// Tapped 觸發點擊回呼。
func (t *tapBox) Tapped(*fyne.PointEvent) {
	if t.onTap != nil {
		t.onTap()
	}
}

// consoleDock 是底部可折疊控制台 dock。
type consoleDock struct {
	object    fyne.CanvasObject
	title     *widget.Label
	badge     *Badge
	collapse  *widget.Button
	bodyHost  *fyne.Container
	body      *minSizeBox
	u         *UI
	collapsed bool
	view      fyne.CanvasObject
	visible   bool
}

// newConsoleDock 建立底部 dock（預設展開）。
func newConsoleDock(u *UI) *consoleDock {
	d := &consoleDock{u: u, visible: true}
	d.title = widget.NewLabel("")
	d.title.TextStyle = fyne.TextStyle{Bold: true}
	d.badge = newBadge(u.palette)
	d.badge.Set(SevNeutral, u.tr("status.ready"))
	d.bodyHost = container.NewStack(newHint(nil, u.tr("console.selectProcess")))
	d.body = newMinSizeBox(d.bodyHost, 0, ConsoleDockMinH-ConsoleDockTitleH)
	d.collapse = widget.NewButtonWithIcon("", theme.MenuIcon(), d.toggle)
	d.collapse.Importance = widget.LowImportance

	bar := container.NewBorder(nil, nil,
		padded(Space1, 0, Space1, Space3, d.title),
		container.NewHBox(container.NewCenter(d.badge), d.collapse),
		container.NewHBox(),
	)
	d.object = container.NewBorder(
		newMinSizeBox(bar, 0, ConsoleDockTitleH),
		nil, nil, nil,
		d.body,
	)
	return d
}

// Object 回傳 dock 控件。
func (d *consoleDock) Object() fyne.CanvasObject { return d.object }

// setView 設定 dock 內顯示的控制台檢視（nil 表示移除）。
func (d *consoleDock) setView(obj fyne.CanvasObject) {
	d.view = obj
	if obj == nil {
		d.bodyHost.Objects = []fyne.CanvasObject{newHint(nil, d.u.tr("console.selectProcess"))}
	} else {
		d.bodyHost.Objects = []fyne.CanvasObject{obj}
	}
	d.bodyHost.Refresh()
}

// SetVisible 切換 dock 顯示；回傳是否為顯示狀態。
func (d *consoleDock) SetVisible(visible bool) bool {
	d.visible = visible
	if visible {
		d.object.Show()
	} else {
		d.object.Hide()
	}
	return visible
}

// toggle 切換 dock 展開／折疊。
func (d *consoleDock) toggle() {
	d.collapsed = !d.collapsed
	if d.collapsed {
		d.body.Hide()
		d.collapse.SetIcon(theme.MenuExpandIcon())
	} else {
		d.body.Show()
		d.collapse.SetIcon(theme.MenuIcon())
	}
	d.object.Refresh()
}

// setDefaultHeight 依視窗高度調整 dock 預設高度（高度 < 760dp 時降為 200dp）。
func (d *consoleDock) setDefaultHeight(windowHeight float32) {
	minBody := ConsoleDockMinH - ConsoleDockTitleH
	if windowHeight < 760 {
		minBody = 200 - ConsoleDockTitleH
	}
	if minBody < 80 {
		minBody = 80
	}
	d.body.min.Height = minBody
	d.body.Refresh()
}

// applySnapshot 更新 dock 標題與任務計數。
func (d *consoleDock) applySnapshot(snap app.Snapshot) {
	running := 0
	for _, j := range snap.Jobs {
		if j.Running() {
			running++
		}
	}
	switch {
	case running > 0:
		d.badge.Set(SevInfo, d.u.tr("status.runningCount", "count", running))
	case snap.BuildBusy:
		d.badge.Set(SevInfo, d.u.tr("status.preparing"))
	default:
		d.badge.Set(SevNeutral, d.u.tr("status.ready"))
	}
}

// applyLang 重建 dock 文案。
func (d *consoleDock) applyLang() {
	d.title.SetText(d.u.tr("nav.console"))
	d.applySnapshot(d.u.snapshot())
}

// refreshColors 主題切換後重繪。
func (d *consoleDock) refreshColors() {
	d.badge.RefreshColors()
	d.title.Refresh()
	d.object.Refresh()
}

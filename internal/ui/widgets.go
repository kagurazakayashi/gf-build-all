package ui

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// Severity 是狀態徽章與資訊條的語意等級。
type Severity int

// 語意等級；Neutral 表示中性（就緒、未開始等）。
const (
	SevNeutral Severity = iota
	SevInfo
	SevSuccess
	SevWarning
	SevDanger
)

// colors 回傳等級對應的前景與背景色。
func (s Severity) colors(p Palette) (fg, bg color.NRGBA) {
	switch s {
	case SevInfo:
		return p.InfoOnBG, p.InfoBG
	case SevSuccess:
		return p.SuccessOnBG, p.SuccessBG
	case SevWarning:
		return p.WarningOnBG, p.WarningBG
	case SevDanger:
		return p.DangerOnBG, p.DangerBG
	default:
		return p.TextSecondary, p.BGSubtle
	}
}

// importance 回傳等級對應的 Fyne 控件語意，讓文字顏色跟隨主題令牌。
func (s Severity) importance() widget.Importance {
	switch s {
	case SevInfo:
		return widget.HighImportance
	case SevSuccess:
		return widget.SuccessImportance
	case SevWarning:
		return widget.WarningImportance
	case SevDanger:
		return widget.DangerImportance
	default:
		return widget.LowImportance
	}
}

// padLayout 是帶四邊內距的單一子物件版面。
//
// Fyne 標準容器沒有任意四邊內距的公開版面，這裡用最小實作補足，
// 以避免為內距引入第三方版面套件。
type padLayout struct {
	top, right, bottom, left float32
}

// MinSize 回傳子物件最小尺寸加上內距。
func (p padLayout) MinSize(objs []fyne.CanvasObject) fyne.Size {
	size := fyne.NewSize(0, 0)
	for _, o := range objs {
		child := o.MinSize()
		if child.Width+p.left+p.right > size.Width {
			size.Width = child.Width + p.left + p.right
		}
		if child.Height+p.top+p.bottom > size.Height {
			size.Height = child.Height + p.top + p.bottom
		}
	}
	return size
}

// Layout 依內距排列子物件。
func (p padLayout) Layout(objs []fyne.CanvasObject, size fyne.Size) {
	for _, o := range objs {
		o.Move(fyne.NewPos(p.left, p.top))
		w := size.Width - p.left - p.right
		h := size.Height - p.top - p.bottom
		if w < 0 {
			w = 0
		}
		if h < 0 {
			h = 0
		}
		o.Resize(fyne.NewSize(w, h))
	}
}

// padded 回傳加上四邊內距的容器。
func padded(top, right, bottom, left float32, child fyne.CanvasObject) *fyne.Container {
	return container.New(padLayout{top: top, right: right, bottom: bottom, left: left}, child)
}

// minSizeBox 是替子物件加上最小尺寸的薄包裝。
//
// 用途：Fyne 沒有公開的「視窗最小尺寸」API，固定高度列（頂部欄、狀態列、
// 控制台 dock）以內容最小尺寸達成版面穩定；導覽欄寬度亦同。
type minSizeBox struct {
	widget.BaseWidget
	child fyne.CanvasObject
	min   fyne.Size
}

// newMinSizeBox 建立具有最小尺寸的包裝；w 或 h 為 0 表示該軸不設限。
func newMinSizeBox(child fyne.CanvasObject, w, h float32) *minSizeBox {
	m := &minSizeBox{child: child, min: fyne.NewSize(w, h)}
	m.ExtendBaseWidget(m)
	return m
}

// CreateRenderer 讓子物件成為唯一繪製內容。
func (m *minSizeBox) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(m.child)
}

// MinSize 合併子物件最小尺寸與包裝限制。
func (m *minSizeBox) MinSize() fyne.Size {
	size := m.child.MinSize()
	if size.Width < m.min.Width {
		size.Width = m.min.Width
	}
	if size.Height < m.min.Height {
		size.Height = m.min.Height
	}
	return size
}

// SetChild 更換子物件（用於控制台 dock 折疊時只留標題列）。
func (m *minSizeBox) SetChild(child fyne.CanvasObject) {
	m.child = child
	m.Refresh()
}

// Badge 是狀態徽章：色塊底 + 文字，高度依 BadgeHeight。
//
// 設計稿要求圓角 4dp；Fyne 標準 canvas.Rectangle 不支援圓角，依
// docs/ui-design.md §6.1 的取捨使用直角色塊，第二版若可低成本實作再補。
type Badge struct {
	widget.BaseWidget
	root    fyne.CanvasObject
	bg      *canvas.Rectangle
	text    *canvas.Text
	sev     Severity
	palette func() Palette
}

// CreateRenderer 讓 Badge 本身即為可放進版面的 Fyne 控件。
func (b *Badge) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(b.root)
}

// newBadge 建立空徽章；palette 用於主題切換後重新取色。
//
// 文字使用 canvas.Text 而非 widget.Label：Label 的 MinSize 含自身內距，
// 會把 24dp 高的徽章撐到 40dp 以上；canvas.Text 的最小高度只由字型決定，
// 徽章高度才能穩定等於 BadgeHeight。
func newBadge(palette func() Palette) *Badge {
	b := &Badge{
		bg:      canvas.NewRectangle(color.Transparent),
		text:    canvas.NewText("", color.White),
		palette: palette,
	}
	b.bg.SetMinSize(fyne.NewSize(0, BadgeHeight))
	b.bg.CornerRadius = 4
	b.text.TextSize = 12
	b.text.TextStyle = fyne.TextStyle{Bold: true}
	b.text.Alignment = fyne.TextAlignCenter
	// 文字與徽章邊緣留白，高度由 bg 的 MinSize 固定。
	b.root = container.NewStack(b.bg, padded(4, 8, 4, 8, b.text))
	b.ExtendBaseWidget(b)
	b.refresh()
	return b
}

// MinSize 依目前文字重新計算徽章最小尺寸。
//
// canvas.Text 的度量會隨 SetText 改變，而 SimpleRenderer 的最小尺寸在某些
// 版面配置時機可能仍是舊值，導致 CJK 徽章被壓窄成多行；這裡直接以目前
// 文字的度量加左右內距作為下限，並固定高度為 BadgeHeight。
func (b *Badge) MinSize() fyne.Size {
	size := b.BaseWidget.MinSize()
	if b.text == nil {
		return size
	}
	measured := fyne.MeasureText(b.text.Text, b.text.TextSize, fyne.TextStyle{Bold: true})
	need := fyne.NewSize(measured.Width+2*Space2, BadgeHeight)
	if size.Width < need.Width {
		size.Width = need.Width
	}
	size.Height = BadgeHeight
	return size
}

// Object 回傳可放進版面的控件（Badge 本身即為 CanvasObject，回傳自身）。
func (b *Badge) Object() fyne.CanvasObject { return b }

// Set 更新徽章等級與文字。
func (b *Badge) Set(sev Severity, text string) {
	b.sev = sev
	if b.text.Text != text {
		b.text.Text = text
	}
	b.refresh()
}

// Text 回傳目前徽章文字。
func (b *Badge) Text() string { return b.text.Text }

// RefreshColors 在主題切換後重新取色。
func (b *Badge) RefreshColors() { b.refresh() }

func (b *Badge) refresh() {
	var fg, bg color.NRGBA
	if b.palette != nil {
		fg, bg = b.sev.colors(b.palette())
	} else {
		fg = color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF}
	}
	b.bg.FillColor = bg
	b.bg.Refresh()
	b.text.Color = color.Color(fg)
	b.text.Refresh()
	// 徽章本身是 Fyne 控件，需透過 Refresh 觸發重新版面配置。
	b.Refresh()
}

// InfoBar 是非阻塞資訊條（Fyne 無標準 Toast，依 design §6.6 自組）。
//
// 規則：同一時間只顯示一條；success/info 6 秒、warning 8 秒後自動消失，
// 錯誤需使用者手動關閉；可帶「查看詳情」動作按鈕。
type InfoBar struct {
	object  fyne.CanvasObject
	bg      *canvas.Rectangle
	label   *widget.Label
	action  *widget.Button
	close   *widget.Button
	timer   *time.Timer
	onAct   func()
	palette func() Palette
}

// newInfoBar 建立空的資訊條（初始隱藏）。
func newInfoBar(palette func() Palette) *InfoBar {
	ib := &InfoBar{palette: palette}
	ib.bg = canvas.NewRectangle(color.Transparent)
	ib.label = widget.NewLabel("")
	ib.label.Wrapping = fyne.TextWrapWord
	ib.action = widget.NewButton("", func() {
		if ib.onAct != nil {
			ib.onAct()
		}
		ib.Hide()
	})
	ib.action.Hide()
	ib.close = widget.NewButtonWithIcon("", theme.CancelIcon(), ib.Hide)
	ib.close.Importance = widget.LowImportance
	ib.close.Hide()

	inner := container.NewBorder(nil, nil, nil,
		container.NewHBox(ib.action, ib.close),
		ib.label,
	)
	ib.object = container.NewStack(ib.bg, padded(8, 12, 8, 12, inner))
	ib.object.Hide()
	ib.RefreshColors()
	return ib
}

// Object 回傳可放進版面的控件。
func (ib *InfoBar) Object() fyne.CanvasObject { return ib.object }

// RefreshColors 在主題切換後重新取色。
func (ib *InfoBar) RefreshColors() {
	ib.bg.Refresh()
	ib.label.Refresh()
}

// Show 顯示一條資訊；duration 為 0 時依等級決定自動消失時間。
func (ib *InfoBar) Show(sev Severity, text string, duration time.Duration) {
	ib.ShowAction(sev, text, "", nil, duration)
}

// ShowError 顯示不自動消失的錯誤資訊。
func (ib *InfoBar) ShowError(text, actionText string, action func()) {
	ib.ShowAction(SevDanger, text, actionText, action, 0)
}

// ShowSuccess 顯示成功資訊。
func (ib *InfoBar) ShowSuccess(text, actionText string, action func()) {
	ib.ShowAction(SevSuccess, text, actionText, action, 6*time.Second)
}

// ShowWarning 顯示警告資訊。
func (ib *InfoBar) ShowWarning(text, actionText string, action func()) {
	ib.ShowAction(SevWarning, text, actionText, action, 8*time.Second)
}

// ShowAction 顯示可帶動作按鈕的資訊條。
//
// duration 為 0 時：錯誤永久顯示，其他等級使用預設時長。
func (ib *InfoBar) ShowAction(sev Severity, text, actionText string, action func(), duration time.Duration) {
	if ib.timer != nil {
		ib.timer.Stop()
		ib.timer = nil
	}
	var bg color.NRGBA
	if ib.palette != nil {
		_, bg = sev.colors(ib.palette())
	}
	ib.bg.FillColor = bg
	ib.bg.Refresh()
	ib.label.SetText(text)
	ib.onAct = action
	if actionText != "" && action != nil {
		ib.action.SetText(actionText)
		ib.action.Show()
	} else {
		ib.action.Hide()
	}
	ib.close.Show()
	ib.object.Show()

	if duration == 0 {
		switch sev {
		case SevSuccess, SevInfo:
			duration = 6 * time.Second
		case SevWarning:
			duration = 8 * time.Second
		}
	}
	if duration > 0 {
		ib.timer = time.AfterFunc(duration, func() {
			fyne.Do(func() { ib.Hide() })
		})
	}
}

// Hide 隱藏資訊條。
func (ib *InfoBar) Hide() {
	if ib.timer != nil {
		ib.timer.Stop()
		ib.timer = nil
	}
	ib.onAct = nil
	if ib.object != nil {
		ib.object.Hide()
	}
}

// PageHeader 是頁面標題區：主標題、副標題與右側頁面級操作。
type PageHeader struct {
	object  fyne.CanvasObject
	title   *canvas.Text
	sub     *widget.Label
	actions *fyne.Container
	palette func() Palette
}

// newPageHeader 建立頁面標題區。
func newPageHeader(palette func() Palette) *PageHeader {
	h := &PageHeader{palette: palette}
	h.title = canvas.NewText("", color.Black)
	h.title.TextStyle = fyne.TextStyle{Bold: true}
	h.title.TextSize = 22
	h.sub = widget.NewLabel("")
	h.sub.Wrapping = fyne.TextWrapWord
	h.actions = container.NewHBox()
	texts := container.NewVBox(h.title, h.sub)
	h.object = padded(0, 0, 8, 0, container.NewBorder(nil, nil, nil, h.actions, texts))
	h.RefreshColors()
	return h
}

// Object 回傳可放進版面的控件。
func (h *PageHeader) Object() fyne.CanvasObject { return h.object }

// SetTitle 更新主標題。
func (h *PageHeader) SetTitle(text string) {
	h.title.Text = text
	h.title.Refresh()
}

// SetSubtitle 更新副標題；空字串會隱藏副標題。
func (h *PageHeader) SetSubtitle(text string) {
	if text == "" {
		h.sub.Hide()
		return
	}
	h.sub.SetText(text)
	h.sub.Show()
}

// SetActions 取代右側操作列。
func (h *PageHeader) SetActions(objs ...fyne.CanvasObject) {
	h.actions.Objects = objs
	h.actions.Refresh()
}

// RefreshColors 在主題切換後重新取色。
func (h *PageHeader) RefreshColors() {
	if h.palette != nil {
		h.title.Color = h.palette().TextPrimary
		h.title.Refresh()
	}
}

// newSectionTitle 建立區塊標題（16dp 粗體）。
func newSectionTitle(palette func() Palette, text string) *canvas.Text {
	t := canvas.NewText(text, color.Black)
	t.TextStyle = fyne.TextStyle{Bold: true}
	t.TextSize = 16
	if palette != nil {
		t.Color = palette().TextPrimary
	}
	return t
}

// newHint 建立次要說明文字（12-13dp，使用低重要性色）。
func newHint(palette func() Palette, text string) *widget.Label {
	l := widget.NewLabel(text)
	l.Wrapping = fyne.TextWrapWord
	l.Importance = widget.LowImportance
	return l
}

// newIconButton 建立只有圖示的按鈕，tooltip 作為可存取名稱。
func newIconButton(icon fyne.Resource, tooltip string, tapped func()) *widget.Button {
	b := widget.NewButtonWithIcon("", icon, tapped)
	b.Importance = widget.LowImportance
	return b
}

// newToolbarRow 建立工具列列（間距 8dp），超過寬度由呼叫端改用換行版面。
func newToolbarRow(objs ...fyne.CanvasObject) *fyne.Container {
	return container.NewHBox(objs...)
}

// hFill 回傳可撐開水平空間的空容器。
func hFill() fyne.CanvasObject {
	r := canvas.NewRectangle(color.Transparent)
	r.SetMinSize(fyne.NewSize(0, 1))
	return r
}

// placeholderIcon 產生內嵌的佔位視窗圖示（256x256 PNG）。
//
// 之後可改為 //go:embed assets/icon.png；本任務不新增資產檔，
// 因此先用程式繪製的簡單圖示，避免二進位缺少資源而無法啟動。
func placeholderIcon() fyne.Resource {
	const size = 256
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	bg := color.NRGBA{R: 0x17, G: 0x5C, B: 0xD3, A: 0xFF}
	fg := color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF}
	accent := color.NRGBA{R: 0x82, G: 0xD9, B: 0xA5, A: 0xFF}
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			img.SetNRGBA(x, y, bg)
		}
	}
	// 中央繪製一個齒輪狀圓環，象徵「建置」。
	cx, cy := float64(size)/2, float64(size)/2
	outer, inner := 92.0, 62.0
	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			dx, dy := float64(x)+0.5-cx, float64(y)+0.5-cy
			d2 := dx*dx + dy*dy
			if d2 <= inner*inner {
				img.SetNRGBA(x, y, accent)
			} else if d2 <= outer*outer {
				img.SetNRGBA(x, y, fg)
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		// 編碼失敗不應中斷啟動，回傳空資源由 Fyne 使用預設圖示。
		fyne.LogError("產生佔位圖示失敗", err)
		return nil
	}
	return fyne.NewStaticResource("icon.png", buf.Bytes())
}

// vCenterLayout 把子物件垂直置中，並沿用父容器給的寬度。
//
// Fyne 的 HBox/Border 會把子物件拉滿整行高度，而 Label/Badge 等控件在自身
// 高度內是頂部對齊（Button 的文字則在按鈕高度內置中），同一行混排時文字會
// 高低不一。Center 版面雖能置中，但會把子物件縮成 MinSize 並水平置中；對
// 有固定最小寬度的容器（狀態列 minSizeBox、導覽 labelBox）會造成文字水平
// 位移。本版面只調整垂直方向：寬度沿用父容器、高度取子物件 MinSize、上下
// 留白平均分配，因此既不改變橫向排版，也不影響最小尺寸。
type vCenterLayout struct{}

// MinSize 回傳子物件最小尺寸的聯集（與 Center 版面一致）。
func (vCenterLayout) MinSize(objs []fyne.CanvasObject) fyne.Size {
	size := fyne.NewSize(0, 0)
	for _, obj := range objs {
		if !obj.Visible() {
			continue
		}
		child := obj.MinSize()
		if child.Width > size.Width {
			size.Width = child.Width
		}
		if child.Height > size.Height {
			size.Height = child.Height
		}
	}
	return size
}

// Layout 依父容器寬度、子物件最小高度垂直置中排列。
func (vCenterLayout) Layout(objs []fyne.CanvasObject, size fyne.Size) {
	for _, obj := range objs {
		height := obj.MinSize().Height
		if height > size.Height {
			height = size.Height
		}
		obj.Resize(fyne.NewSize(size.Width, height))
		obj.Move(fyne.NewPos(0, (size.Height-height)/2))
	}
}

// vCenter 回傳垂直置中的包裝物件（詳見 vCenterLayout）。
func vCenter(obj fyne.CanvasObject) fyne.CanvasObject {
	if obj == nil {
		return nil
	}
	return container.New(vCenterLayout{}, obj)
}

// truncateMiddle 將過長文字置中省略，保留開頭目錄與結尾名稱。
//
// 設計稿要求路徑以中間省略顯示，完整值另提供複製入口。
func truncateMiddle(s string, maxRunes int) string {
	if maxRunes <= 3 {
		maxRunes = 4
	}
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	head := (maxRunes - 1) / 2
	tail := maxRunes - 1 - head
	return string(runes[:head]) + "…" + string(runes[len(runes)-tail:])
}

// shortDuration 將時間長度格式化為 mm:ss 或 h:mm:ss（狀態列與任務列使用）。
func shortDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	total := int(d.Seconds())
	h := total / 3600
	m := (total % 3600) / 60
	sec := total % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, sec)
	}
	return fmt.Sprintf("%02d:%02d", m, sec)
}

// joinNonEmpty 以分隔符連接非空字串（用於工具鏈摘要）。
func joinNonEmpty(sep string, items []string) string {
	parts := make([]string, 0, len(items))
	for _, it := range items {
		if strings.TrimSpace(it) != "" {
			parts = append(parts, it)
		}
	}
	return strings.Join(parts, sep)
}

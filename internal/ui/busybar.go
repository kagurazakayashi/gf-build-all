package ui

import (
	"image/color"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"

	"github.com/kagurazakayashi/gf-build-all/internal/app"
)

// busyBarHeight 是全域忙碌提示條的高度（36-40dp；與 28dp 狀態列區隔）。
const busyBarHeight float32 = 40

// busyInfo 是忙碌提示所需的快照摘要。
type busyInfo struct {
	// Busy 表示有任務進行中（含 BuildBusy 但尚未建立 Job 的準備期）。
	Busy bool
	// Preparing 表示已提交建置但尚無執行中的 Job。
	Preparing bool
	// Title 是代表任務的顯示名稱（多任務時取第一個執行中的 Job）。
	Title string
	// Count 是執行中的 Job 數量。
	Count int
	// Elapsed 是代表任務已執行時間；StartedAt 為零值時為 0。
	Elapsed time.Duration
}

// busyInfoFromSnapshot 從 app 快照推導忙碌摘要。
//
// 只統計「一次性任務」（JobInfo.Transient）：建置/安裝/腳本等會自行結束、
// GUI 需要等待其完成的任務；後端服務與 flutter run 等常駐任務不計入，否則
// 提示條會永遠顯示「正在執行」而無法收起。Jobs 依約定為「新到舊」；
// 多任務時以第一個一次性執行中 Job 作為代表任務，計時也用它。StartedAt 為
// 零值代表尚未開始計時（elapsed 顯示 00:00）。
func busyInfoFromSnapshot(snap app.Snapshot) busyInfo {
	info := busyInfo{Busy: snap.BuildBusy}
	running := make([]app.JobInfo, 0, len(snap.Jobs))
	for _, job := range snap.Jobs {
		if job.Running() && job.Transient() {
			running = append(running, job)
		}
	}
	if len(running) == 0 {
		info.Preparing = snap.BuildBusy
		return info
	}
	info.Busy = true
	info.Count = len(running)
	info.Title = running[0].Title
	if !running[0].StartedAt.IsZero() {
		info.Elapsed = time.Since(running[0].StartedAt)
	}
	return info
}

// text 依目前語言產生提示文案。
func (i busyInfo) text(tr func(string, ...any) string) string {
	switch {
	case i.Count > 1:
		return tr("busy.waitingMultiple",
			"task", i.Title, "count", i.Count, "elapsed", shortDuration(i.Elapsed))
	case i.Count == 1:
		return tr("busy.waiting", "task", i.Title, "elapsed", shortDuration(i.Elapsed))
	default:
		return tr("busy.preparing")
	}
}

// busyBar 是全域「正在工作中」提示條。
//
// 常駐於頂部欄下方、資訊條之上，僅在 BuildBusy 或有執行中的「一次性任務」
// 時顯示（常駐服務型任務不觸發，見 app.JobInfo.Transient）：左側是旋轉活動
// 指示，右側是任務文案與已用時間。外部命令窗口完成後由快照
// （EvJobDone → refresh）收起；500ms loop 只刷新 elapsed 與可見性。
//
// 執行緒規則與其他 UI 相同：所有方法都必須在 Fyne 主 goroutine 呼叫。
type busyBar struct {
	object fyne.CanvasObject
	row    *fyne.Container
	u      *UI
	bg     *canvas.Rectangle
	act    *widget.Activity
	label  *widget.Label

	lastText string
	visible  bool
}

// newBusyBar 建立忙碌提示條（初始隱藏）。
func newBusyBar(u *UI) *busyBar {
	b := &busyBar{u: u}
	b.bg = canvas.NewRectangle(color.Transparent)
	b.act = widget.NewActivity()
	// Label 建立時即帶初值（空字串先排版會讓父容器記住 0 寬）。
	// 不設截斷模式：Fyne 的截斷 Label 最小寬度只回報省略號寬度，HBox 會把
	// 文字壓成「…」；忙碌文案長度受任務標題限制，直接完整顯示即可。
	b.label = widget.NewLabel(u.tr("busy.preparing"))

	// HBox 會把子物件拉滿整行高度；以 vCenter 包裝讓活動指示與文字都在
	// 提示條的垂直中線上（文字本身在 Label 高度內是頂部對齊）。
	b.row = container.NewHBox(vCenter(b.act), vCenter(b.label), layout.NewSpacer())
	bar := container.NewStack(b.bg, padded(Space2, Space3, Space2, Space3, b.row))
	b.object = newMinSizeBox(bar, 0, busyBarHeight)
	b.object.Hide()
	b.RefreshColors()
	return b
}

// Object 回傳可放進版面的控件。
func (b *busyBar) Object() fyne.CanvasObject { return b.object }

// RefreshColors 主題切換後重繪背景（SevInfo 配色，與資訊條一致）。
func (b *busyBar) RefreshColors() {
	if b == nil || b.bg == nil {
		return
	}
	var bg color.NRGBA
	if b.u != nil {
		_, bg = SevInfo.colors(b.u.palette())
	}
	b.bg.FillColor = bg
	b.bg.Refresh()
	if b.label != nil {
		b.label.Refresh()
	}
	if b.act != nil {
		b.act.Refresh()
	}
}

// applySnapshot 依快照更新可見性與文案；回傳可見性是否改變。
func (b *busyBar) applySnapshot(snap app.Snapshot) bool {
	return b.update(busyInfoFromSnapshot(snap))
}

// refresh 供定時器呼叫：以最近一次快照重算 elapsed 與可見性。
func (b *busyBar) refresh() bool {
	if b == nil || b.u == nil {
		return false
	}
	return b.applySnapshot(b.u.snapshot())
}

// update 套用摘要：切換可見性、啟動/停止活動指示並更新文案。
//
// 回傳 true 表示可見性改變，呼叫端（shell）需重新排版父容器。
func (b *busyBar) update(info busyInfo) bool {
	if b == nil || b.object == nil {
		return false
	}
	changed := false
	if !info.Busy {
		if b.visible {
			b.visible = false
			b.act.Stop()
			b.object.Hide()
			b.lastText = ""
			changed = true
		}
		return changed
	}
	text := info.text(b.u.tr)
	if text != b.lastText {
		b.lastText = text
		b.label.SetText(text)
		// Label.SetText 不會通知父容器重算版面；row.Refresh 會依最新 MinSize
		// 重新排版，讓每秒變動的 elapsed 寬度完整顯示、不被相鄰控件裁切。
		b.row.Refresh()
	}
	if !b.visible {
		b.visible = true
		b.act.Start()
		b.object.Show()
		changed = true
	}
	return changed
}

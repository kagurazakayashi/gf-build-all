package ui

import (
	"fmt"
	"runtime"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/kagurazakayashi/gf-build-all/internal/app"
	"github.com/kagurazakayashi/gf-build-all/internal/env"
)

// statusBar 是視窗底部狀態列（設計稿未列，依任務要求補充，高度 28dp）。
//
// 顯示：目前專案路徑、工具鏈摘要、背景任務數、版本；路徑可一鍵複製。
type statusBar struct {
	object   fyne.CanvasObject
	u        *UI
	path     *widget.Label
	pathBox  *minSizeBox
	tools    *widget.Label
	toolsBox *minSizeBox
	jobs     *widget.Label
	jobsBox  *minSizeBox
	version  *widget.Label
	copyBtn  *widget.Button

	projectPath string
	running     int
	startedAt   map[string]string
}

// newStatusBar 建立狀態列。
func newStatusBar(u *UI) *statusBar {
	s := &statusBar{u: u}
	// 所有 Label 在建立時即帶初值：Fyne 的 Label 若先建成空字串、之後才
	// SetText，父容器不會重排，截斷模式（Ellipsis）會把標籤畫成「…」。
	s.path = widget.NewLabel(u.tr("project.none"))
	s.path.Truncation = fyne.TextTruncateEllipsis
	s.path.Importance = widget.LowImportance
	// HBox 會把子物件拉滿高度；Label 以 Center 包裝（在固定最小寬度盒內）
	// 才與同排的複製按鈕共用同一條垂直中線。
	s.pathBox = newMinSizeBox(vCenter(s.path), 160, 0)
	s.tools = widget.NewLabel(u.tr("status.notDetected"))
	s.tools.Importance = widget.LowImportance
	s.toolsBox = newMinSizeBox(vCenter(s.tools), 96, 0)
	s.jobs = widget.NewLabel(u.tr("status.ready"))
	s.jobs.Importance = widget.LowImportance
	s.jobsBox = newMinSizeBox(vCenter(s.jobs), 72, 0)
	s.version = widget.NewLabel("")
	s.version.Importance = widget.LowImportance
	s.copyBtn = newIconButton(theme.ContentCopyIcon(), "", s.copyPath)
	s.copyBtn.Hide()

	row := container.NewBorder(nil, nil,
		padded(0, Space2, 0, 0, s.pathBox),
		container.NewHBox(s.toolsBox, widget.NewSeparator(), s.jobsBox, widget.NewSeparator(), vCenter(s.version), s.copyBtn),
		hFill(),
	)
	s.object = newMinSizeBox(padded(0, Space4, 0, Space4, row), 0, StatusBarHeight)
	// 套用一次目前快照，讓所有欄位在第一次顯示前就有正確文字。
	s.applySnapshot(u.snapshot())
	return s
}

// Object 回傳狀態列控件。
func (s *statusBar) Object() fyne.CanvasObject { return s.object }

// applySnapshot 依快照更新狀態列內容。
func (s *statusBar) applySnapshot(snap app.Snapshot) {
	if snap.Project != nil && snap.Project.Root != "" {
		s.projectPath = snap.Project.Root
		s.path.SetText(truncateMiddle(s.projectPath, 72))
		s.copyBtn.Show()
	} else {
		s.projectPath = ""
		s.path.SetText(s.u.tr("project.none"))
		s.copyBtn.Hide()
	}
	s.tools.SetText(toolsSummary(snap.Tools, s.u.tr))
	running := 0
	for _, j := range snap.Jobs {
		if j.Running() {
			running++
		}
	}
	s.running = running
	if running > 0 {
		s.jobs.SetText(s.u.tr("status.runningCount", "count", running))
	} else {
		s.jobs.SetText(s.u.tr("status.ready"))
	}
	s.version.SetText(fmt.Sprintf("%s %s · %s/%s", s.u.tr("app.name"), s.u.version, runtime.GOOS, runtime.GOARCH))
	s.object.Refresh()
}

// refreshDurations 由定時器呼叫；目前只維持任務計數文字與快照一致。
func (s *statusBar) refreshDurations() {
	running := 0
	for _, j := range s.u.snapshot().Jobs {
		if j.Running() {
			running++
		}
	}
	if running == s.running {
		return
	}
	s.running = running
	if running > 0 {
		s.jobs.SetText(s.u.tr("status.runningCount", "count", running))
	} else {
		s.jobs.SetText(s.u.tr("status.ready"))
	}
}

// applyLang 重建狀態列固定文案。
func (s *statusBar) applyLang() {
	s.applySnapshot(s.u.snapshot())
}

// refreshColors 主題切換後重繪。
func (s *statusBar) refreshColors() {
	s.object.Refresh()
}

// copyPath 複製目前專案完整路徑到剪貼簿。
func (s *statusBar) copyPath() {
	if s.projectPath == "" || s.u.fyneApp == nil {
		return
	}
	s.u.fyneApp.Clipboard().SetContent(s.projectPath)
}

// toolsSummary 產生工具鏈摘要文字（例如「Go · Git · Flutter 未找到」）。
func toolsSummary(tools env.Tools, tr func(string, ...any) string) string {
	type toolEntry struct {
		key  string
		tool env.Tool
	}
	entries := []toolEntry{
		{"tool.go", tools.Go},
		{"tool.dart", tools.Dart},
		{"tool.flutter", tools.Flutter},
		{"tool.git", tools.Git},
	}
	found := 0
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.tool.Found {
			found++
			names = append(names, tr(e.key))
		}
	}
	if found == 0 {
		return tr("status.notDetected")
	}
	return joinNonEmpty(" · ", names)
}

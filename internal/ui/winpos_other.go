//go:build !windows

package ui

import (
	"time"

	"fyne.io/fyne/v2"

	"github.com/kagurazakayashi/gf-build-all/internal/config"
)

// 非 Windows 平台的視窗位置支援。
//
// Fyne v2 沒有公開的視窗座標 API；Linux（Xfce/X11 或 Wayland）需以額外
// 協定或工具取得座標。本版只保存/恢復尺寸與最大化以外的狀態，位置恢復
// 為空實作，並於交付報告列為已知限制。

// platformWindowPlacement 在非 Windows 平台不提供位置讀取。
func platformWindowPlacement(string) (x, y int, maximized, ok bool) {
	return 0, 0, false, false
}

// applyWindowPlacement 在非 Windows 平台只置中，不恢復位置。
func applyWindowPlacement(_ fyne.Window, _ config.WindowState) {}

// screenContains 在非 Windows 平台無螢幕尺寸資訊，一律視為可見。
func screenContains(_, _, _, _ int) bool { return true }

// sleepMillis 是跨平台毫秒等待。
func sleepMillis(ms int) {
	time.Sleep(time.Duration(ms) * time.Millisecond)
}

// minInt 回傳較小值。
func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// maxInt 回傳較大值。
func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

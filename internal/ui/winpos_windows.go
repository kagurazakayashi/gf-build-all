//go:build windows

package ui

import (
	"syscall"
	"time"
	"unsafe"

	"fyne.io/fyne/v2"

	"github.com/kagurazakayashi/gf-build-all/internal/config"
)

// 本檔以標準庫 syscall 呼叫 Win32 API，避免為視窗位置存取引入額外依賴。
//
// Fyne 的 fyne.Window 介面沒有取得/設定螢幕座標的方法，因此位置與最大化
// 狀態在 Windows 上以 user32 的 FindWindowW／GetWindowRect／SetWindowPos／
// IsZoomed 實作；其他平台只保存尺寸（見 winpos_other.go）。
var (
	user32              = syscall.NewLazyDLL("user32.dll")
	procFindWindowW     = user32.NewProc("FindWindowW")
	procGetWindowRect   = user32.NewProc("GetWindowRect")
	procSetWindowPos    = user32.NewProc("SetWindowPos")
	procIsZoomed        = user32.NewProc("IsZoomed")
	procShowWindow      = user32.NewProc("ShowWindow")
	procGetSystemMetric = user32.NewProc("GetSystemMetrics")
)

const (
	swpNoZOrder   = 0x0004
	swpNoActivate = 0x0010
	swpNoSize     = 0x0001
	swMaximize    = 3
	swRestore     = 9
	smCXScreen    = 0
	smCYScreen    = 1
)

// winRect 對應 Win32 RECT。
type winRect struct {
	Left, Top, Right, Bottom int32
}

// findWindowByTitle 以標題尋找頂層視窗控制代碼。
func findWindowByTitle(title string) (syscall.Handle, bool) {
	if title == "" {
		return 0, false
	}
	ptr, err := syscall.UTF16PtrFromString(title)
	if err != nil {
		return 0, false
	}
	h, _, _ := procFindWindowW.Call(0, uintptr(unsafe.Pointer(ptr)))
	if h == 0 {
		return 0, false
	}
	return syscall.Handle(h), true
}

// platformWindowPlacement 讀取視窗目前位置與最大化狀態。
func platformWindowPlacement(title string) (x, y int, maximized, ok bool) {
	h, found := findWindowByTitle(title)
	if !found {
		return 0, 0, false, false
	}
	var r winRect
	if ret, _, _ := procGetWindowRect.Call(uintptr(h), uintptr(unsafe.Pointer(&r))); ret == 0 {
		return 0, 0, false, false
	}
	z, _, _ := procIsZoomed.Call(uintptr(h))
	return int(r.Left), int(r.Top), z != 0, true
}

// applyWindowPlacement 依保存狀態恢復視窗位置與最大化。
//
// 視窗句柄要等 Fyne 真正建立視窗後才存在，因此以背景 goroutine 在有限
// 時間內輪詢標題；找不到時放棄位置恢復（不影響程式啟動）。
func applyWindowPlacement(w fyne.Window, ws config.WindowState) {
	if w == nil {
		return
	}
	x, y, maximized := ws.X, ws.Y, ws.Maximized
	title := w.Title()
	go func() {
		for i := 0; i < 40; i++ {
			h, ok := findWindowByTitle(title)
			if ok {
				if maximized {
					procShowWindow.Call(uintptr(h), swMaximize)
					return
				}
				if x == 0 && y == 0 {
					return
				}
				procShowWindow.Call(uintptr(h), swRestore)
				procSetWindowPos.Call(uintptr(h), 0, uintptr(int32(x)), uintptr(int32(y)), 0, 0, swpNoZOrder|swpNoActivate|swpNoSize)
				return
			}
			sleepMillis(100)
		}
		fyne.LogError("無法在時限內取得視窗控制代碼，略過視窗位置恢復", nil)
	}()
}

// screenContains 檢查保存的視窗矩形是否與主螢幕可見區域重疊。
//
// 僅以主螢幕（GetSystemMetrics）判斷，多螢幕副螢幕上的視窗會被視為越界而
// 置中；這是「位置盡力而為」的已知限制，已記錄於交付報告。
func screenContains(x, y, w, h int) bool {
	cx, _, _ := procGetSystemMetric.Call(smCXScreen)
	cy, _, _ := procGetSystemMetric.Call(smCYScreen)
	sw, sh := int(cx), int(cy)
	if sw <= 0 || sh <= 0 {
		return true
	}
	// 至少要有 80x80 的可見區域才算在螢幕內。
	overlapW := minInt(x+w, sw) - maxInt(x, 0)
	overlapH := minInt(y+h, sh) - maxInt(y, 0)
	return overlapW >= 80 && overlapH >= 80
}

// sleepMillis 以 time.Sleep 實作毫秒等待。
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

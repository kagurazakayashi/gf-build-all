//go:build !windows

package runner

import (
	"fmt"
	"os"
	"syscall"
)

// envCaseInsensitive 表示本平台的環境變數鍵是否不區分大小寫（Unix 為 false）。
const envCaseInsensitive = false

// sysProcAttr 讓子進程成為新進程組的組長（pgid = pid），
// 停止時可對整個進程組發送訊號，回收整棵進程樹。
func sysProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{Setpgid: true}
}

// procGroup 是 Unix 上以「進程組」實作的進程樹群組。
type procGroup struct {
	pid int
}

// newProcGroup 建立空的進程組；實際 PID 於 assign 時填入。
func newProcGroup() (*procGroup, error) {
	return &procGroup{}, nil
}

// assign 記錄子進程 PID（子進程因 Setpgid 已成為組長，pgid = pid）。
func (g *procGroup) assign(process *os.Process) error {
	if process == nil {
		return fmt.Errorf("runner: process 為 nil")
	}
	g.pid = process.Pid
	return nil
}

// kill 對進程組發送訊號：force=false 用 SIGTERM，force=true 用 SIGKILL。
//
// 進程組不存在（ESRCH）視為已結束，回傳 nil。
func (g *procGroup) kill(force bool) error {
	if g == nil || g.pid <= 0 {
		return fmt.Errorf("runner: 沒有可終止的進程組")
	}
	signal := syscall.SIGTERM
	if force {
		signal = syscall.SIGKILL
	}
	if err := syscall.Kill(-g.pid, signal); err != nil {
		if err == syscall.ESRCH {
			return nil
		}
		return fmt.Errorf("runner: 終止進程組失敗：%w", err)
	}
	return nil
}

// close 對 Unix 進程組是空操作（沒有需要釋放的核心 handle）。
func (g *procGroup) close() {}

// killProcessFallback 在沒有進程組時終止單一 PID。
func killProcessFallback(pid int, force bool) error {
	signal := syscall.SIGTERM
	if force {
		signal = syscall.SIGKILL
	}
	if err := syscall.Kill(pid, signal); err != nil && err != syscall.ESRCH {
		return fmt.Errorf("runner: 終止進程失敗：%w", err)
	}
	return nil
}

// killProcessTreeFallback 是「首次強殺無效」後的最後手段（T31 升級路徑）：
// 對進程組與組長 PID 都送 SIGKILL（涵蓋組長脫離進程組等邊界情況）。
func killProcessTreeFallback(pid int) error {
	if pid <= 0 {
		return fmt.Errorf("runner: 沒有可終止的 PID")
	}
	groupErr := syscall.Kill(-pid, syscall.SIGKILL)
	pidErr := syscall.Kill(pid, syscall.SIGKILL)
	if groupErr == syscall.ESRCH && pidErr == syscall.ESRCH {
		return nil
	}
	if groupErr != nil && groupErr != syscall.ESRCH {
		return fmt.Errorf("runner: 整樹強殺進程組失敗：%w", groupErr)
	}
	if pidErr != nil && pidErr != syscall.ESRCH {
		return fmt.Errorf("runner: 整樹強殺 PID 失敗：%w", pidErr)
	}
	return nil
}

// processGroupAlive 檢查進程組是否仍存在（測試與除錯用）。
func processGroupAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	return syscall.Kill(-pid, 0) == nil
}

//go:build windows

package runner

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
)

// envCaseInsensitive 表示本平台的環境變數鍵不區分大小寫（Windows）。
const envCaseInsensitive = true

// createNoWindow 對應 Windows 的 CREATE_NO_WINDOW：子進程不配置主控台視窗。
//
// GUI 以 -H windowsgui 建置時本身沒有主控台；若子進程沒有這個旗標，
// 每次建置/執行都會閃出黑色主控台視窗，因此一律加上。
const createNoWindow = 0x08000000

// sysProcAttr 回傳 Windows 專用的子進程屬性：隱藏視窗、不建立主控台。
func sysProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: createNoWindow,
	}
}

// procGroup 是 Windows 上以 Job Object 實作的「進程樹群組」。
//
// 每個 entry 一個 Job Object，並設定 JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE：
// 即使 GUI 崩潰或未正常關閉，作業系統也會在 handle 關閉時終止整個 Job 內
// 的所有進程（含 go run 派生的編譯子進程）。
type procGroup struct {
	job syscall.Handle
	pid int
}

// newProcGroup 建立一個 kill-on-close 的 Job Object。
func newProcGroup() (*procGroup, error) {
	handle, err := createKillOnCloseJob()
	if err != nil {
		return nil, err
	}
	return &procGroup{job: handle}, nil
}

// assign 把子進程加入 Job Object；失敗時呼叫端會改用 taskkill 兜底。
func (g *procGroup) assign(process *os.Process) error {
	if g == nil || g.job == 0 {
		return fmt.Errorf("runner: Job Object 不可用")
	}
	if process == nil {
		return fmt.Errorf("runner: process 為 nil")
	}
	g.pid = process.Pid
	if err := assignProcessToJob(g.job, process.Pid); err != nil {
		return err
	}
	return nil
}

// kill 終止整個 Job Object。Windows 沒有可靠的優雅終止通道（Lead 決策 Q-7），
// 因此 force 與否都直接終止進程樹；grace 等待由 Manager 的停止流程負責。
func (g *procGroup) kill(force bool) error {
	if g == nil {
		return fmt.Errorf("runner: nil procGroup")
	}
	if g.job != 0 {
		if err := terminateJob(g.job); err == nil {
			return nil
		}
	}
	// Job Object 失效時以 taskkill /T /F 兜底（按 PID，絕不使用 /IM）。
	pid := g.pid
	if pid <= 0 {
		return fmt.Errorf("runner: 沒有可終止的 PID")
	}
	return runTaskkill(pid)
}

// close 關閉 Job Object handle；設定 kill-on-close 後，關閉即終止殘餘進程。
func (g *procGroup) close() {
	if g == nil || g.job == 0 {
		return
	}
	if err := closeHandle(g.job); err != nil {
		fmt.Fprintf(os.Stderr, "runner: 關閉 Job Object 失敗：%v\n", err)
	}
	g.job = 0
}

// killProcessFallback 在沒有 Job Object 時終止單一 PID 的整棵進程樹。
func killProcessFallback(pid int, force bool) error {
	return runTaskkill(pid)
}

// killProcessTreeFallback 是「首次強殺無效」後的最後手段（T31 升級路徑）。
//
// 再次以 taskkill /PID <pid> /T /F 強制終止整棵進程樹（argv 直傳、不用 /IM）；
// Job Object 已由 escalateKill 先重試 TerminateJobObject。
func killProcessTreeFallback(pid int) error {
	return runTaskkill(pid)
}

// runTaskkill 以絕對路徑的 taskkill.exe 終止指定 PID 的整棵進程樹。
//
// 使用 argv 直傳（不經 shell），且只按 PID（不使用 /IM 以免誤殺同名的其他實例）。
func runTaskkill(pid int) error {
	path := taskkillPath()
	if path == "" {
		return fmt.Errorf("runner: 找不到 taskkill.exe")
	}
	cmd := exec.Command(path, "/PID", strconv.Itoa(pid), "/T", "/F")
	cmd.SysProcAttr = sysProcAttr()
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("runner: taskkill 失敗：%w", err)
	}
	return nil
}

// taskkillPath 找出 taskkill.exe 的絕對路徑（優先 %SystemRoot%\System32）。
func taskkillPath() string {
	if root := os.Getenv("SystemRoot"); root != "" {
		candidate := filepath.Join(root, "System32", "taskkill.exe")
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
	}
	path, err := exec.LookPath("taskkill")
	if err != nil {
		return ""
	}
	return path
}

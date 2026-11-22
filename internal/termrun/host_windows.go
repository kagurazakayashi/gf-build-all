//go:build windows

package termrun

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
)

// createNoWindow 對應 Windows 的 CREATE_NO_WINDOW：外層啟動器不配置主控台。
const createNoWindow = 0x08000000

// buildScriptContent 產生腳本內容與檔名（Windows：.cmd）。
func buildScriptContent(spec Spec, markerPath string) (content, fileName string, err error) {
	content, err = buildWindowsScript(spec, markerPath)
	if err != nil {
		return "", "", err
	}
	return content, windowsScriptFileName(spec.ID), nil
}

// newHostCmd 建立「在獨立可見主控台視窗中執行包裝腳本」的外層命令。
//
// 實作說明（與契約字面的 CREATE_NEW_CONSOLE 差異，重要）：
// GUI 進程沒有主控台，而 os/exec 會把 nil 的 Stdout/Stderr 接到 NUL 裝置；
// 若直接對 `cmd.exe /c script.cmd` 設定 CREATE_NEW_CONSOLE，新視窗雖然會出現，
// 但腳本的 echo 全部寫進 NUL、pause 也讀不到按鍵，視窗會空白且立刻關閉。
// 因此改用 `cmd.exe /d /c start "" /wait cmd.exe /c "<script>"`：
//   - 外層 cmd 以 CREATE_NO_WINDOW 隱藏，只作為「等待器」；
//   - `start` 為真正的腳本進程建立**新的可見主控台**（其 stdio 由系統連到新 console），
//     腳本輸出與 pause 才正常；
//   - `/wait` 讓外層 cmd 在子視窗關閉前不退出，Manager 才能以進程結束作為
//     「使用者提前關窗」的判定訊號。
//
// 子進程會繼承外層 cmd 的 Job Object，停止時整樹回收。
//
// keepOpen 在 Windows 上由包裝腳本自身處理（Spec.KeepOpen 決定是否 pause），
// 外層啟動方式與之無關；參數保留是為了與 Unix 實作/Manager 呼叫端簽名一致。
func newHostCmd(scriptPath string, keepOpen bool) (*exec.Cmd, error) {
	comspec := os.Getenv("ComSpec")
	if comspec == "" {
		comspec = "cmd.exe"
	}
	args := []string{"/d", "/c", "start", "", "/wait", "cmd.exe", "/c", scriptPath}
	cmd := exec.Command(comspec, args...)
	cmd.Dir = filepath.Dir(scriptPath)
	return cmd, nil
}

// hostProcess 是 Windows 上以 Job Object 管理的「視窗宿主」。
type hostProcess struct {
	job syscall.Handle
	pid int
}

// newHostProcess 建立 kill-on-close Job Object。
func newHostProcess() (*hostProcess, error) {
	handle, err := createKillOnCloseJob()
	if err != nil {
		return nil, err
	}
	return &hostProcess{job: handle}, nil
}

// prepare 設定外層 cmd 的建立屬性（隱藏外層、不配置自己的主控台）。
func (h *hostProcess) prepare(cmd *exec.Cmd) error {
	if cmd == nil {
		return fmt.Errorf("%w：cmd 為 nil", ErrInvalidSpec)
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: createNoWindow,
	}
	return nil
}

// afterStart 把外層 cmd（連同其 start 子進程樹）加入 Job Object。
func (h *hostProcess) afterStart(cmd *exec.Cmd) error {
	if h == nil || cmd == nil || cmd.Process == nil {
		return nil
	}
	h.pid = cmd.Process.Pid
	if h.job == 0 {
		return nil
	}
	return assignProcessToJob(h.job, h.pid)
}

// kill 終止整棵進程樹：TerminateJobObject 優先，失敗以 taskkill /T /F 兜底。
//
// force 參數在 Windows 上不影響行為（沒有可靠的優雅關閉通道）。
func (h *hostProcess) kill(force bool) error {
	if h == nil {
		return nil
	}
	if h.job != 0 {
		if err := terminateJob(h.job); err == nil {
			return nil
		}
	}
	if h.pid > 0 {
		return runTaskkill(h.pid)
	}
	return fmt.Errorf("%w：沒有可終止的宿主進程", ErrNotFound)
}

// close 關閉 Job Object handle（kill-on-close 會結束殘餘進程）。
func (h *hostProcess) close() {
	if h == nil || h.job == 0 {
		return
	}
	_ = closeHandle(h.job)
	h.job = 0
}

// runTaskkill 以絕對路徑 taskkill 終止指定 PID 的整棵進程樹。
func runTaskkill(pid int) error {
	path := taskkillPath()
	if path == "" {
		return fmt.Errorf("%w：找不到 taskkill.exe", ErrNoTerminal)
	}
	cmd := exec.Command(path, "/PID", strconv.Itoa(pid), "/T", "/F")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("termrun: taskkill 失敗：%w", err)
	}
	return nil
}

// taskkillPath 找出 taskkill.exe 絕對路徑。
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

// defaultStartProcess 是未注入 StartProcess 時的預設啟動方式。
func defaultStartProcess(cmd *exec.Cmd) error { return cmd.Start() }

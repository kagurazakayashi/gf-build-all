//go:build !windows

package termrun

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
)

// buildScriptContent 產生腳本內容與檔名（Unix：.sh）。
func buildScriptContent(spec Spec, markerPath string) (content, fileName string, err error) {
	content, err = buildUnixScript(spec, markerPath)
	if err != nil {
		return "", "", err
	}
	return content, unixScriptFileName(spec.ID), nil
}

// terminalLauncher 描述一種終端模擬器的啟動方式。
type terminalLauncher struct {
	// name 是可執行檔名（以 PATH 探測）。
	name string
	// args 回傳「開啟腳本後保留視窗」所需的參數。
	args func(scriptPath string) []string
}

// terminalCandidates 是依序探測的終端模擬器清單（Linux/X11 常見發行版）。
//
// 各模擬器保持視窗的方式不同：xfce4-terminal/konsole/xterm 用 --hold/-hold；
// gnome-terminal 用 --wait（腳本自身的 read 會保留視窗）；
// x-terminal-emulator 是 Debian alternatives，直接把 sh 與腳本當參數傳給底層。
var terminalCandidates = []terminalLauncher{
	{
		name: "x-terminal-emulator",
		args: func(scriptPath string) []string { return []string{"-e", "sh", scriptPath} },
	},
	{
		name: "xfce4-terminal",
		args: func(scriptPath string) []string {
			// xfce4-terminal 的 --command 只接受單一字串，因此把 sh 與引用後的腳本路徑串起來。
			quoted, err := quotePOSIX(scriptPath)
			if err != nil {
				quoted = scriptPath
			}
			return []string{"--hold", "--command", "sh " + quoted}
		},
	},
	{
		name: "gnome-terminal",
		args: func(scriptPath string) []string { return []string{"--wait", "--", "sh", scriptPath} },
	},
	{
		name: "konsole",
		args: func(scriptPath string) []string { return []string{"--hold", "-e", "sh", scriptPath} },
	},
	{
		name: "xterm",
		args: func(scriptPath string) []string { return []string{"-hold", "-e", "sh", scriptPath} },
	},
}

// newHostCmd 探測可用的終端模擬器並建立啟動命令；找不到時回傳 ErrNoTerminal。
func newHostCmd(scriptPath string) (*exec.Cmd, error) {
	tried := make([]string, 0, len(terminalCandidates))
	for _, candidate := range terminalCandidates {
		path, err := exec.LookPath(candidate.name)
		if err != nil {
			tried = append(tried, candidate.name)
			continue
		}
		cmd := exec.Command(path, candidate.args(scriptPath)...)
		// 從無 LANG 的 SSH 會話啟動時，終端模擬器會繼承 POSIX/C locale，
		// 視窗標題與輸出的中文變成 U+FFFD；若呼叫方未指定可用 locale，
		// 為子進程補 LC_ALL=C.UTF-8（不覆蓋既有的非空 locale 設定）。
		cmd.Env = ensureUTF8Locale(os.Environ())
		return cmd, nil
	}
	return nil, fmt.Errorf("%w（已嘗試：%s）", ErrNoTerminal, strings.Join(tried, ", "))
}

// hostProcess 是 Unix 上以「進程組」管理的視窗宿主。
type hostProcess struct {
	pid int
}

// newHostProcess 建立空的進程組管理器；PID 於 afterStart 填入。
func newHostProcess() (*hostProcess, error) { return &hostProcess{}, nil }

// prepare 讓子進程成為新進程組組長，便於整樹終止。
func (h *hostProcess) prepare(cmd *exec.Cmd) error {
	if cmd == nil {
		return fmt.Errorf("%w：cmd 為 nil", ErrInvalidSpec)
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return nil
}

// afterStart 記錄宿主 PID（pgid = pid）。
func (h *hostProcess) afterStart(cmd *exec.Cmd) error {
	if h == nil || cmd == nil || cmd.Process == nil {
		return nil
	}
	h.pid = cmd.Process.Pid
	return nil
}

// kill 對進程組送訊號：force=false 用 SIGTERM，force=true 用 SIGKILL。
func (h *hostProcess) kill(force bool) error {
	if h == nil || h.pid <= 0 {
		return fmt.Errorf("%w：沒有可終止的宿主進程", ErrNotFound)
	}
	signal := syscall.SIGTERM
	if force {
		signal = syscall.SIGKILL
	}
	if err := syscall.Kill(-h.pid, signal); err != nil && err != syscall.ESRCH {
		if signal == syscall.SIGTERM {
			if killErr := syscall.Kill(-h.pid, syscall.SIGKILL); killErr != nil && killErr != syscall.ESRCH {
				return fmt.Errorf("termrun: 終止進程組失敗：%w", killErr)
			}
			return nil
		}
		return fmt.Errorf("termrun: 終止進程組失敗：%w", err)
	}
	return nil
}

// close 對 Unix 進程組是空操作。
func (h *hostProcess) close() {}

// defaultStartProcess 是未注入 StartProcess 時的預設啟動方式。
func defaultStartProcess(cmd *exec.Cmd) error { return cmd.Start() }

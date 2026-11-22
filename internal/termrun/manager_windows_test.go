//go:build windows

package termrun

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// quietStart 是測試注入的 StartProcess：改寫外層命令，直接以 cmd.exe /c 執行
// 包裝腳本（不經 `start`、不建立新視窗），stdout/stderr 丟棄、stdin 接 NUL，
// 因此 `pause` 會立即返回，不會卡住測試，也不會彈出任何視窗。
func quietStart(cmd *exec.Cmd) error {
	script := ""
	if cmd != nil && len(cmd.Args) > 0 {
		script = cmd.Args[len(cmd.Args)-1]
	}
	if script == "" {
		return fmt.Errorf("quietStart：找不到腳本路徑")
	}
	comspec := os.Getenv("ComSpec")
	if comspec == "" {
		comspec = "cmd.exe"
	}
	cmd.Path = comspec
	cmd.Args = []string{comspec, "/d", "/c", script}
	cmd.SysProcAttr = nil
	cmd.Stdout = io.Discard
	cmd.Stderr = io.Discard
	cmd.Stdin = nil
	return cmd.Start()
}

// newTestManager 建立注入 quietStart、短輪詢的 Manager。
func newTestManager(t *testing.T, opts Options) (*Manager, string) {
	t.Helper()
	opts.StartProcess = quietStart
	opts.MarkerPoll = 30 * time.Millisecond
	logDir := t.TempDir()
	manager := NewManager(opts)
	t.Cleanup(func() { _ = manager.Close() })
	return manager, logDir
}

// waitResult 等待任務完成（15s 上限）。
func waitResult(t *testing.T, manager *Manager, id string) Result {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	result, err := manager.Wait(ctx, id)
	if err != nil {
		t.Fatalf("Wait(%s): %v", id, err)
	}
	return result
}

// exitCommand 回傳以 cmd.exe 產生指定退出碼的步驟。
func exitCommand(title string, code int, optional bool) Command {
	return Command{
		Title:    title,
		Path:     "cmd.exe",
		Args:     []string{"/d", "/c", fmt.Sprintf("exit %d", code)},
		Optional: optional,
	}
}

// TestManagerMarkerSuccess 驗證成功腳本 → marker 解析 → Result/Info。
func TestManagerMarkerSuccess(t *testing.T) {
	manager, logDir := newTestManager(t, Options{})
	spec := Spec{
		ID:       "ok-job",
		Title:    "成功任務",
		Commands: []Command{exitCommand("步驟一", 0, false)},
		LogDir:   logDir,
	}
	info, err := manager.Start(spec)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	if info.State != StateRunning || info.PID <= 0 {
		t.Fatalf("Start Info = %+v", info)
	}
	if _, statErr := os.Stat(info.ScriptPath); statErr != nil {
		t.Fatalf("腳本未產生：%v", statErr)
	}
	result := waitResult(t, manager, "ok-job")
	if !result.OK || result.ExitCode != 0 || result.FailedStep != 0 {
		t.Fatalf("Result = %+v", result)
	}
	if result.ScriptPath == "" {
		t.Fatal("Result.ScriptPath 不可為空")
	}
	info, ok := manager.Info("ok-job")
	if !ok || info.State != StateDone || info.EndedAt.IsZero() {
		t.Fatalf("Info = %+v ok=%v", info, ok)
	}
}

// TestManagerMarkerFailure 驗證非零退出 → ok=false / failedStep。
func TestManagerMarkerFailure(t *testing.T) {
	manager, logDir := newTestManager(t, Options{})
	spec := Spec{
		ID:       "fail-job",
		Title:    "失敗任務",
		Commands: []Command{exitCommand("步驟一", 0, false), exitCommand("步驟二", 3, false)},
		LogDir:   logDir,
	}
	if _, err := manager.Start(spec); err != nil {
		t.Fatalf("Start: %v", err)
	}
	result := waitResult(t, manager, "fail-job")
	if result.OK || result.ExitCode != 3 || result.FailedStep != 2 {
		t.Fatalf("Result = %+v，期望 ok=false exit=3 step=2", result)
	}
	info, _ := manager.Info("fail-job")
	if info.State != StateFailed || !strings.Contains(info.Err, "第 2 步") {
		t.Fatalf("Info = %+v", info)
	}
}

// TestManagerOptionalStepContinues 驗證 Optional 步驟失敗後仍繼續並寫成功 marker。
func TestManagerOptionalStepContinues(t *testing.T) {
	manager, logDir := newTestManager(t, Options{})
	spec := Spec{
		ID:       "optional-job",
		Commands: []Command{exitCommand("可選", 5, true), exitCommand("必要", 0, false)},
		LogDir:   logDir,
	}
	if _, err := manager.Start(spec); err != nil {
		t.Fatalf("Start: %v", err)
	}
	result := waitResult(t, manager, "optional-job")
	if !result.OK || result.ExitCode != 0 {
		t.Fatalf("Result = %+v，期望 Optional 失敗後仍成功", result)
	}
}

// TestManagerEarlyCloseWithoutMarker 驗證視窗提前關閉（無 marker）→ failed/-1。
func TestManagerEarlyCloseWithoutMarker(t *testing.T) {
	manager := NewManager(Options{
		MarkerPoll: 20 * time.Millisecond,
		// 注入：不執行腳本，直接以 exit 0 結束（模擬使用者提前關窗）。
		StartProcess: func(cmd *exec.Cmd) error {
			comspec := os.Getenv("ComSpec")
			if comspec == "" {
				comspec = "cmd.exe"
			}
			cmd.Path = comspec
			cmd.Args = []string{comspec, "/d", "/c", "exit 0"}
			cmd.SysProcAttr = nil
			cmd.Stdout = io.Discard
			cmd.Stderr = io.Discard
			cmd.Stdin = nil
			return cmd.Start()
		},
	})
	t.Cleanup(func() { _ = manager.Close() })
	spec := Spec{
		ID:       "early-close",
		Commands: []Command{exitCommand("步驟一", 0, false)},
		LogDir:   t.TempDir(),
	}
	if _, err := manager.Start(spec); err != nil {
		t.Fatalf("Start: %v", err)
	}
	result := waitResult(t, manager, "early-close")
	if result.OK || result.ExitCode != -1 {
		t.Fatalf("Result = %+v，期望 ok=false exit=-1", result)
	}
	info, _ := manager.Info("early-close")
	if info.State != StateFailed || info.Err == "" {
		t.Fatalf("Info = %+v", info)
	}
}

// TestManagerStopKillsWindow 驗證 Stop 能終止仍在執行的視窗任務並回報 stopped。
func TestManagerStopKillsWindow(t *testing.T) {
	manager, logDir := newTestManager(t, Options{MarkerPoll: 50 * time.Millisecond})
	spec := Spec{
		ID:    "stop-job",
		Title: "長任務",
		Commands: []Command{{
			Title: "等待",
			Path:  "cmd.exe",
			Args:  []string{"/d", "/c", "ping -n 30 127.0.0.1"},
		}},
		LogDir: logDir,
	}
	if _, err := manager.Start(spec); err != nil {
		t.Fatalf("Start: %v", err)
	}
	time.Sleep(300 * time.Millisecond)
	started := time.Now()
	if err := manager.Stop("stop-job", true); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	result := waitResult(t, manager, "stop-job")
	if result.OK {
		t.Fatalf("停止後 Result 不應 OK：%+v", result)
	}
	if elapsed := time.Since(started); elapsed > 10*time.Second {
		t.Fatalf("停止耗時過長：%v", elapsed)
	}
	info, _ := manager.Info("stop-job")
	if info.State != StateStopped {
		t.Fatalf("Info.State = %q，期望 stopped", info.State)
	}
	// 冪等：再停止一次不報錯。
	if err := manager.Stop("stop-job", true); err != nil {
		t.Fatalf("第二次 Stop: %v", err)
	}
}

// TestManagerStopUnknownAndWaitUnknown 驗證未知 ID 的錯誤語義。
func TestManagerStopUnknownAndWaitUnknown(t *testing.T) {
	manager, _ := newTestManager(t, Options{})
	if err := manager.Stop("missing", true); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Stop(missing) err = %v，期望 ErrNotFound", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if _, err := manager.Wait(ctx, "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Wait(missing) err = %v，期望 ErrNotFound", err)
	}
}

// TestManagerTimeout 驗證 Timeout 會終止視窗並回報逾時。
func TestManagerTimeout(t *testing.T) {
	manager, logDir := newTestManager(t, Options{MarkerPoll: 30 * time.Millisecond})
	spec := Spec{
		ID: "timeout-job",
		Commands: []Command{{
			Title: "等待",
			Path:  "cmd.exe",
			Args:  []string{"/d", "/c", "ping -n 30 127.0.0.1"},
		}},
		Timeout: 400 * time.Millisecond,
		LogDir:  logDir,
	}
	if _, err := manager.Start(spec); err != nil {
		t.Fatalf("Start: %v", err)
	}
	result := waitResult(t, manager, "timeout-job")
	if result.OK {
		t.Fatalf("逾時 Result 不應 OK：%+v", result)
	}
	info, _ := manager.Info("timeout-job")
	if info.State != StateFailed || !strings.Contains(info.Err, "逾時") {
		t.Fatalf("Info = %+v", info)
	}
}

// TestManagerKeepScripts 驗證 KeepScripts 對檔案保留的影響。
func TestManagerKeepScripts(t *testing.T) {
	manager, logDir := newTestManager(t, Options{KeepScripts: true})
	spec := Spec{
		ID:       "keep-job",
		Commands: []Command{exitCommand("步驟一", 0, false)},
		LogDir:   logDir,
	}
	info, err := manager.Start(spec)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	waitResult(t, manager, "keep-job")
	if err := manager.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if _, statErr := os.Stat(info.ScriptPath); statErr != nil {
		t.Fatalf("KeepScripts=true 應保留腳本：%v", statErr)
	}
	if _, statErr := os.Stat(info.MarkerPath); statErr != nil {
		t.Fatalf("KeepScripts=true 應保留 marker：%v", statErr)
	}

	manager2, logDir2 := newTestManager(t, Options{KeepScripts: false})
	info2, err := manager2.Start(Spec{
		ID:       "clean-job",
		Commands: []Command{exitCommand("步驟一", 0, false)},
		LogDir:   logDir2,
	})
	if err != nil {
		t.Fatalf("Start(clean): %v", err)
	}
	waitResult(t, manager2, "clean-job")
	if err := manager2.Close(); err != nil {
		t.Fatalf("Close(clean): %v", err)
	}
	if _, statErr := os.Stat(info2.ScriptPath); statErr == nil {
		t.Fatalf("KeepScripts=false 應清理腳本：%s", info2.ScriptPath)
	}
}

// TestManagerCloseIdempotent 驗證 Close 冪等、清空 List、關閉後拒絕 Start。
func TestManagerCloseIdempotent(t *testing.T) {
	manager := NewManager(Options{StartProcess: quietStart, MarkerPoll: 20 * time.Millisecond})
	spec := Spec{ID: "close-job", Commands: []Command{exitCommand("s", 0, false)}, LogDir: t.TempDir()}
	if _, err := manager.Start(spec); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := manager.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := manager.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if infos := manager.List(); len(infos) != 0 {
		t.Fatalf("Close 後 List 應為空，得到 %+v", infos)
	}
	if _, err := manager.Start(spec); !errors.Is(err, ErrClosed) {
		t.Fatalf("Close 後 Start err = %v，期望 ErrClosed", err)
	}
}

// TestManagerStartValidation 驗證非法 Spec 在 Start 就失敗。
func TestManagerStartValidation(t *testing.T) {
	manager, logDir := newTestManager(t, Options{})
	cases := []Spec{
		{ID: "", Commands: []Command{exitCommand("s", 0, false)}, LogDir: logDir},
		{ID: "x", Commands: nil, LogDir: logDir},
		{ID: "x", Commands: []Command{{Title: "s"}}, LogDir: logDir},
		{ID: "x", Commands: []Command{{Title: "s", Path: "cmd.exe", Args: []string{"a&b"}}}, LogDir: logDir},
	}
	for i, spec := range cases {
		if _, err := manager.Start(spec); err == nil {
			t.Fatalf("Start case %d 應失敗", i)
		}
	}
}

// TestManagerKeepOpenScripts 驗證 Spec.KeepOpen 傳達到包裝腳本：
// false（預設）不寫 pause、視窗完成即關；true 維持 Press any key + pause>nul。
func TestManagerKeepOpenScripts(t *testing.T) {
	manager, logDir := newTestManager(t, Options{KeepScripts: true})
	cases := []struct {
		name     string
		keepOpen bool
	}{
		{"關閉視窗", false},
		{"保留視窗", true},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			spec := Spec{
				ID:       "keep-open-" + fmt.Sprintf("%v", tc.keepOpen),
				KeepOpen: tc.keepOpen,
				Commands: []Command{exitCommand("步驟一", 0, false)},
				LogDir:   logDir,
			}
			info, err := manager.Start(spec)
			if err != nil {
				t.Fatalf("Start: %v", err)
			}
			content, readErr := os.ReadFile(info.ScriptPath)
			if readErr != nil {
				t.Fatalf("讀取腳本失敗：%v", readErr)
			}
			script := string(content)
			hasPause := strings.Contains(script, "pause>nul")
			if tc.keepOpen && !hasPause {
				t.Fatalf("KeepOpen=true 腳本應含 pause>nul：\n%s", script)
			}
			if !tc.keepOpen && hasPause {
				t.Fatalf("KeepOpen=false 腳本不應含 pause>nul：\n%s", script)
			}
			waitResult(t, manager, spec.ID)
		})
	}
}

// TestManagerConcurrentStress 以多任務併發 Start/Wait/Info/List/Stop 驗證競態安全。
func TestManagerConcurrentStress(t *testing.T) {
	manager, logDir := newTestManager(t, Options{MarkerPoll: 20 * time.Millisecond})

	const jobs = 8
	var startWG sync.WaitGroup
	for i := 0; i < jobs; i++ {
		startWG.Add(1)
		go func(index int) {
			defer startWG.Done()
			spec := Spec{
				ID:       fmt.Sprintf("job-%d", index),
				Commands: []Command{exitCommand("步驟", 0, false)},
				LogDir:   logDir,
			}
			if _, err := manager.Start(spec); err != nil {
				t.Errorf("Start(%d): %v", index, err)
			}
		}(i)
	}
	startWG.Wait()

	var waitWG sync.WaitGroup
	for i := 0; i < jobs; i++ {
		waitWG.Add(1)
		go func(index int) {
			defer waitWG.Done()
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			result, err := manager.Wait(ctx, fmt.Sprintf("job-%d", index))
			if err != nil {
				t.Errorf("Wait(job-%d): %v", index, err)
				return
			}
			if !result.OK {
				t.Errorf("job-%d Result = %+v", index, result)
			}
		}(i)
	}
	// 併發讀取 Info/List。
	stopReaders := make(chan struct{})
	var readerWG sync.WaitGroup
	for i := 0; i < 3; i++ {
		readerWG.Add(1)
		go func() {
			defer readerWG.Done()
			for {
				select {
				case <-stopReaders:
					return
				default:
					_ = manager.List()
					_, _ = manager.Info("job-0")
				}
			}
		}()
	}
	waitWG.Wait()
	close(stopReaders)
	readerWG.Wait()

	if got := len(manager.List()); got != jobs {
		t.Fatalf("List 長度 = %d，期望 %d", got, jobs)
	}
	manager.StopAll(true)
}

// TestManagerScriptPathsUnderLogDir 驗證腳本/marker 只寫在 <LogDir>/term 下。
func TestManagerScriptPathsUnderLogDir(t *testing.T) {
	manager, logDir := newTestManager(t, Options{})
	spec := Spec{
		ID:       " path#safe ",
		Commands: []Command{exitCommand("s", 0, false)},
		LogDir:   logDir,
	}
	info, err := manager.Start(spec)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	termDir := filepath.Join(logDir, "term")
	if !strings.HasPrefix(filepath.Clean(info.ScriptPath), filepath.Clean(termDir)+string(os.PathSeparator)) {
		t.Fatalf("ScriptPath 不在 %s 下：%s", termDir, info.ScriptPath)
	}
	if !strings.HasPrefix(filepath.Clean(info.MarkerPath), filepath.Clean(termDir)+string(os.PathSeparator)) {
		t.Fatalf("MarkerPath 不在 %s 下：%s", termDir, info.MarkerPath)
	}
	if strings.ContainsAny(filepath.Base(info.ScriptPath), "# ") {
		t.Fatalf("腳本檔名未清洗：%s", info.ScriptPath)
	}
	waitResult(t, manager, "path#safe")
}

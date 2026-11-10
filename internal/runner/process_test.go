package runner

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestHelperProcess 是整合測試用的「輔助進程」入口。
//
// 測試會把測試執行檔自身（os.Args[0]）當作子進程啟動，並以環境變數
// GO_RUNNER_HELPER=1 讓它進入 helper 模式；這是 Go 標準的
// TestHelperProcess 技巧，避免依賴系統工具（cmd/sh/sleep）造成平台差異。
func TestHelperProcess(t *testing.T) {
	if os.Getenv("GO_RUNNER_HELPER") != "1" {
		return
	}
	mode := os.Getenv("GO_RUNNER_HELPER_MODE")
	switch mode {
	case "echo":
		fmt.Fprintln(os.Stdout, "hello stdout")
		fmt.Fprintln(os.Stderr, "hello stderr")
	case "exit3":
		os.Exit(3)
	case "stdin":
		buffer := make([]byte, 64)
		n, _ := os.Stdin.Read(buffer)
		fmt.Fprintf(os.Stdout, "got:%s\n", strings.TrimSpace(string(buffer[:n])))
	case "ansi":
		fmt.Fprint(os.Stdout, "\x1b[31mred\x1b[0m normal\n")
	case "gbk":
		// 「中文」的 GBK 位元組，驗證 GB18030 回退解碼。
		_, _ = os.Stdout.Write([]byte{0xD6, 0xD0, 0xCE, 0xC4, '\n'})
	case "url":
		fmt.Fprintln(os.Stdout, "请在浏览器打开 http://127.0.0.1:18080/config 完成配置")
	case "sleep":
		sleepForever("")
	case "spam":
		for i := 0; i < 300; i++ {
			fmt.Fprintf(os.Stdout, "spam line %d\n", i)
		}
	case "tree":
		pidFile := os.Getenv("GO_RUNNER_HELPER_PIDFILE")
		heartbeat := os.Getenv("GO_RUNNER_HELPER_HB")
		child := exec.Command(os.Args[0], "-test.run=TestHelperProcess")
		child.Env = append(os.Environ(),
			"GO_RUNNER_HELPER=1",
			"GO_RUNNER_HELPER_MODE=child",
			"GO_RUNNER_HELPER_HB="+heartbeat,
		)
		if err := child.Start(); err != nil {
			fmt.Fprintln(os.Stdout, "spawn-error:"+err.Error())
			os.Exit(1)
		}
		if err := os.WriteFile(pidFile, []byte(strconv.Itoa(child.Process.Pid)), 0o600); err != nil {
			fmt.Fprintln(os.Stdout, "pidfile-error:"+err.Error())
			os.Exit(1)
		}
		fmt.Fprintln(os.Stdout, "child-started")
		sleepForever(heartbeat)
	case "child":
		sleepForever(os.Getenv("GO_RUNNER_HELPER_HB"))
	}
	os.Exit(0)
}

// sleepForever 持續寫入心跳檔（若路徑非空）直到被終止，用於驗證進程樹回收。
func sleepForever(heartbeatPath string) {
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		if heartbeatPath != "" {
			file, err := os.OpenFile(heartbeatPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
			if err == nil {
				_, _ = file.Write([]byte("x"))
				_ = file.Close()
			}
		}
		time.Sleep(40 * time.Millisecond)
	}
	os.Exit(0)
}

// helperPath 回傳測試執行檔的絕對路徑。
func helperPath(t *testing.T) string {
	t.Helper()
	path, err := filepath.Abs(os.Args[0])
	if err != nil {
		t.Fatalf("abs(os.Args[0]): %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("helper binary not found: %v", err)
	}
	return path
}

// helperSpec 建立指向輔助進程的 Spec。
func helperSpec(t *testing.T, mode string, kind Kind) Spec {
	t.Helper()
	env := []string{"GO_RUNNER_HELPER=1", "GO_RUNNER_HELPER_MODE=" + mode}
	return Spec{
		ID:    "helper-" + mode,
		Title: "helper " + mode,
		Dir:   testTempDir(t, "work"),
		Path:  helperPath(t),
		Args:  []string{"-test.run=TestHelperProcess"},
		Env:   env,
		Kind:  kind,
	}
}

// subscribeChannel 是測試用的訂閱輔助：把 Subscribe 回呼轉成帶緩衝的通道。
func subscribeChannel(manager *Manager) (<-chan Event, Unsubscribe) {
	events := make(chan Event, 512)
	unsubscribe := manager.Subscribe(func(event Event) {
		select {
		case events <- event:
		default:
		}
	})
	return events, func() {
		unsubscribe()
	}
}

// newTestManager 建立使用暫存日誌目錄、較短寬限的 Manager，並在測試結束時關閉。
func newTestManager(t *testing.T, opts Options) *Manager {
	t.Helper()
	if opts.LogDir == "" {
		opts.LogDir = testTempDir(t, "logs")
	}
	if opts.DefaultGrace == 0 {
		opts.DefaultGrace = 300 * time.Millisecond
	}
	manager := NewManager(opts)
	t.Cleanup(func() {
		_ = manager.Close()
	})
	return manager
}

// waitInfo 等待項目進入終態（或逾時）。
func waitInfo(t *testing.T, manager *Manager, id string, timeout time.Duration) Info {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	info, err := manager.Wait(ctx, id)
	if err != nil {
		t.Fatalf("Wait(%s): %v", id, err)
	}
	return info
}

// logText 串接所有日誌行（用於內容斷言）。
func logText(manager *Manager, id string) string {
	page := manager.Logs(id, 0, 0)
	var builder strings.Builder
	for _, line := range page.Lines {
		builder.WriteString(line.Text)
		builder.WriteString("\n")
	}
	return builder.String()
}

// TestProcessStdoutStderrAndExit 驗證 stdout/stderr 採集與正常退出。
func TestProcessStdoutStderrAndExit(t *testing.T) {
	manager := newTestManager(t, Options{KeepLogFiles: true})
	spec := helperSpec(t, "echo", KindOneShot)
	if _, err := manager.Start(spec); err != nil {
		t.Fatalf("Start: %v", err)
	}
	info := waitInfo(t, manager, spec.ID, 15*time.Second)
	if info.State != StateExited || info.ExitCode != 0 {
		t.Fatalf("info = %+v, want exited/0", info)
	}
	text := logText(manager, spec.ID)
	if !strings.Contains(text, "hello stdout") || !strings.Contains(text, "hello stderr") {
		t.Fatalf("logs missing stdout/stderr: %q", text)
	}
	page := manager.Logs(spec.ID, 0, 0)
	if page.TailSeq == 0 || page.HeadSeq == 0 {
		t.Fatalf("seq snapshot = %+v", page)
	}
	if info.LogPath == "" {
		t.Fatal("finished job should expose log path")
	}
}

// TestProcessNonZeroExit 驗證非零退出被標記為 failed。
func TestProcessNonZeroExit(t *testing.T) {
	manager := newTestManager(t, Options{})
	spec := helperSpec(t, "exit3", KindOneShot)
	if _, err := manager.Start(spec); err != nil {
		t.Fatalf("Start: %v", err)
	}
	info := waitInfo(t, manager, spec.ID, 15*time.Second)
	if info.State != StateFailed || info.ExitCode != 3 || info.ErrKind != ErrKindExit {
		t.Fatalf("info = %+v, want failed/3/exit", info)
	}
}

// TestProcessSendStdin 驗證互動式 stdin 寫入。
func TestProcessSendStdin(t *testing.T) {
	manager := newTestManager(t, Options{})
	spec := helperSpec(t, "stdin", KindInteractive)
	spec.StdinPipe = true
	if _, err := manager.Start(spec); err != nil {
		t.Fatalf("Start: %v", err)
	}
	// 等子進程真正開始讀 stdin 再寫入，避免管道尚在建立。
	deadline := time.Now().Add(5 * time.Second)
	for {
		info, ok := manager.Info(spec.ID)
		if ok && info.State == StateRunning {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("process did not reach running: %+v", info)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err := manager.SendStdin(spec.ID, "ping\n"); err != nil {
		t.Fatalf("SendStdin: %v", err)
	}
	info := waitInfo(t, manager, spec.ID, 15*time.Second)
	if info.State != StateExited {
		t.Fatalf("info = %+v, want exited", info)
	}
	if text := logText(manager, spec.ID); !strings.Contains(text, "got:ping") {
		t.Fatalf("stdin echo missing: %q", text)
	}
}

// TestSendStdinRejectedForOneShot 驗證非互動式項目拒絕 stdin。
func TestSendStdinRejectedForOneShot(t *testing.T) {
	manager := newTestManager(t, Options{})
	spec := helperSpec(t, "echo", KindOneShot)
	if _, err := manager.Start(spec); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := manager.SendStdin(spec.ID, "x\n"); err == nil {
		t.Fatal("SendStdin on one-shot should fail")
	}
	if err := manager.SendStdin("missing-id", "x\n"); err == nil {
		t.Fatal("SendStdin on missing id should fail")
	}
}

// TestProcessANSIAndGBK 驗證 ANSI 保留與 GB18030 解碼。
func TestProcessANSIAndGBK(t *testing.T) {
	manager := newTestManager(t, Options{})

	ansiSpec := helperSpec(t, "ansi", KindOneShot)
	ansiSpec.ID = "ansi"
	if _, err := manager.Start(ansiSpec); err != nil {
		t.Fatalf("Start(ansi): %v", err)
	}
	waitInfo(t, manager, ansiSpec.ID, 15*time.Second)
	ansiText := logText(manager, ansiSpec.ID)
	if !strings.Contains(ansiText, "\x1b[31mred\x1b[0m") {
		t.Fatalf("ANSI should be preserved in memory: %q", ansiText)
	}
	spans := SplitANSI("\x1b[31mred\x1b[0m")
	if len(spans) == 0 || spans[0].Color != ColorRed {
		t.Fatalf("SplitANSI failed: %+v", spans)
	}

	gbkSpec := helperSpec(t, "gbk", KindOneShot)
	gbkSpec.ID = "gbk"
	if _, err := manager.Start(gbkSpec); err != nil {
		t.Fatalf("Start(gbk): %v", err)
	}
	waitInfo(t, manager, gbkSpec.ID, 15*time.Second)
	if text := logText(manager, gbkSpec.ID); !strings.Contains(text, "中文") {
		t.Fatalf("GB18030 decode failed: %q", text)
	}
}

// TestProcessDetectURL 驗證本機 URL 擷取事件。
func TestProcessDetectURL(t *testing.T) {
	manager := newTestManager(t, Options{})
	events, unsubscribe := subscribeChannel(manager)
	defer unsubscribe()

	spec := helperSpec(t, "url", KindOneShot)
	spec.DetectURL = true
	if _, err := manager.Start(spec); err != nil {
		t.Fatalf("Start: %v", err)
	}
	waitInfo(t, manager, spec.ID, 15*time.Second)

	// Info 內應記錄擷取到的 URL。
	info, ok := manager.Info(spec.ID)
	if !ok || info.URL != "http://127.0.0.1:18080/config" {
		t.Fatalf("Info.URL = %q, want http://127.0.0.1:18080/config", info.URL)
	}

	// 事件中應出現 EventURL。
	timeout := time.After(5 * time.Second)
	for {
		select {
		case event := <-events:
			if event.Type == EventURL {
				return
			}
		case <-timeout:
			t.Fatal("EventURL not observed")
		}
	}
}

// TestProcessStopForce 驗證強制停止會把狀態標記為 failed/killed。
func TestProcessStopForce(t *testing.T) {
	manager := newTestManager(t, Options{})
	spec := helperSpec(t, "sleep", KindService)
	if _, err := manager.Start(spec); err != nil {
		t.Fatalf("Start: %v", err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		info, ok := manager.Info(spec.ID)
		if ok && info.State == StateRunning {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("process did not reach running")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err := manager.Stop(spec.ID, true); err != nil {
		t.Fatalf("Stop(force): %v", err)
	}
	info, _ := manager.Info(spec.ID)
	if !info.State.Terminal() {
		t.Fatalf("state after stop = %+v", info)
	}
	if info.State != StateFailed || info.ErrKind != ErrKindKilled {
		t.Fatalf("forced stop info = %+v, want failed/killed", info)
	}
	// 冪等：再次停止不報錯。
	if err := manager.Stop(spec.ID, true); err != nil {
		t.Fatalf("second Stop: %v", err)
	}
	// 不存在 → ErrNotFound。
	if err := manager.Stop("no-such-id", true); err == nil {
		t.Fatal("Stop(missing) should fail")
	}
}

// TestProcessStopGraceful 驗證非強制停止也能在寬限內結束（平台差異不影響斷言）。
func TestProcessStopGraceful(t *testing.T) {
	manager := newTestManager(t, Options{})
	spec := helperSpec(t, "sleep", KindService)
	spec.GraceTimeout = 300 * time.Millisecond
	if _, err := manager.Start(spec); err != nil {
		t.Fatalf("Start: %v", err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		info, ok := manager.Info(spec.ID)
		if ok && info.State == StateRunning {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("process did not reach running")
		}
		time.Sleep(20 * time.Millisecond)
	}
	started := time.Now()
	if err := manager.Stop(spec.ID, false); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if elapsed := time.Since(started); elapsed > 6*time.Second {
		t.Fatalf("stop took too long: %v", elapsed)
	}
	info, _ := manager.Info(spec.ID)
	if !info.State.Terminal() {
		t.Fatalf("state after graceful stop = %+v", info)
	}
}

// TestProcessTreeKill 驗證整棵進程樹（父+子）都被回收。
func TestProcessTreeKill(t *testing.T) {
	dir := testTempDir(t, "tmp")
	heartbeat := filepath.Join(dir, "heartbeat.txt")
	pidFile := filepath.Join(dir, "child.pid")

	manager := newTestManager(t, Options{})
	spec := helperSpec(t, "tree", KindService)
	spec.Env = append(spec.Env,
		"GO_RUNNER_HELPER_HB="+heartbeat,
		"GO_RUNNER_HELPER_PIDFILE="+pidFile,
	)
	if _, err := manager.Start(spec); err != nil {
		t.Fatalf("Start: %v", err)
	}
	// 等子進程啟動（pid 檔出現且心跳檔開始成長）。
	deadline := time.Now().Add(10 * time.Second)
	for {
		_, statErr := os.Stat(pidFile)
		if statErr == nil && fileSize(heartbeat) > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("tree helper did not start (pidfile err=%v, hb=%d)", statErr, fileSize(heartbeat))
		}
		time.Sleep(50 * time.Millisecond)
	}
	childPid := readPid(t, pidFile)

	if err := manager.Stop(spec.ID, true); err != nil {
		t.Fatalf("Stop(force): %v", err)
	}
	// 給作業系統一點時間完成樹狀終止。
	time.Sleep(600 * time.Millisecond)
	first := fileSize(heartbeat)
	time.Sleep(400 * time.Millisecond)
	second := fileSize(heartbeat)
	if first != second {
		// 清理殘留（避免污染後續測試）。
		_ = killProcessFallback(childPid, true)
		t.Fatalf("heartbeat still growing after tree kill: %d -> %d (child pid %d)", first, second, childPid)
	}
}

// fileSize 回傳檔案大小；不存在回傳 -1。
func fileSize(path string) int64 {
	info, err := os.Stat(path)
	if err != nil {
		return -1
	}
	return info.Size()
}

// readPid 讀取 pid 檔。
func readPid(t *testing.T, path string) int {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read pid file: %v", err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		t.Fatalf("parse pid: %v", err)
	}
	return pid
}

// TestProcessEventsChannel 驗證 Events 只推狀態事件且終態後關閉。
func TestProcessEventsChannel(t *testing.T) {
	manager := newTestManager(t, Options{})
	spec := helperSpec(t, "sleep", KindService)
	if _, err := manager.Start(spec); err != nil {
		t.Fatalf("Start: %v", err)
	}
	events, unsubscribe := manager.Events(spec.ID)
	defer unsubscribe()

	deadline := time.Now().Add(5 * time.Second)
	for {
		info, ok := manager.Info(spec.ID)
		if ok && info.State == StateRunning {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("process did not reach running")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err := manager.Stop(spec.ID, true); err != nil {
		t.Fatalf("Stop: %v", err)
	}

	sawTerminal := false
	timeout := time.After(10 * time.Second)
	for {
		select {
		case event, open := <-events:
			if !open {
				if !sawTerminal {
					t.Fatal("events channel closed without terminal event")
				}
				return
			}
			if event.Type == EventLog {
				t.Fatal("Events channel must not carry log events")
			}
			if event.Type.terminal() {
				sawTerminal = true
				if event.Info.ID != spec.ID {
					t.Fatalf("terminal event id = %q", event.Info.ID)
				}
			}
		case <-timeout:
			t.Fatal("timed out waiting for events channel")
		}
	}
}

// TestProcessSubscribeOrdering 驗證 Subscribe 能收到 started/log/終態事件。
func TestProcessSubscribeOrdering(t *testing.T) {
	manager := newTestManager(t, Options{})
	events, unsubscribe := subscribeChannel(manager)
	defer unsubscribe()

	spec := helperSpec(t, "echo", KindOneShot)
	if _, err := manager.Start(spec); err != nil {
		t.Fatalf("Start: %v", err)
	}
	waitInfo(t, manager, spec.ID, 15*time.Second)

	seen := map[EventType]bool{}
	timeout := time.After(5 * time.Second)
	for {
		select {
		case event := <-events:
			seen[event.Type] = true
		case <-time.After(200 * time.Millisecond):
			if !seen[EventStarted] || !seen[EventLog] || (!seen[EventStopped] && !seen[EventFailed]) {
				t.Fatalf("missing events: %v", seen)
			}
			return
		case <-timeout:
			t.Fatalf("timeout collecting events: %v", seen)
		}
	}
}

// TestProcessRingTruncation 驗證小容量環形緩衝的裁剪與 dropped。
func TestProcessRingTruncation(t *testing.T) {
	manager := newTestManager(t, Options{})
	spec := helperSpec(t, "spam", KindOneShot)
	spec.RingSize = 10
	if _, err := manager.Start(spec); err != nil {
		t.Fatalf("Start: %v", err)
	}
	waitInfo(t, manager, spec.ID, 20*time.Second)
	page := manager.Logs(spec.ID, 0, 0)
	if len(page.Lines) != 10 {
		t.Fatalf("lines = %d, want 10", len(page.Lines))
	}
	if page.Dropped == 0 {
		t.Fatalf("dropped = 0, want > 0 (%+v)", page)
	}
	if page.HeadSeq <= 1 {
		t.Fatalf("head seq = %d, want > 1", page.HeadSeq)
	}
	if got := manager.HeadSeq(spec.ID); got != page.HeadSeq {
		t.Fatalf("HeadSeq = %d, want %d", got, page.HeadSeq)
	}
	if got := manager.TailSeq(spec.ID); got != page.TailSeq {
		t.Fatalf("TailSeq = %d, want %d", got, page.TailSeq)
	}
}

// TestProcessConcurrentLogsPolling 以多 goroutine 輪詢日誌，供 -race 檢查資料競爭。
func TestProcessConcurrentLogsPolling(t *testing.T) {
	manager := newTestManager(t, Options{})
	spec := helperSpec(t, "spam", KindOneShot)
	spec.RingSize = 50
	if _, err := manager.Start(spec); err != nil {
		t.Fatalf("Start: %v", err)
	}

	stopPolling := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var last uint64
			for {
				select {
				case <-stopPolling:
					return
				default:
				}
				page := manager.Logs(spec.ID, last, 100)
				if len(page.Lines) > 0 {
					last = page.Lines[len(page.Lines)-1].Seq
				}
				_, _ = manager.Info(spec.ID)
				_ = manager.List()
			}
		}()
	}
	waitInfo(t, manager, spec.ID, 20*time.Second)
	close(stopPolling)
	wg.Wait()
}

// TestProcessLogFileFailureKept 驗證失敗任務日誌檔永久保留且格式正確。
func TestProcessLogFileFailureKept(t *testing.T) {
	logDir := testTempDir(t, "logs")
	manager := newTestManager(t, Options{LogDir: logDir, KeepLogFiles: false})
	spec := helperSpec(t, "exit3", KindOneShot)
	if _, err := manager.Start(spec); err != nil {
		t.Fatalf("Start: %v", err)
	}
	info := waitInfo(t, manager, spec.ID, 15*time.Second)
	if info.LogPath == "" {
		t.Fatal("failed job log should be kept")
	}
	data, err := os.ReadFile(info.LogPath)
	if err != nil {
		t.Fatalf("read log: %v", err)
	}
	content := string(data)
	if !strings.Contains(content, "\tSYSTEM\t") || !strings.Contains(content, "[exited] code=3") {
		t.Fatalf("log content = %q", content)
	}
	if !strings.Contains(content, "[failed]") && !strings.Contains(content, "code=3") {
		t.Fatalf("log content missing failure markers: %q", content)
	}
}

// TestProcessLogFileSuccessRemoved 驗證 KeepLogFiles=false 時成功任務日誌被刪除。
func TestProcessLogFileSuccessRemoved(t *testing.T) {
	logDir := testTempDir(t, "logs")
	manager := newTestManager(t, Options{LogDir: logDir, KeepLogFiles: false})
	spec := helperSpec(t, "echo", KindOneShot)
	if _, err := manager.Start(spec); err != nil {
		t.Fatalf("Start: %v", err)
	}
	info := waitInfo(t, manager, spec.ID, 15*time.Second)
	if info.LogPath != "" {
		t.Fatalf("success log should be removed, got %q", info.LogPath)
	}
	entries, err := os.ReadDir(logDir)
	if err != nil {
		t.Fatalf("read log dir: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("log dir should be empty, got %d entries", len(entries))
	}
}

// TestManagerValidation 驗證 Start 的參數校驗。
func TestManagerValidation(t *testing.T) {
	manager := newTestManager(t, Options{})
	dir := testTempDir(t, "tmp")
	path := helperPath(t)

	cases := []struct {
		name string
		spec Spec
	}{
		{"empty-id", Spec{Dir: dir, Path: path, Kind: KindOneShot}},
		{"relative-dir", Spec{ID: "x", Dir: "relative", Path: path, Kind: KindOneShot}},
		{"missing-dir", Spec{ID: "x", Dir: filepath.Join(dir, "nope"), Path: path, Kind: KindOneShot}},
		{"empty-path", Spec{ID: "x", Dir: dir, Kind: KindOneShot}},
		{"missing-path", Spec{ID: "x", Dir: dir, Path: filepath.Join(dir, "nope.exe"), Kind: KindOneShot}},
		{"invalid-kind", Spec{ID: "x", Dir: dir, Path: path, Kind: Kind(99)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := manager.Start(tc.spec); err == nil {
				t.Fatalf("Start(%s) should fail", tc.name)
			}
		})
	}
}

// TestManagerAlreadyRunning 驗證同 ID 重複启动的保護。
func TestManagerAlreadyRunning(t *testing.T) {
	manager := newTestManager(t, Options{})
	spec := helperSpec(t, "sleep", KindService)
	if _, err := manager.Start(spec); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer func() {
		_ = manager.Stop(spec.ID, true)
	}()
	if _, err := manager.Start(spec); err == nil {
		t.Fatal("second Start with same ID should fail")
	} else if !strings.Contains(err.Error(), "already running") {
		t.Fatalf("unexpected error: %v", err)
	}
}

// TestManagerReplaceFinishedEntry 驗證已完成的同 ID 項目可被替換。
func TestManagerReplaceFinishedEntry(t *testing.T) {
	manager := newTestManager(t, Options{})
	spec := helperSpec(t, "echo", KindOneShot)
	if _, err := manager.Start(spec); err != nil {
		t.Fatalf("first Start: %v", err)
	}
	waitInfo(t, manager, spec.ID, 15*time.Second)
	if _, err := manager.Start(spec); err != nil {
		t.Fatalf("replacing finished entry should succeed: %v", err)
	}
	waitInfo(t, manager, spec.ID, 15*time.Second)
}

// TestManagerCloseIdempotent 驗證 Close 冪等且關閉後拒絕新執行。
func TestManagerCloseIdempotent(t *testing.T) {
	manager := NewManager(Options{LogDir: testTempDir(t, "logs"), DefaultGrace: 300 * time.Millisecond})
	spec := helperSpec(t, "sleep", KindService)
	if _, err := manager.Start(spec); err != nil {
		t.Fatalf("Start: %v", err)
	}
	if err := manager.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := manager.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if _, err := manager.Start(helperSpec(t, "echo", KindOneShot)); err == nil {
		t.Fatal("Start after Close should fail")
	}
	// T31：Close 會清空 entries（含已完成歷史），因此 Close 後 Info/List 皆不可見。
	if _, ok := manager.Info(spec.ID); ok {
		t.Fatal("Close 後 entries 應被清理，Info 不應再找得到")
	}
	if infos := manager.List(); len(infos) != 0 {
		t.Fatalf("Close 後 List 應為空，得到 %d 條：%+v", len(infos), infos)
	}
}

// TestManagerStopAll 驗證 StopAll 一次回收多個執行項目。
func TestManagerStopAll(t *testing.T) {
	manager := newTestManager(t, Options{})
	var ids []string
	for i := 0; i < 3; i++ {
		spec := helperSpec(t, "sleep", KindService)
		spec.ID = "svc-" + itoa(i)
		if _, err := manager.Start(spec); err != nil {
			t.Fatalf("Start(%d): %v", i, err)
		}
		ids = append(ids, spec.ID)
	}
	// 等三個都 running。
	deadline := time.Now().Add(5 * time.Second)
	for {
		allRunning := true
		for _, id := range ids {
			if info, ok := manager.Info(id); !ok || info.State != StateRunning {
				allRunning = false
				break
			}
		}
		if allRunning {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("services did not reach running")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err := manager.StopAll(0, true); err != nil {
		t.Fatalf("StopAll: %v", err)
	}
	for _, id := range ids {
		if info, ok := manager.Info(id); !ok || !info.State.Terminal() {
			t.Fatalf("entry %s not terminal: %+v", id, info)
		}
	}
	// 空集合時 StopAll 回傳 nil。
	if err := manager.StopAll(0, true); err != nil {
		t.Fatalf("StopAll on empty set: %v", err)
	}
}

// TestManagerEventsUnknownID 驗證不存在的 ID 之 Events 回傳已關閉通道。
func TestManagerEventsUnknownID(t *testing.T) {
	manager := newTestManager(t, Options{})
	events, unsubscribe := manager.Events("nope")
	defer unsubscribe()
	if _, open := <-events; open {
		t.Fatal("events channel for unknown id should be closed")
	}
}

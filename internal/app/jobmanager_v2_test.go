package app

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kagurazakayashi/gf-build-all/internal/build"
)

// newTestAppWithTerm 建立注入 fake termRunner 的 headless App。
func newTestAppWithTerm(t *testing.T, tr any) *App {
	t.Helper()
	dir := tempDir(t)
	a, err := New(Options{
		ConfigPath: filepath.Join(dir, "config.json"),
		LogDir:     filepath.Join(dir, "logs"),
		Headless:   true,
		Lang:       "zh-Hans",
		TermRunner: tr,
	})
	if err != nil {
		t.Fatalf("New 失敗：%v", err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := a.Shutdown(ctx); err != nil {
			t.Errorf("Shutdown 失敗：%v", err)
		}
	})
	return a
}

// fixtureBackendProject 建立含 backend 的臨時專案，回傳根目錄。
func fixtureBackendProject(t *testing.T) string {
	t.Helper()
	root := tempDir(t)
	writeFixtureFile(t, filepath.Join(root, "go.mod"), "module example.com/demo\n\ngo 1.25\n")
	writeFixtureFile(t, filepath.Join(root, "build.ini"), "[project]\nname = demo\n\n[platform]\ntarget = windows/amd64\n")
	writeFixtureFile(t, filepath.Join(root, "go-build-all", "go.mod"), "module example.com/go-build-all\n\ngo 1.25\n")
	return root
}

// fixtureFrontendProject 建立含 frontend 的臨時專案，回傳根目錄。
func fixtureFrontendProject(t *testing.T) string {
	t.Helper()
	root := tempDir(t)
	writeFixtureFile(t, filepath.Join(root, "go.mod"), "module example.com/demo\n\ngo 1.25\n")
	writeFixtureFile(t, filepath.Join(root, "build.ini"), "[project]\nname = demo\n")
	writeFixtureFile(t, filepath.Join(root, "go-build-all", "go.mod"), "module example.com/go-build-all\n\ngo 1.25\n")
	writeFixtureFile(t, filepath.Join(root, "frontend", "pubspec.yaml"), "name: demo\n")
	writeFixtureFile(t, filepath.Join(root, "frontend", "build.ini"), "[project]\nname = demo\n[platform]\ntarget = web\n")
	writeFixtureFile(t, filepath.Join(root, "frontend", "flutter-build-all", "pubspec.yaml"), "name: flutter_build_all\n")
	return root
}

// writeFixtureFile 建立 fixture 檔案（自動建立父目錄）。
func writeFixtureFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatalf("建立目錄失敗：%v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("寫入 fixture 失敗：%v", err)
	}
}

// waitJobState 等待 Job 進入指定終態（或逾時）。
func waitJobState(t *testing.T, a *App, jobID string, timeout time.Duration) JobInfo {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		info, ok := a.Job(jobID)
		if ok && !info.Running() {
			return info
		}
		time.Sleep(10 * time.Millisecond)
	}
	info, _ := a.Job(jobID)
	t.Fatalf("Job %s 未在 %s 內結束：%+v", jobID, timeout, info)
	return info
}

// TestPlanSegmentsIntoWindows 驗證連續 OpCmd 合併為窗口、OpFunc 切分且順序正確。
func TestPlanSegmentsIntoWindows(t *testing.T) {
	fake := newFakeTermRunner()
	var orderMu sync.Mutex
	var order []string
	fake.SetStartHook(func(spec termSpec) (termInfo, error) {
		orderMu.Lock()
		order = append(order, "start:"+strings.Join(commandTitles(spec), "|"))
		orderMu.Unlock()
		return termInfo{ID: spec.ID, Title: spec.Title, Kind: spec.Kind, State: termRunning, ScriptPath: "/tmp/" + spec.ID + ".cmd"}, nil
	})
	a := newTestAppWithTerm(t, fake)

	plan := &build.Plan{
		Kind:  build.KindScript,
		Title: "segments",
		Steps: []build.Step{
			{Name: "cmd-a", Op: build.OpCmd, Cmd: build.CmdSpec{Dir: os.TempDir(), Path: "go", Args: []string{"env", "GOVERSION"}}},
			{Name: "cmd-b", Op: build.OpCmd, Cmd: build.CmdSpec{Dir: os.TempDir(), Path: "go", Args: []string{"version"}}},
			{Name: "func-c", Op: build.OpFunc, Fn: func(_ context.Context, emit func(string)) error {
				orderMu.Lock()
				order = append(order, "func")
				orderMu.Unlock()
				if emit != nil {
					emit("同步資源完成")
				}
				return nil
			}},
			{Name: "cmd-d", Op: build.OpCmd, Cmd: build.CmdSpec{Dir: os.TempDir(), Path: "go", Args: []string{"env", "GOOS"}}},
		},
	}
	jobID, err := a.jobs.StartPlan(plan)
	if err != nil {
		t.Fatalf("StartPlan 失敗：%v", err)
	}
	info := waitJobState(t, a, jobID, 10*time.Second)
	if info.State != JobDone {
		t.Fatalf("Job 應成功：%+v", info)
	}
	specs := fake.StartedSpecs()
	if len(specs) != 2 {
		t.Fatalf("應產生 2 個窗口，實際 %d：%s", len(specs), describeSpecs(specs))
	}
	if titles := commandTitles(specs[0]); len(titles) != 2 || titles[0] != "cmd-a" || titles[1] != "cmd-b" {
		t.Fatalf("第一個窗口命令不正確：%v", titles)
	}
	if titles := commandTitles(specs[1]); len(titles) != 1 || titles[0] != "cmd-d" {
		t.Fatalf("第二個窗口命令不正確：%v", titles)
	}
	orderMu.Lock()
	gotOrder := append([]string(nil), order...)
	orderMu.Unlock()
	if len(gotOrder) != 3 || !strings.HasPrefix(gotOrder[0], "start:") || gotOrder[1] != "func" || !strings.HasPrefix(gotOrder[2], "start:") {
		t.Fatalf("窗口/函式執行順序不正確：%v", gotOrder)
	}
	for i, step := range info.Steps {
		if step.State != "exited" {
			t.Errorf("第 %d 步狀態應為 exited：%+v", i, step)
		}
	}
	// 摘要日誌（JobLogs）只含系統摘要行，不含子行程輸出。
	page := a.JobLogs(jobID, 0, 0)
	for _, line := range page.Lines {
		if strings.Contains(line.Text, "GOVERSION") {
			t.Fatalf("JobLogs 不應包含子行程輸出：%q", line.Text)
		}
	}
}

// TestWindowFailureMapsSteps 驗證窗口完成標記的 failedStep 對應到 Job 步驟狀態。
func TestWindowFailureMapsSteps(t *testing.T) {
	fake := newFakeTermRunner()
	fake.SetWaitHook(fakeFailWait(1, 3))
	a := newTestAppWithTerm(t, fake)

	plan := &build.Plan{
		Kind:  build.KindScript,
		Title: "fail",
		Steps: []build.Step{
			{Name: "ok-step", Op: build.OpCmd, Cmd: build.CmdSpec{Dir: os.TempDir(), Path: "go"}},
			{Name: "bad-step", Op: build.OpCmd, Cmd: build.CmdSpec{Dir: os.TempDir(), Path: "go"}},
			{Name: "after-step", Op: build.OpCmd, Cmd: build.CmdSpec{Dir: os.TempDir(), Path: "go"}},
		},
	}
	jobID, err := a.jobs.StartPlan(plan)
	if err != nil {
		t.Fatalf("StartPlan 失敗：%v", err)
	}
	info := waitJobState(t, a, jobID, 10*time.Second)
	if info.State != JobFailed {
		t.Fatalf("Job 應失敗：%+v", info)
	}
	if !strings.Contains(info.Err, "bad-step") || !strings.Contains(info.Err, "3") {
		t.Fatalf("失敗原因應含步驟名與退出碼：%q", info.Err)
	}
	if info.Steps[0].State != "exited" {
		t.Errorf("失敗前的步驟應 exited：%+v", info.Steps[0])
	}
	if info.Steps[1].State != "failed" {
		t.Errorf("失敗步驟應 failed：%+v", info.Steps[1])
	}
	if info.Steps[2].State != "idle" {
		t.Errorf("失敗後步驟應保持 idle：%+v", info.Steps[2])
	}
}

// TestNoTerminalDegradesToRunner 驗證 ErrNoTerminal 時降級為 runner 捕獲並標記警告。
func TestNoTerminalDegradesToRunner(t *testing.T) {
	goPath, lookErr := exec.LookPath("go")
	if lookErr != nil {
		t.Skip("找不到 go，跳過降級執行測試")
	}
	fake := newFakeTermRunner()
	fake.SetStartError(ErrNoTerminal)
	a := newTestAppWithTerm(t, fake)
	workDir := tempDir(t)

	plan := &build.Plan{
		Kind:  build.KindScript,
		Title: "degrade",
		Steps: []build.Step{{
			Name: "go-env",
			Op:   build.OpCmd,
			Cmd:  build.CmdSpec{Dir: workDir, Path: goPath, Args: []string{"env", "GOVERSION"}},
		}},
	}
	jobID, err := a.jobs.StartPlan(plan)
	if err != nil {
		t.Fatalf("StartPlan 失敗：%v", err)
	}
	info := waitJobState(t, a, jobID, 30*time.Second)
	if info.State != JobDone {
		t.Fatalf("降級後命令應成功：%+v", info)
	}
	if !info.Degraded {
		t.Fatalf("應標記 Degraded：%+v", info)
	}
	if len(info.Warnings) == 0 {
		t.Fatalf("應附降級警告：%+v", info)
	}
	// 降級日誌檔應存在（fallback-*）。
	entries, err := os.ReadDir(a.DirInfo().LogDir)
	if err != nil {
		t.Fatalf("讀取日誌目錄失敗：%v", err)
	}
	found := false
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), "fallback-") && strings.HasSuffix(entry.Name(), ".log") {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("缺少降級日誌檔：%v", entries)
	}
}

// TestJobSummaryWritten 驗證 <logs>/jobs.log 摘要寫入。
func TestJobSummaryWritten(t *testing.T) {
	fake := newFakeTermRunner()
	a := newTestAppWithTerm(t, fake)
	plan := &build.Plan{
		Kind:  build.KindWebDeploy,
		Title: "summary-check",
		Steps: []build.Step{{Name: "noop", Op: build.OpFunc, Fn: func(context.Context, func(string)) error { return nil }}},
	}
	jobID, err := a.jobs.StartPlan(plan)
	if err != nil {
		t.Fatalf("StartPlan 失敗：%v", err)
	}
	info := waitJobState(t, a, jobID, 10*time.Second)
	if info.State != JobDone {
		t.Fatalf("Job 應成功：%+v", info)
	}
	path := filepath.Join(a.DirInfo().LogDir, jobSummaryFileName)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("讀取 jobs.log 失敗：%v", err)
	}
	text := string(data)
	if !strings.Contains(text, jobID) || !strings.Contains(text, "done") || !strings.Contains(text, "summary-check") {
		t.Fatalf("jobs.log 摘要不完整：%q", text)
	}
}

// TestConcurrentStopAndFinish 壓力驗證 Stop 與 finishJob 併發不 panic/不競爭。
func TestConcurrentStopAndFinish(t *testing.T) {
	fake := newFakeTermRunner()
	a := newTestAppWithTerm(t, fake)
	for round := 0; round < 20; round++ {
		id, err := a.jobs.StartWindow(kindBackendDebug, "race-window", []termCommand{{
			Title: "svc",
			Dir:   os.TempDir(),
			Path:  "noop.exe",
		}}, termService)
		if err != nil {
			t.Fatalf("StartWindow 失敗：%v", err)
		}
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			_ = a.jobs.Stop(id, false)
		}()
		go func() {
			defer wg.Done()
			_ = a.JobLogs(id, 0, 10)
		}()
		wg.Wait()
		// Stop 會等待終態；確認狀態為終態且不 panic。
		info, ok := a.jobs.Job(id)
		if !ok {
			t.Fatalf("第 %d 輪 Job 消失", round)
		}
		if info.Running() {
			t.Fatalf("第 %d 輪 Stop 後仍在執行：%+v", round, info)
		}
	}
}

// TestSendStdinUnsupported v2 不再支援應用內 stdin。
func TestSendStdinUnsupported(t *testing.T) {
	a := newTestAppWithTerm(t, newFakeTermRunner())
	res := a.SendStdin("missing-job", "r\n")
	if res.OK || res.Err == nil || res.Err.Code != ErrNotFound {
		t.Fatalf("未知 Job 應回傳 ErrNotFound：%+v", res)
	}
}

// TestServiceKindsAndShutdown 驗證 Shutdown 停止所有外部窗口任務。
func TestServiceKindsAndShutdown(t *testing.T) {
	fake := newFakeTermRunner()
	a := newTestAppWithTerm(t, fake)
	if _, err := a.jobs.StartWindow(kindBackendDebug, "backend", []termCommand{{Title: "b", Dir: os.TempDir(), Path: "noop.exe"}}, termService); err != nil {
		t.Fatalf("StartWindow 失敗：%v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := a.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown 失敗：%v", err)
	}
	fake.mu.Lock()
	stopAllCalls := fake.stopAll
	closedCalls := fake.closed
	fake.mu.Unlock()
	if stopAllCalls < 1 {
		t.Fatal("Shutdown 應呼叫 termRunner.StopAll")
	}
	if closedCalls < 1 {
		t.Fatal("Shutdown 應呼叫 termRunner.Close")
	}
}

// TestKeepTerminalWindowPreferenceWiring 驗證「任務完成後保留終端視窗」偏好：
//   - 預設 false：窗口 spec 的 KeepOpen=false（腳本結束即關窗，不留按任意鍵窗口）；
//   - 保存 true 後下一個窗口任務立即帶 KeepOpen=true（不滯留舊值）；
//   - 再改回 false 後同樣立即生效。
func TestKeepTerminalWindowPreferenceWiring(t *testing.T) {
	fake := newFakeTermRunner()
	a := newTestAppWithTerm(t, fake)

	runPlan := func(title string) termSpec {
		plan := &build.Plan{
			Kind:  build.KindScript,
			Title: title,
			Steps: []build.Step{{Name: "go-env", Op: build.OpCmd,
				Cmd: build.CmdSpec{Dir: os.TempDir(), Path: "go", Args: []string{"env", "GOVERSION"}}}},
		}
		before := len(fake.StartedSpecs())
		jobID, err := a.jobs.StartPlan(plan)
		if err != nil {
			t.Fatalf("StartPlan 失敗：%v", err)
		}
		if info := waitJobState(t, a, jobID, 10*time.Second); info.State != JobDone {
			t.Fatalf("Job 應成功：%+v", info)
		}
		specs := fake.StartedSpecs()
		if len(specs) <= before {
			t.Fatalf("未記錄到終端窗口 spec：before=%d got=%d", before, len(specs))
		}
		return specs[len(specs)-1]
	}

	if spec := runPlan("default-close"); spec.KeepOpen {
		t.Fatalf("預設 KeepTerminalWindow=false 時 spec.KeepOpen 應為 false：%+v", spec)
	}

	prefs := a.Preferences()
	prefs.KeepTerminalWindow = true
	if res := a.SavePreferences(prefs); !res.OK {
		t.Fatalf("SavePreferences 失敗：%+v", res.Err)
	}
	if spec := runPlan("keep-open"); !spec.KeepOpen {
		t.Fatalf("偏好改為 true 後下一個任務應帶 KeepOpen=true：%+v", spec)
	}

	prefs = a.Preferences()
	prefs.KeepTerminalWindow = false
	if res := a.SavePreferences(prefs); !res.OK {
		t.Fatalf("SavePreferences 失敗：%+v", res.Err)
	}
	if spec := runPlan("close-again"); spec.KeepOpen {
		t.Fatalf("偏好改回 false 後下一個任務應帶 KeepOpen=false：%+v", spec)
	}
}

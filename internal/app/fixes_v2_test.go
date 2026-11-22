package app

import (
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kagurazakayashi/gf-build-all/internal/build"
)

// TestTermLogDirNoDoubleNesting 驗證交給 termrun 的 LogDir 不含 `term` 子目錄。
//
// termrun 會自行在 LogDir 下建立 `term/`（<LogDir>/term/<id>.cmd）；app 若先
// 拼一次 term，就會產生 <logs>/term/term/ 的雙層嵌套（T49 修復點）。
func TestTermLogDirNoDoubleNesting(t *testing.T) {
	logs := filepath.Join("P:", "repo", "logs")
	if got := termLogDir(logs); got != logs {
		t.Fatalf("termLogDir 不應再拼接 term：%q，預期 %q", got, logs)
	}
	if got := termLogDir("   "); got != "" {
		t.Fatalf("空白 LogDir 應回傳空字串：%q", got)
	}
	full := filepath.Join(termLogDir(logs), "term", "job-1#w1.cmd")
	termSegments := 0
	for _, segment := range strings.Split(filepath.ToSlash(full), "/") {
		if strings.EqualFold(segment, "term") {
			termSegments++
		}
	}
	if termSegments != 1 {
		t.Fatalf("腳本路徑不應出現重複 term 段（實際 %d 段）：%q", termSegments, full)
	}
}

// TestTermSpecLogDirContract 驗證 JobManager 傳給終端窗口的 LogDir 是 logs 根目錄。
func TestTermSpecLogDirContract(t *testing.T) {
	fake := newFakeTermRunner()
	a := newTestAppWithTerm(t, fake)
	plan := &build.Plan{
		Kind:  build.KindWebDeploy,
		Title: "logdir-check",
		Steps: []build.Step{{
			Name: "noop",
			Op:   build.OpCmd,
			Cmd:  build.CmdSpec{Dir: tempDir(t), Path: "go", Args: []string{"env", "GOVERSION"}},
		}},
	}
	jobID, err := a.jobs.StartPlan(plan)
	if err != nil {
		t.Fatalf("StartPlan 失敗：%v", err)
	}
	waitJobState(t, a, jobID, 10*time.Second)
	specs := fake.StartedSpecs()
	if len(specs) != 1 {
		t.Fatalf("應啟動 1 個窗口：%d", len(specs))
	}
	logDir := a.DirInfo().LogDir
	if specs[0].LogDir != logDir {
		t.Fatalf("終端 spec.LogDir 應為 logs 根目錄：%q，預期 %q", specs[0].LogDir, logDir)
	}
	if strings.EqualFold(filepath.Base(specs[0].LogDir), "term") {
		t.Fatalf("spec.LogDir 不可已是 term 目錄：%q", specs[0].LogDir)
	}
	scriptPath := filepath.Join(specs[0].LogDir, "term", sanitizeID(specs[0].ID)+".cmd")
	count := 0
	for _, segment := range strings.Split(filepath.ToSlash(scriptPath), "/") {
		if strings.EqualFold(segment, "term") {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("窗口腳本路徑應只有一層 term：%q", scriptPath)
	}
}

// TestStopDebugIdempotent 驗證停止已結束/未啟動的服務回傳成功。
func TestStopDebugIdempotent(t *testing.T) {
	fake := newFakeTermRunner()
	// 服務型任務立即結束（模擬進程自然退出）。
	fake.SetWaitHook(func(id string) (termResult, error) {
		return termResult{ID: id, OK: true, ExitCode: 0}, nil
	})
	a := newTestAppWithTerm(t, fake)

	// 從未啟動：幂等成功。
	if res := a.StopBackendDebug(); !res.OK {
		t.Fatalf("未啟動時 StopBackendDebug 應成功（幂等）：%+v", res.Err)
	}
	if res := a.StopFrontendDebug(); !res.OK {
		t.Fatalf("未啟動時 StopFrontendDebug 應成功（幂等）：%+v", res.Err)
	}
	if res := a.StopAllDebug(); !res.OK {
		t.Fatalf("無服務時 StopAllDebug 應成功：%+v", res.Err)
	}

	// 啟動後服務自然結束，再停止仍應成功。
	root := fixtureBackendProject(t)
	if res := a.OpenProject(root); !res.OK {
		t.Fatalf("OpenProject 失敗：%v", res.Err)
	}
	createBackendDebugExe(t, a)
	if res := a.StartBackendDebug(); !res.OK {
		t.Fatalf("StartBackendDebug 失敗：%v", res.Err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if !a.Services().BackendRunning {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if status := a.Services(); status.BackendRunning {
		t.Fatalf("服務應已自然結束：%+v", status)
	}
	if res := a.StopBackendDebug(); !res.OK {
		t.Fatalf("停止已結束服務應成功（幂等）：%+v", res.Err)
	}
	if res := a.StopBackendDebug(); !res.OK {
		t.Fatalf("重複停止應仍成功（幂等）：%+v", res.Err)
	}
}

// TestServiceStartFailureRefreshesState 驗證開窗失敗時 Job 狀態與 Services 刷新。
func TestServiceStartFailureRefreshesState(t *testing.T) {
	fake := newFakeTermRunner()
	fake.SetStartError(errors.New("boom: 無法建立窗口"))
	a := newTestAppWithTerm(t, fake)
	root := fixtureBackendProject(t)
	if res := a.OpenProject(root); !res.OK {
		t.Fatalf("OpenProject 失敗：%v", res.Err)
	}
	createBackendDebugExe(t, a)

	// 訂閱 EvJobDone，確認失敗事件有正確終態。
	var mu sync.Mutex
	var doneStates []JobState
	cancel := a.Bus().Subscribe(func(ev Event) {
		if ev.Type == EvJobDone && ev.Job != nil && ev.Job.Kind == kindBackendDebug {
			mu.Lock()
			doneStates = append(doneStates, ev.Job.State)
			mu.Unlock()
		}
	})
	defer cancel()

	if res := a.StartBackendDebug(); !res.OK {
		t.Fatalf("StartBackendDebug 應先回傳 OK（開窗在背景）：%v", res.Err)
	}
	deadline := time.Now().Add(10 * time.Second)
	var status ServiceStatus
	for time.Now().Before(deadline) {
		status = a.Services()
		if !status.BackendRunning && status.Backend.State == JobFailed {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if status.BackendRunning {
		t.Fatalf("開窗失敗後不應顯示執行中：%+v", status)
	}
	if status.Backend.State != JobFailed {
		t.Fatalf("開窗失敗後 Job 狀態應為 failed：%+v", status.Backend)
	}
	if status.Backend.Err == "" {
		t.Fatalf("失敗 Job 應有 Err 說明：%+v", status.Backend)
	}
	mu.Lock()
	states := append([]JobState(nil), doneStates...)
	mu.Unlock()
	if len(states) == 0 || states[len(states)-1] != JobFailed {
		t.Fatalf("EvJobDone 應回報 failed 終態：%v", states)
	}
}

// TestServiceExitRefreshesState 驗證服務進程結束後 Services 回到非執行中。
func TestServiceExitRefreshesState(t *testing.T) {
	fake := newFakeTermRunner()
	fake.SetWaitHook(func(id string) (termResult, error) {
		return termResult{ID: id, OK: true, ExitCode: 0}, nil
	})
	a := newTestAppWithTerm(t, fake)
	root := fixtureBackendProject(t)
	if res := a.OpenProject(root); !res.OK {
		t.Fatalf("OpenProject 失敗：%v", res.Err)
	}
	createBackendDebugExe(t, a)
	if res := a.StartBackendDebug(); !res.OK {
		t.Fatalf("StartBackendDebug 失敗：%v", res.Err)
	}
	deadline := time.Now().Add(10 * time.Second)
	var status ServiceStatus
	for time.Now().Before(deadline) {
		status = a.Services()
		if !status.BackendRunning && status.Backend.State == JobDone {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if status.BackendRunning {
		t.Fatalf("進程結束後 Services 不應顯示執行中：%+v", status)
	}
	if status.Backend.State != JobDone {
		t.Fatalf("進程正常結束後 Job 應為 done：%+v", status.Backend)
	}
	if status.Backend.EndedAt.IsZero() {
		t.Fatalf("結束的 Job 應有 EndedAt：%+v", status.Backend)
	}
}

// TestStopAllDebugKeepsBuildOutputWindow 驗證一鍵停止只停運行服務，不去關閉
// 已完成的構建窗口（其收尾由 KeepTerminalWindow 偏好決定）。
func TestStopAllDebugKeepsBuildOutputWindow(t *testing.T) {
	fake := newFakeTermRunner()
	a := newTestAppWithTerm(t, fake)
	root := fixtureFullProject(t)
	if res := a.OpenProject(root); !res.OK {
		t.Fatalf("OpenProject 失敗：%v", res.Err)
	}
	createBackendDebugExe(t, a)
	a.mu.RLock()
	flutterFound := a.tools.Flutter.Found
	a.mu.RUnlock()
	if !flutterFound {
		t.Skip("環境沒有 flutter，跳過一鍵停止窗口保留測試")
	}

	// 先跑一個「完成的構建」（一次性窗口立即成功）。
	buildPlan := &build.Plan{
		Kind:  build.KindBackendQuick,
		Title: "kept-build-window",
		Steps: []build.Step{{
			Name: "go-env",
			Op:   build.OpCmd,
			Cmd:  build.CmdSpec{Dir: tempDir(t), Path: "go", Args: []string{"env", "GOVERSION"}},
		}},
	}
	buildJobID, err := a.jobs.StartPlan(buildPlan)
	if err != nil {
		t.Fatalf("StartPlan 失敗：%v", err)
	}
	buildInfo := waitJobState(t, a, buildJobID, 10*time.Second)
	if buildInfo.State != JobDone {
		t.Fatalf("構建 Job 應成功：%+v", buildInfo)
	}
	buildSpecs := fake.StartedSpecs()
	if len(buildSpecs) != 1 {
		t.Fatalf("構建窗口數不正確：%d", len(buildSpecs))
	}
	// 預設偏好不保留窗口：構建完成後窗口腳本直接結束（不再 pause 等待按鍵）。
	if buildSpecs[0].KeepOpen {
		t.Fatalf("預設應為 KeepOpen=false（完成即關窗）：%+v", buildSpecs[0])
	}
	buildWindowID := buildSpecs[0].ID

	// 啟動兩個運行服務。
	if res := a.StartBackendDebug(); !res.OK {
		t.Fatalf("StartBackendDebug 失敗：%v", res.Err)
	}
	if res := a.StartFrontendDebug("", nil); !res.OK {
		t.Fatalf("StartFrontendDebug 失敗：%v", res.Err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if len(fake.StartedSpecs()) >= 3 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	if res := a.StopAllDebug(); !res.OK {
		t.Fatalf("StopAllDebug 失敗：%v", res.Err)
	}
	stopped := fake.StoppedIDs()
	for _, id := range stopped {
		if id == buildWindowID {
			t.Fatalf("一鍵停止不應關閉已完成的構建輸出窗口：%v", stopped)
		}
	}
	if len(stopped) < 2 {
		t.Fatalf("應停止後端與前端兩個運行窗口：%v", stopped)
	}
	// 構建 Job 仍保留為 done（一鍵停止只動運行服務，不改已完成 Job 的狀態）。
	kept, ok := a.jobs.Job(buildJobID)
	if !ok || kept.State != JobDone {
		t.Fatalf("構建 Job 應保留為 done：%+v", kept)
	}
	// 服務停止後狀態刷新為非執行中。
	if status := a.Services(); status.BackendRunning || status.FrontendRunning {
		t.Fatalf("StopAllDebug 後服務不應仍在執行：%+v", status)
	}
}

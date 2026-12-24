package app

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/kagurazakayashi/gf-build-all/internal/build"
)

// createBackendDebugExe 在專案 build 目錄建立假的後端除錯產物（測試用）。
func createBackendDebugExe(t *testing.T, a *App) string {
	t.Helper()
	proj := a.Project()
	if proj == nil || proj.Backend == nil {
		t.Fatal("測試專案缺少 backend")
	}
	dir := proj.Backend.BuildDir
	if dir == "" {
		dir = filepath.Join(proj.Root, "build")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("建立 build 目錄失敗：%v", err)
	}
	exe := filepath.Join(dir, build.BackendDebugExeName(proj.Backend)+build.ExeExt())
	if err := os.WriteFile(exe, []byte("fake exe"), 0o700); err != nil {
		t.Fatalf("建立假 exe 失敗：%v", err)
	}
	return exe
}

// fixtureFullProject 建立同時含前後端的臨時專案（一鍵啟動測試用）。
func fixtureFullProject(t *testing.T) string {
	t.Helper()
	root := fixtureBackendProject(t)
	writeFixtureFile(t, filepath.Join(root, "frontend", "pubspec.yaml"), "name: demo\n")
	writeFixtureFile(t, filepath.Join(root, "frontend", "build.ini"), "[project]\nname = demo\n[platform]\ntarget = web\n")
	writeFixtureFile(t, filepath.Join(root, "frontend", "flutter-build-all", "pubspec.yaml"), "name: flutter_build_all\n")
	return root
}

// TestDefaultDebugDevicePlatform 驗證平台預設除錯裝置。
func TestDefaultDebugDevicePlatform(t *testing.T) {
	a := newTestAppWithTerm(t, newFakeTermRunner())
	got := a.DefaultDebugDevice()
	want := ""
	switch runtime.GOOS {
	case "windows":
		want = "windows"
	case "linux":
		want = "linux"
	case "darwin":
		want = "macos"
	}
	if got != want {
		t.Fatalf("DefaultDebugDevice() = %q，預期 %q", got, want)
	}
}

// TestStartBackendDebugFlow 驗證後端除錯窗口啟動/單例/停止。
func TestStartBackendDebugFlow(t *testing.T) {
	fake := newFakeTermRunner()
	a := newTestAppWithTerm(t, fake)
	root := fixtureBackendProject(t)
	if res := a.OpenProject(root); !res.OK {
		t.Fatalf("OpenProject 失敗：%v", res.Err)
	}
	exe := createBackendDebugExe(t, a)
	proj := a.Project()

	res := a.StartBackendDebug()
	if !res.OK {
		t.Fatalf("StartBackendDebug 失敗：%v", res.Err)
	}
	specs := waitFakeSpecs(t, fake, 1, 5*time.Second)
	if len(specs) != 1 {
		t.Fatalf("應啟動 1 個終端窗口，實際 %d", len(specs))
	}
	spec := specs[0]
	if spec.Kind != termService {
		t.Fatalf("後端應為 service 窗口，實際 kind=%d", spec.Kind)
	}
	cmd := spec.Commands[0]
	if cmd.Dir != proj.Backend.BuildDir {
		t.Fatalf("cwd 應為 build 目錄：%q", cmd.Dir)
	}
	if cmd.Path != exe {
		t.Fatalf("可執行檔不正確：%q，預期 %q", cmd.Path, exe)
	}
	status := a.Services()
	if !status.BackendRunning || status.Backend.ID != res.JobID {
		t.Fatalf("Services 狀態不正確：%+v", status)
	}
	// 單例：重複啟動應被拒絕。
	if again := a.StartBackendDebug(); again.OK || again.Err == nil || again.Err.Code != ErrBusy {
		t.Fatalf("重複啟動應回傳 ErrBusy：%+v", again)
	}
	// 停止。
	if stop := a.StopBackendDebug(); !stop.OK {
		t.Fatalf("StopBackendDebug 失敗：%v", stop.Err)
	}
	if status := a.Services(); status.BackendRunning {
		t.Fatalf("停止後不應仍在執行：%+v", status)
	}
	stopped := fake.StoppedIDs()
	if len(stopped) == 0 || !strings.HasPrefix(stopped[0], res.JobID) {
		t.Fatalf("應停止對應窗口任務：%v", stopped)
	}
}

// TestStartBackendDebugMissingExe 驗證未構建時的明確錯誤。
func TestStartBackendDebugMissingExe(t *testing.T) {
	a := newTestAppWithTerm(t, newFakeTermRunner())
	root := fixtureBackendProject(t)
	if res := a.OpenProject(root); !res.OK {
		t.Fatalf("OpenProject 失敗：%v", res.Err)
	}
	res := a.StartBackendDebug()
	if res.OK || res.Err == nil || res.Err.Code != ErrPreflight {
		t.Fatalf("缺少產物應回傳 ErrPreflight：%+v", res)
	}
	if !strings.Contains(res.Err.Detail, "快速構建") {
		t.Fatalf("錯誤應提示先構建：%q", res.Err.Detail)
	}
	if res := a.StopBackendDebug(); !res.OK {
		// T49：停止未啟動的服務改為幂等成功（不再回報「未找到對應進程」）。
		t.Fatalf("未啟動時停止應幂等成功：%+v", res.Err)
	}
}

// TestStartFrontendDebugValidation 驗證裝置預設與額外參數安全檢查。
func TestStartFrontendDebugValidation(t *testing.T) {
	fake := newFakeTermRunner()
	a := newTestAppWithTerm(t, fake)
	root := fixtureFrontendProject(t)
	if res := a.OpenProject(root); !res.OK {
		t.Fatalf("OpenProject 失敗：%v", res.Err)
	}
	a.mu.RLock()
	toolsFlutterFound := a.tools.Flutter.Found
	a.mu.RUnlock()
	if !toolsFlutterFound {
		t.Skip("環境沒有 flutter，跳過前端除錯啟動測試")
	}
	// 不安全參數應被拒絕。
	for _, bad := range []string{"a&b", "x|y", "a<b", `a"b`, "a%PATH%", "line\nbreak"} {
		res := a.StartFrontendDebug("windows", []string{bad})
		if res.OK || res.Err == nil || res.Err.Code != ErrPreflight {
			t.Fatalf("不安全參數 %q 應回傳 ErrPreflight：%+v", bad, res)
		}
	}
	// device 為空時使用平台預設。
	res := a.StartFrontendDebug("", []string{"--dart-define=FOO=1"})
	if !res.OK {
		t.Fatalf("StartFrontendDebug 失敗：%v", res.Err)
	}
	specs := waitFakeSpecs(t, fake, 1, 5*time.Second)
	if len(specs) != 1 {
		t.Fatalf("應啟動 1 個窗口：%d", len(specs))
	}
	spec := specs[0]
	if spec.Kind != termInteractive {
		t.Fatalf("前端除錯應為 interactive 窗口：kind=%d", spec.Kind)
	}
	joined := strings.Join(spec.Commands[0].Args, "\x00")
	if !strings.Contains(joined, "--no-version-check\x00run") {
		t.Fatalf("args 應在 run 前傳入 --no-version-check，避免更新檢查卡住：%v", spec.Commands[0].Args)
	}
	if !strings.Contains(joined, "-d\x00"+a.DefaultDebugDevice()) {
		t.Fatalf("args 應含預設裝置：%v", spec.Commands[0].Args)
	}
	if !strings.Contains(joined, "--dart-define=FOO=1") {
		t.Fatalf("args 應保留額外參數：%v", spec.Commands[0].Args)
	}
	proj := a.Project()
	if spec.Commands[0].Dir != proj.Frontend.Root {
		t.Fatalf("cwd 應為 frontend 根目錄：%q", spec.Commands[0].Dir)
	}
	if status := a.Services(); !status.FrontendRunning {
		t.Fatalf("Services 應顯示前端執行中：%+v", status)
	}
	if stop := a.StopFrontendDebug(); !stop.OK {
		t.Fatalf("StopFrontendDebug 失敗：%v", stop.Err)
	}
}

// TestStartAllDebugChain 驗證一鍵啟動順序：構建窗口 → 後端 → 前端。
func TestStartAllDebugChain(t *testing.T) {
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
		t.Skip("環境沒有 flutter，跳過一鍵啟動測試")
	}

	res := a.StartAllDebug("")
	if !res.OK {
		t.Fatalf("StartAllDebug 失敗：%v", res.Err)
	}
	// 背景鏈：等 3 個窗口出現（build/backend/frontend）。
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		if len(fake.StartedSpecs()) >= 3 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	specs := waitFakeSpecs(t, fake, 3, 15*time.Second)
	if len(specs) < 3 {
		t.Fatalf("一鍵啟動未依序開啟 3 個窗口：%s", describeSpecs(specs))
	}
	// 不依賴 StartedSpecs 的記錄順序（backend/frontend 的開窗 goroutine 在
	// Linux 上可能交錯）：按 Kind 找出各窗口，再用 Job ID 遞增序驗證語意順序
	// 「構建 → 後端 → 前端」。
	buildPos, buildSpec, ok := findSpecByKind(specs, termOneShot)
	if !ok {
		t.Fatalf("找不到快速構建窗口：%s", describeSpecs(specs))
	}
	_, _, backendOK := findSpecByKind(specs, termService)
	_, _, frontendOK := findSpecByKind(specs, termInteractive)
	if !backendOK || !frontendOK {
		t.Fatalf("找不到後端或前端窗口：%s", describeSpecs(specs))
	}
	if path := buildSpec.Commands[0].Path; path != "go" && filepath.Base(path) != "go.exe" {
		t.Fatalf("構建窗口應執行 Go 命令：%+v", buildSpec.Commands[0])
	}
	// 構建窗口必須先於兩個服務窗口開啟（runStartAllDebug 等構建成功才啟服務）。
	backendPos, _, _ := findSpecByKind(specs, termService)
	frontendPos, _, _ := findSpecByKind(specs, termInteractive)
	if buildPos > backendPos || buildPos > frontendPos {
		t.Fatalf("構建窗口應先於服務窗口：build=%d backend=%d frontend=%d", buildPos, backendPos, frontendPos)
	}
	status := a.Services()
	if !status.BackendRunning || !status.FrontendRunning {
		t.Fatalf("一鍵啟動後兩服務應在執行：%+v", status)
	}
	// 語意順序：後端 Job 先於前端 Job 建立（一鍵鏈固定先啟後端）。
	backendSeq := jobSequence(status.Backend.ID)
	frontendSeq := jobSequence(status.Frontend.ID)
	if backendSeq <= 0 || frontendSeq <= 0 || backendSeq >= frontendSeq {
		t.Fatalf("Job 建立順序應為後端先於前端：backend=%q(%d) frontend=%q(%d)",
			status.Backend.ID, backendSeq, status.Frontend.ID, frontendSeq)
	}
	// 執行中再次一鍵啟動應被拒絕。
	if again := a.StartAllDebug(""); again.OK || again.Err == nil || again.Err.Code != ErrBusy {
		t.Fatalf("服務執行中應拒絕一鍵啟動：%+v", again)
	}
	// 全部停止：先前端再後端。
	if stop := a.StopAllDebug(); !stop.OK {
		t.Fatalf("StopAllDebug 失敗：%v", stop.Err)
	}
	if status := a.Services(); status.BackendRunning || status.FrontendRunning {
		t.Fatalf("StopAllDebug 後不應有服務執行：%+v", status)
	}
	stopped := fake.StoppedIDs()
	if len(stopped) < 2 {
		t.Fatalf("應停止兩個服務：%v", stopped)
	}
	if !strings.Contains(stopped[0], kindFrontendDebugIDHint) {
		t.Fatalf("應先停前端：%v", stopped)
	}
}

// kindFrontendDebugIDHint 用於判斷停止順序（Job ID 含 kind 前綴）。
const kindFrontendDebugIDHint = "frontend-debug"

// findSpecByKind 依 Kind 找出第一個符合的窗口 spec，回傳索引、spec 與是否找到。
func findSpecByKind(specs []termSpec, kind termKind) (int, termSpec, bool) {
	for i, spec := range specs {
		if spec.Kind == kind {
			return i, spec, true
		}
	}
	return -1, termSpec{}, false
}

// jobSequence 解析 Job ID 結尾的遞增序號（`<kind>-<時間>-<序號>`）。
func jobSequence(id string) int {
	idx := strings.LastIndex(id, "-")
	if idx < 0 || idx == len(id)-1 {
		return 0
	}
	seq := 0
	for _, r := range id[idx+1:] {
		if r < '0' || r > '9' {
			return 0
		}
		seq = seq*10 + int(r-'0')
	}
	return seq
}

// TestStartAllDebugAbortsOnBuildFailure 驗證快速構建失敗時不啟動任何服務。
func TestStartAllDebugAbortsOnBuildFailure(t *testing.T) {
	fake := newFakeTermRunner()
	fake.SetWaitHook(fakeFailWait(0, 1))
	a := newTestAppWithTerm(t, fake)
	root := fixtureFullProject(t)
	if res := a.OpenProject(root); !res.OK {
		t.Fatalf("OpenProject 失敗：%v", res.Err)
	}
	createBackendDebugExe(t, a)

	res := a.StartAllDebug("")
	if !res.OK {
		t.Fatalf("StartAllDebug 應先回傳已排入的構建 Job：%v", res.Err)
	}
	// 等構建 Job 失敗並確認沒有服務啟動。
	time.Sleep(500 * time.Millisecond)
	status := a.Services()
	if status.BackendRunning || status.FrontendRunning {
		t.Fatalf("構建失敗後不應啟動服務：%+v", status)
	}
	if specs := fake.StartedSpecs(); len(specs) != 1 {
		t.Fatalf("構建失敗後不應開啟其它窗口：%s", describeSpecs(specs))
	}
}

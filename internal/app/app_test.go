package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kagurazakayashi/gf-build-all/internal/build"
	"github.com/kagurazakayashi/gf-build-all/internal/env"
	"github.com/kagurazakayashi/gf-build-all/internal/project"
	"github.com/kagurazakayashi/gf-build-all/internal/runner"
)

// newTestApp 建立使用臨時目錄的 headless App。
func newTestApp(t *testing.T) *App {
	t.Helper()
	dir := t.TempDir()
	a, err := New(Options{
		ConfigPath: filepath.Join(dir, "config.json"),
		LogDir:     filepath.Join(dir, "logs"),
		Headless:   true,
		Lang:       "zh-Hans",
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

// TestOptionsStorePreferences 驗證偏好預設值、保存與重新載入。
func TestOptionsStorePreferences(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "options.json")

	store := newOptionsStore(path)
	prefs := store.preferences()
	if prefs.RecentLimit != 10 || !prefs.ConfirmOnExit || !prefs.DefaultAutoScroll {
		t.Fatalf("預設偏好不正確：%+v", prefs)
	}

	prefs.RecentLimit = 20
	prefs.ExtraPath = []string{"/opt/bin"}
	prefs.ExtraEnv = []string{"PORT=8080"}
	if err := store.PutPreferences(prefs); err != nil {
		t.Fatalf("保存偏好失敗：%v", err)
	}

	reloaded := newOptionsStore(path)
	got := reloaded.preferences()
	if got.RecentLimit != 20 || len(got.ExtraPath) != 1 || got.ExtraPath[0] != "/opt/bin" {
		t.Fatalf("重新載入偏好不正確：%+v", got)
	}
	if len(got.ExtraEnv) != 1 || got.ExtraEnv[0] != "PORT=8080" {
		t.Fatalf("重新載入環境變數不正確：%+v", got.ExtraEnv)
	}
}

// TestOptionsStoreProjectRoundTrip 驗證專案參數存取。
func TestOptionsStoreProjectRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "options.json")
	store := newOptionsStore(path)

	root := filepath.Join(dir, "proj")
	po := ProjectOptions{
		Backend:  BackendOptions{Targets: "windows/amd64", Jobs: 4, Analyze: true, Tags: "a,b"},
		Frontend: FrontendOptions{Targets: []string{"web", "windows"}, L10n: true, BaseHref: "/"},
		Run:      RunOptions{Args: "--config x.yaml"},
	}
	if err := store.Put(root, po); err != nil {
		t.Fatalf("保存專案參數失敗：%v", err)
	}

	reloaded := newOptionsStore(path)
	got := reloaded.Get(root)
	if got.Backend.Targets != "windows/amd64" || got.Backend.Jobs != 4 || !got.Backend.Analyze {
		t.Fatalf("後端參數不一致：%+v", got.Backend)
	}
	if len(got.Frontend.Targets) != 2 || got.Frontend.Targets[0] != "web" {
		t.Fatalf("前端參數不一致：%+v", got.Frontend)
	}
	if got.Run.Args != "--config x.yaml" {
		t.Fatalf("運行參數不一致：%+v", got.Run)
	}
	// 不存在的專案回傳零值。
	if empty := reloaded.Get(filepath.Join(dir, "nope")); empty.Backend.Targets != "" {
		t.Fatalf("不存在專案應回傳零值：%+v", empty)
	}
}

// TestNormalizeOptionsKey 驗證專案鍵歸一化（Windows 需小寫與斜線）。
func TestNormalizeOptionsKey(t *testing.T) {
	key := normalizeOptionsKey(filepath.Join(".", "sub", "proj"))
	if key == "" {
		t.Fatal("歸一化鍵不可為空")
	}
	if runtime.GOOS == "windows" {
		if key != strings.ToLower(key) {
			t.Fatalf("Windows 鍵應為小寫：%s", key)
		}
		if strings.Contains(key, "\\") {
			t.Fatalf("鍵應使用斜線：%s", key)
		}
	}
	if normalizeOptionsKey("  ") != "" {
		t.Fatal("空白路徑應回傳空鍵")
	}
}

// TestBusPublishSubscribe 驗證事件順序與取消訂閱。
func TestBusPublishSubscribe(t *testing.T) {
	bus := newBus()
	defer bus.Close()

	var (
		mu       sync.Mutex
		received []EventType
	)
	done := make(chan struct{})
	cancel := bus.Subscribe(func(ev Event) {
		mu.Lock()
		received = append(received, ev.Type)
		mu.Unlock()
		select {
		case <-done:
		default:
			close(done)
		}
	})
	bus.Publish(Event{Type: EvJobStarted})
	bus.Publish(Event{Type: EvProject})
	bus.Publish(Event{Type: EvJobDone})

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("等待事件逾時")
	}
	// 等待分派 goroutine 處理餘下事件。
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		n := len(received)
		mu.Unlock()
		if n >= 3 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	mu.Lock()
	got := append([]EventType(nil), received...)
	mu.Unlock()
	if len(got) < 3 {
		t.Fatalf("收到事件不足：%v", got)
	}
	if got[0] != EvJobStarted || got[1] != EvProject || got[2] != EvJobDone {
		t.Fatalf("事件順序不正確：%v", got)
	}
}

// TestBuildHealthProblems 驗證自檢問題彙整。
func TestBuildHealthProblems(t *testing.T) {
	tools := env.Tools{
		Go:   env.Tool{Name: "go", Found: true, Version: "1.27.4"},
		Dart: env.Tool{Name: "dart"},
	}
	problems := buildHealthProblems(healthInput{
		ConfigErr:     os.ErrInvalid,
		ActiveMissing: true,
		ActivePath:    "P:/missing",
		Tools:         &tools,
		ToolsChecked:  true,
		Dirs:          DirInfo{LogDir: "/tmp/logs", FallbackWhy: "不可寫"},
	})
	if len(problems) < 3 {
		t.Fatalf("問題數量不足：%+v", problems)
	}
	foundMissingTool := false
	for _, p := range problems {
		if p.Key == "settings.tools.notFoundHelp" && p.Detail == "dart" {
			foundMissingTool = true
		}
	}
	if !foundMissingTool {
		t.Fatalf("缺少 dart 工具鏈警告：%+v", problems)
	}
}

// TestSplitRunnerID 驗證 runner 條目 ID 解析。
func TestSplitRunnerID(t *testing.T) {
	cases := []struct {
		id     string
		job    string
		step   int
		wantOK bool
	}{
		{"backend-quick-1-2#0", "backend-quick-1-2", 0, true},
		{"frontend-1#12", "frontend-1", 12, true},
		{"no-separator", "", -1, false},
		{"#3", "", -1, false},
		{"job#", "", -1, false},
		{"job#x", "", -1, false},
	}
	for _, tc := range cases {
		job, step, ok := splitRunnerID(tc.id)
		if ok != tc.wantOK || job != tc.job || step != tc.step {
			t.Errorf("splitRunnerID(%q)=(%q,%d,%v)，預期 (%q,%d,%v)", tc.id, job, step, ok, tc.job, tc.step, tc.wantOK)
		}
	}
}

// TestRunnerKindMapping 驗證 build.CmdKind → runner.Kind 映射。
func TestRunnerKindMapping(t *testing.T) {
	cases := map[build.CmdKind]runner.Kind{
		"":                   runner.KindOneShot,
		build.CmdOneShot:     runner.KindOneShot,
		build.CmdService:     runner.KindService,
		build.CmdInteractive: runner.KindInteractive,
	}
	for in, want := range cases {
		if got := runnerKind(in); got != want {
			t.Errorf("runnerKind(%q)=%v，預期 %v", in, got, want)
		}
	}
}

// TestFormatLogLine 驗證落盤行格式（含 step 前綴與 ANSI 剝離）。
func TestFormatLogLine(t *testing.T) {
	at := time.Date(2026, 12, 1, 16, 0, 0, 0, time.Local)
	line := formatLogLine(at, runner.StreamStdout, 2, "\x1b[31m紅字\x1b[0m")
	if !strings.Contains(line, "[step 3]") {
		t.Fatalf("缺少 step 前綴：%s", line)
	}
	if strings.Contains(line, "\x1b") {
		t.Fatalf("ANSI 未被剝離：%q", line)
	}
	if !strings.HasSuffix(line, "紅字") {
		t.Fatalf("文字內容不正確：%q", line)
	}
	jobLine := formatLogLine(at, runner.StreamSystem, -1, "系統")
	if !strings.Contains(jobLine, "[job]") {
		t.Fatalf("缺少 job 前綴：%s", jobLine)
	}
}

// TestScriptRisk 驗證危險腳本判定。
func TestScriptRisk(t *testing.T) {
	dir := t.TempDir()
	dangerous := filepath.Join(dir, "danger.bat")
	if err := os.WriteFile(dangerous, []byte("@echo off\r\ngit reset --hard HEAD\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if risk, reason := ScriptRisk(project.Script{Path: dangerous}); !risk || reason != "reset --hard" {
		t.Fatalf("未檢出危險腳本：risk=%v reason=%q", risk, reason)
	}
	safe := filepath.Join(dir, "safe.bat")
	if err := os.WriteFile(safe, []byte("@echo off\r\ngo build ./...\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if risk, reason := ScriptRisk(project.Script{Path: safe}); risk {
		t.Fatalf("誤判安全腳本：%q", reason)
	}
	if risk, _ := ScriptRisk(project.Script{Path: filepath.Join(dir, "missing.bat")}); risk {
		t.Fatal("不存在的腳本不應判定為危險")
	}
}

// TestSetLanguageThemeAndPreferences 驗證偏好類動作方法。
func TestSetLanguageThemeAndPreferences(t *testing.T) {
	a := newTestApp(t)

	if res := a.SetLanguage("en"); !res.Succeeded() {
		t.Fatalf("SetLanguage 失敗：%v", res.Err)
	}
	if a.Lang() != "en" {
		t.Fatalf("語言未切換：%v", a.Lang())
	}
	if res := a.SetTheme("bad-mode"); res.Succeeded() {
		t.Fatal("非法主題應失敗")
	}
	if res := a.SetTheme("dark"); !res.Succeeded() {
		t.Fatalf("SetTheme 失敗：%v", res.Err)
	}
	snap := a.Snapshot()
	if snap.Theme != "dark" || snap.Lang != "en" {
		t.Fatalf("快照未反映偏好：%+v", snap)
	}

	prefs := a.Preferences()
	prefs.TabLimit = 12
	if res := a.SavePreferences(prefs); !res.Succeeded() {
		t.Fatalf("SavePreferences 失敗：%v", res.Err)
	}
	if a.Preferences().TabLimit != 12 {
		t.Fatal("偏好未更新")
	}

	if res := a.SetLimits(5000, false); !res.Succeeded() {
		t.Fatalf("SetLimits 失敗：%v", res.Err)
	}
	if res := a.SetInstallTarget("build/GFBuildAll.exe"); !res.Succeeded() {
		t.Fatalf("SetInstallTarget 失敗：%v", res.Err)
	}
	cfg := a.Config()
	if cfg.Limits.LogLines != 5000 || cfg.Limits.KeepLogFiles {
		t.Fatalf("限制未更新：%+v", cfg.Limits)
	}
	if cfg.InstallTarget != "build/GFBuildAll.exe" {
		t.Fatalf("安裝目標未更新：%q", cfg.InstallTarget)
	}
}

// TestNoProjectActions 驗證未開啟專案時動作方法回傳結構化錯誤。
func TestNoProjectActions(t *testing.T) {
	a := newTestApp(t)
	res := a.QuickBuild(build.BackendQuickOptions{})
	if res.Succeeded() || res.Err == nil || res.Err.Code != ErrNoProject {
		t.Fatalf("未開啟專案應回傳 ErrNoProject：%+v", res)
	}
	res = a.SyncAssets()
	if res.Succeeded() || res.Err == nil || res.Err.Code != ErrNoProject {
		t.Fatalf("SyncAssets 應回傳 ErrNoProject：%+v", res)
	}
	res = a.RunBackend(RunBackendOptions{})
	if res.Succeeded() || res.Err == nil || res.Err.Code != ErrNoProject {
		t.Fatalf("RunBackend 應回傳 ErrNoProject：%+v", res)
	}
	if res := a.StopJob(""); res.Succeeded() || res.Err == nil || res.Err.Code != ErrNotFound {
		t.Fatalf("StopJob 空 ID 應回傳 ErrNotFound：%+v", res)
	}
}

// TestOpenProjectDetectAndRemove 驗證專案開啟與最近專案移除。
func TestOpenProjectDetectAndRemove(t *testing.T) {
	a := newTestApp(t)
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/demo\n\ngo 1.25\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "build.bat"), []byte("@echo off\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	res := a.OpenProject(root)
	if !res.Succeeded() {
		t.Fatalf("OpenProject 失敗：%+v", res.Err)
	}
	proj := a.Project()
	if proj == nil || proj.Backend == nil {
		t.Fatalf("專案探測結果不正確：%+v", proj)
	}
	if proj.Backend.Module != "example.com/demo" {
		t.Fatalf("module 不正確：%q", proj.Backend.Module)
	}
	if len(proj.Scripts) != 1 {
		t.Fatalf("腳本掃描數量不正確：%+v", proj.Scripts)
	}
	cfg := a.Config()
	if len(cfg.Projects) != 1 {
		t.Fatalf("最近專案未寫入：%+v", cfg.Projects)
	}

	if res := a.RemoveRecent(root); !res.Succeeded() {
		t.Fatalf("RemoveRecent 失敗：%v", res.Err)
	}
	if got := a.Config(); len(got.Projects) != 0 {
		t.Fatalf("最近專案未移除：%+v", got.Projects)
	}
	// 再次移除同一筆應回傳 ErrNotFound。
	if res := a.RemoveRecent(root); res.Succeeded() || res.Err.Code != ErrNotFound {
		t.Fatalf("重複移除應回傳 ErrNotFound：%+v", res)
	}
}

// TestRunSelfTestReport 驗證 --selftest 報告可產生且可序列化。
func TestRunSelfTestReport(t *testing.T) {
	dir := t.TempDir()
	report, err := RunSelfTest(Options{
		ConfigPath: filepath.Join(dir, "config.json"),
		LogDir:     filepath.Join(dir, "logs"),
		Lang:       "zh-Hans",
	}, BuildInfo{AppName: "GF Build All", Version: "1.0.0"}, "")
	if err != nil {
		t.Fatalf("RunSelfTest 失敗：%v", err)
	}
	if report.Version != "1.0.0" || report.App != "GF Build All" {
		t.Fatalf("版本資訊不正確：%+v", report)
	}
	if report.ConfigPath == "" || report.OptionsPath == "" || report.DirInfo.LogDir == "" {
		t.Fatalf("路徑資訊缺失：%+v", report)
	}
	if !report.Headless || !report.ToolsChecked {
		t.Fatalf("headless/工具鏈標記不正確：%+v", report)
	}
	if len(report.Tools) == 0 {
		t.Fatalf("工具鏈結果為空")
	}
	data, err := json.Marshal(report)
	if err != nil {
		t.Fatalf("JSON 序列化失敗：%v", err)
	}
	if !strings.Contains(string(data), "\"os\"") {
		t.Fatalf("JSON 缺少 os 欄位：%s", data)
	}
	if report.Health == nil {
		t.Fatal("健康問題清單不應為 nil（應為空切片以輸出 []）")
	}
}

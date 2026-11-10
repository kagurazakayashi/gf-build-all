// 命令 gf-build-all 是「GF Build All」應用程式入口。
//
// 責任（docs/architecture.md §6.1）：
//   - 解析命令列旗標（--version / --project / --selftest / --debug-log）；
//   - 以 app.New 建立無 UI 依賴的門面；
//   - 註冊頁面工廠、建立 Fyne 外殼（internal/ui）與控制台檢視；
//   - 進入 Fyne 事件迴圈，結束後依序釋放 app 資源。
//
// --selftest 是無視窗模式：不初始化 Fyne，只輸出 JSON 自檢報告後退出，
// 供 CI 與 Linux 冒煙測試使用（退出碼 0；初始化失敗時 1）。
//
// 建置（Windows，cgo + gcc）：
//
//	CGO_ENABLED=1 CC=gcc PATH 前置 MSYS2 mingw64\bin \
//	  go build -ldflags "-H windowsgui -s -w -X main.Version=1.0.0" -o bin/GFBuildAll.exe .
//
// 開發用構建保留控制台：go build -o bin/gf-build-all-dev.exe .
package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"

	"github.com/kagurazakayashi/gf-build-all/internal/app"
	"github.com/kagurazakayashi/gf-build-all/internal/ui"
	"github.com/kagurazakayashi/gf-build-all/internal/ui/console"
)

// 版本資訊變數；由 -ldflags -X 覆寫（見檔頭建置說明）。
var (
	// Version 是應用版本號（預設 1.0.0）。
	Version = "1.0.0"
	// Commit 是 Git commit（可空）。
	Commit = ""
	// BuildTime 是構建時間（可空）。
	BuildTime = ""
)

// licenseText 是編進二進位的授權全文（Mulan PSL v2），供關於頁「查看許可」顯示。
//
//go:embed LICENSE
var licenseText string

// appName 是應用顯示名（不翻譯）。
const appName = "GF Build All"

// main 是程式入口。
func main() {
	var (
		showVersion = flag.Bool("version", false, "顯示版本資訊後退出")
		projectDir  = flag.String("project", "", "啟動時開啟的專案目錄")
		selfTest    = flag.Bool("selftest", false, "無視窗自檢並輸出 JSON 後退出（CI/Linux 冒煙）")
		selfTestOut = flag.String("selftest-out", "", "自檢 JSON 原子寫入的檔案路徑（與 --selftest 同用）")
		debugLog    = flag.Bool("debug-log", false, "將應用事件寫入日誌目錄的 debug 檔（除錯用）")
	)
	flag.Parse()
	buildInfo := app.BuildInfo{
		AppName:   appName,
		Version:   Version,
		Commit:    Commit,
		BuildTime: BuildTime,
	}

	if *showVersion {
		printVersion(buildInfo)
		return
	}

	appOpts := app.Options{
		Headless: *selfTest,
		Build:    buildInfo,
	}
	if dir := flag.Arg(0); dir != "" && *projectDir == "" {
		*projectDir = dir
	}

	if *selfTest {
		os.Exit(runSelfTest(appOpts, buildInfo, *projectDir, *selfTestOut))
	}

	if code := runGUI(appOpts, *projectDir, *debugLog); code != 0 {
		os.Exit(code)
	}
}

// printVersion 印出版本與構建資訊（--version）。
func printVersion(info app.BuildInfo) {
	fmt.Printf("%s %s\n", info.AppName, info.Version)
	if info.Commit != "" {
		fmt.Printf("commit: %s\n", info.Commit)
	}
	if info.BuildTime != "" {
		fmt.Printf("buildTime: %s\n", info.BuildTime)
	}
}

// runSelfTest 執行無視窗自檢並輸出 JSON；回傳退出碼。
//
// outPath 非空時，同一份 JSON 會以「臨時檔 + rename」原子寫入該檔案
// （Windows GUI 子系統 exe 的 stdout 無法被擷取，CI 以檔案為準）。
func runSelfTest(opts app.Options, info app.BuildInfo, projectDir, outPath string) int {
	report, runErr := app.RunSelfTest(opts, info, projectDir)
	if runErr != nil {
		// 即使初始化失敗，也輸出可診斷的 JSON，方便 CI 判斷原因。
		report.Error = runErr.Error()
	}
	code := 0
	if runErr != nil {
		code = 1
	}
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		fmt.Fprintf(os.Stderr, "序列化自檢報告失敗：%v\n", err)
		return 1
	}
	data = append(data, '\n')

	if strings.TrimSpace(outPath) != "" {
		if err := writeFileAtomic(outPath, data, 0o600); err != nil {
			fmt.Fprintf(os.Stderr, "寫入自檢報告失敗：%v\n", err)
			return 1
		}
		return code
	}
	if runErr != nil {
		fmt.Fprintln(os.Stderr, string(data))
		return code
	}
	fmt.Print(string(data))
	return code
}

// writeFileAtomic 以「同目錄臨時檔 + rename」原子寫入檔案。
//
// 父目錄不存在時自動建立（0700）；臨時檔與目標同目錄以保證 rename 原子性。
func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	dir := filepath.Dir(abs)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, filepath.Base(abs)+".tmp-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, abs); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}

// runGUI 建立並執行 GUI；回傳退出碼。
func runGUI(opts app.Options, projectDir string, debugLog bool) int {
	a, err := app.New(opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "初始化失敗：%v\n", err)
		return 1
	}
	// 確保任何返回路徑都釋放背景資源（Shutdown 幂等）。
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = a.Shutdown(ctx)
	}()

	if debugLog {
		startDebugLog(a)
	}

	if projectDir != "" {
		if res := a.OpenProject(projectDir); !res.Succeeded() {
			fmt.Fprintf(os.Stderr, "開啟專案失敗：%s\n", a.ErrorText(res.Err))
		}
	}

	u, err := ui.New(a, pageFactories(a), ui.WithVersion(Version))
	if err != nil {
		fmt.Fprintf(os.Stderr, "建立視窗外殼失敗：%v\n", err)
		return 1
	}

	// 底部控制台檢視（資料來源為 app 的 Job 日誌）。
	view := console.New(console.Options{
		Bundle:   a.Bundle(),
		Lang:     a.Lang(),
		Variant:  theme.VariantLight,
		Source:   &consoleSource{app: a},
		MaxLines: consoleMaxLines(a),
	})
	view.SetAutoScroll(a.Preferences().DefaultAutoScroll)
	u.SetConsoleView(view)
	view.SetWindow(u.Window())
	if screen := fyne.CurrentApp(); screen != nil && screen.Settings() != nil {
		view.SetVariant(screen.Settings().ThemeVariant())
	}

	u.Run()
	return 0
}

// consoleMaxLines 回傳控制台記憶體行數上限。
func consoleMaxLines(a *app.App) int {
	cfg := a.Config()
	if cfg != nil && cfg.Limits.LogLines > 0 {
		return cfg.Limits.LogLines
	}
	return 20000
}

// startDebugLog 訂閱應用事件並寫入 debug 日誌檔（--debug-log）。
func startDebugLog(a *app.App) {
	dir := a.DirInfo().LogDir
	if dir == "" {
		return
	}
	path := filepath.Join(dir, "debug-"+time.Now().Format("20060102-150405")+".log")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	var mu sync.Mutex
	a.Bus().Subscribe(func(ev app.Event) {
		line := string(ev.Type)
		if ev.Job != nil {
			line += fmt.Sprintf("\tjob=%s\tstate=%s", ev.Job.ID, ev.Job.State)
		}
		if ev.Problem != nil {
			line += fmt.Sprintf("\tproblem=%s", ev.Problem.Key)
		}
		mu.Lock()
		defer mu.Unlock()
		_, _ = fmt.Fprintf(f, "%s\t%s\n", time.Now().Format("2006-01-02T15:04:05.000"), line)
	})
}

// pageFactories 回傳一級頁面工廠清單（順序即左側導覽順序）。
//
// 控制台頁由 shell 以共用的 console 檢視建立；此處仍註冊一個空工廠以固定
// 導覽順序（New 為 nil 時 shell 使用內建控制台頁）。
//
// 操作面板 / 後端 / 前端三頁由 internal/ui 的 page_dashboard.go、
// page_backend.go、page_frontend.go 提供；其餘頁面由各自檔案提供。
func pageFactories(a *app.App) []ui.PageFactory {
	return []ui.PageFactory{
		{Key: "overview", TitleKey: "nav.overview", New: func(host ui.AppHost) fyne.CanvasObject {
			return ui.NewDashboardPage(appRefOf(host, a))
		}},
		{Key: "backend", TitleKey: "nav.backend", NeedsProject: true, New: func(host ui.AppHost) fyne.CanvasObject {
			return ui.NewBackendPage(appRefOf(host, a))
		}},
		{Key: "frontend", TitleKey: "nav.frontend", NeedsProject: true, New: func(host ui.AppHost) fyne.CanvasObject {
			return ui.NewFrontendPage(appRefOf(host, a))
		}},
		{Key: "scripts", TitleKey: "nav.scripts", NeedsProject: true, New: func(host ui.AppHost) fyne.CanvasObject {
			return ui.NewScriptsPage(appRefOf(host, a))
		}},
		{Key: "maintenance", TitleKey: "nav.maintenance", NeedsProject: true, New: func(host ui.AppHost) fyne.CanvasObject {
			return ui.NewMaintenancePage(appRefOf(host, a))
		}},
		{Key: "console", TitleKey: "nav.console"},
		{Key: "settings", TitleKey: "nav.settings", New: func(host ui.AppHost) fyne.CanvasObject {
			return ui.NewSettingsPage(appRefOf(host, a))
		}},
		{Key: "about", TitleKey: "nav.about", New: func(host ui.AppHost) fyne.CanvasObject {
			return ui.NewAboutPage(appRefOf(host, a),
				ui.WithAboutBuildInfo(Version, Commit, BuildTime),
				ui.WithAboutLicenseText(func() (string, error) { return licenseText, nil }),
			)
		}},
	}
}

// appRefOf 從 AppHost 取回 *app.App（main 以 *app.App 注入，必然成功）。
func appRefOf(host ui.AppHost, fallback *app.App) *app.App {
	if ref, ok := host.(*app.App); ok && ref != nil {
		return ref
	}
	return fallback
}

// consoleSource 把 app 的 Job 日誌轉接為 console.Source。
//
// 控制台顯示「最近一個執行中的 Job；若無則顯示最新結束的 Job」。切換 Job
// 時以 Seq 偏移量維持單調遞增，避免檢視層誤判為日誌被裁剪。
type consoleSource struct {
	app *app.App

	mu    sync.Mutex
	jobID string
	base  uint64
	last  uint64
}

// Poll 實作 console.Source。
func (s *consoleSource) Poll(afterSeq uint64, max int) (lines []console.Line, head, tail uint64, dropped int) {
	s.mu.Lock()
	defer s.mu.Unlock()

	// 選擇顯示中的 Job：優先最早開始的執行中 Job，否則最新結束的 Job。
	target := ""
	if active := s.app.ActiveJobs(); len(active) > 0 {
		target = active[0].ID
	} else if jobs := s.app.Jobs(); len(jobs) > 0 {
		target = jobs[0].ID
	}
	if target == "" {
		return nil, 0, 0, 0
	}
	if target != s.jobID {
		// 切換 Job：把新 Job 的 Seq 接續在已顯示的 Seq 之後。
		s.base = s.last
		s.jobID = target
	}
	local := uint64(0)
	if afterSeq > s.base {
		local = afterSeq - s.base
	}
	page := s.app.JobLogs(target, local, max)
	out := make([]console.Line, 0, len(page.Lines))
	for _, line := range page.Lines {
		out = append(out, console.Line{
			Seq:    s.base + line.Seq,
			Stream: console.Stream(line.Stream),
			Text:   line.Text,
			Time:   line.Time,
		})
	}
	if len(out) > 0 {
		s.last = out[len(out)-1].Seq
	}
	head, tail = s.base+page.HeadSeq, s.base+page.TailSeq
	dropped = int(page.Dropped)
	return out, head, tail, dropped
}

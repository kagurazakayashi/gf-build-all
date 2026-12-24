// 命令 gf-build-all 是「GF Build All」應用程式入口。
//
// 責任（docs/architecture.md §6.1）：
//   - 解析命令列旗標（--version / --project / --selftest / --selftest-out / --debug-log）；
//   - 以 app.New 建立無 UI 依賴的門面，並注入外部終端窗口管理器（internal/termrun）；
//   - 註冊六個頁面、建立 Fyne 外殼（internal/ui）並進入事件迴圈；
//   - 視窗關閉時依序釋放 app 資源（停止全部外部窗口任務 → Shutdown）。
//
// v2 變更：移除了內建控制台（console）與腳本頁；所有構建/執行/除錯都在
// 獨立可見終端窗口中進行，app 只負責編排與狀態。
//
// --selftest 是無視窗模式：不初始化 Fyne，只輸出 JSON 自檢報告後退出，
// 供 CI 與 Linux 冒煙測試使用（退出碼 0；初始化失敗時 1）。
//
// 建置（Windows，cgo + gcc）：
//
//	CGO_ENABLED=1 CC=gcc PATH 前置 MSYS2 mingw64\bin \
//	  go build -ldflags "-H windowsgui -s -w -X main.Version=1.1.0" -o bin/GFBuildAll.exe .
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

	"github.com/kagurazakayashi/gf-build-all/internal/app"
	"github.com/kagurazakayashi/gf-build-all/internal/termrun"
	"github.com/kagurazakayashi/gf-build-all/internal/ui"
)

// 版本資訊變數；由 -ldflags -X 覆寫（見檔頭建置說明）。
var (
	// Version 是應用版本號（預設 1.1.0）。
	Version = "1.1.0"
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
		repairKey   = flag.String("repair-key", "", "受限的 UAC 提權助手：修復指定 Evernight master.key 的擁有者與 ACL 後退出")
	)
	flag.Parse()

	// 僅由非管理員的修復流程透過 ShellExecuteW("runas") 呼叫；不建立視窗或任何
	// 網路/終端任務。目標形狀與大小由 app.RunKeyRepairHelper 再次驗證。
	if *repairKey != "" {
		os.Exit(app.RunKeyRepairHelper(*repairKey))
	}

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

	// 注入外部終端窗口管理器（v2：構建/執行/除錯都在獨立窗口）。
	if res := injectTermRunner(a); !res.Succeeded() {
		fmt.Fprintf(os.Stderr, "初始化終端窗口管理器失敗：%s\n", a.ErrorText(res.Err))
	}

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
	u.Run()
	return 0
}

// injectTermRunner 建立 internal/termrun 管理器並注入 app（v2）。
//
// 管理器負責在獨立可見終端窗口中執行構建/服務命令；若平台沒有可用終端
// （Linux 無 GUI 終端模擬器），JobManager 會自動降級為內建輸出捕獲。
func injectTermRunner(a *app.App) app.Result {
	if a == nil {
		return app.Result{OK: true}
	}
	manager := termrun.NewManager(termrun.Options{
		MarkerPoll:  80 * time.Millisecond,
		KeepScripts: true,
	})
	return a.SetTermrunManager(manager)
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
			line += fmt.Sprintf("\tjob=%s\tkind=%s\tstate=%s", ev.Job.ID, ev.Job.Kind, ev.Job.State)
			if ev.Job.Err != "" {
				line += "\terr=" + ev.Job.Err
			}
			if ev.Job.ScriptPath != "" {
				line += "\tscript=" + ev.Job.ScriptPath
			}
		}
		if ev.Service != nil {
			line += fmt.Sprintf("\tservice=%s\tstate=%s", ev.Service.ID, ev.Service.State)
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
// v2 頁面（6 頁）：操作面板 / 後端 / 前端 / 維護 / 設置 / 關於。
// 內建控制台與腳本頁已移除（建置與除錯改在獨立終端窗口中執行）。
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
		{Key: "maintenance", TitleKey: "nav.maintenance", NeedsProject: true, New: func(host ui.AppHost) fyne.CanvasObject {
			return ui.NewMaintenancePage(host)
		}},
		{Key: "settings", TitleKey: "nav.settings", New: func(host ui.AppHost) fyne.CanvasObject {
			return ui.NewSettingsPage(host)
		}},
		{Key: "about", TitleKey: "nav.about", New: func(host ui.AppHost) fyne.CanvasObject {
			return ui.NewAboutPage(host,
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

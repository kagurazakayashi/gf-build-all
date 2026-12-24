// Package env 偵測建置流程所需的開發工具鏈。
//
// Detect（與可取消的 DetectContext）會並行檢查 Go、Dart、Flutter、Git 以及
// 選用的 GCC、XZ、7-Zip 是否可用，並嘗試取得版本字串。每個工具都有獨立的
// 逾時（預設 8 秒），任何工具缺失或查詢失敗都不會 panic，而是記錄在對應的
// Tool.Err 中，方便介面顯示「缺什麼、為什麼」。
package env

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"
)

// commandTimeout 為單一工具探測的逾時時間（測試會暫時調小以驗證逾時機制）。
var commandTimeout = 8 * time.Second

// waitDelay 為程序被終止後，等待其輸出管線關閉的寬限時間。
var waitDelay = 3 * time.Second

// 工具名稱常數。
const (
	ToolNameGo       = "go"
	ToolNameDart     = "dart"
	ToolNameFlutter  = "flutter"
	ToolNameGit      = "git"
	ToolNameGCC      = "gcc"
	ToolNameXZ       = "xz"
	ToolNameSevenZip = "7z"
)

var (
	// goVersionPattern 比對 "go version go1.27.4 windows/amd64" 中的版本。
	goVersionPattern = regexp.MustCompile(`\bgo(\d+\.\d+(?:\.\d+)?[^\s]*)`)
	// dartVersionPattern 比對 "Dart SDK version: 3.9.2 (stable)" 中的版本。
	dartVersionPattern = regexp.MustCompile(`(?i)dart sdk version:\s*(\d[^\s]*)`)
	// gitVersionPattern 比對 "git version 2.51.0.windows.1" 中的版本。
	gitVersionPattern = regexp.MustCompile(`(?i)git version\s*(\d[^\s]*)`)
	// flutterVersionPattern 比對純文字輸出 "Flutter 3.24.5 • channel stable"。
	flutterVersionPattern = regexp.MustCompile(`(?i)flutter\s+(\d+\.\d+(?:\.\d+)?[0-9a-z.\-+]*)`)
	// gccVersionPattern 比對 "gcc.exe (Rev...) 16.2.0" 中的版本。
	gccVersionPattern = regexp.MustCompile(`(\d+\.\d+\.\d+)`)
	// xzVersionPattern 比對 "xz (XZ Utils) 5.4.4" 中的版本。
	xzVersionPattern = regexp.MustCompile(`(?i)xz \(xz utils\)\s*(\d[^\s]*)`)
	// sevenZipVersionPattern 比對 "7-Zip 24.09 (x64)" 中的版本。
	sevenZipVersionPattern = regexp.MustCompile(`(?i)7-zip\s+(\d+\.\d+)`)
)

// Tool 描述一個工具鏈的偵測結果。
//
// Found 只取決於是否找到可執行檔：Found 為 true 時 Path 一律有值；版本查詢
// 失敗不會把 Found 設為 false，而是把原因記錄在 Err（UI 可顯示「已安裝，
// 版本未知」）。Name 為固定工具名稱（例如 "7z"），Path 才是實際執行檔路徑。
type Tool struct {
	Name    string
	Path    string
	Version string
	Found   bool
	Err     string
}

// Tools 收集所有工具鏈的偵測結果。
//
// Go、Dart、Flutter、Git 為必要工具（Missing 只回報這四個）；GCC、XZ、
// SevenZip 為選用工具，供 cgo 建置與字型解壓等流程判斷使用。
type Tools struct {
	Go      Tool
	Dart    Tool
	Flutter Tool
	Git     Tool
	// ---- 以下為 v1 增量（純追加，不影響 v0 欄位）----
	GCC      Tool // C 編譯器（cgo 建置需要；Windows 可為 MSYS2 gcc）
	XZ       Tool // xz（字型解壓備援）
	SevenZip Tool // 7z / 7za / 7zg（字型解壓優先）
}

// Detect 偵測目前環境中的工具鏈，等同 DetectContext(context.Background())。
//
// 本函式不會回傳錯誤，也不會 panic：任何工具缺失或查詢失敗都記錄在對應的
// Tool 中。全部工具並行探測，單一工具最多等待 8 秒。
func Detect() Tools {
	return DetectContext(context.Background())
}

// DetectContext 與 Detect 相同，但可隨 ctx 取消。
//
// 各工具並行探測，每個工具再套用獨立的 8 秒逾時（由 ctx 衍伸），因此呼叫端
// 取消 ctx 時所有進行中的版本查詢都會結束。
func DetectContext(ctx context.Context) Tools {
	if ctx == nil {
		ctx = context.Background()
	}

	var (
		goTool, dartTool, flutterTool, gitTool Tool
		gccTool, xzTool, sevenZipTool          Tool
		wg                                     sync.WaitGroup
	)
	// 每個工具寫入各自獨立的變數，最後在 wg.Wait() 之後才讀取，無資料競爭。
	run := func(detect func(context.Context) Tool, assign func(Tool)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			toolCtx, cancel := context.WithTimeout(ctx, commandTimeout)
			defer cancel()
			assign(detect(toolCtx))
		}()
	}
	run(detectGo, func(t Tool) { goTool = t })
	run(detectDart, func(t Tool) { dartTool = t })
	run(detectFlutter, func(t Tool) { flutterTool = t })
	run(detectGit, func(t Tool) { gitTool = t })
	run(detectGCC, func(t Tool) { gccTool = t })
	run(detectXZ, func(t Tool) { xzTool = t })
	run(detectSevenZip, func(t Tool) { sevenZipTool = t })
	wg.Wait()

	return Tools{
		Go:       goTool,
		Dart:     dartTool,
		Flutter:  flutterTool,
		Git:      gitTool,
		GCC:      gccTool,
		XZ:       xzTool,
		SevenZip: sevenZipTool,
	}
}

// Missing 回傳必要工具（go、dart、flutter、git）中未找到的名稱清單。
//
// 順序固定為 go、dart、flutter、git；選用工具（GCC、XZ、SevenZip）不列入，
// 由 UI 依建置需求個別判斷。回傳值為空切片代表必要工具齊全。
func (t Tools) Missing() []string {
	missing := make([]string, 0, 4)
	checks := []struct {
		fallback string
		tool     Tool
	}{
		{ToolNameGo, t.Go},
		{ToolNameDart, t.Dart},
		{ToolNameFlutter, t.Flutter},
		{ToolNameGit, t.Git},
	}
	for _, check := range checks {
		if check.tool.Found {
			continue
		}
		name := check.tool.Name
		if name == "" {
			name = check.fallback
		}
		missing = append(missing, name)
	}
	return missing
}

// All 依固定順序（go、dart、flutter、git、gcc、xz、7z）回傳全部 Tool，
// 供 UI 以表格呈現。
func (t Tools) All() []Tool {
	return []Tool{t.Go, t.Dart, t.Flutter, t.Git, t.GCC, t.XZ, t.SevenZip}
}

// detectGo 偵測 Go。
func detectGo(ctx context.Context) Tool {
	return detectCLITool(ctx, ToolNameGo, []string{"version"}, parseGoVersion)
}

// detectDart 偵測 Dart。
func detectDart(ctx context.Context) Tool {
	return detectCLITool(ctx, ToolNameDart, []string{"--version"}, parseDartVersion)
}

// detectGit 偵測 Git。
func detectGit(ctx context.Context) Tool {
	return detectCLITool(ctx, ToolNameGit, []string{"--version"}, parseGitVersion)
}

// detectXZ 偵測 xz。
func detectXZ(ctx context.Context) Tool {
	return detectCLITool(ctx, ToolNameXZ, []string{"--version"}, parseXZVersion)
}

// detectFlutter 偵測 Flutter。
//
// 優先使用 `flutter --no-version-check --version --machine`（輸出 JSON，較穩定），
// 失敗時退回 `flutter --no-version-check --version`（解析人類可讀輸出）。
// 必須在子命令前加 --no-version-check：預設的更新檢查會執行 git fetch --tags，
// 在離線、SSH 認證或遠端倉庫異常時可能永久卡住，既讓工具鏈顯示「版本未知」，
// 也可能留下持有 Flutter 啟動鎖的孤兒行程，阻擋後續 flutter run。
// 若第一個指令已逾時則不再重試，確保單一工具的探測時間不超過逾時上限。
func detectFlutter(ctx context.Context) Tool {
	tool := Tool{Name: ToolNameFlutter}
	path, err := exec.LookPath(ToolNameFlutter)
	if err != nil {
		tool.Err = fmt.Sprintf("PATH 中找不到 %s 可執行檔", ToolNameFlutter)
		return tool
	}
	tool.Path = path
	tool.Found = true

	if output, err := runCommand(ctx, path, "--no-version-check", "--version", "--machine"); err == nil {
		if version := parseFlutterVersionJSON(output); version != "" {
			tool.Version = version
			return tool
		}
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		if errors.Is(ctxErr, context.DeadlineExceeded) {
			tool.Err = timeoutMessage(path, "--version --machine").Error()
		} else {
			tool.Err = fmt.Sprintf("探測 flutter 已取消：%v", ctxErr)
		}
		return tool
	}
	output, err := runCommand(ctx, path, "--no-version-check", "--version")
	if err != nil {
		tool.Err = err.Error()
		return tool
	}
	tool.Version = parseFlutterVersion(output)
	if tool.Version == "" {
		tool.Err = fmt.Sprintf("無法從 flutter 的輸出解析版本：%q", firstLine(output))
	}
	return tool
}

// detectGCC 偵測 C 編譯器（cgo 建置需要）。
//
// 探測順序：PATH 中的 gcc → `go env CC` 的絕對路徑 → Windows 上常見的
// MSYS2 mingw64 gcc。找到後只填入 Path，不會修改環境變數（是否加入子程序
// PATH 由 UI 設定決定）。
func detectGCC(ctx context.Context) Tool {
	tool := Tool{Name: ToolNameGCC}
	path, err := findGCC(ctx)
	if err != nil {
		tool.Err = err.Error()
		return tool
	}
	tool.Path = path
	tool.Found = true

	output, runErr := runCommand(ctx, path, "--version")
	if runErr != nil {
		tool.Err = runErr.Error()
		return tool
	}
	tool.Version = parseGCCVersion(output)
	if tool.Version == "" {
		tool.Err = fmt.Sprintf("無法從 gcc 的輸出解析版本：%q", firstLine(output))
	}
	return tool
}

// findGCC 依序尋找可用的 gcc 執行檔。
func findGCC(ctx context.Context) (string, error) {
	if path, err := exec.LookPath(ToolNameGCC); err == nil {
		return path, nil
	}
	// 退回讀取 `go env CC`；只接受絕對路徑且確實可執行者。
	if goPath, err := exec.LookPath(ToolNameGo); err == nil {
		if output, err := runCommand(ctx, goPath, "env", "CC"); err == nil {
			cc := strings.TrimSpace(firstLine(output))
			if filepath.IsAbs(cc) && isExecutableFile(cc) {
				return cc, nil
			}
		}
	}
	if runtime.GOOS == "windows" {
		const msysGCC = `C:\tools\msys64\mingw64\bin\gcc.exe`
		if isExecutableFile(msysGCC) {
			return msysGCC, nil
		}
	}
	return "", errors.New("PATH 中找不到 gcc 可執行檔（cgo 建置需要）")
}

// detectSevenZip 偵測 7-Zip（依序嘗試 7z、7za、7zg）。
//
// 7zg 為 GUI 版本，執行時可能彈出視窗，因此找到 7zg 時只記錄路徑與 Found，
// 不執行版本查詢。
func detectSevenZip(ctx context.Context) Tool {
	tool := Tool{Name: ToolNameSevenZip}
	var path string
	for _, candidate := range []string{"7z", "7za", "7zg"} {
		if found, err := exec.LookPath(candidate); err == nil {
			path = found
			break
		}
	}
	if path == "" {
		tool.Err = "PATH 中找不到 7z/7za/7zg 可執行檔"
		return tool
	}
	tool.Path = path
	tool.Found = true

	if strings.EqualFold(filepath.Base(path), "7zg.exe") || strings.EqualFold(filepath.Base(path), "7zg") {
		return tool
	}
	output, err := runCommand(ctx, path, "i")
	if err != nil {
		tool.Err = err.Error()
		return tool
	}
	tool.Version = parseSevenZipVersion(output)
	if tool.Version == "" {
		tool.Err = fmt.Sprintf("無法從 7z 的輸出解析版本：%q", firstLine(output))
	}
	return tool
}

// detectCLITool 是通用工具偵測流程：LookPath → 執行版本指令 → 解析版本。
func detectCLITool(ctx context.Context, name string, args []string, parse func(string) string) Tool {
	tool := Tool{Name: name}
	path, err := exec.LookPath(name)
	if err != nil {
		tool.Err = fmt.Sprintf("PATH 中找不到 %s 可執行檔", name)
		return tool
	}
	tool.Path = path
	tool.Found = true

	output, err := runCommand(ctx, path, args...)
	if err != nil {
		tool.Err = err.Error()
		return tool
	}
	tool.Version = parse(output)
	if tool.Version == "" {
		tool.Err = fmt.Sprintf("無法從 %s 的輸出解析版本：%q", name, firstLine(output))
	}
	return tool
}

// runCommand 執行指令並回傳合併 stdout 與 stderr 的輸出。
//
// 逾時與取消由呼叫端的 ctx 控制（DetectContext 已為每個工具加上 8 秒上限）；
// 程序被終止後仍會等待其輸出管線關閉（最多 waitDelay），避免留下殭屍程序。
func runCommand(ctx context.Context, path string, args ...string) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.WaitDelay = waitDelay
	if runtime.GOOS == "windows" {
		// flutter 是 .bat，Go 啟動的根行程只是 cmd.exe；CommandContext 預設只終止
		// 根行程，會留下仍持有啟動鎖的 dart/dartvm。改成 taskkill /T 連同子樹一起
		// 回收，才能避免一次探測逾時演變成後續所有 Flutter 命令永久等待。
		cmd.Cancel = func() error {
			if cmd.Process == nil {
				return nil
			}
			return exec.Command("taskkill", "/PID", fmt.Sprintf("%d", cmd.Process.Pid), "/T", "/F").Run()
		}
	}
	output, err := cmd.CombinedOutput()
	text := string(output)

	if ctxErr := ctx.Err(); ctxErr != nil {
		if errors.Is(ctxErr, context.DeadlineExceeded) {
			return text, timeoutMessage(path, strings.Join(args, " "))
		}
		return text, fmt.Errorf("執行 %s %s 已取消：%w",
			filepath.Base(path), strings.Join(args, " "), ctxErr)
	}
	if err != nil {
		return text, fmt.Errorf("執行 %s %s 失敗：%w",
			filepath.Base(path), strings.Join(args, " "), err)
	}
	return text, nil
}

// timeoutMessage 產生統一的逾時錯誤訊息。
func timeoutMessage(path, args string) error {
	return fmt.Errorf("執行 %s %s 逾時（%s）", filepath.Base(path), args, commandTimeout)
}

// parseGoVersion 解析 `go version` 的輸出，例如
// "go version go1.27.4 windows/amd64" → "1.27.4"。
func parseGoVersion(output string) string {
	match := goVersionPattern.FindStringSubmatch(output)
	if match == nil {
		return ""
	}
	return match[1]
}

// parseDartVersion 解析 `dart --version` 的輸出，例如
// "Dart SDK version: 3.13.4 (stable) ..." → "3.13.4"。
func parseDartVersion(output string) string {
	match := dartVersionPattern.FindStringSubmatch(output)
	if match == nil {
		return ""
	}
	return match[1]
}

// parseGitVersion 解析 `git --version` 的輸出，例如
// "git version 2.51.0.windows.1" → "2.51.0.windows.1"。
func parseGitVersion(output string) string {
	match := gitVersionPattern.FindStringSubmatch(output)
	if match == nil {
		return ""
	}
	return match[1]
}

// parseFlutterVersion 解析 `flutter --version` 的人類可讀輸出，例如
// "Flutter 3.24.5 • channel stable ..." → "3.24.5"。
func parseFlutterVersion(output string) string {
	match := flutterVersionPattern.FindStringSubmatch(output)
	if match == nil {
		return ""
	}
	return match[1]
}

// parseFlutterVersionJSON 解析 `flutter --version --machine` 的 JSON 輸出。
//
// 輸出可能夾帶非 JSON 的警告訊息，因此只取第一個 "{" 到最後一個 "}" 之間
// 的內容解析；失敗時回傳空字串。
func parseFlutterVersionJSON(output string) string {
	start := strings.Index(output, "{")
	end := strings.LastIndex(output, "}")
	if start < 0 || end <= start {
		return ""
	}
	var doc struct {
		FrameworkVersion string `json:"frameworkVersion"`
	}
	if err := json.Unmarshal([]byte(output[start:end+1]), &doc); err != nil {
		return ""
	}
	return strings.TrimSpace(doc.FrameworkVersion)
}

// parseGCCVersion 解析 `gcc --version` 的輸出，例如
// "gcc.exe (Rev5, Built by MSYS2 project) 16.2.0" → "16.2.0"。
func parseGCCVersion(output string) string {
	match := gccVersionPattern.FindStringSubmatch(output)
	if match == nil {
		return ""
	}
	return match[1]
}

// parseXZVersion 解析 `xz --version` 的輸出，例如
// "xz (XZ Utils) 5.4.4" → "5.4.4"。
func parseXZVersion(output string) string {
	match := xzVersionPattern.FindStringSubmatch(output)
	if match == nil {
		return ""
	}
	return match[1]
}

// parseSevenZipVersion 解析 `7z i` 的輸出，例如
// "7-Zip 24.09 (x64) : ..." → "24.09"。
func parseSevenZipVersion(output string) string {
	match := sevenZipVersionPattern.FindStringSubmatch(output)
	if match == nil {
		return ""
	}
	return match[1]
}

// firstLine 回傳字串的第一行，供錯誤訊息精簡顯示。
func firstLine(text string) string {
	line := strings.TrimSpace(strings.SplitN(text, "\n", 2)[0])
	return strings.TrimSpace(strings.TrimSuffix(line, "\r"))
}

// isExecutableFile 判斷路徑是否為可執行的一般檔案。
func isExecutableFile(path string) bool {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	if runtime.GOOS == "windows" {
		return true
	}
	return info.Mode().Perm()&0o111 != 0
}

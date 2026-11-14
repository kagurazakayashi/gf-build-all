package app

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/kagurazakayashi/gf-build-all/internal/project"
)

// maxContainingProjectDepth 是從起始目錄向上搜尋的最大層數（含起始目錄共 9 個候選）。
//
// 需求：exe 放在專案根目錄或其子目錄（例如 bin/、tools/）時要能自動選中該專案；
// 8 層足以涵蓋常見的 bin/build/子模組佈局，同時避免在深層使用者目錄中誤判。
const maxContainingProjectDepth = 8

// DetectContainingProject 從 startDir（含自身）逐級向上尋找「真正的目標專案根目錄」。
//
// 判定標準（刻意嚴格，避免把只含 go.mod 或零散腳本的目錄誤認為專案）：
//   - Backend 存在且 BuildINI 或 GoBuildAllDir 非空；或
//   - Frontend 存在且 Frontend.BuildINI 或 FlutterBuildAllDir 非空。
//
// 路徑以 filepath.Abs + filepath.EvalSymlinks 規範化；startDir 指向檔案時取其
// 所在目錄（方便未來以 exe 路徑直接呼叫）。本函式只讀、不寫任何檔案、不 panic；
// 任何探測失敗都回傳 ok=false 交由呼叫端降級。
func DetectContainingProject(startDir string) (root string, ok bool) {
	startDir = strings.TrimSpace(startDir)
	if startDir == "" {
		return "", false
	}
	abs, err := filepath.Abs(startDir)
	if err != nil {
		return "", false
	}
	resolved := abs
	if real, evalErr := filepath.EvalSymlinks(abs); evalErr == nil {
		resolved = real
	}
	// startDir 若是檔案（例如 exe 路徑），從其所在目錄開始向上找。
	if info, statErr := os.Stat(resolved); statErr == nil && !info.IsDir() {
		resolved = filepath.Dir(resolved)
	}
	current := filepath.Clean(resolved)
	for depth := 0; depth <= maxContainingProjectDepth; depth++ {
		// 先用低成本的標記檔檢查剪枝：沒有 go.mod/build.ini/frontend/go-build-all
		// 等標記的目錄不可能被判定為目標專案，避免對使用者家目錄等大型目錄做
		// 完整掃描（啟動耗時與防毒掃描成本）。
		if hasProjectMarkers(current) {
			if detected, detectErr := project.Detect(current); detectErr == nil && isRealTargetProject(detected) {
				// 再規範化一次：startDir 經過符號連結時 project.Detect 回傳的
				// Root 可能是未解析路徑（例如 EvalSymlinks 失敗的連結子路徑），
				// 這裡以「實際存在的專案根」做最後一次解析，失敗才回退原值。
				if realRoot, evalErr := filepath.EvalSymlinks(detected.Root); evalErr == nil {
					return realRoot, true
				}
				return detected.Root, true
			}
		}
		parent := filepath.Dir(current)
		if parent == current {
			// 已到卷根（Windows 磁碟根或 Unix "/"）。
			break
		}
		current = parent
	}
	return "", false
}

// hasProjectMarkers 以少量 Stat 判斷目錄是否可能為目標專案（剪枝用）。
//
// 目標專案至少具備以下其一：後端的 go.mod 或 build.ini、go-build-all 子模組，
// 或前端的 frontend/pubspec.yaml、frontend/build.ini、frontend/flutter-build-all。
// 此檢查只是 project.Detect 前的快速前置條件，不做完整掃描。
func hasProjectMarkers(dir string) bool {
	markers := []string{
		"go.mod",
		"build.ini",
		filepath.Join("go-build-all", "go.mod"),
		filepath.Join("frontend", "pubspec.yaml"),
		filepath.Join("frontend", "build.ini"),
		filepath.Join("frontend", "flutter-build-all", "pubspec.yaml"),
	}
	for _, marker := range markers {
		if info, err := os.Stat(filepath.Join(dir, marker)); err == nil && !info.IsDir() {
			return true
		}
	}
	return false
}

// isRealTargetProject 判斷探測結果是否為「真正的目標專案」。
//
// 只有 go.mod 或只有幾個 .bat/.sh 的目錄不算：必須具備建置工具設定
// （build.ini）或對應的建置器子目錄（go-build-all / flutter-build-all），
// 這樣才能與一般 Go/Flutter 倉庫區分開。
func isRealTargetProject(p *project.Project) bool {
	if p == nil {
		return false
	}
	if p.Backend != nil && (p.Backend.BuildINI != "" || p.Backend.GoBuildAllDir != "") {
		return true
	}
	if p.Frontend != nil && (p.Frontend.BuildINI != "" || p.Frontend.FlutterBuildAllDir != "") {
		return true
	}
	return false
}

// exeDirOrEmpty 回傳目前 exe 所在目錄；取不到時回傳空字串（呼叫端降級）。
func exeDirOrEmpty() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	dir := filepath.Dir(exe)
	if dir == "." || strings.TrimSpace(dir) == "" {
		return ""
	}
	if resolved, evalErr := filepath.EvalSymlinks(dir); evalErr == nil {
		return resolved
	}
	return dir
}

// applyContainingProject 依 exe 所在目錄自動選擇「當前所在專案」。
//
// 啟動優先序（本函式在 restoreActiveProject 之後執行）：
//  1. `--project` 命令列參數（main.go 在 app.New 之後呼叫 OpenProject 覆蓋）；
//  2. containing 專案（本函式）——**優先於上次保存的 Active**；
//  3. 上次保存的 Active；
//  4. 未選擇。
//
// 已選中的專案與 containing 相同時直接跳過，避免多餘的設定寫入與事件；
// 未偵測到時靜默保持原狀（不阻斷啟動、不產生警告）。
func (a *App) applyContainingProject(startDir string) bool {
	root, ok := DetectContainingProject(startDir)
	if !ok {
		return false
	}
	a.mu.RLock()
	current := a.proj
	a.mu.RUnlock()
	if current != nil && normalizeOptionsKey(current.Root) == normalizeOptionsKey(root) {
		return true
	}
	res := a.OpenProject(root)
	return res.OK
}

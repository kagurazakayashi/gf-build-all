// Package project 提供目標專案的只讀探測功能。
//
// Detect 會分析指定目錄的結構，找出其中的 Go 後端、Flutter 前端與可用腳本，
// 供介面顯示與建置流程使用。本套件保證不做任何寫入操作：只讀取檔案內容、
// 檢查路徑是否存在，不會建立、修改或刪除目標專案中的任何檔案。
//
// 目標專案的典型結構（以 P:\mt2\backend 為例）：
//
//	<root>/
//	  go.mod                     ← 後端識別依據
//	  build.ini                  ← 後端建置設定
//	  go-build-all/              ← 後端建置引擎（子模組）
//	  internal/server/web_dist/  ← 前端 Web 建置產物的部署位置
//	  frontend/
//	    pubspec.yaml             ← 前端識別依據
//	    build.ini                ← 前端建置設定
//	    flutter-build-all/       ← 前端建置引擎（子模組）
//	    script/                  ← 前端平台建置腳本
package project

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/kagurazakayashi/gf-build-all/internal/ini"
)

// 腳本種類（依副檔名判斷）。
const (
	ScriptKindBat = "bat"
	ScriptKindSh  = "sh"
	ScriptKindPS1 = "ps1"
)

// 腳本所屬群組。
const (
	ScriptGroupRoot           = "root"            // 專案根目錄
	ScriptGroupFrontend       = "frontend"        // frontend/ 目錄
	ScriptGroupFrontendScript = "frontend-script" // frontend/script/ 目錄
)

// Backend 描述專案中的 Go 後端。
//
// 路徑欄位皆為絕對路徑；BuildINI 與 GoBuildAllDir 在對應檔案或目錄不存在
// 時為空字串（GoBuildAllDir 需包含 go.mod 才算存在），呼叫端可據此判斷該
// 專案是否具備完整建置設定。
type Backend struct {
	Root          string // 後端根目錄（即專案根目錄）
	GoMod         string // go.mod 路徑
	BuildINI      string // build.ini 路徑；不存在時為空字串
	GoBuildAllDir string // go-build-all 目錄路徑（需含 go.mod）；不存在時為空字串
	Module        string // go.mod 中的 module 路徑
	MainExeName   string // 主執行檔名稱（不含副檔名）
	BinDir        string // 建置輸出根目錄（<root>/bin）
	BuildDir      string // 快速建置輸出目錄（<root>/build）
	HasWebDist    bool   // Web 前端產物目錄 internal/server/web_dist 是否存在
}

// Frontend 描述專案中的 Flutter 前端。
//
// 路徑欄位皆為絕對路徑；PubSpec、BuildINI 與 FlutterBuildAllDir 在對應
// 檔案或目錄不存在時為空字串。WebDistDeployDir 是固定的部署慣例路徑，
// 即使目錄尚未建立也會填入。
type Frontend struct {
	Root               string // 前端根目錄（<root>/frontend）
	PubSpec            string // pubspec.yaml 路徑；不存在時為空字串
	BuildINI           string // build.ini 路徑；不存在時為空字串
	FlutterBuildAllDir string // flutter-build-all 目錄路徑；不存在時為空字串
	BinDir             string // 前端建置輸出目錄（<root>/frontend/bin）
	WebDistDeployDir   string // Web 產物部署目錄（<root>/internal/server/web_dist）
}

// Script 描述一個可執行的專案腳本。
type Script struct {
	Name  string // 檔案名稱（含副檔名）
	Path  string // 絕對路徑
	Kind  string // ScriptKindBat、ScriptKindSh 或 ScriptKindPS1
	Group string // ScriptGroupRoot、ScriptGroupFrontend 或 ScriptGroupFrontendScript
}

// Project 描述探測到的目標專案。
//
// Backend 與 Frontend 可能為 nil；Scripts 依「根目錄 → frontend →
// frontend/script」的順序排列，同群組內依檔名排序。Errors 收集不影響
// 探測結果的非致命問題（例如 go.mod 無法解析），可顯示給使用者參考。
type Project struct {
	Root     string
	Name     string
	Backend  *Backend
	Frontend *Frontend
	Scripts  []Script
	Errors   []string
	// Git 表示 <root>/.git 是否存在（目錄或 worktree 使用的檔案皆算），
	// 供 deploy 判斷是否需要以 git check-ignore 驗證安裝位置。
	Git bool
}

// Detect 探測指定目錄組成的目標專案。
//
// root 可以是相對路徑，但回傳的所有路徑都會轉為絕對路徑。目錄不存在或
// 不是目錄時回傳錯誤；目錄中沒有可識別項目（無 go.mod、無
// frontend/pubspec.yaml、無腳本）不算錯誤，而是回傳空的 Project 並在
// Errors 說明「未識別到建置專案」，供 UI 顯示。
//
// Detect 僅讀取檔案，不會修改目標專案。
func Detect(root string) (*Project, error) {
	trimmed := strings.TrimSpace(root)
	if trimmed == "" {
		return nil, errors.New("專案根目錄不得為空字串")
	}
	abs, err := filepath.Abs(trimmed)
	if err != nil {
		return nil, fmt.Errorf("無法解析專案根目錄路徑：%w", err)
	}
	root = filepath.Clean(abs)
	info, err := os.Stat(root)
	if err != nil {
		return nil, fmt.Errorf("無法存取專案根目錄 %s：%w", root, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s 不是目錄", root)
	}

	p := &Project{
		Root: root,
		Name: filepath.Base(root),
		Git:  pathExists(filepath.Join(root, ".git")),
	}
	if b := detectBackend(root, p); b != nil {
		p.Backend = b
	}
	if f := detectFrontend(root, p); f != nil {
		p.Frontend = f
	}
	p.Scripts = scanScripts(root, p)

	if p.Backend == nil && p.Frontend == nil && len(p.Scripts) == 0 {
		p.addError("未識別到建置專案（找不到 go.mod、frontend/pubspec.yaml 或可執行腳本）")
	}
	return p, nil
}

// detectBackend 探測 Go 後端；沒有 go.mod 時回傳 nil。
func detectBackend(root string, p *Project) *Backend {
	goMod := filepath.Join(root, "go.mod")
	if !isRegularFile(goMod) {
		return nil
	}
	b := &Backend{
		Root:       root,
		GoMod:      goMod,
		BinDir:     filepath.Join(root, "bin"),
		BuildDir:   filepath.Join(root, "build"),
		HasWebDist: isDir(filepath.Join(root, "internal", "server", "web_dist")),
	}

	module, err := moduleFromGoMod(goMod)
	if err != nil {
		p.addError(err.Error())
	}
	b.Module = module

	if buildINI := filepath.Join(root, "build.ini"); isRegularFile(buildINI) {
		b.BuildINI = buildINI
		if cfg, err := ini.Parse(buildINI); err != nil {
			p.addError(fmt.Sprintf("解析後端 build.ini 失敗：%v", err))
		} else {
			b.MainExeName = strings.TrimSpace(cfg.Get("project", "name"))
		}
	}
	goBuildAllMod := filepath.Join(root, "go-build-all", "go.mod")
	if isRegularFile(goBuildAllMod) {
		b.GoBuildAllDir = filepath.Join(root, "go-build-all")
	}

	if b.MainExeName == "" {
		b.MainExeName = moduleLastSegment(b.Module)
	}
	return b
}

// detectFrontend 探測 Flutter 前端。
//
// 前端識別條件為 frontend/pubspec.yaml 存在；build.ini 與 flutter-build-all
// 皆為選配（flutter-build-all 需包含 pubspec.yaml 才算存在）。
func detectFrontend(root string, p *Project) *Frontend {
	dir := filepath.Join(root, "frontend")
	pubspec := filepath.Join(dir, "pubspec.yaml")
	if !isRegularFile(pubspec) {
		return nil
	}
	f := &Frontend{
		Root:             dir,
		PubSpec:          pubspec,
		BinDir:           filepath.Join(dir, "bin"),
		WebDistDeployDir: filepath.Join(root, "internal", "server", "web_dist"),
	}
	if buildINI := filepath.Join(dir, "build.ini"); isRegularFile(buildINI) {
		f.BuildINI = buildINI
		if _, err := ini.Parse(buildINI); err != nil {
			p.addError(fmt.Sprintf("解析前端 build.ini 失敗：%v", err))
		}
	}
	fba := filepath.Join(dir, "flutter-build-all")
	if isRegularFile(filepath.Join(fba, "pubspec.yaml")) {
		f.FlutterBuildAllDir = fba
	}
	return f
}

// scanScripts 掃描專案中的 .bat、.sh、.ps1 腳本。
//
// 掃描範圍僅限三處各一層：專案根目錄、frontend/、frontend/script/；不會
// 遞迴進入 .git、build、bin、.dart_tool、node_modules、flutter-build-all
// 等子目錄，因此不會誤收建置引擎或相依套件內部的模板腳本。
func scanScripts(root string, p *Project) []Script {
	scripts := make([]Script, 0)
	collect := func(dir, group string) {
		entries, err := os.ReadDir(dir)
		if err != nil {
			if !os.IsNotExist(err) {
				p.addError(fmt.Sprintf("讀取腳本目錄 %s 失敗：%v", dir, err))
			}
			return
		}
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			kind := scriptKind(entry.Name())
			if kind == "" {
				continue
			}
			info, err := entry.Info()
			if err != nil || !info.Mode().IsRegular() {
				continue
			}
			scripts = append(scripts, Script{
				Name:  entry.Name(),
				Path:  filepath.Join(dir, entry.Name()),
				Kind:  kind,
				Group: group,
			})
		}
	}

	collect(root, ScriptGroupRoot)
	if p.Frontend != nil {
		collect(p.Frontend.Root, ScriptGroupFrontend)
		collect(filepath.Join(p.Frontend.Root, "script"), ScriptGroupFrontendScript)
	}

	sort.SliceStable(scripts, func(i, j int) bool {
		ri, rj := groupRank(scripts[i].Group), groupRank(scripts[j].Group)
		if ri != rj {
			return ri < rj
		}
		return scripts[i].Name < scripts[j].Name
	})
	return scripts
}

// scriptKind 依副檔名判斷腳本種類；不是支援的腳本時回傳空字串。
func scriptKind(name string) string {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".bat":
		return ScriptKindBat
	case ".sh":
		return ScriptKindSh
	case ".ps1":
		return ScriptKindPS1
	default:
		return ""
	}
}

// groupRank 回傳腳本群組的排序權重（根目錄最前）。
func groupRank(group string) int {
	switch group {
	case ScriptGroupRoot:
		return 0
	case ScriptGroupFrontend:
		return 1
	case ScriptGroupFrontendScript:
		return 2
	default:
		return 3
	}
}

// moduleFromGoMod 從 go.mod 讀取 module 路徑。
func moduleFromGoMod(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("讀取 go.mod 失敗：%w", err)
	}
	text := strings.TrimPrefix(string(data), "\ufeff")
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "//") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] == "module" {
			module := strings.Trim(fields[1], "\"")
			if module == "" {
				return "", fmt.Errorf("go.mod 中的 module 路徑為空：%s", path)
			}
			return module, nil
		}
	}
	return "", fmt.Errorf("go.mod 中找不到 module 宣告：%s", path)
}

// moduleLastSegment 取模組路徑的最後一段（例如
// "github.com/example/app" → "app"）。
func moduleLastSegment(module string) string {
	module = strings.TrimRight(strings.TrimSpace(module), "/")
	if module == "" {
		return ""
	}
	parts := strings.Split(module, "/")
	return parts[len(parts)-1]
}

// addError 追加一筆非致命錯誤訊息。
func (p *Project) addError(message string) {
	if message == "" {
		return
	}
	p.Errors = append(p.Errors, message)
}

// isRegularFile 判斷路徑是否為一般檔案（不含目錄與符號連結）。
func isRegularFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

// isDir 判斷路徑是否為目錄；符號連結指向的目錄視為目錄。
func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// pathExists 判斷路徑是否存在（不區分檔案或目錄），用於偵測 .git 等標記。
func pathExists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

package build

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/kagurazakayashi/gf-build-all/internal/project"
)

// frontendTargets 是 flutter-build-all 支援的目標平台（順序固定，供校驗）。
var frontendTargets = []string{"windows", "linux", "macos", "web", "android", "ios"}

// FrontendOptions 是 Flutter 前端建置（flutter-build-all）的參數。
type FrontendOptions struct {
	// Root 是倉庫根目錄；空字串時使用已開啟專案的根目錄。
	Root string
	// Targets 是要建置的平台（至少一個），可用值見 frontendTargets。
	Targets []string
	// Analyze 是否在建置前執行 flutter analyze；nil 表示不傳。
	Analyze *bool
	// L10n 是否執行 flutter gen-l10n；nil 表示不傳。
	L10n *bool
	// Icon 是否自動生成圖示；nil 表示傳 off（與既有一鍵腳本一致）。
	Icon *bool
	// EmbedFonts 是否把 Flutter fallback 字型內嵌到 Web 產物；nil 表示不傳。
	EmbedFonts *bool
	// Jobs 是平行建置數；nil 表示不傳。
	Jobs *int
	// WebBaseHref 是 Web 建置的 base href；空表示不傳。
	WebBaseHref string
	// Proxy 是字型下載代理；空表示不傳（日誌顯示時需脫敏）。
	Proxy string
	// Name 是輸出名稱；空表示不傳（避免工具把空字串當成覆寫值）。
	Name string
	// Version 是應用版本號；空表示不傳。
	Version string
	// ExtraArgs 是追加到 dart run 的參數。
	ExtraArgs []string
}

// Frontend 建構 Flutter 前端建置計畫（flutter-build-all）。
//
// 等價命令：
//
//	dart run flutter_build_all:build_all
//	  --config <repo>/frontend/build.ini --project-dir <repo>/frontend
//	  --target web,windows --icon off [--analyze on] [--l10n on] ...
//
// 前置條件：frontend/pubspec.yaml 與 frontend/flutter-build-all 均存在。
// 建置工具會先刪除 frontend/bin/ 目錄，因此 Plan.Warnings 一律包含提示。
func Frontend(p *project.Project, o FrontendOptions) (*Plan, error) {
	projectRoot, err := mustProject(p)
	if err != nil {
		return nil, err
	}
	if p.Frontend == nil {
		return nil, fmt.Errorf("%w：%s", ErrNoFrontend, projectRoot)
	}
	root, err := resolveRoot(projectRoot, o.Root)
	if err != nil {
		return nil, err
	}
	if root != projectRoot {
		return nil, fmt.Errorf("%w：前端建置必須使用專案根目錄（%s）", ErrInvalidOption, projectRoot)
	}
	if !isFile(p.Frontend.PubSpec) {
		return nil, fmt.Errorf("%w：找不到 frontend/pubspec.yaml", ErrNoFrontend)
	}
	if !isDir(p.Frontend.Root) {
		return nil, fmt.Errorf("%w：frontend 目錄不存在：%s", ErrNoFrontend, p.Frontend.Root)
	}
	if strings.TrimSpace(p.Frontend.FlutterBuildAllDir) == "" ||
		!isDir(p.Frontend.FlutterBuildAllDir) ||
		!isFile(filepath.Join(p.Frontend.FlutterBuildAllDir, "pubspec.yaml")) {
		return nil, fmt.Errorf("%w：找不到 frontend/flutter-build-all，請先更新子模組", ErrNotInitialized)
	}

	targets, err := normalizeFrontendTargets(o.Targets)
	if err != nil {
		return nil, err
	}
	opts := o
	opts.Root = root
	opts.Targets = targets

	plan := &Plan{
		Kind:        KindFrontend,
		Title:       "前端建置",
		ProjectRoot: root,
		Steps: []Step{
			newCommandStep("前端建置（flutter-build-all）", CmdSpec{
				Dir:  p.Frontend.FlutterBuildAllDir,
				Path: "dart",
				Args: FrontendBuildArgs(opts, p.Frontend.BuildINI, p.Frontend.Root),
				Kind: CmdOneShot,
			}),
		},
	}
	plan.Warnings = append(plan.Warnings,
		"flutter-build-all 會先刪除 frontend/bin/ 目錄，執行前請確認")
	return plan, nil
}

// FrontendBuildArgs 產生前端建置的 argv（不含可執行檔本身）。
//
// 使用「--flag value」形式（與 flutter-build-all 的 ArgParser 及既有腳本
// 一致）：--config、--project-dir、--target、--icon 固定傳；
// analyze/l10n/web-embed-fonts/jobs 等只有指標或非空值才傳。
// --icon 未指定時傳 off（與 build_web.bat、frontend/build_all.bat 一致）。
func FrontendBuildArgs(o FrontendOptions, iniPath, projectDir string) []string {
	args := []string{"run", "flutter_build_all:build_all"}
	if path := strings.TrimSpace(iniPath); path != "" {
		args = append(args, "--config", path)
	}
	if dir := strings.TrimSpace(projectDir); dir != "" {
		args = append(args, "--project-dir", dir)
	}
	if targets := normalizeTargetsForArgs(o.Targets); len(targets) > 0 {
		args = append(args, "--target", strings.Join(targets, ","))
	}

	icon := false
	if o.Icon != nil {
		icon = *o.Icon
	}
	args = append(args, "--icon", onOff(icon))

	if o.Analyze != nil {
		args = append(args, "--analyze", onOff(*o.Analyze))
	}
	if o.L10n != nil {
		args = append(args, "--l10n", onOff(*o.L10n))
	}
	if name := strings.TrimSpace(o.Name); name != "" {
		args = append(args, "--name", name)
	}
	if version := strings.TrimSpace(o.Version); version != "" {
		args = append(args, "--appver", version)
	}
	if href := strings.TrimSpace(o.WebBaseHref); href != "" {
		args = append(args, "--web-base-href", href)
	}
	if o.EmbedFonts != nil {
		args = append(args, "--web-embed-fonts", onOff(*o.EmbedFonts))
	}
	if o.Jobs != nil {
		args = append(args, "--jobs", strconv.Itoa(*o.Jobs))
	}
	if proxy := strings.TrimSpace(o.Proxy); proxy != "" {
		args = append(args, "--proxy", proxy)
	}
	args = append(args, o.ExtraArgs...)
	return args
}

// normalizeFrontendTargets 驗證、去重並保留順序地整理前端目標平台。
func normalizeFrontendTargets(targets []string) ([]string, error) {
	result := make([]string, 0, len(targets))
	seen := make(map[string]bool, len(targets))
	for _, raw := range targets {
		target := strings.ToLower(strings.TrimSpace(raw))
		if target == "" {
			continue
		}
		if !isFrontendTarget(target) {
			return nil, fmt.Errorf("%w：不支援的前端目標平台 %q（可用：%s）",
				ErrInvalidOption, raw, strings.Join(frontendTargets, ", "))
		}
		if seen[target] {
			continue
		}
		seen[target] = true
		result = append(result, target)
	}
	if len(result) == 0 {
		return nil, fmt.Errorf("%w：前端建置至少需要一個目標平台", ErrInvalidOption)
	}
	return result, nil
}

// normalizeTargetsForArgs 是 normalizeFrontendTargets 的寬鬆版本：只做
// 去除空白與去重，不做合法性檢查（供純函式 FrontendBuildArgs 使用）。
func normalizeTargetsForArgs(targets []string) []string {
	result := make([]string, 0, len(targets))
	seen := make(map[string]bool, len(targets))
	for _, raw := range targets {
		target := strings.ToLower(strings.TrimSpace(raw))
		if target == "" || seen[target] {
			continue
		}
		seen[target] = true
		result = append(result, target)
	}
	return result
}

// isFrontendTarget 判斷平台是否為 flutter-build-all 支援的目標。
func isFrontendTarget(target string) bool {
	for _, allowed := range frontendTargets {
		if target == allowed {
			return true
		}
	}
	return false
}

// FlutterRunOptions 是 flutter run 互動式除錯的參數。
type FlutterRunOptions struct {
	// Root 是倉庫根目錄；空字串時使用已開啟專案的根目錄。
	Root string
	// Device 是裝置 ID；空字串時使用 "windows"（與 frontend/run.bat 一致）。
	Device string
	// Debug 為 true 時加入 --debug。
	Debug bool
	// ExtraArgs 是追加到 flutter run 的參數（例如 --dart-define=...）。
	ExtraArgs []string
	// Env 是要追加到子行程環境的 "K=V" 清單。
	Env []string
}

// FlutterRun 建構 flutter run 互動式除錯計畫。
//
// 等價命令：flutter --no-version-check run --debug -d <device> [extra...]
// 全域選項必須放在 run 之前；跳過更新檢查可避免 git fetch --tags 卡住啟動。
// 工作目錄為 <repo>/frontend；命令為互動式（可寫 stdin）並會擷取本機 URL。
// 除錯執行不設逾時（長時間執行），由使用者按停止結束。
func FlutterRun(p *project.Project, o FlutterRunOptions) (*Plan, error) {
	projectRoot, err := mustProject(p)
	if err != nil {
		return nil, err
	}
	if p.Frontend == nil {
		return nil, fmt.Errorf("%w：%s", ErrNoFrontend, projectRoot)
	}
	root, err := resolveRoot(projectRoot, o.Root)
	if err != nil {
		return nil, err
	}
	if root != projectRoot {
		return nil, fmt.Errorf("%w：除錯執行必須使用專案根目錄（%s）", ErrInvalidOption, projectRoot)
	}
	if !isDir(p.Frontend.Root) {
		return nil, fmt.Errorf("%w：frontend 目錄不存在：%s", ErrNoFrontend, p.Frontend.Root)
	}

	device := strings.TrimSpace(o.Device)
	if device == "" {
		device = "windows"
	}
	if strings.HasPrefix(device, "-") {
		return nil, fmt.Errorf("%w：裝置識別碼不得以 '-' 開頭：%q", ErrInvalidOption, device)
	}

	args := make([]string, 0, 5+len(o.ExtraArgs))
	args = append(args, "--no-version-check")
	args = append(args, "run")
	if o.Debug {
		args = append(args, "--debug")
	}
	args = append(args, "-d", device)
	args = append(args, o.ExtraArgs...)

	return &Plan{
		Kind:        KindFlutterRun,
		Title:       "Flutter 除錯執行",
		ProjectRoot: root,
		Steps: []Step{
			newCommandStep("啟動 Flutter 除錯", CmdSpec{
				Dir:       p.Frontend.Root,
				Path:      "flutter",
				Args:      args,
				Env:       append([]string(nil), o.Env...),
				Kind:      CmdInteractive,
				StdinPipe: true,
				DetectURL: true,
			}),
		},
	}, nil
}

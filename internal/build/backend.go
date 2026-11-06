package build

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/kagurazakayashi/gf-build-all/internal/project"
)

// BackendQuickOptions 是後端快速建置（單平台、debug）的參數。
type BackendQuickOptions struct {
	// Root 是倉庫根目錄；空字串時使用已開啟專案的根目錄。
	Root string
	// Tags 是要帶入 -tags 的標籤；空表示不帶 -tags。
	Tags []string
	// Debug 為 true 時加入 -gcflags=all=-N -l（對齊 run.bat）。
	Debug bool
	// ExeName 是輸出檔名（不含副檔名）；空時使用 BackendDebugExeName。
	ExeName string
	// OutputPath 是輸出檔路徑；空時為 <Root>/build/<ExeName><ext>，
	// 相對路徑以 Root 為基準。
	OutputPath string
	// ExtraArgs 是追加到 go build 的參數（置於 -o 之前）。
	ExtraArgs []string
	// Env 是要追加到子行程環境的 "K=V" 清單。
	Env []string
}

// BackendReleaseOptions 是後端發佈建置（go-build-all）的參數。
//
// 所有指標欄位為 nil 表示「不傳該旗標」，讓 go-build-all 使用 build.ini
// 或工具預設值；這對應「GUI 覆寫 > build.ini > 工具預設」的參數優先序。
type BackendReleaseOptions struct {
	// Root 是倉庫根目錄；空字串時使用已開啟專案的根目錄。
	Root string
	// Targets 是 GOOS/GOARCH 模式清單（逗號分隔）；空表示全部平台。
	Targets string
	// Jobs 是平行建置數：0=CPU 核心數、-1=序列模式。
	Jobs *int
	// Analyze 是否在建置前執行 go vet。
	Analyze *bool
	// L10n 是否在建置前執行多語系生成。
	L10n *bool
	// Cgo 是否強制所有平台啟用 CGO。
	Cgo *bool
	// Version 是應用版本號；空表示不傳。
	Version string
	// Name 是輸出名稱；空表示不傳。
	Name string
	// Tags 是標籤清單；只有 InjectTags 為 true 時才會注入。
	Tags []string
	// InjectTags 為 true 時以 GOFLAGS 注入 -tags（實驗性，預設 false）。
	InjectTags bool
	// ExtraArgs 是追加到 go run 的參數。
	ExtraArgs []string
}

// targetPattern 是合法的 GOOS/GOARCH 目標模式字元集合。
var targetPattern = regexp.MustCompile(`^[A-Za-z0-9_.*\-]+(/[A-Za-z0-9_.*\-]+)*$`)

// BackendQuick 建構後端快速建置計畫。
//
// 等價命令（Debug=true、Tags=A,B）：
//
//	go build -gcflags=all=-N -l -tags A,B -o <Root>/build/<module>_build.exe .
//
// 前置條件：專案必須有 Go 後端（go.mod），<Root> 必須可寫入。
// build/ 不存在時，計畫的第一步會建立它（權限 0700）。
func BackendQuick(p *project.Project, o BackendQuickOptions) (*Plan, error) {
	projectRoot, err := mustProject(p)
	if err != nil {
		return nil, err
	}
	if p.Backend == nil {
		return nil, fmt.Errorf("%w：%s", ErrNoBackend, projectRoot)
	}
	root, err := resolveRoot(projectRoot, o.Root)
	if err != nil {
		return nil, err
	}
	if root != projectRoot {
		return nil, fmt.Errorf("%w：快速建置必須在後端根目錄執行（%s）", ErrInvalidOption, projectRoot)
	}
	if !isFile(filepath.Join(root, "go.mod")) {
		return nil, fmt.Errorf("%w：找不到 go.mod：%s", ErrNoBackend, root)
	}

	opts := o
	opts.Root = root
	opts.Tags = dedupeTags(o.Tags)

	if opts.ExeName = strings.TrimSpace(o.ExeName); opts.ExeName == "" {
		opts.ExeName = BackendDebugExeName(p.Backend)
		if opts.ExeName == "" {
			return nil, fmt.Errorf("%w：無法從 go.mod 推導執行檔名稱", ErrInvalidOption)
		}
	}
	if filepath.Base(opts.ExeName) != opts.ExeName {
		return nil, fmt.Errorf("%w：執行檔名稱不得包含路徑：%q", ErrInvalidOption, opts.ExeName)
	}

	buildDir := filepath.Join(root, "build")
	exePath := strings.TrimSpace(o.OutputPath)
	if exePath == "" {
		exePath = filepath.Join(buildDir, opts.ExeName+ExeExt())
	} else {
		exePath, err = resolveWithinRoot(root, exePath)
		if err != nil {
			return nil, err
		}
	}

	if isDir(buildDir) {
		if err := checkWritable(buildDir); err != nil {
			return nil, err
		}
	} else if err := checkWritable(root); err != nil {
		return nil, err
	}

	steps := []Step{
		newFuncStep("建立 build 目錄", func(_ context.Context, emit func(string)) error {
			emitf := systemEmitter(emit)
			if err := os.MkdirAll(buildDir, 0o700); err != nil {
				return fmt.Errorf("建立 build 目錄失敗：%w", err)
			}
			emitf("建置輸出目錄：%s", buildDir)
			return nil
		}, false),
		newCommandStep("快速建置（go build）", CmdSpec{
			Dir:  root,
			Path: "go",
			Args: QuickBuildArgs(opts, exePath),
			Env:  append([]string(nil), o.Env...),
			Kind: CmdOneShot,
		}),
	}

	return &Plan{
		Kind:        KindBackendQuick,
		Title:       "後端快速建置",
		ProjectRoot: root,
		Steps:       steps,
	}, nil
}

// QuickBuildArgs 產生後端快速建置的 argv（不含可執行檔本身）。
//
// 參數順序：build → [-gcflags=all=-N -l] → [-tags <csv>] → ExtraArgs →
// -o <exePath> → .。其中 -gcflags=all=-N -l 是單一 argv 元素。
func QuickBuildArgs(o BackendQuickOptions, exePath string) []string {
	args := []string{"build"}
	if o.Debug {
		args = append(args, "-gcflags=all=-N -l")
	}
	if tags := dedupeTags(o.Tags); len(tags) > 0 {
		args = append(args, "-tags", strings.Join(tags, ","))
	}
	args = append(args, o.ExtraArgs...)
	args = append(args, "-o", exePath, ".")
	return args
}

// BackendRelease 建構後端發佈建置計畫（go-build-all）。
//
// 等價命令：
//
//	go run . --config <repo>/build.ini --project-dir <repo>
//	  [--target windows/amd64,linux/*] [--jobs 0] [--analyze on] [--l10n off]
//	  [--cgo off] [--appver 3.9.0] [--name tongdy-backend-single]
//
// 前置條件：go-build-all 子模組已初始化（含 go.mod）。建置工具會先刪除
// 專案 bin/ 目錄，因此 Plan.Warnings 一律包含提示。
func BackendRelease(p *project.Project, o BackendReleaseOptions) (*Plan, error) {
	projectRoot, err := mustProject(p)
	if err != nil {
		return nil, err
	}
	if p.Backend == nil {
		return nil, fmt.Errorf("%w：%s", ErrNoBackend, projectRoot)
	}
	root, err := resolveRoot(projectRoot, o.Root)
	if err != nil {
		return nil, err
	}
	goBuildAllDir := strings.TrimSpace(p.Backend.GoBuildAllDir)
	if goBuildAllDir == "" || !isDir(goBuildAllDir) || !isFile(filepath.Join(goBuildAllDir, "go.mod")) {
		return nil, fmt.Errorf("%w：找不到 go-build-all/go.mod，請先更新子模組", ErrNotInitialized)
	}

	targets, err := normalizeTargets(o.Targets)
	if err != nil {
		return nil, err
	}
	opts := o
	opts.Root = root
	opts.Targets = targets
	opts.Tags = dedupeTags(o.Tags)

	env := make([]string, 0, 1)
	if opts.InjectTags && len(opts.Tags) > 0 {
		env = append(env, goflagsEnv(opts.Tags)...)
	}

	plan := &Plan{
		Kind:        KindBackendRelease,
		Title:       "後端發佈建置",
		ProjectRoot: root,
		Steps: []Step{
			newCommandStep("發佈建置（go-build-all）", CmdSpec{
				Dir:  goBuildAllDir,
				Path: "go",
				Args: ReleaseBuildArgs(opts, p.Backend.BuildINI, root),
				Env:  env,
				Kind: CmdOneShot,
			}),
		},
	}
	plan.Warnings = append(plan.Warnings,
		"go-build-all 會先刪除專案的 bin/ 目錄，執行前請確認")
	if len(opts.Tags) > 0 && !opts.InjectTags {
		plan.Warnings = append(plan.Warnings, fmt.Sprintf(
			"go-build-all 不支援 tags，發佈產物不含這些標籤；如需注入請啟用實驗性開關（%s）",
			strings.Join(opts.Tags, ",")))
	}
	if opts.InjectTags && len(opts.Tags) > 0 {
		plan.Warnings = append(plan.Warnings,
			"已啟用實驗性 tags 注入（GOFLAGS），效果尚未經完整驗證，失敗不應阻塞其他建置")
	}
	return plan, nil
}

// ReleaseBuildArgs 產生後端發佈建置的 argv（不含可執行檔本身）。
//
// 全部使用 --flag=value 形式：避免負數（--jobs=-1）與 flag 套件的
// 「-flag value」解析歧義；flag 套件同時接受單/雙破折號。
func ReleaseBuildArgs(o BackendReleaseOptions, iniPath, projectDir string) []string {
	args := []string{"run", "."}
	if path := strings.TrimSpace(iniPath); path != "" {
		args = append(args, "--config="+path)
	}
	if dir := strings.TrimSpace(projectDir); dir != "" {
		args = append(args, "--project-dir="+dir)
	}
	if targets := strings.TrimSpace(o.Targets); targets != "" {
		args = append(args, "--target="+targets)
	}
	if o.Jobs != nil {
		args = append(args, "--jobs="+strconv.Itoa(*o.Jobs))
	}
	if o.Analyze != nil {
		args = append(args, "--analyze="+onOff(*o.Analyze))
	}
	if o.L10n != nil {
		args = append(args, "--l10n="+onOff(*o.L10n))
	}
	if o.Cgo != nil {
		args = append(args, "--cgo="+onOff(*o.Cgo))
	}
	if version := strings.TrimSpace(o.Version); version != "" {
		args = append(args, "--appver="+version)
	}
	if name := strings.TrimSpace(o.Name); name != "" {
		args = append(args, "--name="+name)
	}
	args = append(args, o.ExtraArgs...)
	return args
}

// normalizeTargets 驗證並正規化 GOOS/GOARCH 目標清單。
//
// 空字串代表全部平台（合法）；每個模式必須含有 "/" 或 "*"，且只能使用
// 英數字、底線、點、破折號、斜線與星號。重複項目會保留第一次出現的順序。
func normalizeTargets(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", nil
	}
	patterns := make([]string, 0)
	seen := make(map[string]bool)
	for _, part := range strings.Split(trimmed, ",") {
		pattern := strings.TrimSpace(part)
		if pattern == "" {
			continue
		}
		if !strings.Contains(pattern, "/") && !strings.Contains(pattern, "*") {
			return "", fmt.Errorf("%w：目標平台格式錯誤 %q（需形如 windows/amd64 或 windows/*）", ErrInvalidOption, pattern)
		}
		if !targetPattern.MatchString(pattern) {
			return "", fmt.Errorf("%w：目標平台含有非法字元 %q", ErrInvalidOption, pattern)
		}
		if seen[pattern] {
			continue
		}
		seen[pattern] = true
		patterns = append(patterns, pattern)
	}
	if len(patterns) == 0 {
		return "", nil
	}
	return strings.Join(patterns, ","), nil
}

// goflagsEnv 產生注入 -tags 的 GOFLAGS 環境變數。
//
// 會保留使用者既有的 GOFLAGS，只在其後追加 "-tags=<csv>"，不覆蓋原值。
func goflagsEnv(tags []string) []string {
	suffix := "-tags=" + strings.Join(tags, ",")
	if existing := strings.TrimSpace(os.Getenv("GOFLAGS")); existing != "" {
		return []string{"GOFLAGS=" + existing + " " + suffix}
	}
	return []string{"GOFLAGS=" + suffix}
}

// dedupeTags 去除空白、空項目與重複標籤，保留第一次出現的順序。
func dedupeTags(tags []string) []string {
	result := make([]string, 0, len(tags))
	seen := make(map[string]bool, len(tags))
	for _, tag := range tags {
		tag = strings.TrimSpace(tag)
		if tag == "" || seen[tag] {
			continue
		}
		seen[tag] = true
		result = append(result, tag)
	}
	return result
}

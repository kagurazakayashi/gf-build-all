package build

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/kagurazakayashi/gf-build-all/internal/project"
)

// IconOptions 是圖示產生參數（對齊 frontend/script/build_icon.*）。
type IconOptions struct {
	// Root 是倉庫根目錄；空字串時使用已開啟專案的根目錄。
	Root string
	// Foreground 是前景圖路徑；空字串時自動偵測 ico/iconf.png → ico/icon.png。
	Foreground string
	// Background 是背景圖路徑；空字串時自動偵測 ico/iconb.png。
	Background string
}

// GenerateIcons 建構圖示產生計畫（flutter_icon_creator）。
//
// 等價命令（工作目錄為 frontend/flutter-build-all）：
//
//	dart run flutter_icon_creator:flutter_icon_creator
//	  -f <abs frontend> [-i <abs foreground>] [-b <abs background>]
//
// 前景/背景圖不存在時只警告並省略對應參數，由工具自行決定預設圖示。
func GenerateIcons(p *project.Project, o IconOptions) (*Plan, error) {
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
		return nil, fmt.Errorf("%w：圖示產生必須使用專案根目錄（%s）", ErrInvalidOption, projectRoot)
	}
	if strings.TrimSpace(p.Frontend.FlutterBuildAllDir) == "" ||
		!isDir(p.Frontend.FlutterBuildAllDir) {
		return nil, fmt.Errorf("%w：找不到 frontend/flutter-build-all，請先更新子模組", ErrNotInitialized)
	}
	frontendDir := p.Frontend.Root

	plan := &Plan{
		Kind:        KindIcon,
		Title:       "圖示產生",
		ProjectRoot: root,
	}
	foreground, warn := resolveIconPath(root, frontendDir, o.Foreground,
		[]string{"ico/iconf.png", "ico/icon.png"})
	if warn != "" {
		plan.Warnings = append(plan.Warnings, warn)
	}
	background, warn := resolveIconPath(root, frontendDir, o.Background,
		[]string{"ico/iconb.png"})
	if warn != "" {
		plan.Warnings = append(plan.Warnings, warn)
	}

	plan.Steps = []Step{
		newCommandStep("產生應用圖示", CmdSpec{
			Dir:  p.Frontend.FlutterBuildAllDir,
			Path: "dart",
			Args: IconCommandArgs(frontendDir, foreground, background),
			Kind: CmdOneShot,
		}),
	}
	return plan, nil
}

// IconCommandArgs 產生圖示產生指令的 argv（不含可執行檔本身）。
//
// foreground/background 為空字串時不傳對應的 -i/-b 參數。
func IconCommandArgs(frontendDir, foreground, background string) []string {
	args := []string{"run", "flutter_icon_creator:flutter_icon_creator", "-f", frontendDir}
	if fg := strings.TrimSpace(foreground); fg != "" {
		args = append(args, "-i", fg)
	}
	if bg := strings.TrimSpace(background); bg != "" {
		args = append(args, "-b", bg)
	}
	return args
}

// resolveIconPath 解析圖示路徑：使用者指定值優先，否則依候選清單自動偵測。
//
// 相對路徑以 frontend 目錄為基準；解析結果必須位於專案根目錄內且存在，
// 否則回傳空字串與一則可讀警告。
func resolveIconPath(projectRoot, frontendDir, explicit string, candidates []string) (string, string) {
	if raw := strings.TrimSpace(explicit); raw != "" {
		path := raw
		if !filepath.IsAbs(path) {
			path = filepath.Join(frontendDir, path)
		}
		resolved, err := resolveWithinRoot(projectRoot, path)
		if err != nil {
			return "", fmt.Sprintf("忽略圖示路徑 %q：%v", raw, err)
		}
		if !isFile(resolved) {
			return "", fmt.Sprintf("圖示檔案不存在，已忽略：%s", resolved)
		}
		return resolved, ""
	}
	for _, candidate := range candidates {
		path := filepath.Join(frontendDir, filepath.FromSlash(candidate))
		if isFile(path) {
			return path, ""
		}
	}
	return "", ""
}

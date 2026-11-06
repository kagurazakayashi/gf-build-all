package build

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/kagurazakayashi/gf-build-all/internal/project"
)

// SubmoduleOptions 是 Git 子模組更新（submodule_update.bat）的參數。
//
// 這四個布林欄位的零值為 false；「預設開啟」的語義需要呼叫端（app/ui）依
// §2.6.8 的預設值填入 true，build 套件不代為補預設，以免無法表達「明確關閉」。
type SubmoduleOptions struct {
	// Root 是倉庫根目錄；空字串時使用已開啟專案的根目錄。
	Root string
	// Remote 為 true 時使用 --remote（會把子模組移動到遠端最新 commit）。
	Remote bool
	// ExtractFont 為 true 時嘗試解壓 frontend/assets/fonts/font1.otf.xz。
	ExtractFont bool
	// FlutterCreateWeb 為 true 且缺 frontend/web/index.html 時執行
	// flutter create . --platforms web。
	FlutterCreateWeb bool
	// PubGet 為 true 時在 frontend/flutter-build-all 執行 dart pub get。
	PubGet bool
}

// gitSubmoduleEnv 是子模組相關 Git 指令要追加的環境變數。
var gitSubmoduleEnv = []string{
	"GIT_TERMINAL_PROMPT=0",
	"GIT_PAGER=cat",
	"LC_ALL=C",
}

// SubmoduleUpdate 建構子模組更新計畫（對齊 submodule_update.bat）。
//
// 步驟：
//  1. git submodule sync --recursive；
//  2. git submodule update --init --recursive [--remote]；
//  3. （選用、失敗只警告）字型解壓：改用 7z 或 xz 解壓
//     frontend/assets/fonts/font1.otf.xz；
//  4. （選用、失敗只警告）缺 frontend/web/index.html 時
//     flutter create . --platforms web；
//  5. （選用）dart pub get（在 frontend/flutter-build-all）。
//
// 不執行 git reset --hard / git clean -fd（requirements §7.5）。
func SubmoduleUpdate(p *project.Project, o SubmoduleOptions) (*Plan, error) {
	projectRoot, err := mustProject(p)
	if err != nil {
		return nil, err
	}
	root, err := resolveRoot(projectRoot, o.Root)
	if err != nil {
		return nil, err
	}
	if root != projectRoot {
		return nil, fmt.Errorf("%w：子模組更新必須在專案根目錄執行（%s）", ErrInvalidOption, projectRoot)
	}

	updateArgs := []string{"submodule", "update", "--init", "--recursive"}
	if o.Remote {
		updateArgs = append(updateArgs, "--remote")
	}
	plan := &Plan{
		Kind:        KindSubmodule,
		Title:       "子模組更新",
		ProjectRoot: root,
		Steps: []Step{
			newCommandStep("同步子模組 URL", CmdSpec{
				Dir:  root,
				Path: "git",
				Args: []string{"submodule", "sync", "--recursive"},
				Env:  append([]string(nil), gitSubmoduleEnv...),
				Kind: CmdOneShot,
			}),
			newCommandStep("更新子模組", CmdSpec{
				Dir:  root,
				Path: "git",
				Args: updateArgs,
				Env:  append([]string(nil), gitSubmoduleEnv...),
				Kind: CmdOneShot,
			}),
		},
	}
	if o.Remote {
		plan.Warnings = append(plan.Warnings,
			"更新子模組時使用 --remote，會把子模組移動到遠端最新 commit，可能改變專案記錄的版本")
	}

	if p.Frontend == nil {
		plan.Warnings = append(plan.Warnings, "專案沒有 Flutter 前端，已略過字型解壓、web 平台建立與 dart pub get")
		return plan, nil
	}
	if o.ExtractFont {
		plan.Steps = append(plan.Steps, fontExtractStep(p.Frontend.Root))
	}
	if o.FlutterCreateWeb {
		plan.Steps = append(plan.Steps, flutterCreateWebStep(p.Frontend.Root))
	}
	if o.PubGet {
		if dir := strings.TrimSpace(p.Frontend.FlutterBuildAllDir); dir != "" && isDir(dir) {
			plan.Steps = append(plan.Steps, newCommandStep("安裝 Dart 依賴（dart pub get）", CmdSpec{
				Dir:  dir,
				Path: "dart",
				Args: []string{"pub", "get"},
				Kind: CmdOneShot,
			}))
		} else {
			plan.Warnings = append(plan.Warnings, "找不到 frontend/flutter-build-all，已略過 dart pub get")
		}
	}
	return plan, nil
}

// fontExtractStep 建立字型解壓步驟（Optional：失敗只警告）。
//
// 已存在 font1.otf 時跳過；font1.otf.xz 存在時優先使用 7z/7za，其次 xz -d -k。
// 兩者都不可用或解壓失敗時只發出警告。
func fontExtractStep(frontendDir string) Step {
	fontsDir := filepath.Join(frontendDir, "assets", "fonts")
	otfPath := filepath.Join(fontsDir, "font1.otf")
	xzPath := otfPath + ".xz"

	return newFuncStep("解壓字型（font1.otf.xz）", func(ctx context.Context, emit func(string)) error {
		emitf := systemEmitter(emit)
		if isFile(otfPath) {
			emitf("字型已存在，跳過解壓：%s", otfPath)
			return nil
		}
		if !isFile(xzPath) {
			emitf("找不到 font1.otf.xz，跳過字型解壓")
			return nil
		}
		if sevenZip, ok := lookSevenZip(); ok {
			output, err := runQuietCommand(ctx, fontsDir, sevenZip, "x", xzPath, "-o"+fontsDir, "-y")
			if err == nil && isFile(otfPath) {
				emitf("已使用 7-Zip 解壓字型：%s", otfPath)
				return nil
			}
			emitf("7-Zip 解壓失敗（%v），改嘗試 xz：%s", err, lastLines(output, 5))
		}
		if xzExe, ok := lookXZ(); ok {
			output, err := runQuietCommand(ctx, fontsDir, xzExe, "-d", "-k", xzPath)
			if err == nil && isFile(otfPath) {
				emitf("已使用 xz 解壓字型：%s", otfPath)
				return nil
			}
			emitf("xz 解壓失敗（%v）：%s", err, lastLines(output, 5))
			return nil
		}
		emitf("找不到 7z 或 xz，已略過字型解壓（可手動解壓 %s）", xzPath)
		return nil
	}, true)
}

// flutterCreateWebStep 建立「缺 web 平台時補 flutter create」的步驟（Optional）。
func flutterCreateWebStep(frontendDir string) Step {
	indexPath := filepath.Join(frontendDir, "web", "index.html")
	return newFuncStep("建立 Flutter web 平台骨架", func(ctx context.Context, emit func(string)) error {
		emitf := systemEmitter(emit)
		if isFile(indexPath) {
			emitf("frontend/web/index.html 已存在，跳過 flutter create")
			return nil
		}
		flutterPath, err := exec.LookPath("flutter")
		if err != nil {
			emitf("找不到 flutter，已略過 web 平台建立")
			return nil
		}
		output, runErr := runQuietCommand(ctx, frontendDir, flutterPath, "create", ".", "--platforms", "web")
		if runErr != nil {
			emitf("flutter create 失敗（%v）：%s", runErr, lastLines(output, 5))
			return nil
		}
		emitf("已建立 Flutter web 平台骨架：%s", frontendDir)
		return nil
	}, true)
}

// lookSevenZip 尋找可用的 7-Zip 命令列執行檔（排除 GUI 版 7zg）。
func lookSevenZip() (string, bool) {
	for _, candidate := range []string{"7z", "7za"} {
		if path, err := exec.LookPath(candidate); err == nil {
			return path, true
		}
	}
	return "", false
}

// lookXZ 尋找可用的 xz 執行檔。
func lookXZ() (string, bool) {
	path, err := exec.LookPath("xz")
	if err != nil {
		return "", false
	}
	return path, true
}

// runQuietCommand 執行一個短命令並回傳合併輸出（不寫日誌，失敗由呼叫端處理）。
func runQuietCommand(ctx context.Context, dir, path string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, path, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), gitSubmoduleEnv...)
	output, err := cmd.CombinedOutput()
	return string(output), err
}

// lastLines 回傳文字最後 n 行（用於把工具錯誤輸出附在日誌裡）。
func lastLines(text string, n int) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	if len(lines) == 0 {
		return ""
	}
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, " | ")
}

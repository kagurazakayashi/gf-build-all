// Package build 負責構造建置計畫（Plan）與其中的步驟（Step）。
//
// 本套件是純邏輯層：所有「建置動作」都被拆成可測的計畫資料，真正的外部
// 命令由 app 的 JobManager 依 Step.Cmd 啟動，檔案操作由 Step.Fn 執行。
// 因此本套件不啟動任何子行程、不依賴 UI 框架，也不直接依賴 runner：
// Step.Cmd 使用本套件定義的中性 CmdSpec，由 app 在執行時映射成 runner.Spec
// （欄位一一對應；這樣 build 可在 runner 尚未完成時獨立編譯與測試）。
//
// 計畫的建構流程一律先做參數與路徑校驗（必須位於專案根目錄內），再產生
// 步驟；建構失敗時回傳 error，前置條件不足（缺工具、目錄不存在）由
// Plan.Check 另外回報，供 UI 在執行前顯示。
package build

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/kagurazakayashi/gf-build-all/internal/env"
	"github.com/kagurazakayashi/gf-build-all/internal/project"
)

// Kind 是建置計畫的種類，供 UI 決定標題、圖示與後續動作。
type Kind string

const (
	// KindBackendQuick 是後端快速建置（單平台 debug）。
	KindBackendQuick Kind = "backend-quick"
	// KindBackendRelease 是後端發佈建置（go-build-all，多平台）。
	KindBackendRelease Kind = "backend-release"
	// KindFrontend 是 Flutter 前端建置。
	KindFrontend Kind = "frontend"
	// KindWebDeploy 是 Web 產物部署到後端的 web_dist。
	KindWebDeploy Kind = "web-deploy"
	// KindSyncAssets 是共用資源（file/unit.json）同步。
	KindSyncAssets Kind = "sync-assets"
	// KindSubmodule 是 Git 子模組更新。
	KindSubmodule Kind = "submodule-update"
	// KindScript 是專案內既有腳本的一次性執行（由 app 直接建構步驟）。
	KindScript Kind = "script"
	// KindFlutterRun 是 flutter run 互動式除錯。
	KindFlutterRun Kind = "flutter-run"
	// KindIcon 是圖示產生（flutter_icon_creator）。
	KindIcon Kind = "icon"
	// KindCleanup 是建置快取清理與檔案權限修復（維護頁的一次性動作）。
	KindCleanup Kind = "cleanup"
)

// Op 是步驟的執行方式。
type Op uint8

const (
	// OpCmd 啟動一個外部命令（由 JobManager 轉成 runner.Spec 執行）。
	OpCmd Op = iota + 1
	// OpFunc 執行一個 Go 函式（檔案操作），不啟動子行程。
	OpFunc
)

// String 回傳 Op 的可讀名稱。
func (o Op) String() string {
	switch o {
	case OpCmd:
		return "cmd"
	case OpFunc:
		return "func"
	default:
		return fmt.Sprintf("op(%d)", uint8(o))
	}
}

// CmdKind 是命令的性質，對應 runner.Kind。
type CmdKind string

const (
	// CmdOneShot 是一次性命令（建置、腳本）：結束即完成。
	CmdOneShot CmdKind = "one-shot"
	// CmdService 是常駐服務（後端 executable）。
	CmdService CmdKind = "service"
	// CmdInteractive 是互動式命令（flutter run）。
	CmdInteractive CmdKind = "interactive"
)

// CmdSpec 描述一個要執行的外部命令。
//
// 欄位與 runner.Spec 中由建置計畫決定的部分一一對應；ID/Title/LogPath 等
// 由 app 的 JobManager 在執行時补齐，因此不放在這裡。
type CmdSpec struct {
	// Dir 是工作目錄（絕對路徑；Plan.Check 會驗證存在）。
	Dir string
	// Path 是可執行檔路徑或命令名稱（如 "go"、"dart"、"flutter"、"git"）。
	Path string
	// Args 是傳給子行程的參數（不含 argv[0]）。
	Args []string
	// Env 是要追加到子行程環境的 "K=V" 清單。
	Env []string
	// Kind 是命令性質；零值視為 CmdOneShot。
	Kind CmdKind
	// StdinPipe 為 true 時需要 stdin 管道（CmdInteractive 必為 true）。
	StdinPipe bool
	// DetectURL 為 true 時從輸出擷取本機 URL（後端服務、flutter run）。
	DetectURL bool
}

// Step 是建置計畫中的一個步驟。
type Step struct {
	// Name 是步驟顯示名稱（已翻譯）。
	Name string
	// Op 是執行方式；OpCmd 使用 Cmd，OpFunc 使用 Fn。
	Op Op
	// Cmd 是 Op==OpCmd 時要執行的命令。
	Cmd CmdSpec
	// Fn 是 Op==OpFunc 時執行的函式；emit 可輸出 SYSTEM 日誌（可為 nil）。
	Fn func(ctx context.Context, emit func(text string)) error
	// IgnoreExitCodes 是可容忍的退出碼（例如 robocopy 的 1）；空=只接受 0。
	IgnoreExitCodes []int
	// Optional 為 true 時，失敗只警告而不中斷整個計畫。
	Optional bool
	// Timeout 是步驟逾時；0 表示無上限（長時間建置）。
	Timeout time.Duration
}

// Plan 是一個完整的建置計畫。
type Plan struct {
	Kind        Kind
	Title       string
	ProjectRoot string
	Steps       []Step
	// Warnings 是執行前已知的風險提示（例如建置工具會刪除輸出目錄）。
	Warnings []string
}

// Preflight 是執行前的檢查結果。
type Preflight struct {
	// OK 為 true 表示可以執行。
	OK bool
	// Problems 是可讀的問題描述（工具缺失、目錄不存在、參數非法等）。
	Problems []string
}

// Check 依目前工具鏈狀態檢查計畫是否可執行。
//
// 檢查內容：
//   - 計畫非空、專案根目錄存在、至少有一個步驟；
//   - 依計畫種類確認必要工具（後端需要 go、前端與除錯需要 dart/flutter、
//     子模組更新需要 git）；
//   - 每個命令步驟的 Path 可解析、工作目錄存在，函式步驟有 Fn。
//
// 回傳的 Problems 為繁體中文可讀字串；OK 為 true 時 Problems 為 nil。
func (p *Plan) Check(tools env.Tools) Preflight {
	pf := Preflight{OK: true}
	problem := func(format string, args ...any) {
		pf.OK = false
		pf.Problems = append(pf.Problems, fmt.Sprintf(format, args...))
	}

	if p == nil {
		return Preflight{OK: false, Problems: []string{"建置計畫為空"}}
	}
	if strings.TrimSpace(p.ProjectRoot) == "" {
		problem("未指定專案根目錄")
	} else if info, err := os.Stat(p.ProjectRoot); err != nil || !info.IsDir() {
		problem("專案根目錄不存在或不是目錄：%s", p.ProjectRoot)
	}
	if len(p.Steps) == 0 {
		problem("建置計畫沒有任何步驟")
	}

	switch p.Kind {
	case KindBackendQuick, KindBackendRelease:
		if !tools.Go.Found {
			problem("未找到 go 可執行檔（%s）", tools.Go.Err)
		}
	case KindFrontend:
		if !tools.Dart.Found {
			problem("未找到 dart 可執行檔（%s）", tools.Dart.Err)
		}
		if !tools.Flutter.Found {
			problem("未找到 flutter 可執行檔（%s）", tools.Flutter.Err)
		}
	case KindFlutterRun:
		if !tools.Flutter.Found {
			problem("未找到 flutter 可執行檔（%s）", tools.Flutter.Err)
		}
	case KindSubmodule:
		if !tools.Git.Found {
			problem("未找到 git 可執行檔（%s）", tools.Git.Err)
		}
	}

	for i := range p.Steps {
		step := &p.Steps[i]
		label := step.Name
		if label == "" {
			label = fmt.Sprintf("第 %d 步", i+1)
		}
		switch step.Op {
		case OpCmd:
			if strings.TrimSpace(step.Cmd.Path) == "" {
				problem("%s：缺少執行檔路徑", label)
			} else if !filepath.IsAbs(step.Cmd.Path) {
				if _, err := exec.LookPath(step.Cmd.Path); err != nil {
					problem("%s：找不到可執行檔 %q", label, step.Cmd.Path)
				}
			} else if info, err := os.Stat(step.Cmd.Path); err != nil || !info.Mode().IsRegular() {
				problem("%s：執行檔不存在或不是檔案：%s", label, step.Cmd.Path)
			}
			if strings.TrimSpace(step.Cmd.Dir) == "" {
				problem("%s：缺少工作目錄", label)
			} else if info, err := os.Stat(step.Cmd.Dir); err != nil || !info.IsDir() {
				problem("%s：工作目錄不存在：%s", label, step.Cmd.Dir)
			}
		case OpFunc:
			if step.Fn == nil {
				problem("%s：函式步驟沒有實作", label)
			}
		default:
			problem("%s：未知的步驟類型 %d", label, step.Op)
		}
	}
	if len(pf.Problems) == 0 {
		pf.Problems = nil
	}
	return pf
}

// systemEmitter 回傳統一的 SYSTEM 日誌輸出函式；emit 為 nil 時安全忽略。
func systemEmitter(emit func(text string)) func(format string, args ...any) {
	return func(format string, args ...any) {
		if emit == nil {
			return
		}
		emit(fmt.Sprintf(format, args...))
	}
}

// newCommandStep 建立一個命令步驟。
func newCommandStep(name string, spec CmdSpec) Step {
	if spec.Kind == "" {
		spec.Kind = CmdOneShot
	}
	return Step{Name: name, Op: OpCmd, Cmd: spec}
}

// newFuncStep 建立一個函式步驟。
func newFuncStep(name string, fn func(ctx context.Context, emit func(text string)) error, optional bool) Step {
	return Step{Name: name, Op: OpFunc, Fn: fn, Optional: optional}
}

// mustProject 驗證 project 與根目錄，回傳正規化後的專案根目錄。
func mustProject(p *project.Project) (string, error) {
	if p == nil || strings.TrimSpace(p.Root) == "" {
		return "", fmt.Errorf("%w：尚未開啟專案", ErrNoProject)
	}
	root, err := filepath.Abs(p.Root)
	if err != nil {
		return "", fmt.Errorf("無法解析專案根目錄：%w", err)
	}
	root = filepath.Clean(root)
	if info, err := os.Stat(root); err != nil || !info.IsDir() {
		return "", fmt.Errorf("%w：專案根目錄不存在：%s", ErrInvalidOption, root)
	}
	return root, nil
}

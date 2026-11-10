package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/kagurazakayashi/gf-build-all/internal/project"
)

// 本檔提供「腳本頁/維護頁/關於頁」需要的唯讀輔助能力。
//
// 這些方法以「選購介面」形式被 internal/ui 的頁面探測（type assertion）：
//   - ScriptRisk(project.Script) (bool, string)
//   - ScriptRunnable(project.Script) (bool, string, string)
//   - ScriptCommandPreview(project.Script, []string) (string, string)
//   - SubmoduleStatus(root string) (string, error)
//
// 未實作時頁面會降級顯示；實作後自動切換為真實資料。全部方法不得 panic、
// 不做寫入操作（只讀探測與唯讀 git 查詢），且可安全在 UI 主線程以外呼叫。

// submoduleStatusTimeout 是 git submodule status 的查詢逾時。
const submoduleStatusTimeout = 15 * time.Second

// scriptInterpreter 描述某類腳本實際使用的解釋器。
type scriptInterpreter struct {
	// name 是顯示與診斷用的解釋器名稱（如 "bash"、"pwsh"）。
	name string
	// path 是解析到的可執行檔路徑；空字串表示找不到。
	path string
	// args 是解釋器在腳本路徑之前要傳的固定參數。
	args []string
}

// ScriptRisk 判斷腳本是否含危險命令，回傳危險標記與可顯示的原因。
//
// 判定由內建的 DangerousPatterns 逐行比對（大小寫不敏感）；原因為
// 「<本地化危險標籤>: <命中規則>」的短句，供確認對話框直接顯示。
func (a *App) ScriptRisk(s project.Script) (bool, string) {
	risk, pattern := ScriptRisk(s)
	if !risk {
		return false, ""
	}
	label := "DANGER"
	if a != nil {
		label = a.T("status.dangerous")
	}
	return true, label + ": " + pattern
}

// ScriptRunnable 依當前作業系統與解釋器可用性判斷腳本能否執行。
//
// 回傳值：(可運行, 失敗原因 i18n key, 原因參數)。可運行時後兩者為空；
// 不可運行時 reasonKey 為 "scripts.interpreterMissing"（含缺少的解釋器名）
// 或 "scripts.unsupportedType"（含副檔名/類型）。
func (a *App) ScriptRunnable(s project.Script) (bool, string, string) {
	kind := strings.ToLower(strings.TrimSpace(s.Kind))
	switch kind {
	case project.ScriptKindBat:
		if runtime.GOOS == "windows" {
			if cmdShell() != "" {
				return true, "", ""
			}
			return false, "scripts.interpreterMissing", "cmd.exe"
		}
		return false, "scripts.interpreterMissing", "cmd.exe"
	case project.ScriptKindSh:
		interp := bashInterpreter()
		if interp.path != "" {
			return true, "", ""
		}
		return false, "scripts.interpreterMissing", interp.name
	case project.ScriptKindPS1:
		interp := powerShellInterpreter()
		if interp.path != "" {
			return true, "", ""
		}
		return false, "scripts.interpreterMissing", interp.name
	default:
		ext := strings.TrimSpace(filepath.Ext(s.Path))
		if ext == "" {
			ext = kind
		}
		return false, "scripts.unsupportedType", ext
	}
}

// ScriptCommandPreview 產生人類可讀的命令預覽與工作目錄（僅顯示用途）。
//
// 實際執行仍以 argv 直傳（見 RunScript），此處只做等價的字串呈現；
// 參數中含敏感鍵（password/token/secret 等）時值以 *** 遮蔽。
func (a *App) ScriptCommandPreview(s project.Script, extraArgs []string) (string, string) {
	dir := filepath.Dir(s.Path)
	kind := strings.ToLower(strings.TrimSpace(s.Kind))
	args := make([]string, 0, len(extraArgs))
	for _, arg := range extraArgs {
		args = append(args, maskPreviewArg(arg))
	}
	quotedArgs := ""
	if len(args) > 0 {
		quotedArgs = " " + strings.Join(quotePreviewArgs(args), " ")
	}
	scriptPath := quotePreviewArg(s.Path)
	switch kind {
	case project.ScriptKindBat:
		shell := cmdShell()
		if shell == "" {
			shell = "cmd.exe"
		}
		return shell + " /d /c " + scriptPath + quotedArgs, dir
	case project.ScriptKindSh:
		interp := bashInterpreter()
		name := interp.name
		if name == "" {
			name = "bash"
		}
		return name + " " + scriptPath + quotedArgs, dir
	case project.ScriptKindPS1:
		interp := powerShellInterpreter()
		name := interp.name
		if name == "" {
			name = "powershell"
		}
		prefix := strings.Join(interp.args, " ")
		if prefix != "" {
			prefix += " "
		}
		return name + " " + prefix + "-File " + scriptPath + quotedArgs, dir
	default:
		return scriptPath + quotedArgs, dir
	}
}

// SubmoduleStatus 在專案根執行唯讀的 `git submodule status --recursive`。
//
// root 必須是含 git 資訊的目錄；非 Git 專案回傳明確錯誤（供維護頁顯示）。
// 逾時 15 秒；只讀操作，不修改任何 Git 狀態。
func (a *App) SubmoduleStatus(root string) (string, error) {
	root = strings.TrimSpace(root)
	if root == "" {
		return "", errors.New("專案根目錄為空")
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return "", fmt.Errorf("解析專案路徑失敗：%w", err)
	}
	abs = filepath.Clean(abs)
	if info, statErr := os.Stat(abs); statErr != nil || !info.IsDir() {
		return "", fmt.Errorf("專案目錄不存在：%s", abs)
	}
	if !hasGitMetadata(abs) {
		if a != nil {
			return "", errors.New(a.T("maintenance.noRepository"))
		}
		return "", errors.New("目前專案不是 Git 倉庫，或沒有可更新的子模組")
	}
	gitPath := ""
	if a != nil {
		tools := a.Tools()
		if tools.Git.Found && strings.TrimSpace(tools.Git.Path) != "" {
			gitPath = tools.Git.Path
		}
	}
	if gitPath == "" {
		if resolved, lookErr := exec.LookPath("git"); lookErr == nil {
			gitPath = resolved
		}
	}
	if gitPath == "" {
		if a != nil {
			return "", errors.New(a.T("error.toolNotFound", "tool", "git"))
		}
		return "", errors.New("找不到 git 可執行檔")
	}

	runCtx, cancel := context.WithTimeout(context.Background(), submoduleStatusTimeout)
	defer cancel()
	cmd := exec.CommandContext(runCtx, gitPath, "submodule", "status", "--recursive")
	cmd.Dir = abs
	env := []string{"GIT_TERMINAL_PROMPT=0", "GIT_PAGER=cat", "LC_ALL=C"}
	if a != nil {
		env = append(env, a.extraEnvEntries()...)
	}
	cmd.Env = mergeEnvList(os.Environ(), env)
	output, runErr := cmd.CombinedOutput()
	text := strings.TrimRight(string(output), "\r\n")
	if runErr != nil {
		if runCtx.Err() == context.DeadlineExceeded {
			return text, fmt.Errorf("git submodule status 逾時（%s）", submoduleStatusTimeout)
		}
		detail := strings.TrimSpace(text)
		if detail == "" {
			detail = runErr.Error()
		}
		return text, fmt.Errorf("git submodule status 失敗：%s", lastNonEmptyLine(detail))
	}
	return text, nil
}

// lastNonEmptyLine 取多行文字的最後一個非空行（錯誤摘要用）。
func lastNonEmptyLine(text string) string {
	lines := strings.Split(text, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if line := strings.TrimSpace(lines[i]); line != "" {
			return line
		}
	}
	return ""
}

// hasGitMetadata 判斷目錄是否含 Git 資訊（.git 目錄或 worktree 的 .git 檔案）。
func hasGitMetadata(root string) bool {
	if info, err := os.Stat(filepath.Join(root, ".git")); err == nil {
		return info.IsDir() || info.Mode().IsRegular()
	}
	// 極少數情況（bare/gitdir 佈局）：有 .gitmodules 也視為可查詢。
	if info, err := os.Stat(filepath.Join(root, ".gitmodules")); err == nil && info.Mode().IsRegular() {
		return true
	}
	return false
}

// cmdShell 回傳 Windows 命令直譯器路徑（COMSPEC 或 cmd.exe）。
func cmdShell() string {
	if strings.TrimSpace(runtime.GOOS) != "windows" {
		return ""
	}
	if comspec := strings.TrimSpace(os.Getenv("COMSPEC")); comspec != "" {
		if info, err := os.Stat(comspec); err == nil && !info.IsDir() {
			return comspec
		}
	}
	if resolved, err := exec.LookPath("cmd.exe"); err == nil {
		return resolved
	}
	systemRoot := strings.TrimSpace(os.Getenv("SystemRoot"))
	if systemRoot != "" {
		candidate := filepath.Join(systemRoot, "System32", "cmd.exe")
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
	}
	return ""
}

// bashInterpreter 解析 bash：先查 PATH，再回退 MSYS2/Git for Windows 常見路徑。
func bashInterpreter() scriptInterpreter {
	interp := scriptInterpreter{name: "bash"}
	if resolved, err := exec.LookPath("bash"); err == nil && resolved != "" {
		interp.path = resolved
		return interp
	}
	if runtime.GOOS == "windows" {
		for _, candidate := range []string{
			`C:\tools\msys64\usr\bin\bash.exe`,
			`C:\Program Files\Git\bin\bash.exe`,
		} {
			if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() {
				interp.path = candidate
				return interp
			}
		}
	}
	return interp
}

// powerShellInterpreter 解析 PowerShell：優先 pwsh，其次 Windows PowerShell。
func powerShellInterpreter() scriptInterpreter {
	for _, name := range []string{"pwsh", "powershell"} {
		if resolved, err := exec.LookPath(name); err == nil && resolved != "" {
			return scriptInterpreter{
				name: name,
				path: resolved,
				args: []string{"-NoProfile", "-ExecutionPolicy", "Bypass"},
			}
		}
	}
	name := "powershell"
	if runtime.GOOS != "windows" {
		name = "pwsh"
	}
	return scriptInterpreter{
		name: name,
		args: []string{"-NoProfile", "-ExecutionPolicy", "Bypass"},
	}
}

// sensitiveArgKeys 是命令預覽需要遮蔽的參數鍵（小寫、不含前置破折號）。
var sensitiveArgKeys = []string{
	"password", "passwd", "pwd ", "pass", "token", "secret",
	"apikey", "api_key", "apisecret", "auth", "credential", "session", "cookie",
}

// maskPreviewArg 遮蔽參數中的敏感值（僅影響顯示，不影響實際執行）。
func maskPreviewArg(arg string) string {
	trimmed := strings.TrimLeft(arg, "-")
	lower := strings.ToLower(trimmed)
	// 參數鍵以 - 或 _ 分隔都視為同一鍵（--api-key 與 --api_key 等價）。
	normalized := strings.ReplaceAll(lower, "-", "_")
	for _, key := range sensitiveArgKeys {
		key = strings.TrimSpace(key)
		if key == "" {
			continue
		}
		if !strings.HasPrefix(normalized, key) {
			continue
		}
		rest := trimmed[len(key):]
		if rest == "" || (rest[0] != '=' && rest[0] != ':' && rest[0] != ' ') {
			continue
		}
		// 保留鍵與分隔符，值換成 ***。
		return arg[:len(arg)-len(rest)] + rest[:1] + "***"
	}
	return arg
}

// quotePreviewArg 在參數含空白或引號時加上雙引號（僅顯示用途，不做 shell 轉義）。
func quotePreviewArg(arg string) string {
	if arg == "" {
		return `""`
	}
	if strings.ContainsAny(arg, " \t\"") {
		return `"` + arg + `"`
	}
	return arg
}

// quotePreviewArgs 對多個參數逐一加引號。
func quotePreviewArgs(args []string) []string {
	out := make([]string, len(args))
	for i, arg := range args {
		out[i] = quotePreviewArg(arg)
	}
	return out
}

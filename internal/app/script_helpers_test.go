package app

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/kagurazakayashi/gf-build-all/internal/project"
)

// 以下是 internal/ui 頁面以 type assertion 探測的介面鏡像；
// 透過編譯期斷言確保 App 方法名與簽名與消費端完全一致。
type (
	scriptRiskProviderIface interface {
		ScriptRisk(project.Script) (bool, string)
	}
	scriptRunnableProviderIface interface {
		ScriptRunnable(project.Script) (bool, string, string)
	}
	scriptPreviewProviderIface interface {
		ScriptCommandPreview(project.Script, []string) (string, string)
	}
	submoduleStatusProviderIface interface {
		SubmoduleStatus(string) (string, error)
	}
)

var (
	_ scriptRiskProviderIface      = (*App)(nil)
	_ scriptRunnableProviderIface  = (*App)(nil)
	_ scriptPreviewProviderIface   = (*App)(nil)
	_ submoduleStatusProviderIface = (*App)(nil)
)

// writeTempScript 在 t.TempDir 中建立指定副檔名的腳本檔，回傳 project.Script。
func writeTempScript(t *testing.T, name, content string) project.Script {
	t.Helper()
	path := filepath.Join(tempDir(t), name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("建立臨時腳本失敗：%v", err)
	}
	kind := strings.TrimPrefix(strings.ToLower(filepath.Ext(name)), ".")
	return project.Script{Name: name, Path: path, Kind: kind}
}

// TestScriptRiskMethod 驗證危險腳本判定與可顯示原因。
func TestScriptRiskMethod(t *testing.T) {
	a := newTestApp(t)

	dangerous := writeTempScript(t, "danger.bat", "@echo off\r\ngit reset --hard HEAD\r\n")
	risk, reason := a.ScriptRisk(dangerous)
	if !risk {
		t.Fatal("應判定為危險腳本")
	}
	if !strings.Contains(reason, "reset --hard") {
		t.Fatalf("原因未包含命中規則：%q", reason)
	}
	if !strings.Contains(reason, a.T("status.dangerous")) {
		t.Fatalf("原因未包含本地化危險標籤：%q", reason)
	}

	safe := writeTempScript(t, "safe.sh", "go build ./...\n")
	if risk, reason := a.ScriptRisk(safe); risk || reason != "" {
		t.Fatalf("安全腳本被誤判：risk=%v reason=%q", risk, reason)
	}

	missing := project.Script{Name: "missing.bat", Path: filepath.Join(tempDir(t), "missing.bat"), Kind: "bat"}
	if risk, _ := a.ScriptRisk(missing); risk {
		t.Fatal("不存在的腳本不應判定為危險")
	}
}

// TestScriptRunnable 驗證各腳本類型在當前平台的可運行性判定。
func TestScriptRunnable(t *testing.T) {
	a := newTestApp(t)

	// 未知類型：一律不可運行，並回報不支援的類型名稱。
	unknown := project.Script{Name: "run.xyz", Path: "/tmp/run.xyz", Kind: "xyz"}
	if ok, reasonKey, arg := a.ScriptRunnable(unknown); ok || reasonKey != "scripts.unsupportedType" || arg != ".xyz" {
		t.Fatalf("未知類型判定不正確：ok=%v key=%q arg=%q", ok, reasonKey, arg)
	}

	// BAT：Windows 需 cmd.exe；其它平台不可運行。
	bat := project.Script{Name: "a.bat", Path: "/tmp/a.bat", Kind: "bat"}
	batOK, batKey, batArg := a.ScriptRunnable(bat)
	if runtime.GOOS == "windows" {
		if !batOK || batKey != "" || batArg != "" {
			t.Fatalf("Windows 上 BAT 應可運行：ok=%v key=%q arg=%q", batOK, batKey, batArg)
		}
	} else if batOK || batKey != "scripts.interpreterMissing" || batArg != "cmd.exe" {
		t.Fatalf("非 Windows 上 BAT 應不可運行：ok=%v key=%q arg=%q", batOK, batKey, batArg)
	}

	// SH：取決於 bash 是否存在（PATH 或 MSYS2/Git 常見路徑）。
	sh := project.Script{Name: "a.sh", Path: "/tmp/a.sh", Kind: "sh"}
	bashAvailable := bashInterpreter().path != ""
	shOK, shKey, shArg := a.ScriptRunnable(sh)
	if bashAvailable && (!shOK || shKey != "") {
		t.Fatalf("bash 存在時 SH 應可運行：ok=%v key=%q", shOK, shKey)
	}
	if !bashAvailable && (shOK || shKey != "scripts.interpreterMissing" || shArg != "bash") {
		t.Fatalf("bash 缺失時 SH 應不可運行：ok=%v key=%q arg=%q", shOK, shKey, shArg)
	}

	// PS1：取決於 pwsh/powershell 是否存在。
	ps1 := project.Script{Name: "a.ps1", Path: "/tmp/a.ps1", Kind: "ps1"}
	psAvailable := powerShellInterpreter().path != ""
	psOK, psKey, psArg := a.ScriptRunnable(ps1)
	if psAvailable {
		if !psOK || psKey != "" {
			t.Fatalf("PowerShell 存在時 PS1 應可運行：ok=%v key=%q", psOK, psKey)
		}
	} else if psOK || psKey != "scripts.interpreterMissing" || strings.TrimSpace(psArg) == "" {
		t.Fatalf("PowerShell 缺失時 PS1 應不可運行：ok=%v key=%q arg=%q", psOK, psKey, psArg)
	}

	// 類型大小寫不敏感（UI 掃描結果可能是小寫，但呼叫端可能傳入大寫）。
	upper := project.Script{Name: "a.BAT", Path: "/tmp/a.BAT", Kind: "BAT"}
	if ok, _, _ := a.ScriptRunnable(upper); ok != batOK {
		t.Fatalf("類型判定未忽略大小寫：ok=%v 預期 %v", ok, batOK)
	}
}

// TestScriptCommandPreview 驗證命令預覽與敏感參數遮蔽。
func TestScriptCommandPreview(t *testing.T) {
	a := newTestApp(t)

	bat := writeTempScript(t, "build all.bat", "@echo off\n")
	preview, dir := a.ScriptCommandPreview(bat, []string{"--token=secret", "--port", "8080"})
	if dir != filepath.Dir(bat.Path) {
		t.Fatalf("工作目錄不正確：%q", dir)
	}
	if !strings.Contains(preview, "cmd.exe") && !strings.Contains(strings.ToLower(preview), "cmd") {
		t.Fatalf("BAT 預覽缺少命令直譯器：%q", preview)
	}
	if !strings.Contains(preview, `"`+bat.Path+`"`) {
		t.Fatalf("含空白的腳本路徑未加引號：%q", preview)
	}
	if !strings.Contains(preview, "--token=***") {
		t.Fatalf("敏感參數未被遮蔽：%q", preview)
	}
	if strings.Contains(preview, "secret") {
		t.Fatalf("敏感值洩漏：%q", preview)
	}
	if !strings.Contains(preview, "--port 8080") {
		t.Fatalf("一般參數保留不正確：%q", preview)
	}

	sh := writeTempScript(t, "deploy.sh", "echo hi\n")
	shPreview, shDir := a.ScriptCommandPreview(sh, []string{"-v"})
	if shDir != filepath.Dir(sh.Path) || !strings.Contains(shPreview, "bash") {
		t.Fatalf("SH 預覽不正確：cmd=%q dir=%q", shPreview, shDir)
	}
	if !strings.Contains(shPreview, "-v") {
		t.Fatalf("SH 額外參數遺失：%q", shPreview)
	}

	ps1 := writeTempScript(t, "task.ps1", "Write-Output hi\n")
	psPreview, psDir := a.ScriptCommandPreview(ps1, nil)
	if psDir != filepath.Dir(ps1.Path) || !strings.Contains(psPreview, "-File") {
		t.Fatalf("PS1 預覽不正確：cmd=%q dir=%q", psPreview, psDir)
	}

	unknown := project.Script{Name: "x.txt", Path: filepath.Join(tempDir(t), "x.txt"), Kind: "txt"}
	if cmd, d := a.ScriptCommandPreview(unknown, nil); cmd == "" || d == "" {
		t.Fatalf("未知類型預覽不應為空：cmd=%q dir=%q", cmd, d)
	}
}

// TestMaskPreviewArg 驗證敏感參數遮蔽規則。
func TestMaskPreviewArg(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"--password=abc123", "--password=***"},
		{"--token:xyz", "--token:***"},
		{"api_key=value", "api_key=***"},
		{"--api-key=value", "--api-key=***"},
		{"--secret value", "--secret ***"},
		{"--port", "--port"},
		{"--port=8080", "--port=8080"},
		{"normal-arg", "normal-arg"},
		{"--passenger=1", "--passenger=1"}, // 前綴相似但非敏感鍵
	}
	for _, tc := range cases {
		if got := maskPreviewArg(tc.in); got != tc.want {
			t.Errorf("maskPreviewArg(%q)=%q，預期 %q", tc.in, got, tc.want)
		}
	}
}

// TestSubmoduleStatusNonGit 驗證非 Git 目錄回傳明確錯誤。
func TestSubmoduleStatusNonGit(t *testing.T) {
	a := newTestApp(t)
	dir := tempDir(t)
	out, err := a.SubmoduleStatus(dir)
	if err == nil {
		t.Fatalf("非 Git 目錄應回傳錯誤，實際輸出：%q", out)
	}
	if out != "" {
		t.Fatalf("非 Git 目錄不應有輸出：%q", out)
	}
	if !strings.Contains(err.Error(), "Git") && !strings.Contains(err.Error(), "git") {
		t.Fatalf("錯誤訊息未說明原因：%v", err)
	}

	if _, err := a.SubmoduleStatus(""); err == nil {
		t.Fatal("空路徑應回傳錯誤")
	}
	missing := filepath.Join(tempDir(t), "not-exist")
	if _, err := a.SubmoduleStatus(missing); err == nil {
		t.Fatal("不存在的目錄應回傳錯誤")
	}
}

// TestSubmoduleStatusGitRepo 在臨時 Git 倉庫上驗證唯讀查詢可成功。
func TestSubmoduleStatusGitRepo(t *testing.T) {
	gitPath, err := exec.LookPath("git")
	if err != nil {
		t.Skip("找不到 git，跳過 Git 倉庫測試")
	}
	a := newTestApp(t)
	dir := tempDir(t)

	initCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	initCmd := exec.CommandContext(initCtx, gitPath, "init", "-q")
	initCmd.Dir = dir
	if output, initErr := initCmd.CombinedOutput(); initErr != nil {
		t.Skipf("git init 失敗（環境限制）：%v %s", initErr, output)
	}

	out, err := a.SubmoduleStatus(dir)
	if err != nil {
		t.Fatalf("Git 倉庫查詢失敗：%v（輸出：%q）", err, out)
	}
	// 全新倉庫沒有子模組，輸出應為空字串（允許尾端換行已去除）。
	if strings.TrimSpace(out) != "" {
		t.Fatalf("空倉庫不應有子模組輸出：%q", out)
	}
}

package deploy

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// cleanupTempTree 在測試結束時先於 t.TempDir 的自動清理刪除指定路徑。
//
// 原因（Windows 偶發 flaky）：Install 會把目前的測試執行檔（數 MB）複製到
// 臨時目錄；防毒/索引服務常在新建立的 exe 上短暫持有句柄，檔案刪除會先進入
// delete-pending 狀態，緊接著 t.TempDir 的自動 RemoveAll 就可能回報
// "The directory is not empty"（目錄項尚未完全消失），造成與產品無關的紅燈。
//
// t.Cleanup 為 LIFO、且 t.TempDir 的清理是在其被呼叫時註冊，因此本函式（在
// t.TempDir 之後呼叫）會先執行；用短暫重試吸收 delete-pending/sharing 視窗。
// 最終仍失敗時不主動報錯，避免清理問題掩蓋真正的測試結果。
func cleanupTempTree(t *testing.T, paths ...string) {
	t.Helper()
	t.Cleanup(func() {
		for _, path := range paths {
			if path == "" {
				continue
			}
			for attempt := 0; attempt < 20; attempt++ {
				_ = os.RemoveAll(path)
				if _, err := os.Stat(path); os.IsNotExist(err) {
					break
				}
				time.Sleep(time.Duration(10*(attempt+1)) * time.Millisecond)
			}
		}
	})
}

func TestDefaultTarget(t *testing.T) {
	root := t.TempDir()
	target, err := DefaultTarget(root)
	if err != nil {
		t.Fatalf("DefaultTarget 失敗：%v", err)
	}
	var want string
	if runtime.GOOS == "windows" {
		want = filepath.Join(root, "GFBuildAll.exe")
	} else {
		want = filepath.Join(root, "build", "gf-build-all", "gf-build-all")
	}
	if target != want {
		t.Errorf("DefaultTarget = %q，期待 %q", target, want)
	}
}

func TestDefaultTargetInvalidRoot(t *testing.T) {
	if _, err := DefaultTarget(""); !errors.Is(err, ErrInvalidRoot) {
		t.Errorf("空路徑應回傳 ErrInvalidRoot，得到 %v", err)
	}
	if _, err := DefaultTarget(filepath.Join(t.TempDir(), "missing")); !errors.Is(err, ErrInvalidRoot) {
		t.Errorf("不存在的目錄應回傳 ErrInvalidRoot，得到 %v", err)
	}
}

func TestInstall(t *testing.T) {
	root := t.TempDir()
	cleanupTempTree(t, root)
	result, err := Install(Options{ProjectRoot: root})
	if err != nil {
		t.Fatalf("Install 失敗：%v", err)
	}
	if result.Size <= 0 {
		t.Errorf("Size = %d，應大於 0", result.Size)
	}
	if len(result.SHA256) != 64 {
		t.Errorf("SHA256 = %q，長度應為 64", result.SHA256)
	}
	info, err := os.Stat(result.Target)
	if err != nil {
		t.Fatalf("目標檔案不存在：%v", err)
	}
	if info.Size() != result.Size {
		t.Errorf("目標大小 = %d，Result.Size = %d", info.Size(), result.Size)
	}
	sum, err := fileSHA256(result.Target)
	if err != nil {
		t.Fatalf("計算目標雜湊失敗：%v", err)
	}
	if sum != result.SHA256 {
		t.Errorf("目標雜湊 = %q，Result.SHA256 = %q", sum, result.SHA256)
	}

	// 目標已存在且未允許覆寫。
	if _, err := Install(Options{ProjectRoot: root}); !errors.Is(err, ErrTargetExists) {
		t.Errorf("重複安裝應回傳 ErrTargetExists，得到 %v", err)
	}
	// 允許覆寫時應成功。
	if _, err := Install(Options{ProjectRoot: root, Overwrite: true}); err != nil {
		t.Errorf("允許覆寫時應成功，得到 %v", err)
	}
}

func TestInstallCustomTargetCreatesParent(t *testing.T) {
	root := t.TempDir()
	cleanupTempTree(t, root)
	target := filepath.Join(root, "sub", "dir", "gf-build-all")
	if _, err := Install(Options{ProjectRoot: root, Target: target}); err != nil {
		t.Fatalf("Install 失敗：%v", err)
	}
	if info, err := os.Stat(target); err != nil || !info.Mode().IsRegular() {
		t.Errorf("自訂目標應被建立：%v", err)
	}
}

func TestInstallOutsideRoot(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(filepath.Dir(root), "outside.exe")
	if _, err := Install(Options{ProjectRoot: root, Target: outside}); !errors.Is(err, ErrOutsideRoot) {
		t.Errorf("專案根目錄外的目標應回傳 ErrOutsideRoot，得到 %v", err)
	}
	if _, err := Install(Options{ProjectRoot: root, Target: root}); !errors.Is(err, ErrOutsideRoot) {
		t.Errorf("目標為根目錄本身應回傳 ErrOutsideRoot，得到 %v", err)
	}
}

func TestInstallSameFile(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("無法取得執行檔路徑：%v", err)
	}
	exe, err = filepath.Abs(exe)
	if err != nil {
		t.Fatalf("無法解析執行檔路徑：%v", err)
	}
	root := filepath.Dir(exe)
	if _, err := Install(Options{ProjectRoot: root, Target: exe, Overwrite: true}); !errors.Is(err, ErrSameFile) {
		t.Errorf("安裝到執行中的檔案本身應回傳 ErrSameFile，得到 %v", err)
	}
}

func TestIsGitIgnoredNonGitRepo(t *testing.T) {
	root := t.TempDir()
	_, known := IsGitIgnored(root, filepath.Join(root, "GFBuildAll.exe"))
	if known {
		t.Error("非 Git 倉庫時 known 應為 false")
	}
}

// initGitRepo 在 dir 建立 Git 倉庫；git 不可用或失敗時跳過測試。
func initGitRepo(t *testing.T, dir string) {
	t.Helper()
	gitPath, err := exec.LookPath("git")
	if err != nil {
		t.Skip("測試環境沒有 git")
	}
	cmd := exec.Command(gitPath, "init")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Skipf("git init 失敗，略過：%v：%s", err, output)
	}
}

func TestIsGitIgnoredInRepo(t *testing.T) {
	root := t.TempDir()
	initGitRepo(t, root)
	if err := os.WriteFile(filepath.Join(root, ".gitignore"), []byte("GFBuildAll.exe\n"), 0o644); err != nil {
		t.Fatalf("寫入 .gitignore 失敗：%v", err)
	}
	ignored, known := IsGitIgnored(root, filepath.Join(root, "GFBuildAll.exe"))
	if !known || !ignored {
		t.Errorf("被忽略的檔案應回傳 (true,true)，得到 (%v,%v)", ignored, known)
	}
	ignored, known = IsGitIgnored(root, filepath.Join(root, "tracked.txt"))
	if !known || ignored {
		t.Errorf("未被忽略的檔案應回傳 (false,true)，得到 (%v,%v)", ignored, known)
	}
}

func TestInstallReportsGitIgnored(t *testing.T) {
	root := t.TempDir()
	cleanupTempTree(t, root)
	initGitRepo(t, root)

	// 以實際預設目標推導 .gitignore 條目：Windows 為 GFBuildAll.exe，
	// Linux 為 build/gf-build-all/gf-build-all。寫死單一平台名稱會讓另一平台
	// 的「被忽略」斷言失敗。
	target, err := DefaultTarget(root)
	if err != nil {
		t.Fatalf("DefaultTarget 失敗：%v", err)
	}
	rel, err := filepath.Rel(root, target)
	if err != nil {
		t.Fatalf("無法計算目標相對路徑：%v", err)
	}
	pattern := filepath.ToSlash(rel)
	if err := os.WriteFile(filepath.Join(root, ".gitignore"), []byte(pattern+"\n"), 0o644); err != nil {
		t.Fatalf("寫入 .gitignore 失敗：%v", err)
	}

	result, err := Install(Options{ProjectRoot: root})
	if err != nil {
		t.Fatalf("Install 失敗：%v", err)
	}
	if !result.GitIgnored {
		t.Errorf("目標 %s 已被 .gitignore（%s）忽略，Result.GitIgnored 應為 true：%+v",
			rel, pattern, result)
	}
}

func TestSourceFileSHA256Helper(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file.txt")
	if err := os.WriteFile(path, []byte("abc"), 0o644); err != nil {
		t.Fatalf("寫入檔案失敗：%v", err)
	}
	sum, err := fileSHA256(path)
	if err != nil {
		t.Fatalf("fileSHA256 失敗：%v", err)
	}
	// "abc" 的 SHA256。
	const want = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
	if sum != want {
		t.Errorf("SHA256 = %q，期待 %q", sum, want)
	}
}

// Package deploy 提供「把本程式自身安裝（複製）到目標專案倉庫」的能力。
//
// 依 docs/architecture.md §2.7 與 Lead 決策 Q-2：
//   - 預設目標：Windows 為 <repo>\GFBuildAll.exe；Linux 為
//     <repo>/build/gf-build-all/gf-build-all（兩者都已被目標倉庫的 .gitignore
//     覆蓋，Linux 端為 build/ 目錄）；
//   - 安裝前以 git check-ignore 檢查目標是否被忽略，未被忽略時只回報警告，
//     **不修改** 目標倉庫的 .gitignore；
//   - 複製流程為同目錄暫存檔 → 同步 → 重新命名覆蓋，並比對大小與 SHA256；
//   - 目標必須位於專案根目錄內，且不得是目前執行中的檔案本身。
package deploy

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

// 安裝流程可能回傳的哨兵錯誤；app 可用 errors.Is 對應到錯誤碼與提示。
var (
	// ErrInvalidRoot 表示專案根目錄不存在或不是目錄。
	ErrInvalidRoot = errors.New("deploy: 專案根目錄無效")
	// ErrOutsideRoot 表示目標路徑不在專案根目錄內。
	ErrOutsideRoot = errors.New("deploy: 目標路徑不在專案根目錄內")
	// ErrSameFile 表示來源與目標是同一個檔案（包含目前執行中的檔案）。
	ErrSameFile = errors.New("deploy: 來源與目標是同一個檔案")
	// ErrTargetExists 表示目標已存在且未允許覆寫。
	ErrTargetExists = errors.New("deploy: 目標檔案已存在（未允許覆寫）")
	// ErrBusy 表示目標檔案可能正在執行中或被占用，無法替換。
	ErrBusy = errors.New("deploy: 目標檔案可能正在執行中或被占用")
)

// Options 是安裝自身 exe 的參數。
type Options struct {
	// ProjectRoot 是已校驗的目標專案根目錄。
	ProjectRoot string
	// Target 是目的檔案絕對路徑；空字串時依平台使用預設目標。
	Target string
	// Overwrite 為 true 時允許覆寫已存在的目標。
	Overwrite bool
}

// Result 是一次安裝的結果。
type Result struct {
	// Target 是最終目的路徑（絕對路徑）。
	Target string
	// Size 是目的檔案大小（位元組）。
	Size int64
	// SHA256 是目的檔案的 SHA256 十六進位字串。
	SHA256 string
	// GitIgnored 表示目的路徑是否已被 .gitignore 忽略；false 可能代表
	// 「未被忽略」或「無法判斷」（呼叫端可再用 IsGitIgnored 取得 known）。
	GitIgnored bool
}

// Install 將目前執行檔複製到目標專案。
//
// 行為：
//  1. 來源為 os.Executable()（失敗即中止）；目標為 opts.Target，空時使用
//     DefaultTarget。
//  2. 目標必須位於 ProjectRoot 內（解析符號連結後比較），且不得與來源
//     是同一個檔案。
//  3. 目標已存在且 Overwrite=false 時回傳 ErrTargetExists。
//  4. 以同目錄暫存檔複製（權限 0644）→ fsync → 重新命名覆蓋；失敗會清除
//     暫存檔。
//  5. 複製後比對大小與 SHA256，不一致回傳錯誤（不假裝成功）。
//
// 本函式不會修改目標倉庫的 .gitignore；是否被忽略只寫入 Result。
func Install(opts Options) (Result, error) {
	root, err := normalizeRoot(opts.ProjectRoot)
	if err != nil {
		return Result{}, err
	}

	source, err := currentExecutable()
	if err != nil {
		return Result{}, err
	}
	srcInfo, err := os.Stat(source)
	if err != nil {
		return Result{}, fmt.Errorf("無法讀取目前執行檔資訊：%w", err)
	}
	if !srcInfo.Mode().IsRegular() {
		return Result{}, fmt.Errorf("目前執行檔不是一般檔案：%s", source)
	}

	target := strings.TrimSpace(opts.Target)
	if target == "" {
		target, err = DefaultTarget(root)
		if err != nil {
			return Result{}, err
		}
	}
	target, err = resolveTargetWithinRoot(root, target)
	if err != nil {
		return Result{}, err
	}

	// 來源與目標不得是同一個檔案（包含目前執行中的 exe）。
	if samePath(source, target) {
		return Result{}, fmt.Errorf("%w：%s", ErrSameFile, target)
	}
	if dstInfo, statErr := os.Stat(target); statErr == nil {
		if os.SameFile(srcInfo, dstInfo) {
			return Result{}, fmt.Errorf("%w：%s", ErrSameFile, target)
		}
		if !opts.Overwrite {
			return Result{}, fmt.Errorf("%w：%s", ErrTargetExists, target)
		}
		if !dstInfo.Mode().IsRegular() {
			return Result{}, fmt.Errorf("%w：目標不是一般檔案：%s", ErrTargetExists, target)
		}
	} else if !os.IsNotExist(statErr) {
		return Result{}, fmt.Errorf("無法檢查目標檔案：%w", statErr)
	}

	ignored, _ := IsGitIgnored(root, target)

	size, sum, err := copyAndVerify(source, target)
	if err != nil {
		return Result{}, err
	}
	return Result{Target: target, Size: size, SHA256: sum, GitIgnored: ignored}, nil
}

// DefaultTarget 回傳指定專案根目錄的預設安裝路徑。
//
// Windows：<root>/GFBuildAll.exe；Linux 與其它平台：
// <root>/build/gf-build-all/gf-build-all。
func DefaultTarget(projectRoot string) (string, error) {
	root, err := normalizeRoot(projectRoot)
	if err != nil {
		return "", err
	}
	if runtime.GOOS == "windows" {
		return filepath.Join(root, "GFBuildAll.exe"), nil
	}
	return filepath.Join(root, "build", "gf-build-all", "gf-build-all"), nil
}

// IsGitIgnored 查詢 path 是否被專案倉庫的 Git 忽略。
//
// 回傳 (ignored, known)：known=false 表示無法判斷（專案不是 Git 倉庫、
// git 不可用或查詢失敗），此時 UI 只提示「無法確認」，不顯示紅色警告。
// 本函式只查詢，不會修改 .gitignore。
func IsGitIgnored(projectRoot, path string) (bool, bool) {
	root, err := normalizeRoot(projectRoot)
	if err != nil {
		return false, false
	}
	gitPath, err := exec.LookPath("git")
	if err != nil {
		return false, false
	}
	cmd := exec.Command(gitPath, "check-ignore", "-q", "--", path)
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_PAGER=cat")
	runErr := cmd.Run()
	if runErr == nil {
		return true, true
	}
	var exitErr *exec.ExitError
	if errors.As(runErr, &exitErr) && exitErr.ExitCode() == 1 {
		return false, true
	}
	return false, false
}

// currentExecutable 取得目前執行檔路徑，並盡力解析符號連結與 Windows 短路徑。
func currentExecutable() (string, error) {
	path, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("無法取得目前執行檔路徑：%w", err)
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("無法解析目前執行檔路徑：%w", err)
	}
	if resolved, evalErr := filepath.EvalSymlinks(abs); evalErr == nil {
		return filepath.Clean(resolved), nil
	}
	return filepath.Clean(abs), nil
}

// normalizeRoot 驗證並正規化專案根目錄。
func normalizeRoot(projectRoot string) (string, error) {
	trimmed := strings.TrimSpace(projectRoot)
	if trimmed == "" {
		return "", fmt.Errorf("%w：路徑不得為空", ErrInvalidRoot)
	}
	abs, err := filepath.Abs(trimmed)
	if err != nil {
		return "", fmt.Errorf("%w：無法解析路徑：%v", ErrInvalidRoot, err)
	}
	root := filepath.Clean(abs)
	info, err := os.Stat(root)
	if err != nil || !info.IsDir() {
		return "", fmt.Errorf("%w：%s", ErrInvalidRoot, root)
	}
	return root, nil
}

// resolveTargetWithinRoot 驗證目標路徑位於 root 內（解析符號連結後比較）。
func resolveTargetWithinRoot(root, target string) (string, error) {
	path := strings.TrimSpace(target)
	if path == "" {
		return "", fmt.Errorf("%w：目標路徑不得為空", ErrOutsideRoot)
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("無法解析目標路徑：%w", err)
	}
	abs = filepath.Clean(abs)

	rootReal := resolveExistingAncestor(root)
	targetReal := resolveExistingAncestor(abs)
	rel, err := filepath.Rel(rootReal, targetReal)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("%w：%s", ErrOutsideRoot, abs)
	}
	if rel == "." {
		return "", fmt.Errorf("%w：目標不得為專案根目錄本身", ErrOutsideRoot)
	}
	return abs, nil
}

// samePath 判斷兩個路徑是否指向同一個位置（不區分大小寫，相容 Windows）。
func samePath(a, b string) bool {
	if infoA, err := os.Stat(a); err == nil {
		if infoB, err := os.Stat(b); err == nil {
			return os.SameFile(infoA, infoB)
		}
	}
	return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}

// copyAndVerify 以「暫存檔 + rename」複製來源到目標，並比對大小與 SHA256。
func copyAndVerify(source, target string) (int64, string, error) {
	dir := filepath.Dir(target)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return 0, "", fmt.Errorf("建立目標目錄失敗：%w", err)
	}

	src, err := os.Open(source)
	if err != nil {
		return 0, "", fmt.Errorf("讀取來源執行檔失敗：%w", err)
	}
	defer src.Close()

	tmp, err := os.CreateTemp(dir, ".gf-build-all-install-*.tmp")
	if err != nil {
		return 0, "", fmt.Errorf("建立安裝暫存檔失敗：%w", err)
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}

	hasher := sha256.New()
	written, err := io.Copy(io.MultiWriter(tmp, hasher), src)
	if err != nil {
		cleanup()
		return 0, "", fmt.Errorf("複製執行檔失敗：%w", err)
	}
	sum := hex.EncodeToString(hasher.Sum(nil))
	if err := tmp.Sync(); err != nil {
		cleanup()
		return 0, "", fmt.Errorf("同步安裝暫存檔失敗：%w", err)
	}
	if err := tmp.Chmod(0o644); err != nil {
		cleanup()
		return 0, "", fmt.Errorf("設定安裝檔權限失敗：%w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return 0, "", fmt.Errorf("關閉安裝暫存檔失敗：%w", err)
	}

	if err := os.Rename(tmpName, target); err != nil {
		_ = os.Remove(tmpName)
		return 0, "", fmt.Errorf("%w：%v", ErrBusy, err)
	}

	// 重新命名後再次校驗大小與內容雜湊，避免無聲損毀。
	dstInfo, err := os.Stat(target)
	if err != nil {
		return 0, "", fmt.Errorf("安裝後無法取得目標資訊：%w", err)
	}
	if dstInfo.Size() != written {
		return 0, "", fmt.Errorf("安裝後大小不一致：來源 %d bytes、目標 %d bytes（目標：%s）",
			written, dstInfo.Size(), target)
	}
	dstSum, err := fileSHA256(target)
	if err != nil {
		return 0, "", fmt.Errorf("安裝後無法計算目標雜湊：%w", err)
	}
	if dstSum != sum {
		return 0, "", fmt.Errorf("安裝後 SHA256 不一致（目標：%s）", target)
	}
	return written, sum, nil
}

// fileSHA256 計算指定檔案的 SHA256 十六進位字串。
func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	hasher := sha256.New()
	if _, err := io.Copy(hasher, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(hasher.Sum(nil)), nil
}

// resolveExistingAncestor 由深到淺尋找第一個存在的祖先，對它做
// EvalSymlinks 後再接回尚未存在的路徑片段。
func resolveExistingAncestor(path string) string {
	original := path
	remainder := make([]string, 0, 4)
	for {
		if resolved, err := filepath.EvalSymlinks(path); err == nil {
			for i := len(remainder) - 1; i >= 0; i-- {
				resolved = filepath.Join(resolved, remainder[i])
			}
			return filepath.Clean(resolved)
		}
		parent := filepath.Dir(path)
		if parent == path {
			return filepath.Clean(original)
		}
		remainder = append(remainder, filepath.Base(path))
		path = parent
	}
}

package build

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// 本套件回傳的哨兵錯誤；app 可用 errors.Is 對應到自己的錯誤碼。
var (
	// ErrNoProject 表示尚未開啟專案。
	ErrNoProject = errors.New("build: 尚未開啟專案")
	// ErrNoBackend 表示專案沒有 Go 後端（缺少 go.mod）。
	ErrNoBackend = errors.New("build: 專案沒有 Go 後端")
	// ErrNoFrontend 表示專案沒有 Flutter 前端（缺少 frontend/pubspec.yaml）。
	ErrNoFrontend = errors.New("build: 專案沒有 Flutter 前端")
	// ErrNotInitialized 表示必要子模組（go-build-all／flutter-build-all）未初始化。
	ErrNotInitialized = errors.New("build: 必要子模組未初始化")
	// ErrInvalidOption 表示參數或路徑非法。
	ErrInvalidOption = errors.New("build: 參數或路徑非法")
	// ErrOutsideRoot 表示目標路徑不在專案根目錄內。
	ErrOutsideRoot = errors.New("build: 目標路徑不在專案根目錄內")
)

// resolveRoot 解析並驗證建置根目錄。
//
// override 為空時使用 projectRoot；否則必須位於 projectRoot 內。
func resolveRoot(projectRoot, override string) (string, error) {
	projectRoot = filepath.Clean(projectRoot)
	candidate := strings.TrimSpace(override)
	if candidate == "" {
		return projectRoot, nil
	}
	resolved, err := resolveWithinRoot(projectRoot, candidate)
	if err != nil {
		return "", err
	}
	if !isDir(resolved) {
		return "", fmt.Errorf("%w：目錄不存在：%s", ErrInvalidOption, resolved)
	}
	return resolved, nil
}

// resolveWithinRoot 將 candidate 解析為絕對路徑，並確認它位於 root 內。
//
// candidate 可以是相對路徑（以 root 為基準）或絕對路徑；空字串代表 root
// 本身。回傳路徑已 filepath.Clean。此函式只做字串層級的包含檢查。
func resolveWithinRoot(root, candidate string) (string, error) {
	if strings.TrimSpace(root) == "" {
		return "", fmt.Errorf("%w：根目錄不得為空", ErrInvalidOption)
	}
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return "", fmt.Errorf("無法解析根目錄：%w", err)
	}
	rootAbs = filepath.Clean(rootAbs)

	resolved := strings.TrimSpace(candidate)
	if resolved == "" {
		return rootAbs, nil
	}
	if !filepath.IsAbs(resolved) {
		resolved = filepath.Join(rootAbs, resolved)
	}
	resolved, err = filepath.Abs(resolved)
	if err != nil {
		return "", fmt.Errorf("無法解析目標路徑：%w", err)
	}
	resolved = filepath.Clean(resolved)

	rel, err := filepath.Rel(rootAbs, resolved)
	if err != nil {
		return "", fmt.Errorf("%w：無法比較路徑：%v", ErrOutsideRoot, err)
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("%w：%s", ErrOutsideRoot, resolved)
	}
	return resolved, nil
}

// requireChildDir 回傳 root 內指定的子目錄路徑，並拒絕 root 本身。
func requireChildDir(root, candidate string) (string, error) {
	resolved, err := resolveWithinRoot(root, candidate)
	if err != nil {
		return "", err
	}
	if resolved == root {
		return "", fmt.Errorf("%w：目標不得為專案根目錄本身", ErrInvalidOption)
	}
	return resolved, nil
}

// checkWritable 在 dir 內建立並刪除暫存檔，確認可寫入。
//
// dir 不存在時回傳錯誤（呼叫端可先確保目錄存在或把建立步驟放進計畫）。
func checkWritable(dir string) error {
	probe, err := os.CreateTemp(dir, ".gf-build-all-write-*")
	if err != nil {
		return fmt.Errorf("目錄不可寫入：%s：%w", dir, err)
	}
	name := probe.Name()
	_ = probe.Close()
	_ = os.Remove(name)
	return nil
}

// isDir 判斷路徑是否為目錄。
func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// isFile 判斷路徑是否為一般檔案。
func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

// onOff 將布林轉為工具的 on/off 旗標值。
func onOff(value bool) string {
	if value {
		return "on"
	}
	return "off"
}

// boolPtr 回傳 bool 指標（方便建構 Options 與測試）。
func boolPtr(value bool) *bool {
	v := value
	return &v
}

// intPtr 回傳 int 指標。
func intPtr(value int) *int {
	v := value
	return &v
}

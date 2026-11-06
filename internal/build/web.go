package build

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/kagurazakayashi/gf-build-all/internal/project"
)

// WebDeployOptions 是 Web 產物部署到後端 web_dist 的參數。
type WebDeployOptions struct {
	// Root 是倉庫根目錄；空字串時使用已開啟專案的根目錄。
	Root string
	// Name 是輸出名稱；空字串時由 frontend/bin 下的 *_web 目錄推導。
	Name string
	// Version 是產物版本；空字串時同上。
	Version string
	// TargetDir 是部署目標；空字串時為 <repo>/internal/server/web_dist。
	TargetDir string
	// Placeholder 保留欄位：依 requirements FR-F-4 與 build_web.bat，
	// 沒有 index.html 時一律建立 embed_placeholder（Go embed 需要），
	// 因此目前無論值為何都會建立佔位檔。
	Placeholder bool
}

// WebDeploy 建構 Web 產物部署計畫（純檔案操作）。
//
// 行為對齊 build_web.bat 的③④⑤步，並修復 sh 版沒有佔位檔兜底的缺陷：
//  1. 解析來源目錄（精確名稱優先，否則掃描唯一的 *_web，多個取最新）；
//  2. 整體移除舊的 web_dist；
//  3. 移動來源到 web_dist（同卷 rename，跨卷複製後刪除來源）；
//  4. 沒有 index.html 時建立 embed_placeholder；
//  5. 驗證 index.html 或 embed_placeholder 存在。
//
// 目標目錄必須位於專案根目錄內且不得是根目錄本身；未被 Git 忽略時只警告，
// 不會修改 .gitignore。
func WebDeploy(p *project.Project, o WebDeployOptions) (*Plan, error) {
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
		return nil, fmt.Errorf("%w：Web 部署必須使用專案根目錄（%s）", ErrInvalidOption, projectRoot)
	}
	binDir := p.Frontend.BinDir
	if !isDir(binDir) {
		return nil, fmt.Errorf("%w：frontend/bin 不存在，請先完成 Web 建置：%s", ErrInvalidOption, binDir)
	}

	target := strings.TrimSpace(o.TargetDir)
	if target == "" {
		target = p.Frontend.WebDistDeployDir
	}
	if target == "" {
		target = filepath.Join(root, "internal", "server", "web_dist")
	}
	targetDir, err := resolveExistingAncestorWithinRoot(root, target)
	if err != nil {
		return nil, err
	}
	if targetDir == root {
		return nil, fmt.Errorf("%w：部署目標不得為專案根目錄本身", ErrInvalidOption)
	}

	name := strings.TrimSpace(o.Name)
	version := strings.TrimSpace(o.Version)
	var sourceDir string

	plan := &Plan{
		Kind:        KindWebDeploy,
		Title:       "Web 部署",
		ProjectRoot: root,
	}
	if ignored, known := gitIgnoreStatus(root, targetDir); known && !ignored {
		plan.Warnings = append(plan.Warnings, fmt.Sprintf(
			"部署目標 %s 未被 Git 忽略，部署後可能出現在 git status（請手動加入 .gitignore；本程式不會修改它）",
			targetDir))
	} else if !known {
		plan.Warnings = append(plan.Warnings,
			"無法確認部署目標是否被 Git 忽略（非 Git 倉庫或 git 不可用），請自行確認")
	}

	indexPath := filepath.Join(targetDir, "index.html")
	placeholderPath := filepath.Join(targetDir, "embed_placeholder")

	plan.Steps = []Step{
		newFuncStep("解析 Web 建置產物", func(_ context.Context, emit func(string)) error {
			emitf := systemEmitter(emit)
			sources, err := findWebSources(binDir, name, version)
			if err != nil {
				return err
			}
			if len(sources) == 0 {
				emitf("未找到 Web 建置產物（%s/*_web）", binDir)
				return nil
			}
			sourceDir = sources[0]
			if len(sources) > 1 {
				emitf("找到 %d 個 Web 產物目錄，使用最新的：%s", len(sources), sourceDir)
			}
			emitf("使用 Web 建置產物：%s", sourceDir)
			return nil
		}, false),
		newFuncStep("清除舊的 Web 部署目錄", func(_ context.Context, emit func(string)) error {
			emitf := systemEmitter(emit)
			if err := os.RemoveAll(targetDir); err != nil {
				return fmt.Errorf("清除舊的 Web 部署目錄失敗（可能被執行中的後端占用）：%w", err)
			}
			emitf("已清除：%s", targetDir)
			return nil
		}, false),
		newFuncStep("移動 Web 產物到部署目錄", func(_ context.Context, emit func(string)) error {
			emitf := systemEmitter(emit)
			if sourceDir == "" {
				emitf("沒有 Web 建置產物，跳過移動")
				return nil
			}
			if err := os.MkdirAll(filepath.Dir(targetDir), 0o755); err != nil {
				return fmt.Errorf("建立部署目錄的上層目錄失敗：%w", err)
			}
			if err := moveDir(sourceDir, targetDir); err != nil {
				return err
			}
			emitf("已移動：%s → %s", sourceDir, targetDir)
			return nil
		}, false),
		newFuncStep("確保 embed 佔位檔", func(_ context.Context, emit func(string)) error {
			emitf := systemEmitter(emit)
			if isFile(indexPath) {
				emitf("部署完成：找到 index.html")
				return nil
			}
			if err := os.MkdirAll(targetDir, 0o755); err != nil {
				return fmt.Errorf("建立 Web 部署目錄失敗：%w", err)
			}
			if err := os.WriteFile(placeholderPath, []byte(".\n"), 0o644); err != nil {
				return fmt.Errorf("建立 embed_placeholder 失敗：%w", err)
			}
			emitf("未找到 Web 建置產物，已建立 embed_placeholder 佔位檔（Go embed 需要）")
			return nil
		}, false),
		newFuncStep("驗證部署結果", func(_ context.Context, emit func(string)) error {
			emitf := systemEmitter(emit)
			if isFile(indexPath) || isFile(placeholderPath) {
				emitf("部署驗證通過：%s", targetDir)
				return nil
			}
			return fmt.Errorf("部署驗證失敗：%s 中沒有 index.html 或 embed_placeholder", targetDir)
		}, false),
	}
	return plan, nil
}

// webSource 是掃描到的 Web 產物目錄（依修改時間排序用）。
type webSource struct {
	path    string
	modTime time.Time
}

// findWebSources 尋找 frontend/bin 下的 Web 建置產物目錄。
//
// 精確名稱（<name>[_v<ver>]_web）優先；否則收集所有 *_web 目錄，依修改時間
// 由新到舊排序回傳。找不到時回傳空切片。
func findWebSources(binDir, name, ver string) ([]string, error) {
	entries, err := os.ReadDir(binDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("讀取 frontend/bin 失敗：%w", err)
	}
	candidates := make([]webSource, 0)
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		if !strings.HasSuffix(strings.ToLower(entry.Name()), "_web") {
			continue
		}
		path := filepath.Join(binDir, entry.Name())
		info, err := entry.Info()
		if err != nil {
			continue
		}
		candidates = append(candidates, webSource{path: path, modTime: info.ModTime()})
	}
	if len(candidates) == 0 {
		return nil, nil
	}

	exact := filepath.Clean(FrontendBinDir(binDir, name, ver, "web"))
	for _, candidate := range candidates {
		if strings.EqualFold(filepath.Clean(candidate.path), exact) {
			return []string{candidate.path}, nil
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].modTime.Equal(candidates[j].modTime) {
			return candidates[i].path < candidates[j].path
		}
		return candidates[i].modTime.After(candidates[j].modTime)
	})
	result := make([]string, 0, len(candidates))
	for _, candidate := range candidates {
		result = append(result, candidate.path)
	}
	return result, nil
}

// moveDir 將 src 目錄移動到 dst。
//
// 先嘗試 os.Rename（同卷直接移動）；失敗時（例如跨卷的 EXDEV）遞迴複製到
// dst 後刪除 src。dst 的父目錄會自動建立。
func moveDir(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return fmt.Errorf("建立部署目錄的上層目錄失敗：%w", err)
	}
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	if err := copyTree(src, dst); err != nil {
		return fmt.Errorf("移動 Web 產物失敗（rename 與複製皆失敗）：%w", err)
	}
	if err := os.RemoveAll(src); err != nil {
		return fmt.Errorf("已複製 Web 產物但無法移除來源目錄：%w", err)
	}
	return nil
}

// copyTree 遞迴複製目錄樹（一般檔案保留權限；符號連結與特殊檔略過）。
func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if entry.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		return copyFile(path, target, info.Mode().Perm())
	})
}

// copyFile 複製單一檔案並同步到磁碟。
func copyFile(src, dst string, perm os.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	if err := out.Sync(); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

// gitIgnoreStatus 查詢 path 是否被 Git 忽略。
//
// 回傳 (ignored, known)：known=false 表示無法判斷（非 Git 倉庫、git 不可用
// 或查詢失敗）；此時 ignored 無意義。實作以 `git check-ignore -q` 的退出碼
// 判定（0=被忽略、1=未忽略）。
func gitIgnoreStatus(projectRoot, path string) (bool, bool) {
	gitPath, err := exec.LookPath("git")
	if err != nil {
		return false, false
	}
	cmd := exec.Command(gitPath, "check-ignore", "-q", "--", path)
	cmd.Dir = projectRoot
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

// resolveExistingAncestorWithinRoot 驗證路徑位於 root 內，並解析既存祖先的
// 符號連結，避免透過 symlink 跳出專案根目錄。
func resolveExistingAncestorWithinRoot(root, candidate string) (string, error) {
	resolved, err := resolveWithinRoot(root, candidate)
	if err != nil {
		return "", err
	}
	rootReal := resolveExistingAncestor(root)
	targetReal := resolveExistingAncestor(resolved)
	rel, err := filepath.Rel(rootReal, targetReal)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("%w：%s（解析符號連結後）", ErrOutsideRoot, resolved)
	}
	return resolved, nil
}

// resolveExistingAncestor 由深到淺尋找第一個存在的祖先目錄，對它做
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

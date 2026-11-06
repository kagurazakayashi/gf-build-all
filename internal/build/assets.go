package build

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/kagurazakayashi/gf-build-all/internal/project"
)

// assetTargets 是 sync_assets.bat/.sh 的三個同步目標（相對於倉庫根目錄）。
var assetTargets = [][]string{
	{"frontend", "assets"},
	{"frontend", "packages", "mytongdypro_alert_visual_script", "assets"},
	{"alert_visual_script", "assets"},
}

// SyncAssets 建構共用資源同步計畫。
//
// 對齊 sync_assets.bat/.sh：來源為 <repo>/file/unit.json（單一真相來源），
// 目標為 frontend/assets、frontend/packages/mytongdypro_alert_visual_script/
// assets、alert_visual_script/assets。來源不存在時發出 SYSTEM 日誌並以成功
// 結束（與腳本一致，不算失敗）；目標目錄不存在時同樣只發跳過提示。
//
// 複製採「暫存檔 + rename」原子寫入，並在寫入後比對內容，確保同步結果與
// 來源一致。
func SyncAssets(p *project.Project) (*Plan, error) {
	root, err := mustProject(p)
	if err != nil {
		return nil, err
	}
	srcPath := filepath.Join(root, "file", "unit.json")

	targets := make([]string, 0, len(assetTargets))
	for _, parts := range assetTargets {
		dir := filepath.Join(append([]string{root}, parts...)...)
		targets = append(targets, dir)
	}

	step := newFuncStep("同步共用資源（unit.json）", func(_ context.Context, emit func(string)) error {
		emitf := systemEmitter(emit)
		if !isFile(srcPath) {
			emitf("file/unit.json 不存在，已跳過資源同步")
			return nil
		}
		data, err := os.ReadFile(srcPath)
		if err != nil {
			return fmt.Errorf("讀取 file/unit.json 失敗：%w", err)
		}
		copied := 0
		for _, dir := range targets {
			display := displayPath(root, dir)
			if !isDir(dir) {
				emitf("跳過（目錄不存在）：%s", display)
				continue
			}
			dst := filepath.Join(dir, "unit.json")
			if err := writeFileAtomic(dst, data, 0o644); err != nil {
				return fmt.Errorf("同步 unit.json 到 %s 失敗：%w", display, err)
			}
			after, err := os.ReadFile(dst)
			if err != nil {
				return fmt.Errorf("讀取同步結果 %s 失敗：%w", display, err)
			}
			if !bytes.Equal(after, data) {
				return fmt.Errorf("同步後內容不一致：%s", display)
			}
			emitf("unit.json → %s", display)
			copied++
		}
		if copied == 0 {
			emitf("沒有任何可同步的目標目錄")
		}
		return nil
	}, false)

	return &Plan{
		Kind:        KindSyncAssets,
		Title:       "資源同步",
		ProjectRoot: root,
		Steps:       []Step{step},
	}, nil
}

// displayPath 回傳相對 root 的顯示路徑；無法計算時回傳原路徑。
func displayPath(root, path string) string {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return path
	}
	return filepath.ToSlash(rel)
}

// writeFileAtomic 以「同目錄暫存檔 + rename」原子寫入檔案。
func writeFileAtomic(dstPath string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(dstPath)
	tmp, err := os.CreateTemp(dir, ".gf-build-all-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Chmod(tmpName, perm); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	if err := os.Rename(tmpName, dstPath); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return nil
}

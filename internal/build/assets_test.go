package build

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSyncAssetsCopies(t *testing.T) {
	root := t.TempDir()
	source := `{"units":["a","b"]}`
	writeFixtureFile(t, filepath.Join(root, "file", "unit.json"), source)

	targets := []string{
		filepath.Join(root, "frontend", "assets"),
		filepath.Join(root, "alert_visual_script", "assets"),
	}
	for _, dir := range targets {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("建立目標目錄失敗：%v", err)
		}
	}

	p, err := mustDetect(t, root)
	if err != nil {
		t.Fatalf("Detect 失敗：%v", err)
	}
	plan, err := SyncAssets(p)
	if err != nil {
		t.Fatalf("SyncAssets 失敗：%v", err)
	}
	if plan.Kind != KindSyncAssets {
		t.Errorf("Kind = %q", plan.Kind)
	}
	logs := runFuncSteps(t, plan)

	for _, dir := range targets {
		data, err := os.ReadFile(filepath.Join(dir, "unit.json"))
		if err != nil {
			t.Fatalf("目標 %s 應有 unit.json：%v", dir, err)
		}
		if string(data) != source {
			t.Errorf("目標 %s 內容 = %q，期待 %q", dir, data, source)
		}
	}
	if !findLog(logs, "packages/mytongdypro_alert_visual_script/assets") {
		t.Errorf("不存在的目標應有跳過提示，得到 %#v", logs)
	}
}

func TestSyncAssetsMissingSource(t *testing.T) {
	root := t.TempDir()
	p, err := mustDetect(t, root)
	if err != nil {
		t.Fatalf("Detect 失敗：%v", err)
	}
	plan, err := SyncAssets(p)
	if err != nil {
		t.Fatalf("SyncAssets 失敗：%v", err)
	}
	logs := runFuncSteps(t, plan)
	if !findLog(logs, "file/unit.json 不存在") {
		t.Errorf("來源不存在時應提示跳過，得到 %#v", logs)
	}
}

func TestSyncAssetsNoTargets(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, filepath.Join(root, "file", "unit.json"), "{}")
	p, err := mustDetect(t, root)
	if err != nil {
		t.Fatalf("Detect 失敗：%v", err)
	}
	plan, err := SyncAssets(p)
	if err != nil {
		t.Fatalf("SyncAssets 失敗：%v", err)
	}
	logs := runFuncSteps(t, plan)
	if !findLog(logs, "沒有任何可同步的目標目錄") {
		t.Errorf("沒有目標目錄時應提示，得到 %#v", logs)
	}
}

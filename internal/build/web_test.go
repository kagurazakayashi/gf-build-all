package build

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestWebDeployMovesArtifacts(t *testing.T) {
	root, p := newFixture(t)
	binDir := p.Frontend.BinDir
	srcDir := filepath.Join(binDir, "MyTongdy_v1.0.0_web")
	writeFixtureFile(t, filepath.Join(srcDir, "index.html"), "<html>ok</html>")
	writeFixtureFile(t, filepath.Join(srcDir, "assets", "app.js"), "console.log(1)\n")

	targetDir := filepath.Join(root, "internal", "server", "web_dist")
	writeFixtureFile(t, filepath.Join(targetDir, "old.txt"), "old")

	plan, err := WebDeploy(p, WebDeployOptions{Name: "MyTongdy", Version: "1.0.0"})
	if err != nil {
		t.Fatalf("WebDeploy 失敗：%v", err)
	}
	if plan.Kind != KindWebDeploy {
		t.Errorf("Kind = %q", plan.Kind)
	}
	logs := runFuncSteps(t, plan)

	data, err := os.ReadFile(filepath.Join(targetDir, "index.html"))
	if err != nil {
		t.Fatalf("部署後應有 index.html：%v", err)
	}
	if string(data) != "<html>ok</html>" {
		t.Errorf("index.html 內容 = %q", data)
	}
	if !isFile(filepath.Join(targetDir, "assets", "app.js")) {
		t.Error("子目錄檔案應一併搬移")
	}
	if isFile(filepath.Join(targetDir, "old.txt")) {
		t.Error("舊的 web_dist 內容應被清除")
	}
	if isDir(srcDir) {
		t.Error("部署後來源目錄應被移除（移動語義）")
	}
	if !findLog(logs, "index.html") {
		t.Errorf("日誌應提到 index.html，得到 %#v", logs)
	}
	if !findLog(plan.Warnings, "無法確認") {
		t.Errorf("非 Git 倉庫時應有無法確認忽略狀態的警告，得到 %#v", plan.Warnings)
	}
}

func TestWebDeployPlaceholder(t *testing.T) {
	root, p := newFixture(t)
	plan, err := WebDeploy(p, WebDeployOptions{})
	if err != nil {
		t.Fatalf("WebDeploy 失敗：%v", err)
	}
	logs := runFuncSteps(t, plan)

	targetDir := filepath.Join(root, "internal", "server", "web_dist")
	data, err := os.ReadFile(filepath.Join(targetDir, "embed_placeholder"))
	if err != nil {
		t.Fatalf("無產物時應建立 embed_placeholder：%v", err)
	}
	if string(data) != ".\n" {
		t.Errorf("embed_placeholder 內容 = %q，期待 %q", data, ".\n")
	}
	if !findLog(logs, "embed_placeholder") {
		t.Errorf("應警告已建立佔位檔，得到 %#v", logs)
	}
}

func TestWebDeployNewestArtifactWins(t *testing.T) {
	root, p := newFixture(t)
	binDir := p.Frontend.BinDir
	oldDir := filepath.Join(binDir, "old_web")
	newDir := filepath.Join(binDir, "new_web")
	writeFixtureFile(t, filepath.Join(oldDir, "index.html"), "old")
	writeFixtureFile(t, filepath.Join(newDir, "index.html"), "new")
	oldTime := time.Now().Add(-2 * time.Hour)
	newTime := time.Now().Add(-1 * time.Hour)
	if err := os.Chtimes(oldDir, oldTime, oldTime); err != nil {
		t.Fatalf("設定舊目錄時間失敗：%v", err)
	}
	if err := os.Chtimes(newDir, newTime, newTime); err != nil {
		t.Fatalf("設定新目錄時間失敗：%v", err)
	}

	plan, err := WebDeploy(p, WebDeployOptions{})
	if err != nil {
		t.Fatalf("WebDeploy 失敗：%v", err)
	}
	logs := runFuncSteps(t, plan)
	data, err := os.ReadFile(filepath.Join(root, "internal", "server", "web_dist", "index.html"))
	if err != nil {
		t.Fatalf("讀取部署結果失敗：%v", err)
	}
	if string(data) != "new" {
		t.Errorf("應使用最新的產物，得到 %q", data)
	}
	if !findLog(logs, "找到 2 個") {
		t.Errorf("多個產物時應警告，得到 %#v", logs)
	}
}

func TestWebDeployExactNamePreferred(t *testing.T) {
	root, p := newFixture(t)
	binDir := p.Frontend.BinDir
	exactDir := filepath.Join(binDir, "MyTongdy_v1.0.0_web")
	otherDir := filepath.Join(binDir, "Other_web")
	writeFixtureFile(t, filepath.Join(exactDir, "index.html"), "exact")
	writeFixtureFile(t, filepath.Join(otherDir, "index.html"), "other")

	plan, err := WebDeploy(p, WebDeployOptions{Name: "MyTongdy", Version: "1.0.0"})
	if err != nil {
		t.Fatalf("WebDeploy 失敗：%v", err)
	}
	runFuncSteps(t, plan)
	data, err := os.ReadFile(filepath.Join(root, "internal", "server", "web_dist", "index.html"))
	if err != nil {
		t.Fatalf("讀取部署結果失敗：%v", err)
	}
	if string(data) != "exact" {
		t.Errorf("應優先使用精確名稱的目錄，得到 %q", data)
	}
}

func TestWebDeployErrors(t *testing.T) {
	root, p := newFixture(t)

	if _, err := WebDeploy(p, WebDeployOptions{TargetDir: filepath.Join(filepath.Dir(root), "outside")}); !errors.Is(err, ErrOutsideRoot) {
		t.Errorf("專案根目錄外的目標應回傳 ErrOutsideRoot，得到 %v", err)
	}
	if _, err := WebDeploy(p, WebDeployOptions{TargetDir: "."}); err == nil {
		t.Error("目標為專案根目錄時應回傳錯誤")
	}

	_, backendOnly := newBackendOnlyFixture(t)
	if _, err := WebDeploy(backendOnly, WebDeployOptions{}); !errors.Is(err, ErrNoFrontend) {
		t.Errorf("沒有前端時應回傳 ErrNoFrontend，得到 %v", err)
	}

	if err := os.RemoveAll(p.Frontend.BinDir); err != nil {
		t.Fatalf("移除 frontend/bin 失敗：%v", err)
	}
	if _, err := WebDeploy(p, WebDeployOptions{}); !errors.Is(err, ErrInvalidOption) {
		t.Errorf("frontend/bin 不存在時應回傳 ErrInvalidOption，得到 %v", err)
	}
}

func TestMoveDirCopyFallback(t *testing.T) {
	src := filepath.Join(t.TempDir(), "src")
	writeFixtureFile(t, filepath.Join(src, "index.html"), "content")
	writeFixtureFile(t, filepath.Join(src, "sub", "file.txt"), "sub")
	dst := filepath.Join(t.TempDir(), "dst", "nested")

	if err := moveDir(src, dst); err != nil {
		t.Fatalf("moveDir 失敗：%v", err)
	}
	if !isFile(filepath.Join(dst, "index.html")) || !isFile(filepath.Join(dst, "sub", "file.txt")) {
		t.Error("moveDir 後檔案應存在於目的端")
	}
	if isDir(src) {
		t.Error("moveDir 後來源應被移除")
	}
}

func TestFindWebSourcesNone(t *testing.T) {
	binDir := t.TempDir()
	if dirs, err := findWebSources(binDir, "", ""); err != nil || len(dirs) != 0 {
		t.Errorf("空目錄應回傳空清單，得到 %#v / %v", dirs, err)
	}
	if _, err := findWebSources(filepath.Join(binDir, "missing"), "", ""); err != nil {
		t.Errorf("目錄不存在時應視為沒有產物，得到 %v", err)
	}
}

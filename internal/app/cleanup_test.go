package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kagurazakayashi/gf-build-all/internal/build"
	"github.com/kagurazakayashi/gf-build-all/internal/project"
)

// TestFrontendBuildCacheDirBounds 驗證前端快取目錄必須是 <frontend>/build。
func TestFrontendBuildCacheDirBounds(t *testing.T) {
	root := t.TempDir()
	p := &project.Project{Frontend: &project.Frontend{Root: root}}
	got, err := frontendBuildCacheDir(p)
	if err != nil {
		t.Fatalf("frontendBuildCacheDir 失敗：%v", err)
	}
	if want := filepath.Join(root, "build"); got != want {
		t.Fatalf("快取目錄應為 %q，實際 %q", want, got)
	}

	// 相對路徑與檔案系統根都必須被拒絕，避免誤刪。
	for _, bad := range []string{"relative/frontend", string(filepath.Separator)} {
		p := &project.Project{Frontend: &project.Frontend{Root: bad}}
		if _, err := frontendBuildCacheDir(p); err == nil {
			t.Fatalf("前端根目錄 %q 應被拒絕", bad)
		}
	}
}

// TestRemoveBuildDir 驗證遞迴刪除建置快取目錄。
func TestRemoveBuildDir(t *testing.T) {
	a := newTestApp(t)
	dir := filepath.Join(t.TempDir(), "build")
	if err := os.MkdirAll(filepath.Join(dir, "x", "y"), 0o755); err != nil {
		t.Fatalf("建立快取目錄失敗：%v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "x", "y", "cache.bin"), []byte("x"), 0o644); err != nil {
		t.Fatalf("寫入快取檔案失敗：%v", err)
	}
	var logs []string
	if err := removeBuildDir(context.Background(), a, dir, func(s string) { logs = append(logs, s) }); err != nil {
		t.Fatalf("removeBuildDir 失敗：%v", err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("快取目錄應已刪除：%v", err)
	}
	if len(logs) == 0 {
		t.Fatalf("應輸出刪除日誌")
	}

	// 已不存在的目錄視為成功（冪等）。
	if err := removeBuildDir(context.Background(), a, dir, nil); err != nil {
		t.Fatalf("重複清理應成功：%v", err)
	}
}

// TestCleanCachesRequiresProject 驗證未開啟專案時清理被拒絕。
func TestCleanCachesRequiresProject(t *testing.T) {
	a := newTestApp(t)
	res := a.CleanCaches(CleanFrontend)
	if res.OK || res.Err == nil || res.Err.Code != ErrNoProject {
		t.Fatalf("未開啟專案應回傳 no-project：%+v", res)
	}
}

// TestCleanFrontendWithoutFrontend 驗證只有後端時前端清理回傳 no-target。
func TestCleanFrontendWithoutFrontend(t *testing.T) {
	root := t.TempDir()
	writeGoMod(t, root)
	a := openTestProject(t, root)
	res := a.CleanCaches(CleanFrontend)
	if res.OK || res.Err == nil || res.Err.Code != ErrNotFound {
		t.Fatalf("缺少前端時應回傳 not-found：%+v", res)
	}
}

// TestFixPermissionsWithoutKeyFile 驗證沒有 Evernight 主密鑰時修復回報 not-found。
func TestFixPermissionsWithoutKeyFile(t *testing.T) {
	root := t.TempDir()
	writeGoMod(t, root)
	a := openTestProject(t, root)
	res := a.FixPermissions()
	if res.OK || res.Err == nil || res.Err.Code != ErrNotFound {
		t.Fatalf("缺少 master.key 時應回傳 not-found：%+v", res)
	}
	if !strings.Contains(res.Err.Detail, "master.key") {
		t.Fatalf("錯誤詳情應包含 master.key：%q", res.Err.Detail)
	}
}

// TestBackendMasterKeyPath 驗證主密鑰路徑落在後端 build/data/evernight 下。
func TestBackendMasterKeyPath(t *testing.T) {
	root := t.TempDir()
	p := &project.Project{
		Root:    root,
		Backend: &project.Backend{Root: root, BuildDir: filepath.Join(root, "build")},
	}
	got, err := backendMasterKeyPath(p)
	if err != nil {
		t.Fatalf("backendMasterKeyPath 失敗：%v", err)
	}
	want := filepath.Join(root, "build", "data", "evernight", "master.key")
	if got != want {
		t.Fatalf("主密鑰路徑應為 %q，實際 %q", want, got)
	}
}

// TestBuildCleanPlanBackend 驗證後端清理計畫先刪除 debug 執行檔，
// 且不把 build/data 等資料目錄當成清理目標。
func TestBuildCleanPlanBackend(t *testing.T) {
	root := t.TempDir()
	writeGoMod(t, root)
	a := openTestProject(t, root)
	plan, err := a.buildCleanPlan(a.Project(), CleanBackend)
	if err != nil {
		t.Fatalf("buildCleanPlan 失敗：%v", err)
	}
	if len(plan.Steps) == 0 {
		t.Fatalf("後端清理計畫不應為空")
	}
	if plan.Steps[0].Op != build.OpFunc {
		t.Fatalf("第一步應為刪除執行檔的 OpFunc：%+v", plan.Steps[0])
	}
	for _, step := range plan.Steps {
		if step.Op == build.OpCmd && strings.TrimSpace(step.Cmd.Path) == "" {
			t.Fatalf("命令步驟缺少執行檔：%+v", step)
		}
		if strings.Contains(filepath.ToSlash(step.Cmd.Dir), "/build/data") {
			t.Fatalf("清理步驟不可指向資料目錄：%+v", step)
		}
	}
}

// writeGoMod 建立最小 Go 後端專案結構。
func writeGoMod(t *testing.T, root string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, "go.mod"),
		[]byte("module example.com/my-app\n\ngo 1.25\n"), 0o644); err != nil {
		t.Fatalf("寫入 go.mod 失敗：%v", err)
	}
}

// openTestProject 開啟（探測）指定目錄並回傳 App。
func openTestProject(t *testing.T, root string) *App {
	t.Helper()
	a := newTestApp(t)
	res := a.OpenProject(root)
	if !res.OK {
		t.Fatalf("OpenProject 失敗：%+v", res.Err)
	}
	return a
}

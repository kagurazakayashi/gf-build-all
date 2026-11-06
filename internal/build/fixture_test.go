package build

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/kagurazakayashi/gf-build-all/internal/project"
)

// writeFixtureFile 建立目錄並寫入測試檔案。
func writeFixtureFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("建立目錄失敗：%v", err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("寫入檔案失敗：%v", err)
	}
}

// newFixture 建立一個最小可用的目標倉庫結構並回傳探測結果。
func newFixture(t *testing.T) (string, *project.Project) {
	t.Helper()
	root := t.TempDir()
	writeFixtureFile(t, filepath.Join(root, "go.mod"), "module example.com/my-app\n\ngo 1.25\n")
	writeFixtureFile(t, filepath.Join(root, "build.ini"),
		"[project]\nname = custom-exe\nappver = 3.9.0\n")
	writeFixtureFile(t, filepath.Join(root, "go-build-all", "go.mod"),
		"module example.com/go-build-all\n")
	writeFixtureFile(t, filepath.Join(root, "frontend", "pubspec.yaml"), "name: demo\n")
	writeFixtureFile(t, filepath.Join(root, "frontend", "build.ini"),
		"[project]\nname = MyTongdy\n")
	writeFixtureFile(t, filepath.Join(root, "frontend", "flutter-build-all", "pubspec.yaml"),
		"name: flutter_build_all\n")
	if err := os.MkdirAll(filepath.Join(root, "frontend", "bin"), 0o755); err != nil {
		t.Fatalf("建立 frontend/bin 失敗：%v", err)
	}
	p, err := project.Detect(root)
	if err != nil {
		t.Fatalf("project.Detect 失敗：%v", err)
	}
	return root, p
}

// newBackendOnlyFixture 建立只有 Go 後端（沒有前端）的倉庫。
func newBackendOnlyFixture(t *testing.T) (string, *project.Project) {
	t.Helper()
	root := t.TempDir()
	writeFixtureFile(t, filepath.Join(root, "go.mod"), "module example.com/my-app\n")
	writeFixtureFile(t, filepath.Join(root, "go-build-all", "go.mod"),
		"module example.com/go-build-all\n")
	p, err := project.Detect(root)
	if err != nil {
		t.Fatalf("project.Detect 失敗：%v", err)
	}
	return root, p
}

// mustDetect 直接呼叫 project.Detect，回傳錯誤供測試斷言。
func mustDetect(t *testing.T, root string) (*project.Project, error) {
	t.Helper()
	return project.Detect(root)
}

// runFuncSteps 依序執行計畫中所有 OpFunc 步驟，回傳收集到的日誌。
//
// OpCmd 步驟會被跳過（本套件不啟動子行程）；任何步驟失敗都會讓測試結束。
func runFuncSteps(t *testing.T, plan *Plan) []string {
	t.Helper()
	logs := make([]string, 0)
	emit := func(text string) { logs = append(logs, text) }
	for i := range plan.Steps {
		step := &plan.Steps[i]
		if step.Op != OpFunc {
			continue
		}
		if err := step.Fn(context.Background(), emit); err != nil {
			t.Fatalf("步驟 %q 失敗：%v", step.Name, err)
		}
	}
	return logs
}

// findLog 判斷日誌中是否有包含指定片段的行。
func findLog(logs []string, fragment string) bool {
	for _, line := range logs {
		if len(fragment) == 0 || contains(line, fragment) {
			return true
		}
	}
	return false
}

// contains 是 strings.Contains 的簡化包裝，避免測試檔引入過多 import。
func contains(text, fragment string) bool {
	if len(fragment) > len(text) {
		return false
	}
	for i := 0; i+len(fragment) <= len(text); i++ {
		if text[i:i+len(fragment)] == fragment {
			return true
		}
	}
	return false
}

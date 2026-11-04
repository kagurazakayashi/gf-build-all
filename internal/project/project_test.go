package project

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// writeFile 建立目錄並寫入檔案。
func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("建立目錄 %s 失敗：%v", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("寫入檔案 %s 失敗：%v", path, err)
	}
}

// mkdir 建立目錄。
func mkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatalf("建立目錄 %s 失敗：%v", path, err)
	}
}

// scriptByName 在腳本清單中尋找指定檔名的腳本。
func scriptByName(scripts []Script, name string) *Script {
	for i := range scripts {
		if scripts[i].Name == name {
			return &scripts[i]
		}
	}
	return nil
}

// buildFixtureProject 建立一個完整的測試專案結構。
func buildFixtureProject(t *testing.T) string {
	t.Helper()
	root := t.TempDir()

	writeFile(t, filepath.Join(root, "go.mod"),
		"module github.com/example/backend-svc\n\ngo 1.25\n")
	writeFile(t, filepath.Join(root, "build.ini"),
		"[project]\nname = custom-exe\n[build]\njobs = 4\n")
	writeFile(t, filepath.Join(root, "go-build-all", "go.mod"),
		"module example.com/go-build-all\n")
	writeFile(t, filepath.Join(root, "internal", "server", "web_dist", "index.html"),
		"<html></html>")

	writeFile(t, filepath.Join(root, "build_all.bat"), "@echo off\n")
	writeFile(t, filepath.Join(root, "build_all.sh"), "#!/bin/sh\n")
	writeFile(t, filepath.Join(root, "build.ps1"), "# ps\n")
	writeFile(t, filepath.Join(root, "UPPER.BAT"), "@echo off\n")
	writeFile(t, filepath.Join(root, "notes.txt"), "not a script\n")
	writeFile(t, filepath.Join(root, "legacy.cmd"), "@echo off\n")

	// 以下腳本位於不掃描的目錄，不應被收集。
	writeFile(t, filepath.Join(root, "sub", "nested.sh"), "#!/bin/sh\n")
	writeFile(t, filepath.Join(root, "go-build-all", "inside.sh"), "#!/bin/sh\n")

	writeFile(t, filepath.Join(root, "frontend", "pubspec.yaml"), "name: demo\n")
	writeFile(t, filepath.Join(root, "frontend", "build.ini"),
		"[project]\nname = Front\n")
	writeFile(t, filepath.Join(root, "frontend", "flutter-build-all", "pubspec.yaml"),
		"name: flutter_build_all\n")
	writeFile(t, filepath.Join(root, "frontend", "flutter-build-all", "script.sh"),
		"#!/bin/sh\n")
	writeFile(t, filepath.Join(root, "frontend", "bin", "tool.sh"), "#!/bin/sh\n")
	writeFile(t, filepath.Join(root, "frontend", "run.bat"), "@echo off\n")
	writeFile(t, filepath.Join(root, "frontend", "script", "build_web.bat"), "@echo off\n")
	writeFile(t, filepath.Join(root, "frontend", "script", "build_web.sh"), "#!/bin/sh\n")
	writeFile(t, filepath.Join(root, "frontend", "script", "submodule_update.bat"), "@echo off\n")
	writeFile(t, filepath.Join(root, "frontend", "script", "README.md"), "# 說明\n")
	writeFile(t, filepath.Join(root, "frontend", "script", "nested", "deep.sh"), "#!/bin/sh\n")

	return root
}

func TestDetectFullProject(t *testing.T) {
	root := buildFixtureProject(t)
	p, err := Detect(root)
	if err != nil {
		t.Fatalf("Detect 失敗：%v", err)
	}

	if p.Root != filepath.Clean(root) {
		t.Errorf("Root = %q，期待 %q", p.Root, filepath.Clean(root))
	}
	if p.Name != filepath.Base(root) {
		t.Errorf("Name = %q，期待 %q", p.Name, filepath.Base(root))
	}
	if len(p.Errors) != 0 {
		t.Errorf("完整專案不應有錯誤，得到 %v", p.Errors)
	}

	if p.Backend == nil {
		t.Fatal("應偵測到 Go 後端")
	}
	b := p.Backend
	if b.Module != "github.com/example/backend-svc" {
		t.Errorf("Module = %q", b.Module)
	}
	if b.GoMod != filepath.Join(root, "go.mod") {
		t.Errorf("GoMod = %q", b.GoMod)
	}
	if b.BuildINI != filepath.Join(root, "build.ini") {
		t.Errorf("BuildINI = %q", b.BuildINI)
	}
	if b.GoBuildAllDir != filepath.Join(root, "go-build-all") {
		t.Errorf("GoBuildAllDir = %q", b.GoBuildAllDir)
	}
	if b.MainExeName != "custom-exe" {
		t.Errorf("MainExeName 應取自 build.ini，得到 %q", b.MainExeName)
	}
	if b.BinDir != filepath.Join(root, "bin") {
		t.Errorf("BinDir = %q", b.BinDir)
	}
	if b.BuildDir != filepath.Join(root, "build") {
		t.Errorf("BuildDir = %q", b.BuildDir)
	}
	if !b.HasWebDist {
		t.Error("HasWebDist 應為 true（web_dist 內有 index.html）")
	}

	if p.Frontend == nil {
		t.Fatal("應偵測到 Flutter 前端")
	}
	f := p.Frontend
	if f.Root != filepath.Join(root, "frontend") {
		t.Errorf("Frontend.Root = %q", f.Root)
	}
	if f.PubSpec != filepath.Join(root, "frontend", "pubspec.yaml") {
		t.Errorf("PubSpec = %q", f.PubSpec)
	}
	if f.BuildINI != filepath.Join(root, "frontend", "build.ini") {
		t.Errorf("Frontend.BuildINI = %q", f.BuildINI)
	}
	if f.FlutterBuildAllDir != filepath.Join(root, "frontend", "flutter-build-all") {
		t.Errorf("FlutterBuildAllDir = %q", f.FlutterBuildAllDir)
	}
	if f.BinDir != filepath.Join(root, "frontend", "bin") {
		t.Errorf("Frontend.BinDir = %q", f.BinDir)
	}
	if f.WebDistDeployDir != filepath.Join(root, "internal", "server", "web_dist") {
		t.Errorf("WebDistDeployDir = %q", f.WebDistDeployDir)
	}

	// 腳本應只包含三個掃描目錄中的支援副檔名檔案。
	want := map[string]string{
		"UPPER.BAT":            ScriptGroupRoot,
		"build.ps1":            ScriptGroupRoot,
		"build_all.bat":        ScriptGroupRoot,
		"build_all.sh":         ScriptGroupRoot,
		"run.bat":              ScriptGroupFrontend,
		"build_web.bat":        ScriptGroupFrontendScript,
		"build_web.sh":         ScriptGroupFrontendScript,
		"submodule_update.bat": ScriptGroupFrontendScript,
	}
	if len(p.Scripts) != len(want) {
		t.Fatalf("腳本數量 = %d，期待 %d：%+v", len(p.Scripts), len(want), p.Scripts)
	}
	for name, group := range want {
		s := scriptByName(p.Scripts, name)
		if s == nil {
			t.Errorf("缺少腳本 %q", name)
			continue
		}
		if s.Group != group {
			t.Errorf("腳本 %q 的 Group = %q，期待 %q", name, s.Group, group)
		}
		if !filepath.IsAbs(s.Path) {
			t.Errorf("腳本 %q 的路徑應為絕對路徑，得到 %q", name, s.Path)
		}
		wantKind := scriptKind(name)
		if s.Kind != wantKind {
			t.Errorf("腳本 %q 的 Kind = %q，期待 %q", name, s.Kind, wantKind)
		}
	}
	for _, excluded := range []string{"nested.sh", "inside.sh", "tool.sh", "deep.sh", "notes.txt", "legacy.cmd", "README.md"} {
		if scriptByName(p.Scripts, excluded) != nil {
			t.Errorf("不應收集腳本 %q", excluded)
		}
	}

	// 群組順序：root → frontend → frontend-script，同群組內依檔名排序。
	for i := 1; i < len(p.Scripts); i++ {
		prev, cur := p.Scripts[i-1], p.Scripts[i]
		if groupRank(prev.Group) > groupRank(cur.Group) {
			t.Errorf("腳本群組順序錯誤：%q 在 %q 之前", prev.Name, cur.Name)
		}
		if prev.Group == cur.Group && prev.Name > cur.Name {
			t.Errorf("同群組腳本應依檔名排序：%q 在 %q 之前", prev.Name, cur.Name)
		}
	}
}

func TestDetectMinimalGoProject(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "go.mod"), "module example.com/my-app\n\ngo 1.25\n")

	p, err := Detect(root)
	if err != nil {
		t.Fatalf("Detect 失敗：%v", err)
	}
	if p.Backend == nil {
		t.Fatal("應偵測到 Go 後端")
	}
	if p.Backend.MainExeName != "my-app" {
		t.Errorf("build.ini 不存在時應取 go.mod 末段，得到 %q", p.Backend.MainExeName)
	}
	if p.Backend.BuildINI != "" {
		t.Errorf("不存在的 build.ini 應為空字串，得到 %q", p.Backend.BuildINI)
	}
	if p.Backend.GoBuildAllDir != "" {
		t.Errorf("不存在的 go-build-all 應為空字串，得到 %q", p.Backend.GoBuildAllDir)
	}
	if p.Backend.HasWebDist {
		t.Error("沒有 web_dist 時 HasWebDist 應為 false")
	}
	if p.Frontend != nil {
		t.Errorf("沒有 frontend 時 Frontend 應為 nil，得到 %+v", p.Frontend)
	}
	if len(p.Scripts) != 0 {
		t.Errorf("沒有腳本時應為空切片，得到 %+v", p.Scripts)
	}
	if p.Scripts == nil {
		t.Error("Scripts 應為空切片而非 nil")
	}
}

func TestDetectBuildINIEmptyNameFallsBackToModule(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "go.mod"), "module example.com/service-x\n")
	writeFile(t, filepath.Join(root, "build.ini"), "[project]\nname =\n")

	p, err := Detect(root)
	if err != nil {
		t.Fatalf("Detect 失敗：%v", err)
	}
	if p.Backend.MainExeName != "service-x" {
		t.Errorf("build.ini 名稱為空時應取 go.mod 末段，得到 %q", p.Backend.MainExeName)
	}
}

func TestDetectMalformedGoMod(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "go.mod"), "go 1.25\n")

	p, err := Detect(root)
	if err != nil {
		t.Fatalf("Detect 失敗：%v", err)
	}
	if p.Backend == nil {
		t.Fatal("go.mod 存在時仍應偵測到後端")
	}
	if p.Backend.Module != "" {
		t.Errorf("無法解析時 Module 應為空字串，得到 %q", p.Backend.Module)
	}
	if len(p.Errors) == 0 {
		t.Error("go.mod 解析失敗應記錄到 Errors")
	}
	if p.Backend.MainExeName != "" {
		t.Errorf("module 也不可得時 MainExeName 應為空字串，得到 %q", p.Backend.MainExeName)
	}
	if p.Git {
		t.Error("沒有 .git 時 Git 應為 false")
	}
}

func TestDetectModuleParsingCRLFAndComment(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "go.mod"),
		"module github.com/example/app // 行尾註解\r\ngo 1.25\r\n")

	p, err := Detect(root)
	if err != nil {
		t.Fatalf("Detect 失敗：%v", err)
	}
	if p.Backend.Module != "github.com/example/app" {
		t.Errorf("Module = %q，應容忍 CRLF 與行尾註解", p.Backend.Module)
	}
	if p.Backend.MainExeName != "app" {
		t.Errorf("MainExeName = %q，期待 %q", p.Backend.MainExeName, "app")
	}
}

func TestDetectFrontendOnlyProject(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "frontend", "pubspec.yaml"), "name: demo\n")
	writeFile(t, filepath.Join(root, "run.bat"), "@echo off\n")
	writeFile(t, filepath.Join(root, "frontend", "run.bat"), "@echo off\n")

	p, err := Detect(root)
	if err != nil {
		t.Fatalf("Detect 失敗：%v", err)
	}
	if p.Backend != nil {
		t.Errorf("沒有 go.mod 時 Backend 應為 nil，得到 %+v", p.Backend)
	}
	if p.Frontend == nil {
		t.Fatal("應偵測到前端")
	}
	if p.Frontend.BuildINI != "" {
		t.Errorf("不存在的 build.ini 應為空字串，得到 %q", p.Frontend.BuildINI)
	}
	if p.Frontend.FlutterBuildAllDir != "" {
		t.Errorf("不存在的 flutter-build-all 應為空字串，得到 %q", p.Frontend.FlutterBuildAllDir)
	}
	if len(p.Scripts) != 2 {
		t.Fatalf("應收集 2 個腳本，得到 %+v", p.Scripts)
	}
}

func TestDetectFrontendWithoutMarkers(t *testing.T) {
	root := t.TempDir()
	mkdir(t, filepath.Join(root, "frontend", "lib"))
	writeFile(t, filepath.Join(root, "frontend", "lib", "main.dart"), "void main() {}\n")

	p, err := Detect(root)
	if err != nil {
		t.Fatalf("Detect 失敗：%v", err)
	}
	if p.Frontend != nil {
		t.Errorf("frontend 目錄缺少識別檔案時不應視為前端，得到 %+v", p.Frontend)
	}
}

func TestDetectWebDistDirectoryExists(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "go.mod"), "module example.com/app\n")
	writeFile(t, filepath.Join(root, "internal", "server", "web_dist", "embed_placeholder"), ".")

	p, err := Detect(root)
	if err != nil {
		t.Fatalf("Detect 失敗：%v", err)
	}
	if !p.Backend.HasWebDist {
		t.Error("web_dist 目錄存在時 HasWebDist 應為 true（即使只有占位檔）")
	}
}

func TestDetectGoBuildAllRequiresGoMod(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "go.mod"), "module example.com/app\n")
	mkdir(t, filepath.Join(root, "go-build-all"))

	p, err := Detect(root)
	if err != nil {
		t.Fatalf("Detect 失敗：%v", err)
	}
	if p.Backend.GoBuildAllDir != "" {
		t.Errorf("go-build-all 缺少 go.mod 時應視為不存在，得到 %q", p.Backend.GoBuildAllDir)
	}
}

func TestDetectFrontendRequiresPubspec(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "frontend", "build.ini"), "[project]\nname = x\n")
	writeFile(t, filepath.Join(root, "frontend", "flutter-build-all", "pubspec.yaml"),
		"name: flutter_build_all\n")

	p, err := Detect(root)
	if err != nil {
		t.Fatalf("Detect 失敗：%v", err)
	}
	if p.Frontend != nil {
		t.Errorf("frontend/pubspec.yaml 不存在時不應視為前端專案，得到 %+v", p.Frontend)
	}
}

func TestDetectGit(t *testing.T) {
	t.Run("一般倉庫", func(t *testing.T) {
		root := t.TempDir()
		mkdir(t, filepath.Join(root, ".git"))
		p, err := Detect(root)
		if err != nil {
			t.Fatalf("Detect 失敗：%v", err)
		}
		if !p.Git {
			t.Error(".git 目錄存在時 Git 應為 true")
		}
	})

	t.Run("worktree 的 .git 檔案", func(t *testing.T) {
		root := t.TempDir()
		writeFile(t, filepath.Join(root, ".git"), "gitdir: D:/repo/.git/worktrees/wt\n")
		p, err := Detect(root)
		if err != nil {
			t.Fatalf("Detect 失敗：%v", err)
		}
		if !p.Git {
			t.Error("worktree 的 .git 檔案存在時 Git 應為 true")
		}
	})
}

func TestDetectNoRecognizableItems(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "README.md"), "# 空倉庫\n")

	p, err := Detect(root)
	if err != nil {
		t.Fatalf("無法識別項目時不應回傳 error：%v", err)
	}
	if p.Backend != nil || p.Frontend != nil {
		t.Errorf("不應識別到後端或前端：%+v", p)
	}
	if len(p.Errors) == 0 {
		t.Error("無法識別項目時應在 Errors 說明")
	}
}

func TestDetectDoesNotWrite(t *testing.T) {
	root := buildFixtureProject(t)

	type snapshot struct {
		size    int64
		modTime string
	}
	// 只比對一般檔案的大小與修改時間；Windows 上目錄的修改時間可能因檔案
	// 系統延遲更新而不穩定，目錄部分只確認存在。
	collect := func() map[string]snapshot {
		result := make(map[string]snapshot)
		err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() {
				result[path] = snapshot{modTime: "directory"}
				return nil
			}
			info, infoErr := entry.Info()
			if infoErr != nil {
				return infoErr
			}
			result[path] = snapshot{size: info.Size(), modTime: info.ModTime().String()}
			return nil
		})
		if err != nil {
			t.Fatalf("掃描目錄失敗：%v", err)
		}
		return result
	}
	before := collect()

	if _, err := Detect(root); err != nil {
		t.Fatalf("Detect 失敗：%v", err)
	}

	after := collect()
	if len(before) != len(after) {
		t.Fatalf("Detect 前後檔案數量不同：%d → %d", len(before), len(after))
	}
	for path, want := range before {
		got, ok := after[path]
		if !ok {
			t.Errorf("Detect 後檔案消失：%s", path)
			continue
		}
		if got != want {
			t.Errorf("Detect 修改了檔案 %s：%+v → %+v", path, want, got)
		}
	}
}

func TestDetectInvalidRoot(t *testing.T) {
	if _, err := Detect(""); err == nil {
		t.Error("空路徑應回傳錯誤")
	}
	if _, err := Detect(filepath.Join(t.TempDir(), "not-exist")); err == nil {
		t.Error("不存在的目錄應回傳錯誤")
	}
	filePath := filepath.Join(t.TempDir(), "file.txt")
	writeFile(t, filePath, "x")
	if _, err := Detect(filePath); err == nil {
		t.Error("檔案路徑應回傳錯誤")
	}
}

func TestDetectNormalizesRootPath(t *testing.T) {
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "go.mod"), "module example.com/app\n")

	p, err := Detect(root + string(os.PathSeparator) + "." + string(os.PathSeparator))
	if err != nil {
		t.Fatalf("Detect 失敗：%v", err)
	}
	want, err := filepath.Abs(root)
	if err != nil {
		t.Fatalf("filepath.Abs 失敗：%v", err)
	}
	if p.Root != filepath.Clean(want) {
		t.Errorf("Root 應正規化為 %q，得到 %q", filepath.Clean(want), p.Root)
	}

	if runtime.GOOS == "windows" {
		mixed := strings.ReplaceAll(root, `\`, "/")
		p2, err := Detect(mixed)
		if err != nil {
			t.Fatalf("以混合分隔符號呼叫 Detect 失敗：%v", err)
		}
		if !strings.Contains(p2.Backend.GoMod, `\`) {
			t.Errorf("Windows 上回傳路徑應使用反斜線，得到 %q", p2.Backend.GoMod)
		}
	}
}

func TestScriptKind(t *testing.T) {
	cases := map[string]string{
		"build.bat":  ScriptKindBat,
		"BUILD.BAT":  ScriptKindBat,
		"build.sh":   ScriptKindSh,
		"setup.PS1":  ScriptKindPS1,
		"notes.txt":  "",
		"legacy.cmd": "",
		"":           "",
		"noext":      "",
	}
	for name, want := range cases {
		if got := scriptKind(name); got != want {
			t.Errorf("scriptKind(%q) = %q，期待 %q", name, got, want)
		}
	}
}

func TestModuleLastSegment(t *testing.T) {
	cases := map[string]string{
		"github.com/example/app": "app",
		"example.com/app/":       "app",
		"single":                 "single",
		"":                       "",
		"  github.com/x/y  ":     "y",
	}
	for module, want := range cases {
		if got := moduleLastSegment(module); got != want {
			t.Errorf("moduleLastSegment(%q) = %q，期待 %q", module, got, want)
		}
	}
}

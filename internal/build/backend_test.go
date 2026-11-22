package build

import (
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestQuickBuildArgs(t *testing.T) {
	exePath := filepath.Join("C:", "repo", "build", "my-app_build.exe")

	opts := BackendQuickOptions{
		Debug:     true,
		Tags:      []string{" mqtt ", "mqttedit", "mqtt"},
		ExtraArgs: []string{"-trimpath"},
	}
	want := []string{
		"build",
		"-gcflags=all=-N -l",
		"-tags", "mqtt,mqttedit",
		"-trimpath",
		"-o", exePath,
		".",
	}
	if got := QuickBuildArgs(opts, exePath); !reflect.DeepEqual(got, want) {
		t.Errorf("QuickBuildArgs = %#v\n期待 %#v", got, want)
	}

	minimal := QuickBuildArgs(BackendQuickOptions{}, exePath)
	wantMinimal := []string{"build", "-o", exePath, "."}
	if !reflect.DeepEqual(minimal, wantMinimal) {
		t.Errorf("無除錯/標籤時 QuickBuildArgs = %#v，期待 %#v", minimal, wantMinimal)
	}
}

func TestBackendQuickPlan(t *testing.T) {
	root, p := newFixture(t)
	plan, err := BackendQuick(p, BackendQuickOptions{
		Debug: true,
		Tags:  []string{"mqtt", "mqttedit"},
		Env:   []string{"CGO_ENABLED=0"},
	})
	if err != nil {
		t.Fatalf("BackendQuick 失敗：%v", err)
	}
	if plan.Kind != KindBackendQuick {
		t.Errorf("Kind = %q，期待 %q", plan.Kind, KindBackendQuick)
	}
	if plan.ProjectRoot != root {
		t.Errorf("ProjectRoot = %q，期待 %q", plan.ProjectRoot, root)
	}
	if len(plan.Steps) != 2 {
		t.Fatalf("步驟數 = %d，期待 2", len(plan.Steps))
	}
	if plan.Steps[0].Op != OpFunc {
		t.Errorf("第一步應為建立 build 目錄的 OpFunc，得到 %v", plan.Steps[0].Op)
	}
	cmd := plan.Steps[1].Cmd
	exePath := filepath.Join(root, "build", "my-app_build"+ExeExt())
	if cmd.Dir != root {
		t.Errorf("Dir = %q，期待 %q", cmd.Dir, root)
	}
	if cmd.Path != "go" {
		t.Errorf("Path = %q，期待 go", cmd.Path)
	}
	if !reflect.DeepEqual(cmd.Args, QuickBuildArgs(BackendQuickOptions{
		Debug: true, Tags: []string{"mqtt", "mqttedit"},
	}, exePath)) {
		t.Errorf("Args = %#v", cmd.Args)
	}
	if cmd.Env[0] != "CGO_ENABLED=0" {
		t.Errorf("Env = %#v，應保留呼叫端環境變數", cmd.Env)
	}

	if logs := runFuncSteps(t, plan); !findLog(logs, "build") {
		t.Errorf("建立 build 目錄步驟應輸出日誌，得到 %#v", logs)
	}
	if !isDir(filepath.Join(root, "build")) {
		t.Error("執行第一步後 build 目錄應存在")
	}
}

func TestBackendQuickOptionsOverride(t *testing.T) {
	root, p := newFixture(t)
	customExe := filepath.Join("out", "custom.exe")
	plan, err := BackendQuick(p, BackendQuickOptions{ExeName: "named", OutputPath: customExe})
	if err != nil {
		t.Fatalf("BackendQuick 失敗：%v", err)
	}
	wantAlias := filepath.Join(root, "out", "custom.exe")
	if !reflect.DeepEqual(plan.Steps[1].Cmd.Args[len(plan.Steps[1].Cmd.Args)-2], wantAlias) {
		t.Errorf("-o 參數 = %q，期待 %q", plan.Steps[1].Cmd.Args[len(plan.Steps[1].Cmd.Args)-2], wantAlias)
	}
}

func TestBackendQuickErrors(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, filepath.Join(root, "frontend", "pubspec.yaml"), "name: x\n")
	p, err := mustDetect(t, root)
	if err != nil {
		t.Fatalf("Detect 失敗：%v", err)
	}
	if _, err := BackendQuick(p, BackendQuickOptions{}); !errors.Is(err, ErrNoBackend) {
		t.Errorf("沒有後端時應回傳 ErrNoBackend，得到 %v", err)
	}

	_, backendProject := newFixture(t)
	if _, err := BackendQuick(backendProject, BackendQuickOptions{ExeName: "a/b"}); !errors.Is(err, ErrInvalidOption) {
		t.Errorf("ExeName 含路徑時應回傳 ErrInvalidOption，得到 %v", err)
	}
	if _, err := BackendQuick(backendProject, BackendQuickOptions{OutputPath: "../escape"}); !errors.Is(err, ErrOutsideRoot) {
		t.Errorf("OutputPath 越界時應回傳 ErrOutsideRoot，得到 %v", err)
	}
}

func TestReleaseBuildArgs(t *testing.T) {
	iniPath := filepath.Join("C:", "repo", "build.ini")
	projectDir := filepath.Join("C:", "repo")
	opts := BackendReleaseOptions{
		Targets:   "windows/amd64,linux/*",
		Jobs:      intPtr(0),
		Analyze:   boolPtr(true),
		L10n:      boolPtr(false),
		Cgo:       boolPtr(false),
		Trimpath:  boolPtr(true),
		Version:   "3.9.0",
		Name:      "tongdy-backend-single",
		Tags:      []string{" mqtt ", "mqttedit", "mqtt"},
		ExtraArgs: []string{"--debug"},
	}
	want := []string{
		"run", ".",
		"--config=" + iniPath,
		"--project-dir=" + projectDir,
		"--target=windows/amd64,linux/*",
		"--jobs=0",
		"--analyze=on",
		"--l10n=off",
		"--cgo=off",
		"--trimpath=true",
		"--appver=3.9.0",
		"--name=tongdy-backend-single",
		"--tags=mqtt,mqttedit",
		"--debug",
	}
	if got := ReleaseBuildArgs(opts, iniPath, projectDir); !reflect.DeepEqual(got, want) {
		t.Errorf("ReleaseBuildArgs = %#v\n期待 %#v", got, want)
	}

	// 空 tags 仍須輸出 --tags=，以覆蓋 build.ini 的 [build] tags；
	// nil Trimpath 按 false 傳，以顯式覆蓋 build.ini 的 [build] trimpath。
	minimal := ReleaseBuildArgs(BackendReleaseOptions{}, "", "")
	wantMinimal := []string{"run", ".", "--trimpath=false", "--tags="}
	if !reflect.DeepEqual(minimal, wantMinimal) {
		t.Errorf("最小參數 = %#v，期待 %#v", minimal, wantMinimal)
	}

	negative := ReleaseBuildArgs(BackendReleaseOptions{Jobs: intPtr(-1)}, "", "")
	if negative[1] != "." || negative[2] != "--jobs=-1" {
		t.Errorf("負數 jobs 應使用 --jobs=-1，得到 %#v", negative)
	}
	if last := negative[len(negative)-1]; last != "--tags=" {
		t.Errorf("空 tags 應在 ExtraArgs 前輸出 --tags=，得到 %#v", negative)
	}
}

// TestReleaseBuildArgsTrimpath 檢查 --trimpath 恆定以布林字面值輸出：
// true/false/nil（nil 按 false）皆為顯式覆蓋，且不受 tags 等其他參數影響。
func TestReleaseBuildArgsTrimpath(t *testing.T) {
	base := BackendReleaseOptions{
		Targets: "windows/amd64",
		Name:    "app",
		Tags:    []string{"mqtt", "alert"},
	}
	withTrue := base
	withTrue.Trimpath = boolPtr(true)
	withFalse := base
	withFalse.Trimpath = boolPtr(false)
	wantSuffix := []string{"--name=app", "--tags=mqtt,alert"}

	cases := []struct {
		name string
		opts BackendReleaseOptions
		want string
	}{
		{"true", withTrue, "--trimpath=true"},
		{"false", withFalse, "--trimpath=false"},
		{"nil 預設 false", base, "--trimpath=false"},
	}
	for _, cse := range cases {
		t.Run(cse.name, func(t *testing.T) {
			got := ReleaseBuildArgs(cse.opts, "", "")
			idx := -1
			for i, arg := range got {
				if strings.HasPrefix(arg, "--trimpath=") {
					idx = i
				}
			}
			if idx < 0 {
				t.Fatalf("缺少 --trimpath 參數，得到 %#v", got)
			}
			if got[idx] != cse.want {
				t.Errorf("--trimpath 參數 = %q，期待 %q（完整 %#v）", got[idx], cse.want, got)
			}
			if !reflect.DeepEqual(got[idx+1:], wantSuffix) {
				t.Errorf("--trimpath 後應緊接 name/tags，得到 %#v", got)
			}
		})
	}
}

func TestBackendReleasePlan(t *testing.T) {
	root, p := newFixture(t)
	plan, err := BackendRelease(p, BackendReleaseOptions{
		Targets:  "windows/amd64, windows/amd64",
		Tags:     []string{"mqtt", " alert_advanced ", "mqtt"},
		Trimpath: boolPtr(true),
	})
	if err != nil {
		t.Fatalf("BackendRelease 失敗：%v", err)
	}
	if plan.Kind != KindBackendRelease {
		t.Errorf("Kind = %q", plan.Kind)
	}
	cmd := plan.Steps[0].Cmd
	if cmd.Dir != p.Backend.GoBuildAllDir {
		t.Errorf("Dir = %q，期待 %q", cmd.Dir, p.Backend.GoBuildAllDir)
	}
	if cmd.Path != "go" {
		t.Errorf("Path = %q，期待 go", cmd.Path)
	}
	wantArgs := ReleaseBuildArgs(BackendReleaseOptions{
		Targets:  "windows/amd64",
		Tags:     []string{"mqtt", "alert_advanced"},
		Trimpath: boolPtr(true),
	}, p.Backend.BuildINI, root)
	if !reflect.DeepEqual(cmd.Args, wantArgs) {
		t.Errorf("Args = %#v\n期待 %#v", cmd.Args, wantArgs)
	}
	if !findLog(cmd.Args, "--tags=mqtt,alert_advanced") {
		t.Errorf("發佈建置應以原生 --tags 傳遞去重後的標籤，得到 %#v", cmd.Args)
	}
	if !findLog(cmd.Args, "--trimpath=true") {
		t.Errorf("發佈建置應以 --trimpath=true 傳遞 trimpath 開關，得到 %#v", cmd.Args)
	}

	// Warnings 只剩「go-build-all 會先刪除 bin/」一條。
	if len(plan.Warnings) != 1 {
		t.Errorf("應只有 bin/ 刪除警告，得到 %#v", plan.Warnings)
	}
	if !findLog(plan.Warnings, "bin/") {
		t.Errorf("警告應提到 bin/ 會被刪除，得到 %#v", plan.Warnings)
	}
	if findLog(plan.Warnings, "tags") || findLog(plan.Warnings, "標籤") ||
		findLog(plan.Warnings, "實驗性") {
		t.Errorf("不應再有 tags 不支援或實驗性注入警告，得到 %#v", plan.Warnings)
	}

	// 發佈建置不再注入任何環境變數（尤其 GOFLAGS）。
	for _, env := range cmd.Env {
		if strings.HasPrefix(env, "GOFLAGS=") {
			t.Errorf("發佈建置不應注入 GOFLAGS，得到 %#v", cmd.Env)
		}
	}
	if len(cmd.Env) != 0 {
		t.Errorf("發佈建置不應注入環境變數，得到 %#v", cmd.Env)
	}
}

// TestBackendReleaseInvalidTags 檢查非法建置標籤在建立計畫前就被拒絕。
func TestBackendReleaseInvalidTags(t *testing.T) {
	_, fixture := newFixture(t)
	cases := []struct {
		name string
		tags []string
	}{
		{"空白", []string{"mqtt alert"}},
		{"分號", []string{"mqtt;rm"}},
		{"連字號開頭", []string{"-tags"}},
		{"驚嘆號", []string{"mqtt!"}},
		{"中文", []string{"標籤"}},
		{"等號", []string{"tags=mqtt"}},
	}
	for _, cse := range cases {
		t.Run(cse.name, func(t *testing.T) {
			_, err := BackendRelease(fixture, BackendReleaseOptions{Tags: cse.tags})
			if !errors.Is(err, ErrInvalidOption) {
				t.Errorf("非法標籤 %v 應回傳 ErrInvalidOption，得到 %v", cse.tags, err)
			}
		})
	}

	// 去重後合法的標籤（含點與底線）不得被拒絕。
	if _, err := BackendRelease(fixture, BackendReleaseOptions{
		Tags: []string{" mqtt ", "mqtt", "alert_advanced", "x.y_z"},
	}); err != nil {
		t.Errorf("合法標籤不應報錯，得到 %v", err)
	}
}

func TestBackendReleaseErrors(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, filepath.Join(root, "go.mod"), "module example.com/app\n")
	p, err := mustDetect(t, root)
	if err != nil {
		t.Fatalf("Detect 失敗：%v", err)
	}
	if _, err := BackendRelease(p, BackendReleaseOptions{}); !errors.Is(err, ErrNotInitialized) {
		t.Errorf("缺少 go-build-all 時應回傳 ErrNotInitialized，得到 %v", err)
	}

	_, fixture := newFixture(t)
	if _, err := BackendRelease(fixture, BackendReleaseOptions{Targets: "windows"}); !errors.Is(err, ErrInvalidOption) {
		t.Errorf("非法目標格式應回傳 ErrInvalidOption，得到 %v", err)
	}
	if _, err := BackendRelease(fixture, BackendReleaseOptions{Targets: "windows/amd64;rm -rf"}); !errors.Is(err, ErrInvalidOption) {
		t.Errorf("非法字元應回傳 ErrInvalidOption，得到 %v", err)
	}
}

func TestNormalizeTargets(t *testing.T) {
	cases := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"", "", false},
		{"windows/amd64", "windows/amd64", false},
		{" windows/amd64 , linux/* ", "windows/amd64,linux/*", false},
		{"windows/amd64,windows/amd64", "windows/amd64", false},
		{"windows", "", true},
		{"windows/amd64;bad", "", true},
	}
	for _, cse := range cases {
		got, err := normalizeTargets(cse.in)
		if cse.wantErr {
			if err == nil {
				t.Errorf("normalizeTargets(%q) 應回傳錯誤", cse.in)
			}
			continue
		}
		if err != nil {
			t.Errorf("normalizeTargets(%q) 失敗：%v", cse.in, err)
			continue
		}
		if got != cse.want {
			t.Errorf("normalizeTargets(%q) = %q，期待 %q", cse.in, got, cse.want)
		}
	}
}

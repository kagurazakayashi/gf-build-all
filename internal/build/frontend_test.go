package build

import (
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestFrontendBuildArgs(t *testing.T) {
	iniPath := filepath.Join("C:", "repo", "frontend", "build.ini")
	projectDir := filepath.Join("C:", "repo", "frontend")
	opts := FrontendOptions{
		Targets:     []string{"web", "windows"},
		Analyze:     boolPtr(true),
		L10n:        boolPtr(false),
		Icon:        boolPtr(false),
		EmbedFonts:  boolPtr(true),
		Jobs:        intPtr(0),
		WebBaseHref: "/app/",
		Proxy:       "http://127.0.0.1:23333",
		Name:        "MyTongdy",
		Version:     "1.0.0",
		ExtraArgs:   []string{"--verbose"},
	}
	want := []string{
		"run", "flutter_build_all:build_all",
		"--config", iniPath,
		"--project-dir", projectDir,
		"--target", "web,windows",
		"--icon", "off",
		"--analyze", "on",
		"--l10n", "off",
		"--name", "MyTongdy",
		"--appver", "1.0.0",
		"--web-base-href", "/app/",
		"--web-embed-fonts", "on",
		"--jobs", "0",
		"--proxy", "http://127.0.0.1:23333",
		"--verbose",
	}
	if got := FrontendBuildArgs(opts, iniPath, projectDir); !reflect.DeepEqual(got, want) {
		t.Errorf("FrontendBuildArgs = %#v\n期待 %#v", got, want)
	}

	// 未指定的指標/空值不應產生旗標；--icon 一律傳 off。
	minimal := FrontendBuildArgs(FrontendOptions{Targets: []string{"web"}}, "", "")
	wantMinimal := []string{
		"run", "flutter_build_all:build_all",
		"--target", "web",
		"--icon", "off",
	}
	if !reflect.DeepEqual(minimal, wantMinimal) {
		t.Errorf("最小參數 = %#v，期待 %#v", minimal, wantMinimal)
	}
}

func TestFrontendPlan(t *testing.T) {
	_, p := newFixture(t)
	plan, err := Frontend(p, FrontendOptions{Targets: []string{"web", "WEB", " windows "}})
	if err != nil {
		t.Fatalf("Frontend 失敗：%v", err)
	}
	if plan.Kind != KindFrontend {
		t.Errorf("Kind = %q", plan.Kind)
	}
	cmd := plan.Steps[0].Cmd
	if cmd.Dir != p.Frontend.FlutterBuildAllDir {
		t.Errorf("Dir = %q，期待 %q", cmd.Dir, p.Frontend.FlutterBuildAllDir)
	}
	if cmd.Path != "dart" {
		t.Errorf("Path = %q，期待 dart", cmd.Path)
	}
	wantArgs := FrontendBuildArgs(FrontendOptions{Targets: []string{"web", "windows"}},
		p.Frontend.BuildINI, p.Frontend.Root)
	if !reflect.DeepEqual(cmd.Args, wantArgs) {
		t.Errorf("Args = %#v\n期待 %#v", cmd.Args, wantArgs)
	}
	if !findLog(plan.Warnings, "frontend/bin/") {
		t.Errorf("應警告 frontend/bin/ 會被刪除，得到 %#v", plan.Warnings)
	}
}

func TestFrontendErrors(t *testing.T) {
	_, backendOnly := newBackendOnlyFixture(t)
	if _, err := Frontend(backendOnly, FrontendOptions{Targets: []string{"web"}}); !errors.Is(err, ErrNoFrontend) {
		t.Errorf("沒有前端時應回傳 ErrNoFrontend，得到 %v", err)
	}

	_, p := newFixture(t)
	if _, err := Frontend(p, FrontendOptions{}); !errors.Is(err, ErrInvalidOption) {
		t.Errorf("沒有目標平台時應回傳 ErrInvalidOption，得到 %v", err)
	}
	if _, err := Frontend(p, FrontendOptions{Targets: []string{"solaris"}}); !errors.Is(err, ErrInvalidOption) {
		t.Errorf("不支援的平台應回傳 ErrInvalidOption，得到 %v", err)
	}
}

func TestFrontendMissingSubmodule(t *testing.T) {
	root := t.TempDir()
	writeFixtureFile(t, filepath.Join(root, "frontend", "pubspec.yaml"), "name: demo\n")
	p, err := mustDetect(t, root)
	if err != nil {
		t.Fatalf("Detect 失敗：%v", err)
	}
	if _, err := Frontend(p, FrontendOptions{Targets: []string{"web"}}); !errors.Is(err, ErrNotInitialized) {
		t.Errorf("缺少 flutter-build-all 時應回傳 ErrNotInitialized，得到 %v", err)
	}
}

func TestFlutterRun(t *testing.T) {
	_, p := newFixture(t)

	plan, err := FlutterRun(p, FlutterRunOptions{Debug: true})
	if err != nil {
		t.Fatalf("FlutterRun 失敗：%v", err)
	}
	if plan.Kind != KindFlutterRun {
		t.Errorf("Kind = %q", plan.Kind)
	}
	cmd := plan.Steps[0].Cmd
	if cmd.Dir != p.Frontend.Root {
		t.Errorf("Dir = %q，期待 %q", cmd.Dir, p.Frontend.Root)
	}
	if cmd.Path != "flutter" {
		t.Errorf("Path = %q，期待 flutter", cmd.Path)
	}
	want := []string{"--no-version-check", "run", "--debug", "-d", "windows"}
	if !reflect.DeepEqual(cmd.Args, want) {
		t.Errorf("Args = %#v，期待 %#v", cmd.Args, want)
	}
	if cmd.Kind != CmdInteractive || !cmd.StdinPipe || !cmd.DetectURL {
		t.Errorf("除錯命令應為互動式且擷取 URL：%+v", cmd)
	}

	custom, err := FlutterRun(p, FlutterRunOptions{
		Device:    "emulator-5554",
		ExtraArgs: []string{"--dart-define=AA=1"},
	})
	if err != nil {
		t.Fatalf("FlutterRun 失敗：%v", err)
	}
	wantCustom := []string{"--no-version-check", "run", "-d", "emulator-5554", "--dart-define=AA=1"}
	if !reflect.DeepEqual(custom.Steps[0].Cmd.Args, wantCustom) {
		t.Errorf("自訂參數 = %#v，期待 %#v", custom.Steps[0].Cmd.Args, wantCustom)
	}
}

func TestFlutterRunErrors(t *testing.T) {
	_, p := newFixture(t)
	if _, err := FlutterRun(p, FlutterRunOptions{Device: "-dangerous"}); !errors.Is(err, ErrInvalidOption) {
		t.Errorf("裝置以 '-' 開頭時應回傳 ErrInvalidOption，得到 %v", err)
	}
	_, backendOnly := newBackendOnlyFixture(t)
	if _, err := FlutterRun(backendOnly, FlutterRunOptions{}); !errors.Is(err, ErrNoFrontend) {
		t.Errorf("沒有前端時應回傳 ErrNoFrontend，得到 %v", err)
	}
}

func TestNormalizeFrontendTargets(t *testing.T) {
	got, err := normalizeFrontendTargets([]string{" web ", "Web", "", "windows"})
	if err != nil {
		t.Fatalf("normalizeFrontendTargets 失敗：%v", err)
	}
	if strings.Join(got, ",") != "web,windows" {
		t.Errorf("normalizeFrontendTargets = %#v，期待 [web windows]", got)
	}
	if _, err := normalizeFrontendTargets([]string{"web", "solaris"}); err == nil {
		t.Error("不支援的平台應回傳錯誤")
	}
	if _, err := normalizeFrontendTargets(nil); err == nil {
		t.Error("空清單應回傳錯誤")
	}
}

package build

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestIconCommandArgs(t *testing.T) {
	frontend := filepath.Join("C:", "repo", "frontend")
	got := IconCommandArgs(frontend, "", "")
	want := []string{
		"run", "flutter_icon_creator:flutter_icon_creator",
		"-f", frontend,
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("IconCommandArgs = %#v，期待 %#v", got, want)
	}

	got = IconCommandArgs(frontend, "fg.png", "bg.png")
	want = append(want, "-i", "fg.png", "-b", "bg.png")
	if !reflect.DeepEqual(got, want) {
		t.Errorf("含圖片的 IconCommandArgs = %#v，期待 %#v", got, want)
	}
}

func TestGenerateIconsAutoDetect(t *testing.T) {
	_, p := newFixture(t)
	fg := filepath.Join(p.Frontend.Root, "ico", "iconf.png")
	bg := filepath.Join(p.Frontend.Root, "ico", "iconb.png")
	writeFixtureFile(t, fg, "png-fg")
	writeFixtureFile(t, bg, "png-bg")

	plan, err := GenerateIcons(p, IconOptions{})
	if err != nil {
		t.Fatalf("GenerateIcons 失敗：%v", err)
	}
	if len(plan.Warnings) != 0 {
		t.Errorf("自動偵測成功時不應有警告，得到 %#v", plan.Warnings)
	}
	cmd := plan.Steps[0].Cmd
	if cmd.Dir != p.Frontend.FlutterBuildAllDir {
		t.Errorf("Dir = %q", cmd.Dir)
	}
	if cmd.Path != "dart" {
		t.Errorf("Path = %q", cmd.Path)
	}
	if !reflect.DeepEqual(cmd.Args, IconCommandArgs(p.Frontend.Root, fg, bg)) {
		t.Errorf("Args = %#v", cmd.Args)
	}
}

func TestGenerateIconsExplicitMissing(t *testing.T) {
	_, p := newFixture(t)
	plan, err := GenerateIcons(p, IconOptions{Foreground: "ico/nope.png"})
	if err != nil {
		t.Fatalf("GenerateIcons 失敗：%v", err)
	}
	if !findLog(plan.Warnings, "不存在") {
		t.Errorf("指定圖示不存在時應警告，得到 %#v", plan.Warnings)
	}
	args := plan.Steps[0].Cmd.Args
	for i := 0; i+1 < len(args); i++ {
		if args[i] == "-i" {
			t.Errorf("找不到的圖示不應出現在參數中：%#v", args)
		}
	}
}

func TestGenerateIconsNoFrontend(t *testing.T) {
	_, backendOnly := newBackendOnlyFixture(t)
	if _, err := GenerateIcons(backendOnly, IconOptions{}); err == nil {
		t.Error("沒有前端時應回傳錯誤")
	}
}

func TestFontExtractStepSkipsExisting(t *testing.T) {
	frontendDir := t.TempDir()
	font := filepath.Join(frontendDir, "assets", "fonts", "font1.otf")
	writeFixtureFile(t, font, "otf")
	step := fontExtractStep(frontendDir)
	if !step.Optional {
		t.Error("字型解壓步驟應為 Optional")
	}
	logs := make([]string, 0)
	if err := step.Fn(context.Background(), func(text string) { logs = append(logs, text) }); err != nil {
		t.Fatalf("字型步驟失敗：%v", err)
	}
	if !findLog(logs, "跳過") {
		t.Errorf("字型已存在時應跳過，得到 %#v", logs)
	}
}

func TestFontExtractStepWithoutArchive(t *testing.T) {
	frontendDir := t.TempDir()
	step := fontExtractStep(frontendDir)
	logs := make([]string, 0)
	if err := step.Fn(context.Background(), func(text string) { logs = append(logs, text) }); err != nil {
		t.Fatalf("字型步驟失敗：%v", err)
	}
	if !findLog(logs, "找不到 font1.otf.xz") {
		t.Errorf("沒有壓縮檔時應提示跳過，得到 %#v", logs)
	}
}

func TestFlutterCreateWebStepSkipsExisting(t *testing.T) {
	frontendDir := t.TempDir()
	writeFixtureFile(t, filepath.Join(frontendDir, "web", "index.html"), "<html></html>")
	step := flutterCreateWebStep(frontendDir)
	logs := make([]string, 0)
	if err := step.Fn(context.Background(), func(text string) { logs = append(logs, text) }); err != nil {
		t.Fatalf("web 平台步驟失敗：%v", err)
	}
	if !findLog(logs, "已存在") {
		t.Errorf("index.html 已存在時應跳過，得到 %#v", logs)
	}
}

func TestSubmoduleUpdatePlan(t *testing.T) {
	root, p := newFixture(t)
	plan, err := SubmoduleUpdate(p, SubmoduleOptions{
		Remote:           true,
		ExtractFont:      true,
		FlutterCreateWeb: true,
		PubGet:           true,
	})
	if err != nil {
		t.Fatalf("SubmoduleUpdate 失敗：%v", err)
	}
	if plan.Kind != KindSubmodule {
		t.Errorf("Kind = %q", plan.Kind)
	}
	if len(plan.Steps) != 5 {
		t.Fatalf("步驟數 = %d，期待 5：%#v", len(plan.Steps), plan.Steps)
	}
	if !reflect.DeepEqual(plan.Steps[0].Cmd.Args, []string{"submodule", "sync", "--recursive"}) {
		t.Errorf("同步步驟參數 = %#v", plan.Steps[0].Cmd.Args)
	}
	wantUpdate := []string{"submodule", "update", "--init", "--recursive", "--remote"}
	if !reflect.DeepEqual(plan.Steps[1].Cmd.Args, wantUpdate) {
		t.Errorf("更新步驟參數 = %#v，期待 %#v", plan.Steps[1].Cmd.Args, wantUpdate)
	}
	if plan.Steps[1].Cmd.Dir != root {
		t.Errorf("更新步驟 Dir = %q，期待 %q", plan.Steps[1].Cmd.Dir, root)
	}
	if !findLog(plan.Steps[1].Cmd.Env, "GIT_TERMINAL_PROMPT=0") {
		t.Errorf("應設定 GIT_TERMINAL_PROMPT=0，得到 %#v", plan.Steps[1].Cmd.Env)
	}
	if !plan.Steps[2].Optional || plan.Steps[2].Op != OpFunc {
		t.Errorf("字型步驟應為 Optional OpFunc：%+v", plan.Steps[2])
	}
	if !plan.Steps[3].Optional || plan.Steps[3].Op != OpFunc {
		t.Errorf("flutter create 步驟應為 Optional OpFunc：%+v", plan.Steps[3])
	}
	if plan.Steps[4].Cmd.Dir != p.Frontend.FlutterBuildAllDir {
		t.Errorf("dart pub get Dir = %q", plan.Steps[4].Cmd.Dir)
	}
	if !reflect.DeepEqual(plan.Steps[4].Cmd.Args, []string{"pub", "get"}) {
		t.Errorf("dart pub get 參數 = %#v", plan.Steps[4].Cmd.Args)
	}
	if !findLog(plan.Warnings, "--remote") {
		t.Errorf("Remote 時應警告子模組指標會移動，得到 %#v", plan.Warnings)
	}
}

func TestSubmoduleUpdateMinimal(t *testing.T) {
	_, p := newFixture(t)
	plan, err := SubmoduleUpdate(p, SubmoduleOptions{})
	if err != nil {
		t.Fatalf("SubmoduleUpdate 失敗：%v", err)
	}
	if len(plan.Steps) != 2 {
		t.Fatalf("未啟用選用步驟時應只有 2 步，得到 %d", len(plan.Steps))
	}
	if !reflect.DeepEqual(plan.Steps[1].Cmd.Args, []string{"submodule", "update", "--init", "--recursive"}) {
		t.Errorf("未設 Remote 時不應有 --remote，得到 %#v", plan.Steps[1].Cmd.Args)
	}
}

func TestSubmoduleUpdateNoFrontend(t *testing.T) {
	root, p := newBackendOnlyFixture(t)
	plan, err := SubmoduleUpdate(p, SubmoduleOptions{
		Root:             root,
		ExtractFont:      true,
		FlutterCreateWeb: true,
		PubGet:           true,
	})
	if err != nil {
		t.Fatalf("SubmoduleUpdate 失敗：%v", err)
	}
	if len(plan.Steps) != 2 {
		t.Errorf("沒有前端時應只有 2 步，得到 %d", len(plan.Steps))
	}
	if !findLog(plan.Warnings, "沒有 Flutter 前端") {
		t.Errorf("應警告已略過前端相關步驟，得到 %#v", plan.Warnings)
	}
}

func TestLastLines(t *testing.T) {
	if got := lastLines("a\nb\nc\nd", 2); got != "c | d" {
		t.Errorf("lastLines = %q，期待 %q", got, "c | d")
	}
	if got := lastLines("", 3); got != "" {
		t.Errorf("空字串 = %q", got)
	}
}

func TestWriteFileAtomic(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "unit.json")
	if err := writeFileAtomic(target, []byte("data"), 0o644); err != nil {
		t.Fatalf("writeFileAtomic 失敗：%v", err)
	}
	data, err := os.ReadFile(target)
	if err != nil || string(data) != "data" {
		t.Errorf("寫入結果 = %q / %v", data, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("讀取目錄失敗：%v", err)
	}
	for _, entry := range entries {
		if entry.Name() != "unit.json" {
			t.Errorf("不應殘留暫存檔：%s", entry.Name())
		}
	}
}

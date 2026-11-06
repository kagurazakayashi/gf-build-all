package build

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kagurazakayashi/gf-build-all/internal/env"
)

func goTool() env.Tool { return env.Tool{Name: env.ToolNameGo, Found: true, Path: "go"} }
func dartTool() env.Tool {
	return env.Tool{Name: env.ToolNameDart, Found: true, Path: "dart"}
}
func flutterTool() env.Tool {
	return env.Tool{Name: env.ToolNameFlutter, Found: true, Path: "flutter"}
}
func gitTool() env.Tool { return env.Tool{Name: env.ToolNameGit, Found: true, Path: "git"} }

func TestResolveWithinRoot(t *testing.T) {
	root := t.TempDir()
	sub := filepath.Join(root, "sub", "dir")

	resolved, err := resolveWithinRoot(root, "sub/dir")
	if err != nil {
		t.Fatalf("相對路徑失敗：%v", err)
	}
	if resolved != sub {
		t.Errorf("相對路徑 = %q，期待 %q", resolved, sub)
	}

	if got, err := resolveWithinRoot(root, ""); err != nil || got != root {
		t.Errorf("空路徑應回傳根目錄，得到 %q / %v", got, err)
	}

	outside := filepath.Join(filepath.Dir(root), "outside")
	if _, err := resolveWithinRoot(root, outside); !errors.Is(err, ErrOutsideRoot) {
		t.Errorf("根目錄外的絕對路徑應回傳 ErrOutsideRoot，得到 %v", err)
	}
	if _, err := resolveWithinRoot(root, "../escape"); !errors.Is(err, ErrOutsideRoot) {
		t.Errorf("以 .. 越界應回傳 ErrOutsideRoot，得到 %v", err)
	}
}

func TestRequireChildDir(t *testing.T) {
	root := t.TempDir()
	if _, err := requireChildDir(root, "."); err == nil {
		t.Error("根目錄本身應被拒絕")
	}
	if got, err := requireChildDir(root, "child"); err != nil || got != filepath.Join(root, "child") {
		t.Errorf("requireChildDir 子目錄 = %q / %v", got, err)
	}
}

func TestPlanCheckBackendQuick(t *testing.T) {
	_, p := newFixture(t)
	plan, err := BackendQuick(p, BackendQuickOptions{})
	if err != nil {
		t.Fatalf("BackendQuick 失敗：%v", err)
	}
	pf := plan.Check(env.Tools{Go: goTool()})
	if !pf.OK {
		t.Fatalf("工具齊全時應通過，得到 %#v", pf.Problems)
	}
	if pf.Problems != nil {
		t.Errorf("通過時 Problems 應為 nil，得到 %#v", pf.Problems)
	}

	pf = plan.Check(env.Tools{})
	if pf.OK {
		t.Error("缺少 go 時不應通過")
	}
	if !findLog(pf.Problems, "go") {
		t.Errorf("問題應提到 go，得到 %#v", pf.Problems)
	}
}

func TestPlanCheckFrontend(t *testing.T) {
	_, p := newFixture(t)
	plan, err := Frontend(p, FrontendOptions{Targets: []string{"web"}})
	if err != nil {
		t.Fatalf("Frontend 失敗：%v", err)
	}
	if pf := plan.Check(env.Tools{Dart: dartTool(), Flutter: flutterTool()}); !pf.OK {
		t.Errorf("工具齊全時應通過，得到 %#v", pf.Problems)
	}
	pf := plan.Check(env.Tools{Dart: dartTool()})
	if pf.OK || !findLog(pf.Problems, "flutter") {
		t.Errorf("缺少 flutter 時應不通過並提示，得到 %#v", pf.Problems)
	}
}

func TestPlanCheckSubmodule(t *testing.T) {
	root, p := newFixture(t)
	plan, err := SubmoduleUpdate(p, SubmoduleOptions{Root: root})
	if err != nil {
		t.Fatalf("SubmoduleUpdate 失敗：%v", err)
	}
	if pf := plan.Check(env.Tools{Git: gitTool()}); !pf.OK {
		t.Errorf("git 齊全時應通過，得到 %#v", pf.Problems)
	}
	if pf := plan.Check(env.Tools{}); pf.OK {
		t.Error("缺少 git 時不應通過")
	}
}

func TestPlanCheckInvalidSteps(t *testing.T) {
	root := t.TempDir()
	plan := &Plan{
		Kind:        KindSyncAssets,
		ProjectRoot: root,
		Steps: []Step{
			{Name: "缺函式", Op: OpFunc},
			{Name: "缺目錄", Op: OpCmd, Cmd: CmdSpec{Path: "go"}},
			{Name: "缺執行檔", Op: OpCmd, Cmd: CmdSpec{Dir: root}},
			{Name: "未知步驟", Op: Op(99)},
		},
	}
	pf := plan.Check(env.Tools{})
	if pf.OK {
		t.Fatal("非法步驟不應通過")
	}
	for _, fragment := range []string{"函式", "工作目錄", "執行檔", "未知"} {
		if !findLog(pf.Problems, fragment) {
			t.Errorf("問題清單應包含 %q，得到 %#v", fragment, pf.Problems)
		}
	}
}

func TestPlanCheckEmpty(t *testing.T) {
	var nilPlan *Plan
	if pf := nilPlan.Check(env.Tools{}); pf.OK {
		t.Error("nil 計畫不應通過")
	}
	plan := &Plan{Kind: KindSyncAssets, Steps: []Step{}}
	if pf := plan.Check(env.Tools{}); pf.OK || !findLog(pf.Problems, "專案根目錄") {
		t.Errorf("缺根目錄與步驟時應不通過，得到 %#v", pf.Problems)
	}
}

func TestResolveRoot(t *testing.T) {
	root := t.TempDir()
	if got, err := resolveRoot(root, ""); err != nil || got != filepath.Clean(root) {
		t.Errorf("空 override = %q / %v", got, err)
	}
	if _, err := resolveRoot(root, filepath.Join(filepath.Dir(root), "outside")); !errors.Is(err, ErrOutsideRoot) {
		t.Errorf("越界 override 應回傳 ErrOutsideRoot，得到 %v", err)
	}
	if _, err := resolveRoot(root, "not-exist"); !errors.Is(err, ErrInvalidOption) {
		t.Errorf("不存在的目錄應回傳 ErrInvalidOption，得到 %v", err)
	}
}

func TestDedupeTags(t *testing.T) {
	got := dedupeTags([]string{" a ", "a", "", "b", " b "})
	if strings.Join(got, ",") != "a,b" {
		t.Errorf("dedupeTags = %#v，期待 [a b]", got)
	}
}

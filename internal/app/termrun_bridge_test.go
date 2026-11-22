package app

import (
	"context"
	"testing"
	"time"

	"github.com/kagurazakayashi/gf-build-all/internal/termrun"
)

// TestTermrunKindMapping 驗證 app 與 termrun 的 Kind 雙向映射。
func TestTermrunKindMapping(t *testing.T) {
	cases := []struct {
		app    termKind
		runner termrun.Kind
	}{
		{termOneShot, termrun.OneShot},
		{termService, termrun.Service},
		{termInteractive, termrun.Interactive},
	}
	for _, tc := range cases {
		if got := toTermrunKind(tc.app); got != tc.runner {
			t.Errorf("toTermrunKind(%d) = %v，預期 %v", tc.app, got, tc.runner)
		}
		if got := fromTermrunKind(tc.runner); got != tc.app {
			t.Errorf("fromTermrunKind(%v) = %d，預期 %d", tc.runner, got, tc.app)
		}
	}
}

// TestTermrunSpecConversion 驗證規格轉換保留所有欄位。
func TestTermrunSpecConversion(t *testing.T) {
	spec := termSpec{
		ID:       "job#w1",
		Title:    "demo",
		Kind:     termInteractive,
		Timeout:  3 * time.Second,
		KeepOpen: true,
		LogDir:   "/tmp/logs",
		Commands: []termCommand{{
			Title:    "step 1",
			Dir:      "/tmp/work",
			Path:     "go",
			Args:     []string{"build", "."},
			Env:      []string{"GOFLAGS=-mod=mod"},
			Optional: true,
		}},
	}
	got := toTermrunSpec(spec)
	if got.ID != spec.ID || got.Title != spec.Title || got.Kind != termrun.Interactive {
		t.Fatalf("規格基本欄位不正確：%+v", got)
	}
	if got.Timeout != spec.Timeout || got.LogDir != spec.LogDir {
		t.Fatalf("Timeout/LogDir 不正確：%+v", got)
	}
	if !got.KeepOpen {
		t.Fatalf("KeepOpen 未傳遞：%+v", got)
	}
	if len(got.Commands) != 1 {
		t.Fatalf("命令數量不正確：%+v", got.Commands)
	}
	cmd := got.Commands[0]
	if cmd.Title != "step 1" || cmd.Dir != "/tmp/work" || cmd.Path != "go" {
		t.Fatalf("命令欄位不正確：%+v", cmd)
	}
	if len(cmd.Args) != 2 || cmd.Args[0] != "build" || cmd.Args[1] != "." {
		t.Fatalf("命令參數不正確：%+v", cmd.Args)
	}
	if len(cmd.Env) != 1 || cmd.Env[0] != "GOFLAGS=-mod=mod" || !cmd.Optional {
		t.Fatalf("命令環境/Optional 不正確：%+v", cmd)
	}
}

// TestFromTermrunInfoAndResult 驗證狀態與結果轉換。
func TestFromTermrunInfoAndResult(t *testing.T) {
	now := time.Now()
	info := fromTermrunInfo(termrun.Info{
		ID:         "id1",
		Title:      "title",
		Kind:       termrun.Service,
		State:      termrun.StateRunning,
		PID:        123,
		StartedAt:  now,
		ExitCode:   0,
		FailedStep: -1,
		ScriptPath: "/tmp/x.cmd",
		MarkerPath: "/tmp/x.done.json",
	})
	if info.ID != "id1" || info.Kind != termService || info.State != termRunning || info.PID != 123 {
		t.Fatalf("Info 轉換不正確：%+v", info)
	}
	if info.ScriptPath != "/tmp/x.cmd" || info.MarkerPath != "/tmp/x.done.json" {
		t.Fatalf("腳本/標記路徑不正確：%+v", info)
	}
	result := fromTermrunResult(termrun.Result{
		ID:         "id1",
		OK:         false,
		ExitCode:   2,
		FailedStep: 1,
		EndedAt:    now,
		ScriptPath: "/tmp/x.cmd",
	})
	if result.OK || result.ExitCode != 2 || result.FailedStep != 1 || result.ScriptPath != "/tmp/x.cmd" {
		t.Fatalf("Result 轉換不正確：%+v", result)
	}
}

// TestSetTermrunManagerInjection 驗證真實 manager 的注入與關閉。
func TestSetTermrunManagerInjection(t *testing.T) {
	a := newTestApp(t)
	if res := a.SetTermrunManager(nil); res.OK {
		t.Fatal("注入 nil manager 應失敗")
	}
	manager := termrun.NewManager(termrun.Options{MarkerPoll: 20 * time.Millisecond})
	res := a.SetTermrunManager(manager)
	if !res.OK {
		t.Fatalf("注入 termrun manager 失敗：%v", res.Err)
	}
	if a.jobs.termRunner() == nil {
		t.Fatal("JobManager 未取得 termRunner")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := a.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown 失敗：%v", err)
	}
}

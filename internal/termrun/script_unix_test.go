//go:build !windows

package termrun

import (
	"strings"
	"testing"
)

// TestBuildUnixScript 驗證 POSIX 腳本結構（編譯驗證用；本機 Windows 不執行）。
func TestBuildUnixScript(t *testing.T) {
	marker := "/tmp/term/job.done.json"
	spec := Spec{
		ID:    "job",
		Title: "一鍵構建",
		Commands: []Command{
			{
				Title: "後端構建",
				Dir:   "/repo",
				Path:  "go",
				Args:  []string{"build", "-o", "build/app", "."},
				Env:   []string{"GOFLAGS=-tags=mqtt"},
			},
			{
				Title:    "可選步驟",
				Path:     "sh",
				Args:     []string{"-c", "exit 0"},
				Optional: true,
			},
		},
	}
	script, err := buildUnixScript(spec, marker)
	if err != nil {
		t.Fatalf("buildUnixScript: %v", err)
	}
	for _, fragment := range []string{
		"#!/bin/sh",
		"gf_fail=0",
		"echo \"[gf] step 1/2: \" '後端構建'",
		"if ! cd '/repo'; then",
		"export GOFLAGS='-tags=mqtt'",
		"'go' 'build' '-o' 'build/app' '.'",
		"gf_step=2",
		"Optional 繼續",
		"\"ok\":false",
		"\"ok\":true",
		marker,
		"Press Enter to close this window...",
		"read -r _gf_keep_window",
	} {
		if !strings.Contains(script, fragment) {
			t.Fatalf("Unix 腳本缺少片段 %q\n---腳本---\n%s", fragment, script)
		}
	}
}

// TestTerminalCandidates 驗證終端模擬器候選順序與各模擬器 argv。
func TestTerminalCandidates(t *testing.T) {
	wantOrder := []string{"x-terminal-emulator", "xfce4-terminal", "gnome-terminal", "konsole", "xterm"}
	if len(terminalCandidates) != len(wantOrder) {
		t.Fatalf("候選數量 = %d，期望 %d", len(terminalCandidates), len(wantOrder))
	}
	for i, name := range wantOrder {
		if terminalCandidates[i].name != name {
			t.Fatalf("候選 %d = %q，期望 %q", i, terminalCandidates[i].name, name)
		}
	}
	cases := map[string][]string{
		"xterm":               {"-hold", "-e", "sh", "/tmp/a b/x.sh"},
		"konsole":             {"--hold", "-e", "sh", "/tmp/a b/x.sh"},
		"gnome-terminal":      {"--wait", "--", "sh", "/tmp/a b/x.sh"},
		"x-terminal-emulator": {"-e", "sh", "/tmp/a b/x.sh"},
	}
	for _, candidate := range terminalCandidates {
		want, ok := cases[candidate.name]
		if !ok {
			continue
		}
		got := candidate.args("/tmp/a b/x.sh")
		if strings.Join(got, "\x00") != strings.Join(want, "\x00") {
			t.Fatalf("%s argv = %v，期望 %v", candidate.name, got, want)
		}
	}
	// xfce4-terminal 的 --command 是單一字串，需含 sh 與引用後的腳本路徑。
	for _, candidate := range terminalCandidates {
		if candidate.name != "xfce4-terminal" {
			continue
		}
		got := candidate.args("/tmp/a b/x.sh")
		if len(got) != 3 || got[0] != "--hold" || got[1] != "--command" {
			t.Fatalf("xfce4-terminal argv = %v", got)
		}
		if got[2] != "sh '/tmp/a b/x.sh'" {
			t.Fatalf("xfce4-terminal --command = %q", got[2])
		}
	}
}

// TestBuildUnixScriptWindowTitle 驗證 Unix 腳本以 OSC 設定終端標題。
func TestBuildUnixScriptWindowTitle(t *testing.T) {
	spec := Spec{
		ID:       "title-job",
		Title:    "後端構建 & 部署 'v2'",
		Commands: []Command{{Title: "步驟一", Path: "sh", Args: []string{"-c", "exit 0"}}},
	}
	script, err := buildUnixScript(spec, "/tmp/term/title.done.json")
	if err != nil {
		t.Fatalf("buildUnixScript: %v", err)
	}
	// printf 格式與 POSIX 引用：單引號以 '\'' 跳脫。
	wantFragment := `printf '\033]0;%s\007' 'GF Build All - 後端構建 & 部署 '\''v2'\'''`
	if !strings.Contains(script, wantFragment) {
		t.Fatalf("Unix 腳本缺少 OSC 標題行 %q\n---腳本---\n%s", wantFragment, script)
	}
	if strings.ContainsAny(script, "\x1b\x07") {
		t.Fatal("腳本不應含原始 ESC/BEL 位元組（printf 以反斜線序列表示）")
	}
	// 控制字元標題需被清理（不得把 ESC/BEL 帶進終端）。
	controlled := Spec{
		ID:       "ctrl",
		Title:    "構建\x1b]0;evil\x07部署",
		Commands: []Command{{Title: "s", Path: "sh", Args: []string{"-c", "exit 0"}}},
	}
	script2, err := buildUnixScript(controlled, "/tmp/term/ctrl.done.json")
	if err != nil {
		t.Fatalf("buildUnixScript(ctrl): %v", err)
	}
	if strings.ContainsAny(script2, "\x1b\x07") {
		t.Fatal("控制字元標題未清理")
	}
	if !strings.Contains(script2, "構建") || !strings.Contains(script2, "部署") {
		t.Fatalf("清理後遺失中文：\n%s", script2)
	}
}

// TestBuildUnixScriptControlChars 驗證 Unix 腳本的 spec.Title/Command.Title
// 控制字元已被清理（不把 ESC/BEL 寫進腳本，避免終端控制序列注入）。
func TestBuildUnixScriptControlChars(t *testing.T) {
	spec := Spec{
		ID:    "ctrl-job",
		Title: "構建\x1b]0;evil\x07 部署",
		Commands: []Command{
			{Title: "步驟\x07一\x1b[31m", Path: "sh", Args: []string{"-c", "exit 0"}},
		},
	}
	script, err := buildUnixScript(spec, "/tmp/term/ctrl.done.json")
	if err != nil {
		t.Fatalf("buildUnixScript: %v", err)
	}
	if strings.ContainsAny(script, "\x1b\x07") {
		t.Fatalf("Unix 腳本含原始 ESC/BEL：%q", script)
	}
	for _, fragment := range []string{"構建", "部署", "步驟", "evil", "[gf] ====="} {
		if !strings.Contains(script, fragment) {
			t.Fatalf("清理後遺失文字 %q\n---腳本---\n%s", fragment, script)
		}
	}
	if !strings.Contains(script, `echo "[gf] step 1/1: " '步驟 一'`) {
		t.Fatalf("step 標題未正確清理：\n%s", script)
	}
	// Optional 警告行也須使用清理後標題（另行建構一個 Optional 範例）。
	optional := Spec{
		ID:    "ctrl-opt",
		Title: "t",
		Commands: []Command{
			{Title: "可選\x1b步驟", Path: "sh", Args: []string{"-c", "exit 1"}, Optional: true},
		},
	}
	script2, err := buildUnixScript(optional, "/tmp/term/ctrl-opt.done.json")
	if err != nil {
		t.Fatalf("buildUnixScript(optional): %v", err)
	}
	if strings.ContainsAny(script2, "\x1b\x07") {
		t.Fatalf("Optional WARN 行含原始控制字元：%q", script2)
	}
	if !strings.Contains(script2, "可選 步驟") {
		t.Fatalf("Optional 標題未保留文字：\n%s", script2)
	}
}

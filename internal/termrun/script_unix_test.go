//go:build !windows

package termrun

import (
	"strings"
	"testing"
)

// TestBuildUnixScript 驗證 POSIX 腳本結構（編譯驗證用；本機 Windows 不執行）。
//
// 預設 Spec.KeepOpen=false：腳本寫完 marker 即結束，不得有 Press Enter / read。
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
	} {
		if !strings.Contains(script, fragment) {
			t.Fatalf("Unix 腳本缺少片段 %q\n---腳本---\n%s", fragment, script)
		}
	}
	for _, absent := range []string{"Press Enter", "read -r _gf_keep_window"} {
		if strings.Contains(script, absent) {
			t.Fatalf("KeepOpen=false 時腳本不應保留視窗（不應含 %q）\n---腳本---\n%s", absent, script)
		}
	}
}

// TestBuildUnixScriptKeepOpen 驗證 KeepOpen=true 時維持舊行為：寫完 marker
// 後輸出 Press Enter 並以 read 等待，視窗保留。
func TestBuildUnixScriptKeepOpen(t *testing.T) {
	marker := "/tmp/term/keep.done.json"
	spec := Spec{
		ID:       "keep",
		Title:    "保留視窗",
		KeepOpen: true,
		Commands: []Command{{Title: "步驟一", Path: "sh", Args: []string{"-c", "exit 0"}}},
	}
	script, err := buildUnixScript(spec, marker)
	if err != nil {
		t.Fatalf("buildUnixScript: %v", err)
	}
	for _, fragment := range []string{
		"Press Enter to close this window...",
		"read -r _gf_keep_window",
		marker,
	} {
		if !strings.Contains(script, fragment) {
			t.Fatalf("KeepOpen=true 腳本缺少片段 %q\n---腳本---\n%s", fragment, script)
		}
	}
	// 順序約束：先寫 marker（Manager 才能判定完成），再等待 Enter。
	markerAt := strings.Index(script, "keep.done.json")
	readAt := strings.Index(script, "read -r _gf_keep_window")
	if markerAt < 0 || readAt < 0 || markerAt > readAt {
		t.Fatalf("marker 必須在 read 之前寫入：marker=%d read=%d", markerAt, readAt)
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

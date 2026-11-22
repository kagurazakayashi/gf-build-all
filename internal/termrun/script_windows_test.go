//go:build windows

package termrun

import (
	"strings"
	"testing"
)

// TestBuildWindowsScript 驗證 .cmd 腳本內容結構（步驟順序、引用、失敗處理）。
//
// 預設 Spec.KeepOpen=false：腳本寫完 marker 即結束、視窗自動關閉，
// 因此不得出現 Press any key / pause。
func TestBuildWindowsScript(t *testing.T) {
	marker := `C:\tmp\term\job.done.json`
	spec := Spec{
		ID:    "job",
		Title: "一鍵構建",
		Commands: []Command{
			{
				Title: "後端構建",
				Dir:   `C:\repo`,
				Path:  "go",
				Args:  []string{"build", "-o", `build\app.exe`, "."},
				Env:   []string{"GOFLAGS=-tags=mqtt"},
			},
			{
				Title:    "可選步驟",
				Path:     "cmd.exe",
				Args:     []string{"/d", "/c", "exit 0"},
				Optional: true,
			},
		},
	}
	script, err := buildWindowsScript(spec, marker)
	if err != nil {
		t.Fatalf("buildWindowsScript: %v", err)
	}
	required := []string{
		"@echo off",
		"chcp 65001>nul",
		"setlocal enableextensions",
		`echo [gf] ===== 一鍵構建 =====`,
		`echo [gf] step 1/2: 後端構建`,
		`set "gf_step=1"`,
		`cd /d C:\repo`,
		`set "GOFLAGS=-tags=mqtt"`,
		`go build -o build\app.exe .`,
		`echo [gf] step 2/2: 可選步驟`,
		`:gf_fail_1`,
		`goto gf_end`,
		`:gf_fail_2`,
		`Optional 繼續`,
		`:gf_end`,
		`"ok":false`,
		`"ok":true`,
		marker,
	}
	for _, fragment := range required {
		if !strings.Contains(script, fragment) {
			t.Fatalf("腳本缺少片段 %q\n---腳本---\n%s", fragment, script)
		}
	}
	if strings.Contains(script, "pause>nul") || strings.Contains(script, "Press any key") {
		t.Fatalf("KeepOpen=false 時腳本不應保留視窗（不得含 pause/Press any key）\n---腳本---\n%s", script)
	}
	if !strings.Contains(script, "\r\n") {
		t.Fatal("腳本應使用 CRLF 換行")
	}
	if strings.Contains(strings.ReplaceAll(script, "\r\n", ""), "\n") {
		t.Fatal("腳本不應含裸 LF 換行")
	}
}

// TestBuildWindowsScriptKeepOpen 驗證 KeepOpen=true 時維持舊行為：
// 寫完 marker 後輸出 Press any key 並以 pause>nul 等待，視窗保留。
func TestBuildWindowsScriptKeepOpen(t *testing.T) {
	marker := `C:\tmp\term\keep.done.json`
	spec := Spec{
		ID:       "keep",
		Title:    "保留視窗",
		KeepOpen: true,
		Commands: []Command{{Title: "步驟一", Path: "cmd.exe", Args: []string{"/d", "/c", "exit 0"}}},
	}
	script, err := buildWindowsScript(spec, marker)
	if err != nil {
		t.Fatalf("buildWindowsScript: %v", err)
	}
	for _, fragment := range []string{
		"echo.",
		"Press any key to close this window...",
		"pause>nul",
		marker,
	} {
		if !strings.Contains(script, fragment) {
			t.Fatalf("KeepOpen=true 腳本缺少片段 %q\n---腳本---\n%s", fragment, script)
		}
	}
	// 順序約束：先寫 marker（Manager 才能判定完成），再等待按鍵。
	markerAt := strings.Index(script, marker)
	pauseAt := strings.Index(script, "pause>nul")
	if markerAt < 0 || pauseAt < 0 || markerAt > pauseAt {
		t.Fatalf("marker 必須在 pause 之前寫入：marker=%d pause=%d", markerAt, pauseAt)
	}
	if !strings.Contains(script, "\r\n") {
		t.Fatal("腳本應使用 CRLF 換行")
	}
	if strings.Contains(strings.ReplaceAll(script, "\r\n", ""), "\n") {
		t.Fatal("腳本不應含裸 LF 換行")
	}
}

// TestBuildWindowsScriptRejectsDangerousArg 驗證危險參數在產生腳本前就失敗。
func TestBuildWindowsScriptRejectsDangerousArg(t *testing.T) {
	spec := Spec{
		ID:       "bad",
		Commands: []Command{{Title: "s", Path: "go", Args: []string{"a&b"}}},
	}
	if _, err := buildWindowsScript(spec, `C:\tmp\bad.done.json`); err == nil {
		t.Fatal("含 & 的參數應讓腳本產生失敗")
	}
	badEnv := Spec{
		ID:       "bad2",
		Commands: []Command{{Title: "s", Path: "go", Env: []string{"K=a|b"}}},
	}
	if _, err := buildWindowsScript(badEnv, `C:\tmp\bad2.done.json`); err == nil {
		t.Fatal("含 | 的環境變數值應讓腳本產生失敗")
	}
}

// TestEchoSafeWindows 驗證批次 echo 轉義。
func TestEchoSafeWindows(t *testing.T) {
	got, err := echoSafeWindows("進度 100% & 完成 <ok>")
	if err != nil {
		t.Fatalf("echoSafeWindows: %v", err)
	}
	if strings.Contains(got, " 100% ") {
		t.Fatalf("`%%` 未轉義：%q", got)
	}
	for _, fragment := range []string{"100%%", "^&", "^<ok^>"} {
		if !strings.Contains(got, fragment) {
			t.Fatalf("echoSafeWindows(%q) 缺少 %q：%q", "進度 100% & 完成 <ok>", fragment, got)
		}
	}
}

// TestBuildWindowsScriptWindowTitle 驗證 .cmd 開頭設定視窗標題（中文 + 危險字元轉義）。
func TestBuildWindowsScriptWindowTitle(t *testing.T) {
	spec := Spec{
		ID:       "title-job",
		Title:    "後端構建 & 部署 (100%)",
		Commands: []Command{{Title: "步驟一", Path: "cmd.exe", Args: []string{"/d", "/c", "exit 0"}}},
	}
	script, err := buildWindowsScript(spec, `C:\tmp\term\title.done.json`)
	if err != nil {
		t.Fatalf("buildWindowsScript: %v", err)
	}
	wantTitle := `title GF Build All - 後端構建 ^& 部署 (100%%)`
	if !strings.Contains(script, wantTitle) {
		t.Fatalf("腳本缺少轉義後的標題行 %q\n---腳本---\n%s", wantTitle, script)
	}
	// 中文標題必須在 chcp 65001 之後（否則標題會亂碼）。
	chcp := strings.Index(script, "chcp 65001")
	title := strings.Index(script, "title GF Build All")
	if chcp < 0 || title < 0 || title < chcp {
		t.Fatalf("title 行位置錯誤：chcp=%d title=%d", chcp, title)
	}
	// 危險字元不得以原始形式出現在 title 行。
	titleLine := script[title:]
	if idx := strings.IndexAny(titleLine, "\r\n"); idx >= 0 {
		titleLine = titleLine[:idx]
	}
	// 先把合法的轉義序列去除，剩下的原始危險字元才算未轉義。
	stripped := titleLine
	for _, escaped := range []string{"^&", "^|", "^<", "^>", "^^", "%%"} {
		stripped = strings.ReplaceAll(stripped, escaped, "")
	}
	if strings.ContainsAny(stripped, "&|<>^%\"") {
		t.Fatalf("title 行含未轉義危險字元：%q", titleLine)
	}
	// 原本的 echo 標題行保持存在。
	if !strings.Contains(script, "echo [gf] ===== 後端構建 ^& 部署 (100%%) =====") {
		t.Fatalf("echo 標題行異常：\n%s", script)
	}
}

// TestBuildWindowsScriptTitleFallback 驗證空標題回退為固定前綴。
func TestBuildWindowsScriptTitleFallback(t *testing.T) {
	spec := Spec{
		ID:       "empty-title",
		Commands: []Command{{Title: "s", Path: "cmd.exe", Args: []string{"/d", "/c", "exit 0"}}},
	}
	script, err := buildWindowsScript(spec, `C:\tmp\term\x.done.json`)
	if err != nil {
		t.Fatalf("buildWindowsScript: %v", err)
	}
	if !strings.Contains(script, "title GF Build All\r\n") {
		t.Fatalf("空標題應回退為 %q：\n%s", "title GF Build All", script)
	}
}

// TestBuildWindowsScriptControlChars 驗證 spec.Title/Command.Title 的 ESC/BEL
// 等控制字元不會被寫進 .cmd（Linux 側審計發現的注入缺口，兩平台皆須清理）。
func TestBuildWindowsScriptControlChars(t *testing.T) {
	spec := Spec{
		ID:    "ctrl-job",
		Title: "構建\x1b]0;evil\x07 部署",
		Commands: []Command{
			{Title: "步驟\x07一\x1b[31m", Path: "cmd.exe", Args: []string{"/d", "/c", "exit 0"}},
		},
	}
	script, err := buildWindowsScript(spec, `C:\tmp\term\ctrl.done.json`)
	if err != nil {
		t.Fatalf("buildWindowsScript: %v", err)
	}
	if strings.ContainsAny(script, "\x1b\x07") {
		t.Fatalf("腳本含原始 ESC/BEL 控制字元：%q", script)
	}
	// 中文與普通文字要保留（控制字元變成空白）。
	for _, fragment := range []string{"構建", "部署", "步驟", "evil", "====="} {
		if !strings.Contains(script, fragment) {
			t.Fatalf("清理後遺失文字 %q\n---腳本---\n%s", fragment, script)
		}
	}
	// Optional WARN 行同樣使用清理後文字（此步非 Optional，僅檢查 step 行）。
	if !strings.Contains(script, "echo [gf] step 1/1: 步驟 一") {
		t.Fatalf("step 標題未正確清理：\n%s", script)
	}
}

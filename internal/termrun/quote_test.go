package termrun

import (
	"errors"
	"strings"
	"testing"
)

// TestQuoteWindowsArg 以表驅動驗證 Windows 參數引用與危險字元拒絕。
func TestQuoteWindowsArg(t *testing.T) {
	cases := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"go", "go", false},
		{"windows/amd64", "windows/amd64", false},
		{"build/x.exe", "build/x.exe", false},
		{"a b", `"a b"`, false},
		{"a\tb", "\"a\tb\"", false},
		{"", `""`, false},
		{"--tags=mqtt,alert", "--tags=mqtt,alert", false},
		{`C:\Program Files\Go\bin\go.exe`, `"C:\Program Files\Go\bin\go.exe"`, false},
		{`a&b`, "", true},
		{`a|b`, "", true},
		{`a<b`, "", true},
		{`a>b`, "", true},
		{`a^b`, "", true},
		{`a%b`, "", true},
		{`a!b`, "", true},
		{`a"b`, "", true},
		{"a\rb", "", true},
		{"a\nb", "", true},
	}
	for _, tc := range cases {
		got, err := quoteWindowsArg(tc.in)
		if tc.wantErr {
			if err == nil {
				t.Fatalf("quoteWindowsArg(%q) 應回傳錯誤，得到 %q", tc.in, got)
			}
			if !errors.Is(err, ErrInvalidSpec) {
				t.Fatalf("quoteWindowsArg(%q) 錯誤應包 ErrInvalidSpec：%v", tc.in, err)
			}
			continue
		}
		if err != nil {
			t.Fatalf("quoteWindowsArg(%q) 非預期錯誤：%v", tc.in, err)
		}
		if got != tc.want {
			t.Fatalf("quoteWindowsArg(%q) = %q，期望 %q", tc.in, got, tc.want)
		}
	}
}

// TestQuoteWindowsCommand 驗證程式路徑與參數串接。
func TestQuoteWindowsCommand(t *testing.T) {
	got, err := quoteWindowsCommand(`C:\Program Files\Go\bin\go.exe`, []string{"build", "-o", "build/x.exe", "."})
	if err != nil {
		t.Fatalf("quoteWindowsCommand: %v", err)
	}
	want := `"C:\Program Files\Go\bin\go.exe" build -o build/x.exe .`
	if got != want {
		t.Fatalf("quoteWindowsCommand = %q，期望 %q", got, want)
	}
	if _, err := quoteWindowsCommand("go", []string{"a&b"}); err == nil {
		t.Fatal("含 & 的參數應被拒絕")
	}
}

// TestQuotePOSIX 驗證 POSIX 單引號引用。
func TestQuotePOSIX(t *testing.T) {
	cases := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"abc", "'abc'", false},
		{"a b", "'a b'", false},
		{"a'b", `'a'\''b'`, false},
		{"", "''", false},
		{"$HOME", "'$HOME'", false},
		{"a\nb", "", true},
	}
	for _, tc := range cases {
		got, err := quotePOSIX(tc.in)
		if tc.wantErr {
			if err == nil {
				t.Fatalf("quotePOSIX(%q) 應回傳錯誤", tc.in)
			}
			continue
		}
		if err != nil {
			t.Fatalf("quotePOSIX(%q): %v", tc.in, err)
		}
		if got != tc.want {
			t.Fatalf("quotePOSIX(%q) = %q，期望 %q", tc.in, got, tc.want)
		}
	}
}

// TestValidateEnvEntry 驗證環境變數字串格式。
func TestValidateEnvEntry(t *testing.T) {
	key, value, err := validateEnvEntry("GOFLAGS=-tags=mqtt")
	if err != nil || key != "GOFLAGS" || value != "-tags=mqtt" {
		t.Fatalf("validateEnvEntry 合法輸入失敗：key=%q value=%q err=%v", key, value, err)
	}
	bad := []string{"", "NOEQUALS", "=x", "1BAD=x", "BAD-NAME=x", "A B=x"}
	for _, entry := range bad {
		if _, _, err := validateEnvEntry(entry); err == nil {
			t.Fatalf("validateEnvEntry(%q) 應失敗", entry)
		}
	}
}

// TestSanitizeID 驗證腳本/marker 檔名清洗。
func TestSanitizeID(t *testing.T) {
	cases := map[string]string{
		"build#1":     "build_1",
		"a b/c":       "a_b_c",
		"":            "term",
		"..\\..\\etc": "etc",
	}
	for in, want := range cases {
		if got := sanitizeID(in); got != want {
			t.Fatalf("sanitizeID(%q) = %q，期望 %q", in, got, want)
		}
	}
}

// TestReadMarker 驗證 marker JSON 讀取與半寫入容錯。
func TestReadMarker(t *testing.T) {
	dir := t.TempDir()
	if _, ok := readMarker(""); ok {
		t.Fatal("空路徑不應視為有效 marker")
	}
	missing := dir + "/nope.json"
	if _, ok := readMarker(missing); ok {
		t.Fatal("不存在的 marker 不應視為有效")
	}
	partial := dir + "/partial.json"
	if err := osWriteFile(partial, `{"ok":fal`); err != nil {
		t.Fatalf("write partial: %v", err)
	}
	if _, ok := readMarker(partial); ok {
		t.Fatal("半寫入的 marker 不應被解析成功")
	}
	full := dir + "/full.json"
	if err := osWriteFile(full, `{"ok":true,"exitCode":0,"failedStep":0,"endedAt":""}`); err != nil {
		t.Fatalf("write full: %v", err)
	}
	marker, ok := readMarker(full)
	if !ok || !marker.OK || marker.ExitCode != 0 {
		t.Fatalf("readMarker = %+v ok=%v", marker, ok)
	}
}

// TestNormalizeSpec 驗證 Spec 驗證與 Kind 預設。
func TestNormalizeSpec(t *testing.T) {
	valid := Spec{ID: " x ", Title: "t", Commands: []Command{{Title: "s", Path: "go"}}}
	got, err := normalizeSpec(valid)
	if err != nil {
		t.Fatalf("normalizeSpec: %v", err)
	}
	if got.Kind != OneShot || got.ID != "x" {
		t.Fatalf("normalizeSpec = %+v", got)
	}

	bad := []Spec{
		{Title: "t", Commands: []Command{{Path: "go"}}},
		{ID: "x", Commands: nil},
		{ID: "x", Commands: []Command{{Title: "s"}}},
		{ID: "x", Kind: Kind(99), Commands: []Command{{Path: "go"}}},
		{ID: "x", Commands: []Command{{Title: "bad&title", Path: "go"}}},
	}
	for i, spec := range bad {
		if _, err := normalizeSpec(spec); err == nil {
			t.Fatalf("normalizeSpec case %d 應失敗", i)
		}
	}
}

// TestStateTerminal 驗證狀態終態判定。
func TestStateTerminal(t *testing.T) {
	for _, state := range []State{StateDone, StateFailed, StateStopped} {
		if !state.Terminal() {
			t.Fatalf("%q 應為終態", state)
		}
	}
	for _, state := range []State{StateStarting, StateRunning} {
		if state.Terminal() {
			t.Fatalf("%q 不應為終態", state)
		}
	}
	if !strings.Contains(ErrNoTerminal.Error(), "終端") {
		t.Fatalf("ErrNoTerminal 訊息異常：%q", ErrNoTerminal)
	}
}

// osWriteFile 是測試輔助（避免到處 import os）。
func osWriteFile(path, content string) error {
	return writeFileAtomic(path, []byte(content), 0o600)
}

// TestWindowTitleFor 驗證視窗標題前綴、清理與空值回退。
func TestWindowTitleFor(t *testing.T) {
	if got := windowTitleFor(""); got != "GF Build All" {
		t.Fatalf("windowTitleFor(\"\") = %q", got)
	}
	if got := windowTitleFor("   "); got != "GF Build All" {
		t.Fatalf("windowTitleFor(空白) = %q", got)
	}
	if got := windowTitleFor("後端構建"); got != "GF Build All - 後端構建" {
		t.Fatalf("windowTitleFor(中文) = %q", got)
	}
	// 控制字元（含 ESC/BEL/CR/LF/Tab）一律清理成空白並合併。
	cleaned := sanitizeWindowTitle("構建\x1b]0;evil\x07\r\n\t部署")
	if strings.ContainsAny(cleaned, "\x1b\x07\r\n\t") {
		t.Fatalf("控制字元未清除：%q", cleaned)
	}
	if !strings.Contains(cleaned, "構建") || !strings.Contains(cleaned, "部署") {
		t.Fatalf("清理後遺失中文：%q", cleaned)
	}
	// 超長標題截斷。
	long := strings.Repeat("字", windowTitleMaxRunes+50)
	if got := sanitizeWindowTitle(long); len([]rune(got)) != windowTitleMaxRunes {
		t.Fatalf("截斷後長度 = %d，期望 %d", len([]rune(got)), windowTitleMaxRunes)
	}
}

// TestEscapeWindowsTitle 驗證批次 title 命令的危險字元轉義。
func TestEscapeWindowsTitle(t *testing.T) {
	got := escapeWindowsTitle(`GF Build All - a&b|c<d>e^f%g"h`)
	want := `GF Build All - a^&b^|c^<d^>e^^f%%gh`
	if got != want {
		t.Fatalf("escapeWindowsTitle = %q，期望 %q", got, want)
	}
}

// TestSanitizeScriptTextStripsANSI 驗證腳本輸出用的清理會先剝離 ANSI CSI
// （顏色/游標序列），再清理控制字元；OSC 內的可讀文字保留。
func TestSanitizeScriptTextStripsANSI(t *testing.T) {
	cases := map[string]string{
		"步驟\x07一\x1b[31m":        "步驟 一", // Unix 腳本測試的關鍵期望
		"構建\x1b[1;32m 成功\x1b[0m": "構建 成功",
		"a\x1b[2Jb":              "ab",             // CSI 直接移除，不留下 [2J
		"OSC\x1b]0;evil\x07文字":   "OSC ]0;evil 文字", // OSC 不剝離，只把 ESC/BEL 變空白
	}
	for input, want := range cases {
		got := sanitizeScriptText(input)
		if got != want {
			t.Fatalf("sanitizeScriptText(%q) = %q，期望 %q", input, got, want)
		}
		if strings.ContainsAny(got, "\x1b\x07") || strings.Contains(got, "[31m") || strings.Contains(got, "[1;32m") {
			t.Fatalf("sanitizeScriptText(%q) 仍含 ANSI/控制字元：%q", input, got)
		}
	}
}

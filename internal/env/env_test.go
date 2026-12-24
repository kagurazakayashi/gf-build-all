package env

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestParseGoVersion(t *testing.T) {
	cases := map[string]string{
		"go version go1.27.4 windows/amd64\n":    "1.27.4",
		"go version go1.25 linux/amd64":          "1.25",
		"go version devel go1.28-abcdef windows": "1.28-abcdef",
		"go version go1.24.0 darwin/arm64 extra": "1.24.0",
		"":                                       "",
		"not a go version output":                "",
	}
	for in, want := range cases {
		if got := parseGoVersion(in); got != want {
			t.Errorf("parseGoVersion(%q) = %q，期待 %q", in, got, want)
		}
	}
}

func TestParseDartVersion(t *testing.T) {
	cases := map[string]string{
		"Dart SDK version: 3.13.4 (stable) (Tue Sep 15 2026) on \"windows_x64\"\r\n": "3.13.4",
		"Dart SDK version: 3.4.0 (beta)\n":                                           "3.4.0",
		"":                                                                           "",
		"unknown output":                                                             "",
	}
	for in, want := range cases {
		if got := parseDartVersion(in); got != want {
			t.Errorf("parseDartVersion(%q) = %q，期待 %q", in, got, want)
		}
	}
}

func TestParseGitVersion(t *testing.T) {
	cases := map[string]string{
		"git version 2.51.0.windows.1\n": "2.51.0.windows.1",
		"git version 2.43.0":             "2.43.0",
		"GIT VERSION 3.0.1":              "3.0.1",
		"":                               "",
		"fatal: not a git repo":          "",
	}
	for in, want := range cases {
		if got := parseGitVersion(in); got != want {
			t.Errorf("parseGitVersion(%q) = %q，期待 %q", in, got, want)
		}
	}
}

func TestParseFlutterVersion(t *testing.T) {
	cases := map[string]string{
		"Flutter 3.24.5 • channel stable • https://github.com/flutter/flutter.git\nFramework • revision 1234\n": "3.24.5",
		"Flutter 3.47.5 • channel stable\n": "3.47.5",
		"":                                  "",
		"Warning: something\n":              "",
	}
	for in, want := range cases {
		if got := parseFlutterVersion(in); got != want {
			t.Errorf("parseFlutterVersion(%q) = %q，期待 %q", in, got, want)
		}
	}
}

func TestParseFlutterVersionJSON(t *testing.T) {
	cases := map[string]string{
		`{"frameworkVersion": "3.47.5", "channel": "stable"}`:        "3.47.5",
		"warning message\n{\n \"frameworkVersion\": \"3.24.5\"\n}\n": "3.24.5",
		`{"channel": "stable"}`:                                      "",
		"not json":                                                   "",
		"":                                                           "",
	}
	for in, want := range cases {
		if got := parseFlutterVersionJSON(in); got != want {
			t.Errorf("parseFlutterVersionJSON(%q) = %q，期待 %q", in, got, want)
		}
	}
}

func TestParseGCCVersion(t *testing.T) {
	cases := map[string]string{
		"gcc.exe (Rev5, Built by MSYS2 project) 16.2.0\nCopyright (C) 2026 Free Software Foundation, Inc.\n": "16.2.0",
		"gcc (GCC) 13.2.1 20231011\n": "13.2.1",
		"gcc (GCC) 12.2.0":            "12.2.0",
		"":                            "",
		"no version here":             "",
	}
	for in, want := range cases {
		if got := parseGCCVersion(in); got != want {
			t.Errorf("parseGCCVersion(%q) = %q，期待 %q", in, got, want)
		}
	}
}

func TestParseXZVersion(t *testing.T) {
	cases := map[string]string{
		"xz (XZ Utils) 5.4.4\nliblzma 5.4.4\n": "5.4.4",
		"xz (XZ Utils) 5.6.2":                  "5.6.2",
		"":                                     "",
		"unknown":                              "",
	}
	for in, want := range cases {
		if got := parseXZVersion(in); got != want {
			t.Errorf("parseXZVersion(%q) = %q，期待 %q", in, got, want)
		}
	}
}

func TestParseSevenZipVersion(t *testing.T) {
	cases := map[string]string{
		"\n7-Zip 24.09 (x64) : Copyright (c) 1999-2024 Igor Pavlov : 2024-11-29\n": "24.09",
		"7-Zip 23.01 (x64)": "23.01",
		"":                  "",
		"not 7zip":          "",
	}
	for in, want := range cases {
		if got := parseSevenZipVersion(in); got != want {
			t.Errorf("parseSevenZipVersion(%q) = %q，期待 %q", in, got, want)
		}
	}
}

func TestFirstLine(t *testing.T) {
	cases := map[string]string{
		"first line\nsecond line": "first line",
		"first line\r\nsecond":    "first line",
		"  padded  ":              "padded",
		"":                        "",
	}
	for in, want := range cases {
		if got := firstLine(in); got != want {
			t.Errorf("firstLine(%q) = %q，期待 %q", in, got, want)
		}
	}
}

func TestDetectCLIToolNotFound(t *testing.T) {
	tool := detectCLITool(context.Background(), "gf-build-all-definitely-not-a-real-tool",
		[]string{"--version"}, parseGoVersion)
	if tool.Found {
		t.Errorf("不存在的工具不應回報 Found：%+v", tool)
	}
	if tool.Name != "gf-build-all-definitely-not-a-real-tool" {
		t.Errorf("Name = %q", tool.Name)
	}
	if tool.Err == "" {
		t.Error("找不到工具時應記錄 Err")
	}
	if tool.Path != "" || tool.Version != "" {
		t.Errorf("找不到工具時 Path 與 Version 應為空：%+v", tool)
	}
}

func TestDetectCLIToolParsesVersion(t *testing.T) {
	// 以本機一定存在的 go 驗證完整流程（LookPath → 執行 → 解析）。
	tool := detectCLITool(context.Background(), ToolNameGo, []string{"version"}, parseGoVersion)
	if !tool.Found {
		t.Fatalf("測試環境應能找到 go：%+v", tool)
	}
	if tool.Path == "" {
		t.Error("Found 為 true 時 Path 應有值")
	}
	if tool.Version == "" {
		t.Errorf("應能解析 go 版本，得到 %+v", tool)
	}
	if tool.Err != "" {
		t.Errorf("成功時 Err 應為空，得到 %q", tool.Err)
	}
}

func TestMissing(t *testing.T) {
	all := Tools{
		Go:      Tool{Name: ToolNameGo, Found: true},
		Dart:    Tool{Name: ToolNameDart, Found: true},
		Flutter: Tool{Name: ToolNameFlutter, Found: true},
		Git:     Tool{Name: ToolNameGit, Found: true},
	}
	if missing := all.Missing(); len(missing) != 0 {
		t.Errorf("必要工具齊全時 Missing 應為空，得到 %v", missing)
	}
	if all.Missing() == nil {
		t.Error("Missing 應回傳空切片而非 nil")
	}

	partial := Tools{
		Go:   Tool{Name: ToolNameGo, Found: true},
		Dart: Tool{Name: ToolNameDart, Found: false},
	}
	missing := partial.Missing()
	want := []string{ToolNameDart, ToolNameFlutter, ToolNameGit}
	if len(missing) != len(want) {
		t.Fatalf("Missing() = %v，期待 %v", missing, want)
	}
	for i := range want {
		if missing[i] != want[i] {
			t.Errorf("Missing()[%d] = %q，期待 %q", i, missing[i], want[i])
		}
	}

	// Tool 的 Name 為空時使用預設名稱。
	zero := Tools{}
	missing = zero.Missing()
	if len(missing) != 4 {
		t.Fatalf("零值 Tools 應回報 4 個缺失，得到 %v", missing)
	}
	for i, wantName := range []string{ToolNameGo, ToolNameDart, ToolNameFlutter, ToolNameGit} {
		if missing[i] != wantName {
			t.Errorf("零值 Tools Missing()[%d] = %q，期待 %q", i, missing[i], wantName)
		}
	}
}

func TestAllOrder(t *testing.T) {
	tools := Tools{
		Go:       Tool{Name: ToolNameGo},
		Dart:     Tool{Name: ToolNameDart},
		Flutter:  Tool{Name: ToolNameFlutter},
		Git:      Tool{Name: ToolNameGit},
		GCC:      Tool{Name: ToolNameGCC},
		XZ:       Tool{Name: ToolNameXZ},
		SevenZip: Tool{Name: ToolNameSevenZip},
	}
	all := tools.All()
	want := []string{
		ToolNameGo, ToolNameDart, ToolNameFlutter, ToolNameGit,
		ToolNameGCC, ToolNameXZ, ToolNameSevenZip,
	}
	if len(all) != len(want) {
		t.Fatalf("All() 長度 = %d，期待 %d", len(all), len(want))
	}
	for i := range want {
		if all[i].Name != want[i] {
			t.Errorf("All()[%d].Name = %q，期待 %q", i, all[i].Name, want[i])
		}
	}
}

// fakeToolScript 在指定目錄建立偽造的 go 執行檔，內容為給定的主體。
// Windows 使用 .bat，其他平台使用含 shebang 的腳本。
func fakeToolScript(t *testing.T, dir, body string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		path := filepath.Join(dir, "go.bat")
		if err := os.WriteFile(path, []byte("@echo off\r\n"+body+"\r\n"), 0o644); err != nil {
			t.Fatalf("建立偽造 go 失敗：%v", err)
		}
		return
	}
	path := filepath.Join(dir, "go")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatalf("建立偽造 go 失敗：%v", err)
	}
	if err := os.Chmod(path, 0o755); err != nil {
		t.Fatalf("設定偽造 go 執行權限失敗：%v", err)
	}
}

// isolatePATH 將 PATH 指向指定目錄，並保留 Windows 的 PATHEXT 設定。
func isolatePATH(t *testing.T, dir string) {
	t.Helper()
	t.Setenv("PATH", dir)
	if runtime.GOOS == "windows" {
		t.Setenv("PATHEXT", ".COM;.EXE;.BAT;.CMD")
	}
}

func TestDetectWithFakePATH(t *testing.T) {
	dir := t.TempDir()
	fakeToolScript(t, dir, "echo go version go9.9.9 windows/amd64")
	isolatePATH(t, dir)

	tools := DetectContext(context.Background())
	if !tools.Go.Found {
		t.Fatalf("偽造的 go 應被找到：%+v", tools.Go)
	}
	if tools.Go.Version != "9.9.9" {
		t.Errorf("go 版本 = %q，期待 9.9.9", tools.Go.Version)
	}
	if tools.Go.Err != "" {
		t.Errorf("成功時 Err 應為空，得到 %q", tools.Go.Err)
	}
	for _, tool := range []Tool{tools.Dart, tools.Flutter, tools.Git} {
		if tool.Found {
			t.Errorf("%s 不應在只含偽造 go 的 PATH 中被找到：%+v", tool.Name, tool)
		}
	}
	if got := tools.Missing(); len(got) != 3 {
		t.Errorf("Missing() = %v，期待 3 個（dart/flutter/git）", got)
	}
}

// TestDetectFlutterSkipsVersionCheck 驗證探測 Flutter 時把 --no-version-check
// 放在全域選項位置，避免版本查詢觸發 git fetch --tags 而逾時或留下孤兒行程。
func TestDetectFlutterSkipsVersionCheck(t *testing.T) {
	dir := t.TempDir()
	if runtime.GOOS == "windows" {
		body := "@echo off\r\n" +
			"if not \"%~1\"==\"--no-version-check\" exit /b 9\r\n" +
			"echo {\"frameworkVersion\":\"9.8.7\"}\r\n"
		if err := os.WriteFile(filepath.Join(dir, "flutter.bat"), []byte(body), 0o644); err != nil {
			t.Fatalf("建立偽造 flutter 失敗：%v", err)
		}
	} else {
		body := "#!/bin/sh\n[ \"$1\" = \"--no-version-check\" ] || exit 9\nprintf '%s\\n' '{\"frameworkVersion\":\"9.8.7\"}'\n"
		if err := os.WriteFile(filepath.Join(dir, "flutter"), []byte(body), 0o755); err != nil {
			t.Fatalf("建立偽造 flutter 失敗：%v", err)
		}
	}
	isolatePATH(t, dir)
	tool := detectFlutter(context.Background())
	if !tool.Found {
		t.Fatalf("應找到偽造 flutter：%+v", tool)
	}
	if tool.Version != "9.8.7" {
		t.Fatalf("版本應為 9.8.7，實際 %q（Err=%q）", tool.Version, tool.Err)
	}
}

func TestDetectContextCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	tools := DetectContext(ctx)
	// 已取消的 ctx 下，找到的工具會在版本查詢時失敗；重要的是不 panic、
	// 不阻塞，且錯誤有被記錄（找不到的工具仍只有 LookPath 的 Err）。
	for _, tool := range []Tool{tools.Go, tools.Dart, tools.Flutter, tools.Git} {
		if tool.Found && tool.Err == "" {
			t.Logf("%s 已找到且無 Err（可能是 LookPath 階段完成）", tool.Name)
		}
	}
	if len(tools.All()) != 7 {
		t.Errorf("All() 應固定回傳 7 個工具，得到 %d", len(tools.All()))
	}
}

func TestCommandTimeout(t *testing.T) {
	oldTimeout, oldWaitDelay := commandTimeout, waitDelay
	commandTimeout = 300 * time.Millisecond
	waitDelay = 300 * time.Millisecond
	t.Cleanup(func() {
		commandTimeout = oldTimeout
		waitDelay = oldWaitDelay
	})

	dir := t.TempDir()
	if runtime.GOOS == "windows" {
		// PATH 已被替換，因此用絕對路徑呼叫 ping（改用系統內建指令避免額外檔案）。
		fakeToolScript(t, dir, `%SystemRoot%\System32\ping.exe -n 5 127.0.0.1 >nul`)
	} else {
		// PATH 已被 isolatePATH 換成只含臨時目錄，`sleep` 不會被找到（exit 127），
		// 因此改用絕對路徑；用 exec 讓 sh 直接替換成 sleep，逾時終止才會殺到
		// 真正在等待的行程。
		fakeToolScript(t, dir, "exec "+testSleepBinary(t)+" 5")
	}
	isolatePATH(t, dir)

	start := time.Now()
	tools := DetectContext(context.Background())
	elapsed := time.Since(start)

	if !tools.Go.Found {
		t.Fatalf("偽造的 go 應被找到：%+v", tools.Go)
	}
	if tools.Go.Err == "" {
		t.Fatal("逾時時應記錄 Err")
	}
	if !strings.Contains(tools.Go.Err, "逾時") {
		t.Errorf("Err 應說明逾時，得到 %q", tools.Go.Err)
	}
	if elapsed > 5*time.Second {
		t.Errorf("逾時應在短時間內返回（實測 %s）", elapsed)
	}
}

// testSleepBinary 回傳可用的 sleep 絕對路徑。
//
// 逾時測試會把 PATH 換成只含臨時目錄，因此腳本內不能用裸 `sleep`（Linux 上
// 會 exit 127，永遠測不到逾時路徑）。找不到時略過測試而非誤報失敗。
func testSleepBinary(t *testing.T) string {
	t.Helper()
	for _, candidate := range []string{"/bin/sleep", "/usr/bin/sleep"} {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
	}
	t.Skip("找不到 /bin/sleep 或 /usr/bin/sleep，略過逾時測試")
	return ""
}

// TestDetectSmoke 實際偵測本機工具鏈，確認不會 panic 且結構合理。
// 此測試會執行真實的版本查詢指令（通常數秒內完成），-short 模式下略過。
func TestDetectSmoke(t *testing.T) {
	if testing.Short() {
		t.Skip("short 模式略過真實工具鏈探測")
	}
	tools := Detect()
	for _, tool := range tools.All() {
		if tool.Name == "" {
			t.Errorf("工具名稱不應為空：%+v", tool)
		}
		if tool.Found && tool.Path == "" {
			t.Errorf("%s 回報 Found 但 Path 為空", tool.Name)
		}
		if !tool.Found && tool.Err == "" {
			t.Errorf("%s 未找到時應記錄 Err", tool.Name)
		}
		t.Logf("%s: found=%v path=%q version=%q err=%q",
			tool.Name, tool.Found, tool.Path, tool.Version, tool.Err)
	}
	_ = tools.Missing()
}

// TestRunCommandError 驗證指令執行失敗時會回傳錯誤與說明。
func TestRunCommandError(t *testing.T) {
	goPath := detectCLITool(context.Background(), ToolNameGo, []string{"version"}, parseGoVersion).Path
	if goPath == "" {
		t.Skip("測試環境沒有 go")
	}
	output, err := runCommand(context.Background(), goPath, "not-a-real-subcommand")
	if err == nil {
		t.Fatal("執行失敗的指令應回傳錯誤")
	}
	if !strings.Contains(err.Error(), "not-a-real-subcommand") {
		t.Errorf("錯誤訊息應包含失敗的參數，得到 %v", err)
	}
	if strings.TrimSpace(output) == "" {
		t.Error("失敗的指令通常仍有輸出（例如用法說明），不應為空")
	}
}

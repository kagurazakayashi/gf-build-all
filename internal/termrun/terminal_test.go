package termrun

import (
	"strings"
	"testing"
)

// TestTerminalCandidates 驗證終端模擬器候選順序與各模擬器 argv（兩種 KeepOpen）。
//
// 本檔無 build tag：候選清單/argv 是純資料，Windows 上也能直接跑這些斷言
// （真正啟動終端仍只在 Unix 生效）。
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
	// KeepOpen=true：保留視窗時的 argv（舊行為）。
	keepCases := map[string][]string{
		"xterm":               {"-hold", "-e", "sh", "/tmp/a b/x.sh"},
		"konsole":             {"--hold", "-e", "sh", "/tmp/a b/x.sh"},
		"gnome-terminal":      {"--wait", "--", "sh", "/tmp/a b/x.sh"},
		"x-terminal-emulator": {"-e", "sh", "/tmp/a b/x.sh"},
	}
	// KeepOpen=false：腳本結束即關窗，不得有保窗參數（gnome 的 --wait 例外）。
	closeCases := map[string][]string{
		"xterm":               {"-e", "sh", "/tmp/a b/x.sh"},
		"konsole":             {"-e", "sh", "/tmp/a b/x.sh"},
		"gnome-terminal":      {"--wait", "--", "sh", "/tmp/a b/x.sh"},
		"x-terminal-emulator": {"-e", "sh", "/tmp/a b/x.sh"},
	}
	for _, candidate := range terminalCandidates {
		for _, tc := range []struct {
			keepOpen bool
			cases    map[string][]string
		}{
			{true, keepCases},
			{false, closeCases},
		} {
			want, ok := tc.cases[candidate.name]
			if !ok {
				continue
			}
			got := candidate.args("/tmp/a b/x.sh", tc.keepOpen)
			if strings.Join(got, "\x00") != strings.Join(want, "\x00") {
				t.Fatalf("%s argv(keepOpen=%v) = %v，期望 %v", candidate.name, tc.keepOpen, got, want)
			}
		}
	}
}

// TestTerminalKeepOpenFlags 驗證 --hold/-hold 只在 KeepOpen=true 時出現，
// 且 gnome-terminal 的 --wait 在兩種模式下都必須保留。
func TestTerminalKeepOpenFlags(t *testing.T) {
	holdFlags := map[string]string{
		"xfce4-terminal": "--hold",
		"konsole":        "--hold",
		"xterm":          "-hold",
	}
	for _, candidate := range terminalCandidates {
		argsOpen := candidate.args("/tmp/x.sh", true)
		argsClose := candidate.args("/tmp/x.sh", false)
		hold, wantHold := holdFlags[candidate.name]
		if wantHold {
			if !containsArg(argsOpen, hold) {
				t.Fatalf("%s KeepOpen=true 應含 %q：%v", candidate.name, hold, argsOpen)
			}
			if containsArg(argsClose, hold) {
				t.Fatalf("%s KeepOpen=false 不應含保窗參數 %q：%v", candidate.name, hold, argsClose)
			}
		}
		// gnome-terminal 的 --wait 是「等待行程」而非保窗，必須無條件保留，
		// 否則行程提早結束會被 Manager 誤判為視窗提前關閉。
		if candidate.name == "gnome-terminal" {
			if !containsArg(argsOpen, "--wait") || !containsArg(argsClose, "--wait") {
				t.Fatalf("gnome-terminal 必須恆含 --wait：open=%v close=%v", argsOpen, argsClose)
			}
		}
	}
}

// TestXfce4TerminalDisablesDBusServer 驗證 xfce4-terminal 使用 --disable-server。
//
// 背景（Linux 真機缺陷）：xfce4-terminal 預設註冊為 D-Bus server，第一個行程
// 託管後續所有視窗，第二/三次啟動的行程立刻退出 → termrun 誤判視窗關閉而 failed，
// 且 Stop 變 no-op，一鍵停止無法清理。修復要求每次啟動都是獨立行程。
func TestXfce4TerminalDisablesDBusServer(t *testing.T) {
	var xfce *terminalLauncher
	for i := range terminalCandidates {
		if terminalCandidates[i].name == "xfce4-terminal" {
			xfce = &terminalCandidates[i]
			break
		}
	}
	if xfce == nil {
		t.Fatal("找不到 xfce-terminal 候選")
	}
	// KeepOpen=true：--disable-server --hold --command "sh ..."
	argsOpen := xfce.args("/tmp/a b/x.sh", true)
	if len(argsOpen) != 4 || argsOpen[0] != "--disable-server" || argsOpen[1] != "--hold" ||
		argsOpen[2] != "--command" || !strings.HasPrefix(argsOpen[3], "sh ") {
		t.Fatalf("xfce4-terminal(keepOpen=true) 參數格式錯誤：%v", argsOpen)
	}
	// KeepOpen=false：--disable-server --command "sh ..."（無 --hold）
	argsClose := xfce.args("/tmp/a b/x.sh", false)
	if len(argsClose) != 3 || argsClose[0] != "--disable-server" ||
		argsClose[1] != "--command" || !strings.HasPrefix(argsClose[2], "sh ") {
		t.Fatalf("xfce4-terminal(keepOpen=false) 參數格式錯誤：%v", argsClose)
	}
}

// TestTerminalServerFlags 驗證其它終端模擬器的視窗/等待參數符合預期。
func TestTerminalServerFlags(t *testing.T) {
	wantContains := map[string][]string{
		// gnome-terminal 以 --wait 等待視窗關閉（無 D-Bus server 轉發問題）。
		"gnome-terminal": {"--wait"},
		// konsole 每個行程獨立開窗，不是 D-Bus 單實例；維持 -e（不引入可能不存在的 --separate）。
		"konsole":             {"-e"},
		"xterm":               {"-e"},
		"x-terminal-emulator": {"-e"},
	}
	for _, candidate := range terminalCandidates {
		want, ok := wantContains[candidate.name]
		if !ok {
			continue
		}
		args := candidate.args("/tmp/x.sh", false)
		for _, fragment := range want {
			if !containsArg(args, fragment) {
				t.Fatalf("%s argv 缺少 %q：%v", candidate.name, fragment, args)
			}
		}
	}
}

// containsArg 判斷參數清單是否包含指定字串。
func containsArg(args []string, want string) bool {
	for _, arg := range args {
		if arg == want {
			return true
		}
	}
	return false
}

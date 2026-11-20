package termrun

import (
	"strings"
	"testing"
)

// TestTerminalCandidates 驗證終端模擬器候選順序與各模擬器 argv。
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
	args := xfce.args("/tmp/a b/x.sh")
	if len(args) < 2 || args[0] != "--disable-server" {
		t.Fatalf("xfce4-terminal 參數必須以 --disable-server 開頭，得到 %v", args)
	}
	if args[1] != "--hold" {
		t.Fatalf("xfce4-terminal 第二個參數應為 --hold，得到 %v", args)
	}
	if len(args) != 4 || args[2] != "--command" || !strings.HasPrefix(args[3], "sh ") {
		t.Fatalf("xfce4-terminal 參數格式錯誤：%v", args)
	}
}

// TestTerminalServerFlags 驗證其它終端模擬器的視窗/等待參數符合預期。
func TestTerminalServerFlags(t *testing.T) {
	wantContains := map[string][]string{
		// gnome-terminal 以 --wait 等待視窗關閉（無 D-Bus server 轉發問題）。
		"gnome-terminal": {"--wait"},
		// konsole 每個行程獨立開窗，不是 D-Bus 單實例；維持 --hold -e（不引入可能不存在的 --separate）。
		"konsole":             {"--hold", "-e"},
		"xterm":               {"-hold", "-e"},
		"x-terminal-emulator": {"-e"},
	}
	for _, candidate := range terminalCandidates {
		want, ok := wantContains[candidate.name]
		if !ok {
			continue
		}
		args := candidate.args("/tmp/x.sh")
		for _, fragment := range want {
			found := false
			for _, arg := range args {
				if arg == fragment {
					found = true
					break
				}
			}
			if !found {
				t.Fatalf("%s argv 缺少 %q：%v", candidate.name, fragment, args)
			}
		}
	}
}

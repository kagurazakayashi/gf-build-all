package termrun

// terminalLauncher 描述一種終端模擬器的啟動方式。
//
// 此檔刻意不放 build tag：候選清單與 argv 構造是純資料/純函式，
// 可在 Windows 上以單元測試驗證（真正啟動仍由 host_unix.go 負責）。
type terminalLauncher struct {
	// name 是可執行檔名（以 PATH 探測）。
	name string
	// args 回傳「開啟腳本後保留視窗」所需的參數。
	args func(scriptPath string) []string
}

// terminalCandidates 是依序探測的終端模擬器清單（Linux/X11 常見發行版）。
//
// 各模擬器保持視窗的方式不同：xfce4-terminal/konsole/xterm 用 --hold/-hold；
// gnome-terminal 用 --wait（腳本自身的 read 會保留視窗）；
// x-terminal-emulator 是 Debian alternatives，直接把 sh 與腳本當參數傳給底層。
//
// 重要（Linux 實測缺陷修復）：xfce4-terminal 預設會把自身註冊成 D-Bus server，
// 第一個行程成為 server 並託管所有視窗；第二、三次啟動的行程會立刻退出，
// 導致 termrun 誤判「視窗提前關閉、無 marker」→ 任務 failed（但視窗其實正常）。
// 因此必須加 `--disable-server`，讓每次啟動都是獨立行程、隨視窗關閉而退出，
// Manager 才能以行程結束判定「使用者關窗」並正確支援一鍵停止。
//
// konsole 評估：konsole 每個行程各自開新視窗，不是 D-Bus 單實例轉發模式；
// 其 `--separate` 只在 session 還原等邊界情境需要，且舊版本可能不認識此參數
// （未知參數會讓啟動直接失敗），因此不加入，維持 `--hold -e sh <script>`。
var terminalCandidates = []terminalLauncher{
	{
		name: "x-terminal-emulator",
		args: func(scriptPath string) []string { return []string{"-e", "sh", scriptPath} },
	},
	{
		name: "xfce4-terminal",
		args: func(scriptPath string) []string {
			// xfce4-terminal 的 --command 只接受單一字串，因此把 sh 與引用後的腳本路徑串起來。
			quoted, err := quotePOSIX(scriptPath)
			if err != nil {
				quoted = scriptPath
			}
			return []string{"--disable-server", "--hold", "--command", "sh " + quoted}
		},
	},
	{
		name: "gnome-terminal",
		args: func(scriptPath string) []string { return []string{"--wait", "--", "sh", scriptPath} },
	},
	{
		name: "konsole",
		args: func(scriptPath string) []string { return []string{"--hold", "-e", "sh", scriptPath} },
	},
	{
		name: "xterm",
		args: func(scriptPath string) []string { return []string{"-hold", "-e", "sh", scriptPath} },
	},
}

// Package termrun 在「獨立可見終端視窗」中執行一組外部命令，供 v2 版
// GF Build All 以外部 cmd 視窗取代內建控制台與舊批次腳本。
//
// 設計要點（詳見 docs/architecture.md v2 章節）：
//   - Windows：在 <LogDir>/term/ 產生 .cmd 包裝腳本，透過 cmd.exe 開新主控台視窗執行；
//   - Unix：產生 #!/bin/sh 包裝腳本，探測可用終端模擬器（x-terminal-emulator /
//     xfce4-terminal / gnome-terminal / konsole / xterm）開啟視窗；
//   - 腳本逐步輸出 `[gf] step i/N: <標題>` 與命令本身，結束時輸出 marker JSON 檔
//     （ok / exitCode / failedStep / endedAt），Manager 以輪詢 marker 判定完成；
//   - 完成後的視窗行為由 Spec.KeepOpen 決定：true 時維持舊行為（Windows 以 pause、
//     Unix 以 read 或終端 --hold 等待按鍵/關窗，輸出不會一閃而過）；false（預設）
//     時腳本直接結束、視窗自動關閉，不留「按任意鍵」窗口。不論哪種模式，使用者
//     關閉視窗前 Manager 都已能判定完成（marker 先寫入，再決定是否等待）；
//   - 停止時回收整棵進程樹（Windows Job Object + taskkill /T /F 兜底；
//     Unix 對進程組 SIGTERM → SIGKILL）。
//
// 本包**不捕獲 stdout/stderr**：長輸出全部由終端視窗本身呈現與保留（視窗關閉前
// 不會遺失），因此不佔用 GUI 記憶體，也不做 ANSI 解碼。若需要程式化紀錄，請讓
// 命令自行輸出到檔案，或由 app 讀取 LogDir 下的腳本/marker。
package termrun

import (
	"errors"
	"os/exec"
	"time"
)

// Kind 表示一組命令的性質。
type Kind uint8

const (
	// OneShot 是一次性任務（建置、部署、腳本）：完成後即結束（視窗仍保留輸出）。
	OneShot Kind = iota + 1
	// Service 是常駐服務（例如啟動後端）：通常由使用者手動關閉視窗或 Stop 停止。
	Service
	// Interactive 是互動式任務（例如 flutter run）：視窗保留 stdin 讓使用者操作。
	Interactive
)

// String 回傳 Kind 的可讀名稱。
func (k Kind) String() string {
	switch k {
	case OneShot:
		return "one-shot"
	case Service:
		return "service"
	case Interactive:
		return "interactive"
	default:
		return "kind(0)"
	}
}

// Command 是終端視窗中要被執行的一個步驟。
type Command struct {
	// Title 是步驟標題（顯示在 `[gf] step i/N: <Title>` 與視窗標題）。
	Title string
	// Dir 是此步驟的工作目錄；空字串表示沿用包裝腳本所在目錄。
	Dir string
	// Path 是要執行的程式（絕對路徑或 PATH 內名稱）。
	Path string
	// Args 是傳給程式的參數（不含 argv[0]）。
	Args []string
	// Env 是要在執行此步驟前追加的環境變數（"K=V"）；只影響本步驟之後的腳本環境。
	Env []string
	// Optional 為 true 時，此步驟失敗只警告並繼續；否則記錄失敗步並停止。
	Optional bool
}

// Spec 描述一次「開新終端視窗執行一組命令」的請求。
type Spec struct {
	// ID 是必填的唯一識別碼（用於腳本與 marker 檔名，非法字元會被清洗）。
	ID string
	// Title 是視窗/腳本標題。
	Title string
	// Commands 是依序執行的步驟（至少 1 個）。
	Commands []Command
	// Kind 是任務性質；零值視為 OneShot。
	Kind Kind
	// Timeout 是整體逾時；0 表示不設限。逾時會終止整棵進程樹。
	Timeout time.Duration
	// KeepOpen 為 true 時，命令/腳本結束後保留終端視窗並等待使用者關閉
	// （Windows 腳本輸出 Press any key + pause>nul，Unix 腳本以 read 等待、
	// 終端模擬器另加 --hold/-hold）；false（預設）時腳本結束即讓視窗自動關閉，
	// 不留下任何「按任意鍵」視窗。
	KeepOpen bool
	// LogDir 是腳本與 marker 的根目錄；實際檔案位於 <LogDir>/term/。
	// 空字串時使用系統暫存目錄下的 gf-build-all-term。
	LogDir string
}

// State 是任務的生命週期狀態。
type State string

const (
	StateStarting State = "starting"
	StateRunning  State = "running"
	StateDone     State = "done"
	StateFailed   State = "failed"
	StateStopped  State = "stopped"
)

// Terminal 回傳狀態是否為終態。
func (s State) Terminal() bool {
	return s == StateDone || s == StateFailed || s == StateStopped
}

// Info 是一次 terminal run 的狀態快照。
type Info struct {
	ID         string
	Title      string
	Kind       Kind
	State      State
	PID        int
	StartedAt  time.Time
	EndedAt    time.Time
	ExitCode   int
	FailedStep int
	ScriptPath string
	MarkerPath string
	Err        string
}

// Result 是 Wait 的回傳結果（與 Info 的終態欄位一致）。
type Result struct {
	ID         string
	OK         bool
	ExitCode   int
	FailedStep int
	EndedAt    time.Time
	ScriptPath string
}

// Options 是 Manager 的全域設定。
type Options struct {
	// MarkerPoll 是 marker 檔輪詢間隔；0 表示預設 80ms。
	MarkerPoll time.Duration
	// KeepScripts 為 true 時保留 .cmd/.sh 與 marker 檔（預設完成後清理）。
	KeepScripts bool
	// StartProcess 是測試注入用的啟動函式；nil 表示使用 cmd.Start()。
	// 測試可在此改寫 *exec.Cmd（清除 SysProcAttr、導向 io.Discard）以避免彈出真實視窗。
	StartProcess func(cmd *exec.Cmd) error
}

// 錯誤定義。呼叫端以 errors.Is 判定。
var (
	// ErrNoTerminal 表示 Unix 上找不到任何可用的終端模擬器。
	ErrNoTerminal = errors.New("termrun: 找不到可用的終端模擬器")
	// ErrNotFound 表示找不到指定 ID 的執行項目。
	ErrNotFound = errors.New("termrun: not found")
	// ErrAlreadyRunning 表示同 ID 的執行項目仍在執行。
	ErrAlreadyRunning = errors.New("termrun: already running")
	// ErrClosed 表示 Manager 已關閉。
	ErrClosed = errors.New("termrun: manager closed")
	// ErrInvalidSpec 表示 Spec/Command 參數非法（含不安全字元）。
	ErrInvalidSpec = errors.New("termrun: invalid spec")
)

// markerPollDefault 是 marker 輪詢預設間隔。
const markerPollDefault = 80 * time.Millisecond

// doneMarker 是腳本結束時寫入的完成標記（JSON）。
//
// endedAt 由腳本留空，Manager 讀取時以當前時間補上（批次/sh 不易取得穩定的
// ISO 時間字串）；ExitCode 只在 ok=false 時有意義。
type doneMarker struct {
	OK         bool   `json:"ok"`
	ExitCode   int    `json:"exitCode"`
	FailedStep int    `json:"failedStep"`
	EndedAt    string `json:"endedAt"`
}

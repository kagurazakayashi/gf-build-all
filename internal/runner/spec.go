// Package runner 提供外部命令的執行、輸出採集、日誌持久化與停止能力。
//
// 本套件是 gf-build-all 的執行層核心，設計依據 docs/architecture.md §2.5：
//   - 每次執行（一個 Spec）對應一個 entry，狀態機為
//     idle → starting → running → stopping → exited / failed；
//   - 子進程的 stdout/stderr 以「行」為單位採集（LogLine），帶單調遞增的 Seq，
//     寫入環形緩衝並同步落盤；解碼支援 UTF-8 與 GB18030 回退；
//   - 停止時必須回收整棵進程樹（Windows Job Object、Unix 進程組），
//     避免 go run / dart run 之類工具的子進程殘留；
//   - UI 的日誌以 Logs 輪詢增量讀取，狀態變化走 Events 通道，
//     避免高頻逐行事件造成事件洪水。
//
// 本套件不依賴任何 UI 框架，也不依賴 fyne；平台差異集中在
// runner_windows.go / runner_unix.go / jobobject_windows.go。
package runner

import (
	"errors"
	"fmt"
	"time"
)

// Kind 表示一個執行項目的性質，影響結束時的狀態判定。
type Kind uint8

const (
	// KindOneShot 是一次性命令（建置、腳本）：正常結束即完成。
	KindOneShot Kind = iota + 1
	// KindService 是常駐服務（例如後端 executable）：非預期結束要特別標記。
	KindService
	// KindInteractive 是互動式命令（例如 flutter run）：允許 SendStdin 寫入按鍵。
	KindInteractive
)

// String 回傳 Kind 的可讀名稱（用於日誌與除錯）。
func (k Kind) String() string {
	switch k {
	case KindOneShot:
		return "one-shot"
	case KindService:
		return "service"
	case KindInteractive:
		return "interactive"
	default:
		return fmt.Sprintf("kind(%d)", uint8(k))
	}
}

// valid 回傳 Kind 是否為已定義的值。
func (k Kind) valid() bool {
	return k == KindOneShot || k == KindService || k == KindInteractive
}

// StreamKind 表示一行輸出的來源串流。
type StreamKind uint8

const (
	// StreamStdout 是子進程的標準輸出。
	StreamStdout StreamKind = iota + 1
	// StreamStderr 是子進程的標準錯誤。
	StreamStderr
	// StreamSystem 是 runner 自己產生的系統訊息（啟動、結束、解碼警告等）。
	StreamSystem
)

// String 回傳串流名稱（落盤格式使用大寫）。
func (s StreamKind) String() string {
	switch s {
	case StreamStdout:
		return "STDOUT"
	case StreamStderr:
		return "STDERR"
	case StreamSystem:
		return "SYSTEM"
	default:
		return fmt.Sprintf("STREAM(%d)", uint8(s))
	}
}

// State 是單一執行項目的生命週期狀態。
type State string

const (
	// StateIdle 表示尚未啟動（保留給呼叫端初始狀態）。
	StateIdle State = "idle"
	// StateStarting 表示已建立 entry、正在啟動子進程。
	StateStarting State = "starting"
	// StateRunning 表示子進程正在執行。
	StateRunning State = "running"
	// StateStopping 表示已收到停止請求、正在等待或終止子進程。
	StateStopping State = "stopping"
	// StateExited 表示正常結束（依 Kind 判定，見 Manager 的結束邏輯）。
	StateExited State = "exited"
	// StateFailed 表示啟動失敗、非零退出、非預期結束或強制終止。
	StateFailed State = "failed"
)

// Terminal 回傳狀態是否為終態。
func (s State) Terminal() bool {
	return s == StateExited || s == StateFailed
}

// LogLine 是一行已解碼的輸出。
//
// Seq 在同一個執行項目內從 1 開始單調遞增，stdout/stderr/system 共用同一條序號；
// Text 已解碼為 UTF-8 且保留 ANSI 轉義碼（由 UI 決定是否著色），不含結尾換行。
type LogLine struct {
	Seq    uint64
	Stream StreamKind
	Time   time.Time
	Text   string
}

// LogPage 是一次增量日誌讀取結果，供 UI 定時輪詢使用。
type LogPage struct {
	// Lines 是 Seq 大於呼叫端 sinceSeq 的日誌行（最多 max 行）。
	Lines []LogLine
	// HeadSeq 是目前緩衝中最舊的 Seq；0 表示緩衝為空。
	HeadSeq uint64
	// TailSeq 是目前緩衝中最新的 Seq；0 表示緩衝為空。
	TailSeq uint64
	// Dropped 是因超過緩衝容量而被丟棄的累計行數。
	Dropped uint64
}

// Info 是一次執行項目的狀態快照（值拷貝，呼叫端可安全保存）。
type Info struct {
	ID        string
	Title     string
	Kind      Kind
	State     State
	PID       int
	StartedAt time.Time
	EndedAt   time.Time
	// ExitCode 是子進程退出碼；尚未結束或未知時為 -1。
	ExitCode int
	// Err 是人類可讀的失敗原因（i18n 由呼叫端依 ErrKind 再翻譯）。
	Err string
	// ErrKind 是機器可讀的失敗分類，見 ErrKind* 常數。
	ErrKind string
	// LogPath 是落盤日誌檔路徑；空字串表示沒有落盤。
	LogPath string
	// URL 是 DetectURL 啟用時從輸出擷取到的第一個本機 URL。
	URL string
}

// ErrKind* 是 Info.ErrKind 的合法值。
const (
	ErrKindStart     = "start"     // 進程啟動失敗
	ErrKindExit      = "exit"      // 非零退出
	ErrKindKilled    = "killed"    // 被停止請求強制終止
	ErrKindLost      = "lost"      // 逾時無法確認退出
	ErrKindDecode    = "decode"    // 解碼問題（非致命，僅記錄）
	ErrKindEscalated = "escalated" // 首次強殺無效、升級整樹強殺後才結束（T31 新增）
)

// Spec 描述一次要執行的外部命令。
type Spec struct {
	// ID 是必填的唯一識別碼；同一 ID 的舊已完成項目會被替換。
	ID string
	// Title 是顯示名稱（已翻譯）。
	Title string
	// Dir 是必填的工作目錄（絕對路徑且必須存在）。
	Dir string
	// Path 是必填的可執行檔路徑；非絕對路徑時先經 exec.LookPath 解析。
	Path string
	// Args 是傳給子進程的參數（不含 argv[0]）。
	Args []string
	// Env 是要追加到子進程環境的 "K=V" 清單；同名變數以追加值為準。
	Env []string
	// Kind 是執行性質，預設（0）視為 KindOneShot。
	Kind Kind
	// GraceTimeout 是停止時的寬限時間；0 表示使用 Manager 預設值。
	GraceTimeout time.Duration
	// RingSize 是該項目的日誌環形緩衝行數；0 表示使用 Manager 預設值。
	RingSize int
	// DetectURL 為 true 時從輸出擷取本機 URL（127.0.0.1 / localhost / [::1]）。
	DetectURL bool
	// LogPath 是指定的日誌檔路徑；空字串表示由 Manager 依 LogDir 自動命名。
	LogPath string
	// StdinPipe 為 true 時建立 stdin 管道；KindInteractive 必須為 true。
	StdinPipe bool
}

// EventType 是事件種類。
type EventType uint8

const (
	// EventStarted 表示子進程已成功啟動。
	EventStarted EventType = iota + 1
	// EventLog 表示有新的日誌行（僅經 Subscribe 分發，不進 Events 通道）。
	EventLog
	// EventURL 表示擷取到本機 URL。
	EventURL
	// EventStopped 表示正常結束（終態事件）。
	EventStopped
	// EventFailed 表示失敗結束（終態事件）。
	EventFailed
)

// String 回傳事件名稱（除錯用）。
func (t EventType) String() string {
	switch t {
	case EventStarted:
		return "started"
	case EventLog:
		return "log"
	case EventURL:
		return "url"
	case EventStopped:
		return "stopped"
	case EventFailed:
		return "failed"
	default:
		return fmt.Sprintf("event(%d)", uint8(t))
	}
}

// terminal 回傳事件是否為終態事件。
func (t EventType) terminal() bool {
	return t == EventStopped || t == EventFailed
}

// Event 是 Manager 發出的事件。
type Event struct {
	Type EventType
	// Info 是事件發生當下的狀態快照。
	Info Info
	// Line 僅在 EventLog 時非 nil。
	Line *LogLine
}

// Options 是 Manager 的全域設定。
type Options struct {
	// LogDir 是日誌目錄；空字串表示不落盤。
	LogDir string
	// DefaultRing 是預設環形緩衝行數（預設 20000，最小 100）。
	DefaultRing int
	// KeepLogFiles 為 true 時成功任務的日誌也保留（最多 MaxLogFiles 個）。
	KeepLogFiles bool
	// MaxLogFiles 是成功任務日誌的保留上限（預設 50）。
	MaxLogFiles int
	// DefaultGrace 是預設停止寬限（預設 5 秒）。
	DefaultGrace time.Duration
	// MaxLineBytes 是單行上限（預設 64 KiB）。
	MaxLineBytes int
	// MaxFinishedEntries 是「已結束執行項目」的保留上限（預設 128，最小 1）。
	// 超過上限時最舊的已完成條目會從 Manager 移除；日誌檔不受影響（T31 修復）。
	MaxFinishedEntries int
}

// DefaultMaxFinishedEntries 是已結束執行項目的預設保留上限。
const DefaultMaxFinishedEntries = 128

// withDefaults 回傳補上預設值後的 Options，非法值一律回退預設。
func (o Options) withDefaults() Options {
	if o.DefaultRing <= 0 {
		o.DefaultRing = 20000
	}
	if o.DefaultRing < 100 {
		o.DefaultRing = 100
	}
	if o.MaxLogFiles <= 0 {
		o.MaxLogFiles = 50
	}
	if o.DefaultGrace <= 0 {
		o.DefaultGrace = 5 * time.Second
	}
	if o.MaxLineBytes <= 0 {
		o.MaxLineBytes = 64 << 10
	}
	if o.MaxFinishedEntries <= 0 {
		o.MaxFinishedEntries = DefaultMaxFinishedEntries
	}
	return o
}

// Subscriber 是事件訂閱回呼；回呼在 Manager 的分發 goroutine 中串行呼叫。
type Subscriber func(Event)

// Unsubscribe 取消訂閱；必須可重複呼叫。
type Unsubscribe func()

// Manager 與 Stop 相關的錯誤。呼叫端可用 errors.Is 判定。
var (
	// ErrNotFound 表示找不到指定 ID 的執行項目。
	ErrNotFound = errors.New("runner: not found")
	// ErrAlreadyRunning 表示同 ID 的執行項目仍在執行中。
	ErrAlreadyRunning = errors.New("runner: already running")
	// ErrNotRunning 表示執行項目已結束或尚未啟動。
	ErrNotRunning = errors.New("runner: not running")
	// ErrClosed 表示 Manager 已關閉，不再接受新的執行。
	ErrClosed = errors.New("runner: manager closed")
	// ErrNoStdin 表示該執行項目沒有可用的 stdin 管道。
	ErrNoStdin = errors.New("runner: stdin not available")
	// ErrStopTimeout 表示停止逾時，無法確認子進程已退出。
	ErrStopTimeout = errors.New("runner: stop timeout")
)

package app

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/kagurazakayashi/gf-build-all/internal/build"
	"github.com/kagurazakayashi/gf-build-all/internal/runner"
)

// 本檔定義 v2「外部終端窗口執行」的消費側契約。
//
// app 不直接 import internal/termrun：套件可能晚於 app 落地，且用介面可讓
// JobManager 以 fake 做單元測試（不彈真實窗口）。main.go 以 adapter 把
// *termrun.Manager 轉接為 termRunner 後注入（見 SetTermRunner）。
//
// 型別與 internal/termrun 一一對應，但刻意使用 app 內的小寫鏡像型別，
// 使 adapter 可吸收欄位差異（例如 Kind 的數值定義）。

// termKind 是外部窗口任務的性質（對應 termrun.Kind）。
type termKind uint8

// 終端任務性質列舉。
const (
	// termOneShot 是一次性任務（建置/腳本）：命令結束即完成。
	termOneShot termKind = iota + 1
	// termService 是常駐服務（後端）：窗口保留輸出，行程結束後是否等待關窗
	// 由 termSpec.KeepOpen（應用偏好）決定。
	termService
	// termInteractive 是互動式任務（flutter run）：窗口可輸入。
	termInteractive
)

// termState 是外部窗口任務的狀態（對應 termrun.State）。
type termState string

// 終端任務狀態列舉。
const (
	termStarting termState = "starting"
	termRunning  termState = "running"
	termDone     termState = "done"
	termFailed   termState = "failed"
	termStopped  termState = "stopped"
)

// termCommand 是窗口內的一條命令（對應 termrun.Command）。
type termCommand struct {
	// Title 是步驟標題（窗口內以 `echo [gf] step i/N` 顯示）。
	Title string
	// Dir 是工作目錄（絕對路徑）。
	Dir string
	// Path 是可執行檔或命令名稱。
	Path string
	// Args 是命令參數。
	Args []string
	// Env 是要追加的環境變數（"K=V"）。
	Env []string
	// Optional 為 true 時失敗只記錄警告並繼續。
	Optional bool
}

// termSpec 是一次外部窗口任務的規格（對應 termrun.Spec）。
type termSpec struct {
	// ID 是任務唯一識別碼。
	ID string
	// Title 是窗口標題。
	Title string
	// Commands 是要在窗口內依序執行的命令。
	Commands []termCommand
	// Kind 是任務性質。
	Kind termKind
	// Timeout 是整體逾時；0 表示無上限。
	Timeout time.Duration
	// KeepOpen 為 true 時，任務完成後保留終端視窗等待使用者關閉；
	// false（預設）時腳本結束即自動關閉視窗。
	KeepOpen bool
	// LogDir 是腳本與完成標記的根目錄（app 傳入 <logs>/term）。
	LogDir string
}

// termInfo 是外部窗口任務的狀態快照（對應 termrun.Info）。
type termInfo struct {
	ID         string
	Title      string
	Kind       termKind
	State      termState
	PID        int
	StartedAt  time.Time
	EndedAt    time.Time
	ExitCode   int
	FailedStep int
	ScriptPath string
	MarkerPath string
	Err        string
}

// termResult 是外部窗口任務的完成結果（對應 termrun.Result）。
type termResult struct {
	ID         string
	OK         bool
	ExitCode   int
	FailedStep int
	EndedAt    time.Time
	ScriptPath string
}

// termRunner 是 app 消費的外部終端窗口管理器子集。
type termRunner interface {
	// Start 開啟窗口並啟動任務（不阻塞到結束）。
	Start(spec termSpec) (termInfo, error)
	// Wait 等待任務完成（完成標記出現）。
	Wait(ctx context.Context, id string) (termResult, error)
	// Stop 停止任務（kill 整棵進程樹；force 直接強殺）。
	Stop(id string, force bool) error
	// StopAll 停止所有任務。
	StopAll(force bool)
	// Info 取得單一任務狀態。
	Info(id string) (termInfo, bool)
	// List 列出所有任務。
	List() []termInfo
	// Close 釋放資源（幂等）。
	Close() error
}

// ErrNoTerminal 表示目前環境沒有可用的終端模擬器（Linux 無 GUI 終端等）。
//
// adapter 需把 internal/termrun.ErrNoTerminal 轉譯成本錯誤，JobManager 才能
// 統一降級為「runner 捕獲 + 日誌檔」模式。
var ErrNoTerminal = errors.New("app: 找不到可用的終端模擬器")

// termCommandFromBuildStep 把建置計畫中的 OpCmd 步驟轉為窗口命令。
func termCommandFromBuildStep(step build.Step, extraEnv []string) termCommand {
	env := append([]string(nil), step.Cmd.Env...)
	env = append(env, extraEnv...)
	return termCommand{
		Title:    step.Name,
		Dir:      step.Cmd.Dir,
		Path:     step.Cmd.Path,
		Args:     append([]string(nil), step.Cmd.Args...),
		Env:      env,
		Optional: step.Optional,
	}
}

// termKindFromRunner 把 runner.Kind 映射為 termKind（舊 API 相容）。
func termKindFromRunner(kind runner.Kind) termKind {
	switch kind {
	case runner.KindService:
		return termService
	case runner.KindInteractive:
		return termInteractive
	default:
		return termOneShot
	}
}

// normalizeTermRunner 由 any 取得 termRunner（供 SetTermRunner/Options 注入）。
func normalizeTermRunner(value any) (termRunner, bool) {
	if value == nil {
		return nil, false
	}
	if tr, ok := value.(termRunner); ok && tr != nil {
		return tr, true
	}
	return nil, false
}

// validateDebugExtraArgs 檢查除錯額外參數是否安全。
//
// 拒絕 shell 控制字元（& | < > ^ " %）與換行，避免在外部窗口腳本中被當成
// 命令分隔或展開語法；參數本身可由多個 argv 元素組成，不做字串拼接。
func validateDebugExtraArgs(args []string) error {
	const forbidden = "&|<>^\"%"
	for _, arg := range args {
		if strings.ContainsAny(arg, forbidden) {
			return errors.New("額外參數含不允許的字元（& | < > ^ \" %）")
		}
		if strings.ContainsAny(arg, "\r\n") {
			return errors.New("額外參數不可含換行")
		}
	}
	return nil
}

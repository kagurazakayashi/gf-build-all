package app

import (
	"time"

	"github.com/kagurazakayashi/gf-build-all/internal/build"
	"github.com/kagurazakayashi/gf-build-all/internal/env"
	"github.com/kagurazakayashi/gf-build-all/internal/project"
	"github.com/kagurazakayashi/gf-build-all/internal/runner"
)

// JobState 是 Job 級狀態（與 docs/architecture.md §2.9.2 一致）。
type JobState string

// Job 狀態列舉。
const (
	// JobRunning 表示 Job 正在執行。
	JobRunning JobState = "running"
	// JobStopping 表示已請求停止、尚未結束。
	JobStopping JobState = "stopping"
	// JobDone 表示 Job 全部非 Optional 步驟成功。
	JobDone JobState = "done"
	// JobFailed 表示 Job 失敗。
	JobFailed JobState = "failed"
	// JobCanceled 表示使用者主動停止（取消）。
	JobCanceled JobState = "canceled"
)

// StepStatus 是 Job 內單一步驟的狀態。
type StepStatus struct {
	// Name 是步驟顯示名稱（已依當前語言翻譯）。
	Name string `json:"name"`
	// State 是 runner 的行程狀態（starting/running/exited/failed）。
	State runner.State `json:"state"`
	// Err 是步驟失敗原因（可空）。
	Err string `json:"err,omitempty"`
}

// JobInfo 是 Job 的對外狀態快照（值複本，UI 可安全保存）。
type JobInfo struct {
	// ID 是 Job 唯一識別碼。
	ID string `json:"id"`
	// Kind 是 Job 種類（與 build.Kind 對齊；執行服務/安裝等使用 app 自訂值）。
	Kind build.Kind `json:"kind"`
	// Title 是顯示名稱（已翻譯）。
	Title string `json:"title"`
	// State 是 Job 狀態。
	State JobState `json:"state"`
	// Steps 是各步驟狀態。
	Steps []StepStatus `json:"steps,omitempty"`
	// StartedAt 是開始時間。
	StartedAt time.Time `json:"startedAt"`
	// EndedAt 是結束時間（執行中為零值）。
	EndedAt time.Time `json:"endedAt,omitempty"`
	// Err 是失敗原因（可空）。
	Err string `json:"err,omitempty"`
	// LogPath 是關聯的日誌/腳本檔路徑（v2 起優先指向外部窗口腳本）。
	LogPath string `json:"logPath,omitempty"`
	// URL 是服務/除錯行程偵測到的本機 URL（v2 外部窗口不擷取輸出，保留欄位）。
	URL string `json:"url,omitempty"`
	// ScriptPath 是外部窗口腳本路徑（cmd/sh；供審計與「開啟腳本」）。
	ScriptPath string `json:"scriptPath,omitempty"`
	// PID 是外部窗口任務的程序 ID（服務型任務用；未知時為 0）。
	PID int `json:"pid,omitempty"`
	// Warnings 是任務期間的非致命警告（例如終端窗口不可用而降級）。
	Warnings []string `json:"warnings,omitempty"`
	// Degraded 為 true 表示本次任務因無法開啟終端窗口而改用內建輸出捕獲。
	Degraded bool `json:"degraded,omitempty"`
}

// ServiceStatus 是前後端除錯服務的目前狀態（v2 UI 輪詢用）。
type ServiceStatus struct {
	// Backend 是目前後端除錯 Job（未啟動時為零值）。
	Backend JobInfo `json:"backend"`
	// BackendRunning 表示後端除錯窗口/行程仍在執行。
	BackendRunning bool `json:"backendRunning"`
	// Frontend 是目前前端除錯 Job（未啟動時為零值）。
	Frontend JobInfo `json:"frontend"`
	// FrontendRunning 表示前端除錯窗口/行程仍在執行。
	FrontendRunning bool `json:"frontendRunning"`
}

// Running 回傳 Job 是否仍在執行（running/stopping）。
func (j JobInfo) Running() bool {
	return j.State == JobRunning || j.State == JobStopping
}

// Transient 回報 Job 是否為「一次性、會自行結束」的任務。
//
// v2 的外部命令窗口任務分兩類：
//   - 一次性任務（transient=true）：建置、安裝、腳本、子模組更新、部署等，
//     開始後會自行結束，GUI 期間是在「等待該窗口完成」；
//   - 常駐服務型任務（transient=false）：舊 API 啟動的後端服務（backend-run）、
//     後端除錯（backend-debug）與前端 flutter run 除錯（frontend-debug），
//     會一直維持執行中直到使用者停止。
//
// UI 的「忙碌提示條」與視窗標題「（執行中）」後綴只應反映前者：若把常駐
// 任務算進忙碌，提示條會永遠顯示「正在執行」而無法收起。頂欄徽章與
// 狀態列的「N 項執行中」仍使用 Running()，保留常駐任務的可見性。
func (j JobInfo) Transient() bool {
	switch j.Kind {
	case kindBackendRun, kindBackendDebug, kindFrontendDebug:
		return false
	default:
		return true
	}
}

// JobLine 是 Job 的一行日誌。
type JobLine struct {
	// Seq 在 Job 內從 1 單調遞增，跨步驟共用。
	Seq uint64 `json:"seq"`
	// Step 是步驟索引；-1 表示 Job 級系統訊息。
	Step int `json:"step"`
	// Stream 是輸出來源。
	Stream runner.StreamKind `json:"stream"`
	// Time 是該行產生時間。
	Time time.Time `json:"time"`
	// Text 是已解碼的文字（保留 ANSI 轉義）。
	Text string `json:"text"`
}

// JobLogPage 是 JobLogs 的分頁結果（與 runner.LogPage 同構，UI 定時輪詢）。
type JobLogPage struct {
	// Lines 是 Seq 大於 sinceSeq 的最多 max 行。
	Lines []JobLine `json:"lines,omitempty"`
	// HeadSeq 是目前緩衝中最舊的 Seq；0 表示空。
	HeadSeq uint64 `json:"headSeq"`
	// TailSeq 是目前緩衝中最新的 Seq；0 表示空。
	TailSeq uint64 `json:"tailSeq"`
	// Dropped 是因超過上限而被丟棄的累計行數。
	Dropped uint64 `json:"dropped"`
}

// Snapshot 是 UI 輪詢 + 事件混合使用的全域狀態快照。
type Snapshot struct {
	// Lang 是當前語言代碼（i18n.Lang 字串形式）。
	Lang string `json:"lang"`
	// Theme 是當前主題（system/light/dark）。
	Theme string `json:"theme"`
	// Project 是目前專案（未開啟時為 nil）。
	Project *project.Project `json:"-"`
	// Tools 是工具鏈探測結果。
	Tools env.Tools `json:"tools"`
	// Jobs 是最近 Job 清單（新到舊）。
	Jobs []JobInfo `json:"jobs,omitempty"`
	// Services 是目前運行中的常駐行程（service/interactive）。
	Services []runner.Info `json:"services,omitempty"`
	// BuildBusy 表示是否已有構建 Plan 在跑（全域互斥）。
	BuildBusy bool `json:"buildBusy"`
	// DirInfo 是 config/log 路徑與便携狀態。
	DirInfo DirInfo `json:"dirInfo"`
	// Health 是啟動自檢問題清單。
	Health []Problem `json:"health,omitempty"`
	// BackendJobID 是目前後端服務所屬 Job（未運行時為空）。
	BackendJobID string `json:"backendJobId,omitempty"`
	// FlutterJobID 是目前 flutter run 所屬 Job（未運行時為空）。
	FlutterJobID string `json:"flutterJobId,omitempty"`
}

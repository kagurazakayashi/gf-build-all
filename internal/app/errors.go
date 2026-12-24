// Package app 提供與 UI 無關的應用門面（Application Facade）。
//
// 本套件是 Fyne UI 與底層能力（config/project/env/runner/build/deploy）之間的唯一橋樑：
//   - App 持有設定、專案探測結果、工具鏈、行程管理器、事件匯流排與 Job 管理器；
//   - UI 只能呼叫本套件的動作方法（全部回傳結構化 Result），不得直接碰 shell 或 runner；
//   - App 不 import fyne；狀態變化一律經 Bus 推送，由 UI 在 fyne.Do 內處理；
//   - 啟動自檢（docs/architecture.md §5.2）的結果以 Health/Problem 形式提供給 UI。
//
// 檔案劃分：errors.go（錯誤與結果型別）、bus.go（事件匯流排）、model.go（Job 模型）、
// jobmanager.go（Plan 執行與日誌落盤）、options.go（options.json）、dirs.go（目錄決策）、
// health.go（自檢）、app.go（門面本體）、actions*.go（動作方法）、selftest.go（--selftest）、
// devices.go（flutter 裝置）、dangerous.go（危險腳本判定）。
package app

import (
	"errors"
	"fmt"
)

// ErrorCode 是機器可讀的錯誤碼；UI 依碼選擇 i18n key 與提示樣式。
type ErrorCode string

// 錯誤碼列舉（與 docs/architecture.md §2.9.1 一致）。
const (
	// ErrOK 表示沒有錯誤。
	ErrOK ErrorCode = ""
	// ErrNoProject 表示尚未開啟專案。
	ErrNoProject ErrorCode = "no-project"
	// ErrNotSupported 表示該專案缺少對應能力（例如沒有前端）。
	ErrNotSupported ErrorCode = "not-supported"
	// ErrBusy 表示已有構建或服務在執行。
	ErrBusy ErrorCode = "busy"
	// ErrPreflight 表示前置檢查失敗（工具缺失、路徑不存在、參數非法）。
	ErrPreflight ErrorCode = "preflight"
	// ErrNeedsRepair 表示前置檢查發現本機權限問題，可由內建修復流程處理後重試。
	ErrNeedsRepair ErrorCode = "needs-repair"
	// ErrRecovery 表示權限/環境修復流程本身失敗。
	ErrRecovery ErrorCode = "recovery"
	// ErrStart 表示行程啟動失敗。
	ErrStart ErrorCode = "start"
	// ErrExit 表示行程非零退出。
	ErrExit ErrorCode = "exit"
	// ErrIO 表示檔案操作失敗。
	ErrIO ErrorCode = "io"
	// ErrConfig 表示設定或參數持久化失敗。
	ErrConfig ErrorCode = "config"
	// ErrNotFound 表示目標 Job、專案或路徑不存在。
	ErrNotFound ErrorCode = "not-found"
	// ErrCanceled 表示使用者取消。
	ErrCanceled ErrorCode = "canceled"
	// ErrInternal 表示未預期錯誤（已 recover）。
	ErrInternal ErrorCode = "internal"
)

// ErrBuildBusy 是構建互斥鎖被佔用時的錯誤碼（等價於 ErrBusy，
// 保留獨立名稱以對應團隊任務用語「構建互斥 ErrBuildBusy」）。
const ErrBuildBusy = ErrBusy

// AppError 是可呈現給使用者的錯誤；不包裹底層 panic，保留 LogPath 供「詳情」定位。
type AppError struct {
	// Code 是機器可讀錯誤碼。
	Code ErrorCode `json:"code"`
	// Key 是 i18n key（例如 "error.toolNotFound"）。
	Key string `json:"-"`
	// Detail 是人類可讀細節（含工具原始輸出的末尾若干行；已脫敏）。
	Detail string `json:"detail,omitempty"`
	// LogPath 是關聯日誌檔（可空）。
	LogPath string `json:"logPath,omitempty"`
	// JobID 是關聯 Job（可空）。
	JobID string `json:"jobId,omitempty"`
}

// Error 實作 error 介面。
func (e *AppError) Error() string {
	if e == nil {
		return ""
	}
	if e.Detail != "" {
		if e.Key != "" {
			return fmt.Sprintf("%s: %s (%s)", e.Key, e.Detail, e.Code)
		}
		return fmt.Sprintf("%s (%s)", e.Detail, e.Code)
	}
	if e.Key != "" {
		return fmt.Sprintf("%s (%s)", e.Key, e.Code)
	}
	return string(e.Code)
}

// Unwrap 回傳 nil；AppError 不包裹底層 error，保有獨立語意。
func (e *AppError) Unwrap() error { return nil }

// newError 建構一個 AppError。
func newError(code ErrorCode, key, detail string) *AppError {
	return &AppError{Code: code, Key: key, Detail: detail}
}

// wrapError 由底層 error 建構 AppError。
func wrapError(code ErrorCode, key string, err error) *AppError {
	if err == nil {
		return nil
	}
	return &AppError{Code: code, Key: key, Detail: err.Error()}
}

// Result 是所有動作方法的統一返回型別。
type Result struct {
	// OK 表示動作是否成功（非同步動作代表已成功排入佇列）。
	OK bool `json:"ok"`
	// JobID 是非同步動作（構建/運行/安裝）回傳的 Job ID；同步動作可空。
	JobID string `json:"jobId,omitempty"`
	// Err 在 OK=false 時非 nil。
	Err *AppError `json:"error,omitempty"`
	// Data 是可選附加資料（例如 deploy.Result、[]build.Device、env.Tools）。
	Data any `json:"-"`
}

// Succeeded 是 OK 的語意化別名。
func (r Result) Succeeded() bool { return r.OK }

// okResult 建構成功的 Result。
func okResult(jobID string, data any) Result {
	return Result{OK: true, JobID: jobID, Data: data}
}

// failResult 建構失敗的 Result。
func failResult(err *AppError) Result {
	if err == nil {
		err = newError(ErrInternal, "error.unknown", "")
	}
	return Result{OK: false, Err: err}
}

// fail 以錯誤碼與 i18n key 建構失敗 Result。
func fail(code ErrorCode, key, detail string) Result {
	return failResult(newError(code, key, detail))
}

// failErr 由底層 error 建構失敗 Result。
func failErr(code ErrorCode, key string, err error) Result {
	return failResult(wrapError(code, key, err))
}

// noProjectResult 是「尚未選擇專案」的標準失敗結果。
func noProjectResult() Result {
	return fail(ErrNoProject, "project.required", "")
}

// notSupportedResult 是「該專案缺少能力」的標準失敗結果。
func notSupportedResult(what string) Result {
	return fail(ErrNotSupported, "error.featureUnavailable", what)
}

// busyResult 是「已有同類任務」的標準失敗結果。
func busyResult(ownerJobID string) Result {
	res := fail(ErrBusy, "error.operationInProgress", "")
	if res.Err != nil {
		res.Err.JobID = ownerJobID
	}
	return res
}

// isAppError 判斷 err 是否為 *AppError（供內部轉換用）。
func isAppError(err error) (*AppError, bool) {
	var appErr *AppError
	if errors.As(err, &appErr) {
		return appErr, true
	}
	return nil, false
}

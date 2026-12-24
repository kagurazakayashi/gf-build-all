package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/kagurazakayashi/gf-build-all/internal/build"
	"github.com/kagurazakayashi/gf-build-all/internal/project"
	"github.com/kagurazakayashi/gf-build-all/internal/runner"
)

// 本檔提供 v2「前後端除錯服務」動作：所有命令都在獨立可見終端窗口執行。
//
// 簽名為 UI 契約（T44 凍結）：
//
//	StartBackendDebug() Result
//	StopBackendDebug() Result
//	StartFrontendDebug(device string, extraArgs []string) Result
//	StopFrontendDebug() Result
//	StartAllDebug(device string) Result
//	StopAllDebug() Result
//	Services() ServiceStatus
//	DefaultDebugDevice() string

// stopServiceWait 是停止服務時等待狀態收斂的上限（終端窗口 kill 後等 marker）。
const stopServiceWait = time.Second

// startAllDebugWait 是「一鍵啟動」整體（含快速構建）的等待上限。
const startAllDebugWait = 60 * time.Minute

// DefaultDebugDevice 回傳目前平台的預設除錯裝置。
func (a *App) DefaultDebugDevice() string {
	switch runtime.GOOS {
	case "windows":
		return "windows"
	case "linux":
		return "linux"
	case "darwin":
		return "macos"
	default:
		return ""
	}
}

// Services 回傳前後端除錯服務的目前狀態。
func (a *App) Services() ServiceStatus {
	a.mu.RLock()
	backendID := a.backendJobID
	frontendID := a.flutterJobID
	a.mu.RUnlock()
	status := ServiceStatus{}
	if backendID != "" {
		if info, ok := a.jobs.Job(backendID); ok {
			status.Backend = info
			status.BackendRunning = info.Running()
		}
	}
	if frontendID != "" {
		if info, ok := a.jobs.Job(frontendID); ok {
			status.Frontend = info
			status.FrontendRunning = info.Running()
		}
	}
	return status
}

// StartBackendDebug 在外部終端窗口啟動後端除錯服務。
func (a *App) StartBackendDebug() Result {
	return a.startBackendDebug(RunBackendOptions{})
}

// startBackendDebug 是 StartBackendDebug 的內部實作（相容舊 RunBackend 參數）。
func (a *App) startBackendDebug(o RunBackendOptions) Result {
	return a.action("start-backend-debug", func() Result {
		proj := a.Project()
		if proj == nil {
			return noProjectResult()
		}
		if proj.Backend == nil {
			return notSupportedResult("backend")
		}
		exe := strings.TrimSpace(o.ExePath)
		if exe == "" {
			defaultExe, err := a.DefaultBackendExe()
			if err != nil {
				return failErr(ErrPreflight, "backend.run.executableRequired", err)
			}
			exe = defaultExe
		}
		if info, err := os.Stat(exe); err != nil || info.IsDir() {
			return fail(ErrPreflight, "backend.run.executableRequired",
				exe+"（請先執行快速構建）")
		}
		dir := strings.TrimSpace(o.Dir)
		if dir == "" {
			dir = a.BackendBuildDir()
		}
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			return fail(ErrPreflight, "backend.run.workingDirectoryRequired", dir)
		}
		// Evernight 會在啟動初期載入 master.key。檔案存在但目前使用者讀不到時，
		// 先回傳可修復的錯誤讓 UI 引導處理，避免白等 30 秒致命退出計時。
		if keyPath, keyErr := backendKeyAccessError(proj); keyErr != nil {
			return fail(ErrNeedsRepair, "recovery.backend.keyUnreadable",
				fmt.Sprintf("%s：%v", keyPath, keyErr))
		}
		// 服務單例：同類型同時只允許一個。
		a.mu.RLock()
		runningID := a.backendJobID
		a.mu.RUnlock()
		if runningID != "" {
			if info, ok := a.jobs.Job(runningID); ok && info.Running() {
				return busyResult(runningID)
			}
		}
		cmd := termCommand{
			Title: a.T("backend.run.tab"),
			Dir:   dir,
			Path:  exe,
			Args:  append([]string(nil), o.Args...),
			Env:   append([]string(nil), o.Env...),
		}
		title := a.T("backend.run.tab") + " · " + filepath.Base(exe)
		id, err := a.jobs.StartWindow(kindBackendDebug, title, []termCommand{cmd}, termService)
		if err != nil {
			return failErr(ErrStart, "error.commandStart", err)
		}
		a.mu.Lock()
		a.backendJobID = id
		a.mu.Unlock()
		a.publishService(id)
		return okResult(id, nil)
	})
}

// StopBackendDebug 停止後端除錯服務（kill 整棵終端窗口進程樹）。
//
// 幂等：若後端從未啟動或已結束（done/failed/canceled），回傳成功且不改變狀態；
// 只有停止動作本身失敗（例如 kill 失敗）才回傳錯誤。
func (a *App) StopBackendDebug() Result {
	return a.action("stop-backend-debug", func() Result {
		a.mu.RLock()
		id := a.backendJobID
		a.mu.RUnlock()
		if id == "" {
			// 沒有執行中的後端：停止是幂等操作，視為成功。
			return okResult("", nil)
		}
		if info, ok := a.jobs.Job(id); !ok || !info.Running() {
			// 任務已進入終態（正常結束/失敗/已停止）：不報「未找到對應進程」。
			return okResult(id, nil)
		}
		if err := a.jobs.Stop(id, false); err != nil {
			return failErr(ErrExit, "error.processStop", err)
		}
		a.waitServiceStopped(id)
		return okResult(id, nil)
	})
}

// StartFrontendDebug 在外部終端窗口啟動 flutter run 除錯。
func (a *App) StartFrontendDebug(device string, extraArgs []string) Result {
	return a.action("start-frontend-debug", func() Result {
		proj := a.Project()
		if proj == nil {
			return noProjectResult()
		}
		if proj.Frontend == nil {
			return notSupportedResult("frontend")
		}
		if err := validateDebugExtraArgs(extraArgs); err != nil {
			return fail(ErrPreflight, "validation.invalidValue", err.Error())
		}
		if strings.TrimSpace(device) == "" {
			device = a.DefaultDebugDevice()
		}
		if strings.TrimSpace(device) == "" {
			return fail(ErrPreflight, "frontend.debug.deviceRequired", "")
		}
		tools := a.Tools()
		if !tools.Flutter.Found || strings.TrimSpace(tools.Flutter.Path) == "" {
			return fail(ErrPreflight, "error.toolNotFound", "flutter")
		}
		// 服務單例。
		a.mu.RLock()
		runningID := a.flutterJobID
		a.mu.RUnlock()
		if runningID != "" {
			if info, ok := a.jobs.Job(runningID); ok && info.Running() {
				return busyResult(runningID)
			}
		}
		flutterPath := strings.TrimSpace(tools.Flutter.Path)
		// 全域選項須在 run 之前。Flutter 預設的更新檢查可能執行 git fetch --tags
		// 並長時間卡住（尤其 SSH 認證/遠端不可用）；--no-version-check 只跳過
		// 這項非必要的線上檢查，不影響依賴、編譯、除錯器或應用執行。
		args := []string{"--no-version-check", "run", "--debug", "-d", device}
		args = append(args, extraArgs...)
		var cmd termCommand
		if runtime.GOOS == "windows" {
			// flutter 是 .bat：用 cmd /c 執行，命令結束後才能回到包裝腳本收尾。
			shell := cmdShell()
			if shell == "" {
				return fail(ErrPreflight, "error.toolNotFound", "cmd.exe")
			}
			cmd = termCommand{
				Title: a.T("frontend.debug.tab"),
				Dir:   proj.Frontend.Root,
				Path:  shell,
				Args:  append([]string{"/d", "/c", flutterPath}, args...),
			}
		} else {
			cmd = termCommand{
				Title: a.T("frontend.debug.tab"),
				Dir:   proj.Frontend.Root,
				Path:  flutterPath,
				Args:  args,
			}
		}
		title := a.T("frontend.debug.tab") + " · " + device
		id, err := a.jobs.StartWindow(kindFrontendDebug, title, []termCommand{cmd}, termInteractive)
		if err != nil {
			return failErr(ErrStart, "error.commandStart", err)
		}
		a.mu.Lock()
		a.flutterJobID = id
		a.mu.Unlock()
		a.publishService(id)
		return okResult(id, nil)
	})
}

// StopFrontendDebug 停止前端除錯（kill 整棵終端窗口進程樹）。
//
// 幂等：若前端從未啟動或已結束（done/failed/canceled），回傳成功且不改變狀態。
func (a *App) StopFrontendDebug() Result {
	return a.action("stop-frontend-debug", func() Result {
		a.mu.RLock()
		id := a.flutterJobID
		a.mu.RUnlock()
		if id == "" {
			return okResult("", nil)
		}
		if info, ok := a.jobs.Job(id); !ok || !info.Running() {
			return okResult(id, nil)
		}
		if err := a.jobs.Stop(id, false); err != nil {
			return failErr(ErrExit, "error.processStop", err)
		}
		a.waitServiceStopped(id)
		return okResult(id, nil)
	})
}

// StartAllDebug 一鍵啟動：快速構建（外部窗口）→ 啟動後端 → 啟動前端。
//
// 快速構建完成且成功後才啟動服務；任何一步失敗都中止並保持後端未啟動
// （若後端已啟動則停止其運行進程；已完成的構建輸出窗口是否保留由偏好
// Preferences.KeepTerminalWindow 決定）。
// 建置在背景進行，結果經 Bus/EvHealth 通知 UI。
func (a *App) StartAllDebug(device string) Result {
	return a.action("start-all-debug", func() Result {
		proj := a.Project()
		if proj == nil {
			return noProjectResult()
		}
		if proj.Backend == nil || proj.Frontend == nil {
			return notSupportedResult("backend+frontend")
		}
		if strings.TrimSpace(device) == "" {
			device = a.DefaultDebugDevice()
		}
		if strings.TrimSpace(device) == "" {
			return fail(ErrPreflight, "frontend.debug.deviceRequired", "")
		}
		// 服務已在執行時避免重複一鍵啟動。
		status := a.Services()
		if status.BackendRunning {
			return busyResult(status.Backend.ID)
		}
		if status.FrontendRunning {
			return busyResult(status.Frontend.ID)
		}
		if keyPath, keyErr := backendKeyAccessError(proj); keyErr != nil {
			return fail(ErrNeedsRepair, "recovery.backend.keyUnreadable",
				fmt.Sprintf("%s：%v", keyPath, keyErr))
		}
		// 快速構建（沿用 GUI 已保存的快速構建參數，預設開啟除錯優化）。
		quick := a.ProjectOptions().Backend
		quickOpts := build.BackendQuickOptions{
			Root:  proj.Root,
			Tags:  splitTagList(quick.QuickTags),
			Debug: quick.Debug || quick.QuickTags == "",
		}
		buildPlanRes := a.QuickBuild(quickOpts)
		if !buildPlanRes.OK {
			return buildPlanRes
		}
		buildJobID := buildPlanRes.JobID
		go a.runStartAllDebug(buildJobID, device)
		return okResult(buildJobID, nil)
	})
}

// runStartAllDebug 是一鍵啟動的背景編排（構建成功 → 後端 → 前端）。
func (a *App) runStartAllDebug(buildJobID, device string) {
	ctx, cancel := context.WithTimeout(context.Background(), startAllDebugWait)
	defer cancel()
	info, ok := a.jobs.waitDone(ctx, buildJobID)
	if !ok || info.State != JobDone {
		reason := "快速構建未完成"
		if ok && info.Err != "" {
			reason = info.Err
		}
		a.publishDebugFailure(a.T("notice.taskFailed", "task", a.T("backend.quick.tab"), "reason", reason))
		return
	}
	if res := a.StartBackendDebug(); !res.OK {
		a.publishDebugFailure(a.T("notice.taskFailed", "task", a.T("backend.run.tab"), "reason", a.ErrorText(res.Err)))
		return
	}
	if res := a.StartFrontendDebug(device, nil); !res.OK {
		// 前端啟動失敗：中止並回收已啟動的後端。
		_ = a.StopBackendDebug()
		a.publishDebugFailure(a.T("notice.taskFailed", "task", a.T("frontend.debug.tab"), "reason", a.ErrorText(res.Err)))
	}
}

// StopAllDebug 停止一鍵啟動的「運行中服務」：先前端、再後端。
//
// 只停止後端/前端運行進程（連同其端口）；不呼叫全域 StopAll，避免誤殺本次
// 一鍵啟動之外的任務窗口。快速構建窗口的收尾由偏好 Preferences.KeepTerminalWindow
// 決定：預設 false 時腳本完成即結束、視窗自動關閉，因此一鍵停止後桌面不會留下
// 「按任意鍵」的構建窗口；使用者顯式設為 true 時，已完成的構建窗口依其意願保留。
func (a *App) StopAllDebug() Result {
	return a.action("stop-all-debug", func() Result {
		status := a.Services()
		var errs []error
		if status.FrontendRunning {
			if res := a.StopFrontendDebug(); !res.OK {
				errs = append(errs, errors.New(a.ErrorText(res.Err)))
			}
		}
		if status.BackendRunning {
			if res := a.StopBackendDebug(); !res.OK {
				errs = append(errs, errors.New(a.ErrorText(res.Err)))
			}
		}
		if len(errs) > 0 {
			return fail(ErrExit, "error.processStop", errors.Join(errs...).Error())
		}
		return okResult("", nil)
	})
}

// waitServiceStopped 等待服務 Job 進入終態（最多 stopServiceWait）。
func (a *App) waitServiceStopped(jobID string) {
	ctx, cancel := context.WithTimeout(context.Background(), stopServiceWait)
	defer cancel()
	_, _ = a.jobs.waitDone(ctx, jobID)
}

// publishService 推送服務狀態事件（供 UI 更新徽章）。
func (a *App) publishService(jobID string) {
	if a.bus == nil {
		return
	}
	info, ok := a.jobs.Job(jobID)
	if !ok {
		return
	}
	svc := runner.Info{
		ID:        info.ID,
		Title:     info.Title,
		Kind:      runner.KindService,
		State:     runner.StateRunning,
		StartedAt: info.StartedAt,
	}
	if info.Kind == kindFrontendDebug {
		svc.Kind = runner.KindInteractive
	}
	a.bus.Publish(Event{Type: EvService, Service: &svc})
}

// publishDebugFailure 把一鍵啟動失敗轉成 UI 可見的非阻塞警告事件。
func (a *App) publishDebugFailure(message string) {
	if a.bus == nil || strings.TrimSpace(message) == "" {
		return
	}
	a.bus.Publish(Event{Type: EvHealth, Problem: &Problem{
		Key:    "notice.taskFailed",
		Detail: message,
		Sev:    SevWarn,
	}})
}

// splitTagList 把逗號分隔的 tags 轉為切片（去空白、去重）。
func splitTagList(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	seen := make(map[string]bool)
	out := make([]string, 0, 4)
	for _, part := range strings.Split(raw, ",") {
		tag := strings.TrimSpace(part)
		if tag == "" || seen[tag] {
			continue
		}
		seen[tag] = true
		out = append(out, tag)
	}
	return out
}

// projectFrontendRoot 回傳前端根目錄（除錯 cwd）。
func projectFrontendRoot(p *project.Project) string {
	if p == nil || p.Frontend == nil {
		return ""
	}
	return p.Frontend.Root
}

// formatServiceLabel 產生服務顯示名稱（診斷用）。
func formatServiceLabel(info JobInfo) string {
	if info.ID == "" {
		return ""
	}
	return fmt.Sprintf("%s (%s)", info.Title, info.State)
}

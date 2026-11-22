package app

import (
	"context"
	"errors"

	"github.com/kagurazakayashi/gf-build-all/internal/termrun"
)

// 本檔把 internal/termrun.Manager 轉接為 app 的消費側介面 termRunner。
//
// app 其餘部分只依賴 termRunner（可用 fake 測試、不彈真實窗口）；main.go 以
// termrun.NewManager 建立管理器後呼叫 a.SetTermrunManager 注入，所有型別與
// 錯誤碼轉換集中在這裡。

// termrunAdapter 讓 *termrun.Manager 滿足 termRunner。
type termrunAdapter struct {
	manager *termrun.Manager
}

// newTermrunAdapter 建立轉接器。
func newTermrunAdapter(manager *termrun.Manager) *termrunAdapter {
	return &termrunAdapter{manager: manager}
}

// toTermrunKind 把 app 的 termKind 映射為 termrun.Kind。
func toTermrunKind(kind termKind) termrun.Kind {
	switch kind {
	case termService:
		return termrun.Service
	case termInteractive:
		return termrun.Interactive
	default:
		return termrun.OneShot
	}
}

// fromTermrunKind 把 termrun.Kind 映射回 app 的 termKind。
func fromTermrunKind(kind termrun.Kind) termKind {
	switch kind {
	case termrun.Service:
		return termService
	case termrun.Interactive:
		return termInteractive
	default:
		return termOneShot
	}
}

// toTermrunSpec 轉換任務規格。
func toTermrunSpec(spec termSpec) termrun.Spec {
	commands := make([]termrun.Command, 0, len(spec.Commands))
	for _, cmd := range spec.Commands {
		commands = append(commands, termrun.Command{
			Title:    cmd.Title,
			Dir:      cmd.Dir,
			Path:     cmd.Path,
			Args:     append([]string(nil), cmd.Args...),
			Env:      append([]string(nil), cmd.Env...),
			Optional: cmd.Optional,
		})
	}
	return termrun.Spec{
		ID:       spec.ID,
		Title:    spec.Title,
		Commands: commands,
		Kind:     toTermrunKind(spec.Kind),
		Timeout:  spec.Timeout,
		KeepOpen: spec.KeepOpen,
		LogDir:   spec.LogDir,
	}
}

// fromTermrunInfo 轉換任務狀態快照。
func fromTermrunInfo(info termrun.Info) termInfo {
	return termInfo{
		ID:         info.ID,
		Title:      info.Title,
		Kind:       fromTermrunKind(info.Kind),
		State:      termState(info.State),
		PID:        info.PID,
		StartedAt:  info.StartedAt,
		EndedAt:    info.EndedAt,
		ExitCode:   info.ExitCode,
		FailedStep: info.FailedStep,
		ScriptPath: info.ScriptPath,
		MarkerPath: info.MarkerPath,
		Err:        info.Err,
	}
}

// fromTermrunResult 轉換完成結果。
func fromTermrunResult(result termrun.Result) termResult {
	return termResult{
		ID:         result.ID,
		OK:         result.OK,
		ExitCode:   result.ExitCode,
		FailedStep: result.FailedStep,
		EndedAt:    result.EndedAt,
		ScriptPath: result.ScriptPath,
	}
}

// Start 實作 termRunner。
func (t *termrunAdapter) Start(spec termSpec) (termInfo, error) {
	info, err := t.manager.Start(toTermrunSpec(spec))
	if err != nil {
		if errors.Is(err, termrun.ErrNoTerminal) {
			return termInfo{}, ErrNoTerminal
		}
		return termInfo{}, err
	}
	return fromTermrunInfo(info), nil
}

// Wait 實作 termRunner。
func (t *termrunAdapter) Wait(ctx context.Context, id string) (termResult, error) {
	result, err := t.manager.Wait(ctx, id)
	if err != nil {
		return termResult{}, err
	}
	return fromTermrunResult(result), nil
}

// Stop 實作 termRunner。
func (t *termrunAdapter) Stop(id string, force bool) error {
	return t.manager.Stop(id, force)
}

// StopAll 實作 termRunner。
func (t *termrunAdapter) StopAll(force bool) {
	t.manager.StopAll(force)
}

// Info 實作 termRunner。
func (t *termrunAdapter) Info(id string) (termInfo, bool) {
	info, ok := t.manager.Info(id)
	if !ok {
		return termInfo{}, false
	}
	return fromTermrunInfo(info), true
}

// List 實作 termRunner。
func (t *termrunAdapter) List() []termInfo {
	list := t.manager.List()
	out := make([]termInfo, 0, len(list))
	for _, info := range list {
		out = append(out, fromTermrunInfo(info))
	}
	return out
}

// Close 實作 termRunner。
func (t *termrunAdapter) Close() error {
	return t.manager.Close()
}

// SetTermrunManager 注入 *termrun.Manager（main.go 使用；等價於 SetTermRunner）。
//
// 傳入 nil 表示取消注入（全部命令降級為 runner 捕獲）。
func (a *App) SetTermrunManager(manager *termrun.Manager) Result {
	if manager == nil {
		return fail(ErrPreflight, "error.featureUnavailable", "termrun manager 為 nil")
	}
	return a.SetTermRunner(newTermrunAdapter(manager))
}

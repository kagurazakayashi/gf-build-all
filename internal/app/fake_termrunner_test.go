package app

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"
)

// fakeTermRunner 是 termRunner 的測試替身（不彈真實窗口）。
//
// 行為可注入：
//   - startHook：取得 spec 後回傳 info/error（預設成功）；
//   - waitHook：等待結果（預設立即成功）；
//   - stopHook：被 Stop 時的處理（預設讓 Wait 回傳 ErrNoTerminal 以外的取消）。
//
// 所有呼叫都被記錄，供測試斷言分段/順序/參數。
type fakeTermRunner struct {
	mu sync.Mutex

	started   []termSpec
	stopped   []string
	stopAll   int
	closed    int
	startErr  error
	startHook func(spec termSpec) (termInfo, error)
	waitHook  func(id string) (termResult, error)
	stopHook  func(id string, force bool) error
	closeHook func() error

	// waitCh 用於服務型任務：Stop 時關閉對應 channel 讓 Wait 返回。
	waitChs map[string]chan struct{}
}

// newFakeTermRunner 建立預設行為的 fake。
func newFakeTermRunner() *fakeTermRunner {
	return &fakeTermRunner{waitChs: make(map[string]chan struct{})}
}

// SetStartError 設定 Start 一律回傳的錯誤。
func (f *fakeTermRunner) SetStartError(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.startErr = err
}

// SetStartHook 設定 Start 的自訂行為。
func (f *fakeTermRunner) SetStartHook(fn func(termSpec) (termInfo, error)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.startHook = fn
}

// SetWaitHook 設定 Wait 的自訂行為。
func (f *fakeTermRunner) SetWaitHook(fn func(string) (termResult, error)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.waitHook = fn
}

// StartedSpecs 回傳已啟動的 spec 清單（複本）。
func (f *fakeTermRunner) StartedSpecs() []termSpec {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]termSpec(nil), f.started...)
}

// StoppedIDs 回傳被 Stop 的 ID 清單。
func (f *fakeTermRunner) StoppedIDs() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.stopped...)
}

// Start 實作 termRunner。
func (f *fakeTermRunner) Start(spec termSpec) (termInfo, error) {
	f.mu.Lock()
	f.started = append(f.started, spec)
	startErr := f.startErr
	hook := f.startHook
	ch := make(chan struct{})
	f.waitChs[spec.ID] = ch
	f.mu.Unlock()
	if startErr != nil {
		return termInfo{}, startErr
	}
	if hook != nil {
		return hook(spec)
	}
	return termInfo{
		ID:         spec.ID,
		Title:      spec.Title,
		Kind:       spec.Kind,
		State:      termRunning,
		PID:        4242,
		StartedAt:  time.Now(),
		ScriptPath: "/tmp/fake-" + spec.ID + ".cmd",
	}, nil
}

// Wait 實作 termRunner：一次性任務立即成功；服務型任務阻塞到 Stop。
func (f *fakeTermRunner) Wait(ctx context.Context, id string) (termResult, error) {
	f.mu.Lock()
	hook := f.waitHook
	ch := f.waitChs[id]
	specKind := termOneShot
	for _, spec := range f.started {
		if spec.ID == id {
			specKind = spec.Kind
			break
		}
	}
	f.mu.Unlock()
	if hook != nil {
		return hook(id)
	}
	if specKind == termService || specKind == termInteractive {
		select {
		case <-ch:
			return termResult{ID: id, OK: true}, nil
		case <-ctx.Done():
			return termResult{ID: id}, ctx.Err()
		}
	}
	return termResult{ID: id, OK: true}, nil
}

// Stop 實作 termRunner。
func (f *fakeTermRunner) Stop(id string, force bool) error {
	f.mu.Lock()
	f.stopped = append(f.stopped, id)
	if ch := f.waitChs[id]; ch != nil {
		select {
		case <-ch:
		default:
			close(ch)
		}
	}
	hook := f.stopHook
	f.mu.Unlock()
	if hook != nil {
		return hook(id, force)
	}
	return nil
}

// StopAll 實作 termRunner。
func (f *fakeTermRunner) StopAll(force bool) {
	f.mu.Lock()
	f.stopAll++
	chs := make([]chan struct{}, 0, len(f.waitChs))
	for _, ch := range f.waitChs {
		chs = append(chs, ch)
	}
	f.mu.Unlock()
	for _, ch := range chs {
		select {
		case <-ch:
		default:
			close(ch)
		}
	}
}

// Info 實作 termRunner。
func (f *fakeTermRunner) Info(id string) (termInfo, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, spec := range f.started {
		if spec.ID == id {
			return termInfo{ID: id, Title: spec.Title, Kind: spec.Kind, State: termRunning}, true
		}
	}
	return termInfo{}, false
}

// List 實作 termRunner。
func (f *fakeTermRunner) List() []termInfo {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]termInfo, 0, len(f.started))
	for _, spec := range f.started {
		out = append(out, termInfo{ID: spec.ID, Title: spec.Title, Kind: spec.Kind, State: termRunning})
	}
	return out
}

// Close 實作 termRunner。
func (f *fakeTermRunner) Close() error {
	f.mu.Lock()
	f.closed++
	hook := f.closeHook
	f.mu.Unlock()
	if hook != nil {
		return hook()
	}
	return nil
}

// 測試輔助：讓 fake 對一次性任務回傳失敗結果。
func fakeFailWait(failedStep, exitCode int) func(string) (termResult, error) {
	return func(id string) (termResult, error) {
		return termResult{ID: id, OK: false, FailedStep: failedStep, ExitCode: exitCode}, nil
	}
}

// errFakeWait 是測試用的 Wait 錯誤。
var errFakeWait = errors.New("fake wait error")

// commandTitles 取出 spec 中各命令的標題（測試斷言用）。
func commandTitles(spec termSpec) []string {
	out := make([]string, 0, len(spec.Commands))
	for _, cmd := range spec.Commands {
		out = append(out, cmd.Title)
	}
	return out
}

// describeSpecs 將 spec 轉為可讀字串（測試失敗訊息用）。
func describeSpecs(specs []termSpec) string {
	out := ""
	for _, spec := range specs {
		out += fmt.Sprintf("[%s kind=%d cmds=%v] ", spec.ID, spec.Kind, commandTitles(spec))
	}
	return out
}

// waitFakeSpecs 等待 fake 收到至少 n 個 Start（窗口非同步開啟）。
func waitFakeSpecs(t *testing.T, f *fakeTermRunner, n int, timeout time.Duration) []termSpec {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if specs := f.StartedSpecs(); len(specs) >= n {
			return specs
		}
		time.Sleep(10 * time.Millisecond)
	}
	return f.StartedSpecs()
}

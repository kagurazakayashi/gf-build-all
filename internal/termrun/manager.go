package termrun

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// termSubdir 是 LogDir 下存放腳本與 marker 的子目錄。
const termSubdir = "term"

// markerSuffix 是完成標記檔的後綴。
const markerSuffix = ".done.json"

// entry 是一次 terminal run 的內部狀態。
//
// 鎖順序：Manager.mu → entry.mu（不可反向）。host 的 kill/close 只依賴平台狀態，
// 不取得 Manager.mu。
type entry struct {
	spec       Spec
	scriptPath string
	markerPath string

	mu      sync.Mutex
	info    Info
	result  Result
	host    *hostProcess
	cmd     *exec.Cmd
	done    chan struct{}
	started bool
	live    bool // 視窗宿主進程仍在執行（含已完成但依 KeepOpen 保留視窗、等待使用者關窗的狀態）
	stopped bool
	force   bool
	waitOK  bool // done 是否已關閉（避免重複 close）
}

// Manager 管理多個外部終端視窗任務；可安全地被多個 goroutine 同時使用。
type Manager struct {
	opts Options

	mu      sync.Mutex
	entries map[string]*entry
	closed  bool

	wg        sync.WaitGroup // 監控與清理 goroutine
	closeOnce sync.Once
	closedCh  chan struct{} // Close 時關閉，通知 cleanup 不再等待使用者關窗
}

// NewManager 建立 Manager；opts 的零值會補上預設（MarkerPoll=80ms）。
func NewManager(opts Options) *Manager {
	if opts.MarkerPoll <= 0 {
		opts.MarkerPoll = markerPollDefault
	}
	return &Manager{opts: opts, entries: make(map[string]*entry), closedCh: make(chan struct{})}
}

// Start 產生包裝腳本並在獨立終端視窗中啟動它，立即回傳狀態（不等待完成）。
func (m *Manager) Start(spec Spec) (Info, error) {
	normalized, err := normalizeSpec(spec)
	if err != nil {
		return Info{}, err
	}

	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return Info{}, ErrClosed
	}
	if existing, ok := m.entries[normalized.ID]; ok {
		existing.mu.Lock()
		running := !existing.waitOK
		existing.mu.Unlock()
		if running {
			m.mu.Unlock()
			return Info{}, fmt.Errorf("%w: %s", ErrAlreadyRunning, normalized.ID)
		}
	}

	host, hostErr := newHostProcess()
	if hostErr != nil {
		m.mu.Unlock()
		return Info{}, hostErr
	}

	logDir := strings.TrimSpace(normalized.LogDir)
	if logDir == "" {
		logDir = filepath.Join(os.TempDir(), "gf-build-all-term")
	}
	termDir := filepath.Join(logDir, termSubdir)
	if err := os.MkdirAll(termDir, 0o700); err != nil {
		m.mu.Unlock()
		host.close()
		return Info{}, fmt.Errorf("termrun: 建立終端目錄失敗：%w", err)
	}
	markerPath := filepath.Join(termDir, sanitizeID(normalized.ID)+markerSuffix)

	content, fileName, buildErr := buildScriptContent(normalized, markerPath)
	if buildErr != nil {
		m.mu.Unlock()
		host.close()
		return Info{}, buildErr
	}
	scriptPath := filepath.Join(termDir, fileName)
	if writeErr := writeFileAtomic(scriptPath, []byte(content), 0o600); writeErr != nil {
		m.mu.Unlock()
		host.close()
		return Info{}, fmt.Errorf("termrun: 寫入包裝腳本失敗：%w", writeErr)
	}
	_ = os.Remove(markerPath)

	hostCmd, cmdErr := newHostCmd(scriptPath, normalized.KeepOpen)
	if cmdErr != nil {
		m.mu.Unlock()
		host.close()
		if !m.opts.KeepScripts {
			_ = os.Remove(scriptPath)
		}
		return Info{}, cmdErr
	}
	if prepErr := host.prepare(hostCmd); prepErr != nil {
		m.mu.Unlock()
		host.close()
		return Info{}, prepErr
	}

	e := &entry{
		spec:       normalized,
		scriptPath: scriptPath,
		markerPath: markerPath,
		host:       host,
		cmd:        hostCmd,
		done:       make(chan struct{}),
		result:     Result{ID: normalized.ID, ScriptPath: scriptPath},
	}
	e.info = Info{
		ID:         normalized.ID,
		Title:      normalized.Title,
		Kind:       normalized.Kind,
		State:      StateStarting,
		StartedAt:  time.Now(),
		ExitCode:   -1,
		ScriptPath: scriptPath,
		MarkerPath: markerPath,
	}
	m.entries[normalized.ID] = e
	m.mu.Unlock()

	start := m.opts.StartProcess
	if start == nil {
		start = defaultStartProcess
	}
	if startErr := start(hostCmd); startErr != nil {
		e.finalize(StateFailed, doneMarker{OK: false, ExitCode: -1}, "啟動終端視窗失敗："+startErr.Error())
		host.close()
		return e.snapshot(), fmt.Errorf("termrun: 啟動終端視窗失敗：%w", startErr)
	}
	_ = host.afterStart(hostCmd)

	e.mu.Lock()
	e.started = true
	e.live = true
	e.info.State = StateRunning
	e.info.PID = hostCmd.Process.Pid
	stoppedDuringStart := e.stopped
	forceDuringStart := e.force
	e.mu.Unlock()
	if stoppedDuringStart {
		// Start 與 Stop 併發：視窗剛建立就被要求停止，立即回收。
		_ = host.kill(forceDuringStart)
	}

	m.wg.Add(1)
	go m.monitor(e)
	return e.snapshot(), nil
}

// Wait 等待指定任務完成（marker 出現、進程結束或逾時）。
func (m *Manager) Wait(ctx context.Context, id string) (Result, error) {
	e, ok := m.lookup(id)
	if !ok {
		return Result{}, fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	select {
	case <-e.done:
		e.mu.Lock()
		defer e.mu.Unlock()
		return e.result, nil
	case <-ctx.Done():
		return Result{}, ctx.Err()
	}
}

// Stop 停止指定任務的整棵進程樹；已結束/已停止時為 no-op（冪等）。
//
// force=false 時 Unix 先 SIGTERM（進程組），Windows 直接 Job Object 終止；
// force=true 一律強制終止（Unix SIGKILL）。
func (m *Manager) Stop(id string, force bool) error {
	e, ok := m.lookup(id)
	if !ok {
		return fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	e.mu.Lock()
	if e.stopped {
		e.mu.Unlock()
		return nil
	}
	e.stopped = true
	if force {
		e.force = true
	}
	live := e.live
	host := e.host
	e.mu.Unlock()
	if !live || host == nil {
		return nil
	}
	if err := host.kill(force); err != nil {
		return err
	}
	return nil
}

// StopAll 停止所有任務（含已完成但視窗仍開著的包裝器）；不等待完成。
func (m *Manager) StopAll(force bool) {
	m.mu.Lock()
	ids := make([]string, 0, len(m.entries))
	for id := range m.entries {
		ids = append(ids, id)
	}
	m.mu.Unlock()
	for _, id := range ids {
		_ = m.Stop(id, force)
	}
}

// Info 回傳指定任務的狀態快照。
func (m *Manager) Info(id string) (Info, bool) {
	e, ok := m.lookup(id)
	if !ok {
		return Info{}, false
	}
	return e.snapshot(), true
}

// List 回傳所有任務快照（依 StartedAt 遞增）。
func (m *Manager) List() []Info {
	m.mu.Lock()
	entries := make([]*entry, 0, len(m.entries))
	for _, e := range m.entries {
		entries = append(entries, e)
	}
	m.mu.Unlock()
	infos := make([]Info, 0, len(entries))
	for _, e := range entries {
		infos = append(infos, e.snapshot())
	}
	sort.Slice(infos, func(i, j int) bool { return infos[i].StartedAt.Before(infos[j].StartedAt) })
	return infos
}

// Close 停止所有任務、等待監控 goroutine 收尾；重複呼叫冪等。
func (m *Manager) Close() error {
	m.closeOnce.Do(func() {
		m.mu.Lock()
		m.closed = true
		m.mu.Unlock()
		m.StopAll(true)
		close(m.closedCh)

		finished := make(chan struct{})
		go func() {
			m.wg.Wait()
			close(finished)
		}()
		select {
		case <-finished:
		case <-time.After(8 * time.Second):
		}

		m.mu.Lock()
		for id, e := range m.entries {
			e.mu.Lock()
			host := e.host
			live := e.live
			e.host = nil
			e.live = false
			e.mu.Unlock()
			if host != nil {
				if live {
					_ = host.kill(true)
				}
				host.close()
			}
			delete(m.entries, id)
		}
		m.mu.Unlock()
	})
	return nil
}

// lookup 依 ID 取得 entry。
func (m *Manager) lookup(id string) (*entry, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	e, ok := m.entries[id]
	return e, ok
}

// monitor 是每個任務的監控 goroutine：等待 marker / 進程結束 / 逾時。
func (m *Manager) monitor(e *entry) {
	defer m.wg.Done()

	exitCh := make(chan struct{})
	go func() {
		if e.cmd == nil {
			close(exitCh)
			return
		}
		_ = e.cmd.Wait()
		close(exitCh)
	}()

	ticker := time.NewTicker(m.opts.MarkerPoll)
	defer ticker.Stop()

	var timeoutCh <-chan time.Time
	if e.spec.Timeout > 0 {
		timer := time.NewTimer(e.spec.Timeout)
		defer timer.Stop()
		timeoutCh = timer.C
	}

	for {
		select {
		case <-exitCh:
			// 進程結束：先確認是否已寫入 marker（腳本可能在關窗前已完成）。
			if marker, ok := readMarker(e.markerPath); ok {
				state := StateDone
				if !marker.OK {
					state = StateFailed
				}
				e.finalize(state, marker, "")
				m.startCleanup(e, exitCh)
				return
			}
			e.mu.Lock()
			stopped := e.stopped
			e.mu.Unlock()
			if stopped {
				e.finalize(StateStopped, doneMarker{OK: false, ExitCode: -1}, "已被使用者停止")
			} else {
				e.finalize(StateFailed, doneMarker{OK: false, ExitCode: -1},
					"終端視窗在完成前關閉，或腳本異常結束（找不到完成標記）")
			}
			m.startCleanup(e, exitCh)
			return
		case <-ticker.C:
			if marker, ok := readMarker(e.markerPath); ok {
				state := StateDone
				if !marker.OK {
					state = StateFailed
				}
				e.finalize(state, marker, "")
				m.startCleanup(e, exitCh)
				return
			}
		case <-timeoutCh:
			e.mu.Lock()
			e.stopped = true
			e.force = true
			host := e.host
			e.mu.Unlock()
			if host != nil {
				_ = host.kill(true)
			}
			select {
			case <-exitCh:
			case <-time.After(3 * time.Second):
			}
			e.finalize(StateFailed, doneMarker{OK: false, ExitCode: -1}, "執行逾時，已終止終端視窗")
			m.startCleanup(e, exitCh)
			return
		}
	}
}

// startCleanup 在視窗宿主退出後釋放資源（Job handle、腳本/marker 清理）。
func (m *Manager) startCleanup(e *entry, exitCh <-chan struct{}) {
	m.wg.Add(1)
	go func() {
		defer m.wg.Done()
		select {
		case <-exitCh:
		case <-m.closedCh:
			// Manager.Close：不再等待使用者關窗，直接回收宿主並清檔案。
		}
		e.mu.Lock()
		host := e.host
		e.host = nil
		e.live = false
		markerPath := e.markerPath
		scriptPath := e.scriptPath
		e.mu.Unlock()
		if host != nil {
			host.close()
		}
		if !m.opts.KeepScripts {
			_ = os.Remove(markerPath)
			_ = os.Remove(scriptPath)
		}
	}()
}

// finalize 完成任務：更新 Info/Result 並關閉 done。
//
// reason 非空時寫入 Info.Err（失敗/停止/提前關閉的原因）。
func (e *entry) finalize(state State, marker doneMarker, reason string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.waitOK {
		return
	}
	endedAt := time.Now()
	if parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(marker.EndedAt)); err == nil {
		endedAt = parsed
	}
	e.info.State = state
	e.info.EndedAt = endedAt
	e.info.ExitCode = marker.ExitCode
	e.info.FailedStep = marker.FailedStep
	e.info.Err = reason
	if state == StateFailed && reason == "" {
		e.info.Err = fmt.Sprintf("第 %d 步失敗，退出碼 %d", marker.FailedStep, marker.ExitCode)
	}
	e.result = Result{
		ID:         e.spec.ID,
		OK:         marker.OK && state == StateDone,
		ExitCode:   marker.ExitCode,
		FailedStep: marker.FailedStep,
		EndedAt:    endedAt,
		ScriptPath: e.info.ScriptPath,
	}
	e.waitOK = true
	close(e.done)
}

// snapshot 回傳目前狀態的值拷貝。
func (e *entry) snapshot() Info {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.info
}

// normalizeSpec 驗證並補上 Spec 的預設值。
func normalizeSpec(spec Spec) (Spec, error) {
	spec.ID = strings.TrimSpace(spec.ID)
	if spec.ID == "" {
		return Spec{}, fmt.Errorf("%w：ID 不可為空", ErrInvalidSpec)
	}
	if spec.Kind == 0 {
		spec.Kind = OneShot
	}
	if spec.Kind != OneShot && spec.Kind != Service && spec.Kind != Interactive {
		return Spec{}, fmt.Errorf("%w：未定義的 Kind：%d", ErrInvalidSpec, uint8(spec.Kind))
	}
	if len(spec.Commands) == 0 {
		return Spec{}, fmt.Errorf("%w：Commands 不可為空", ErrInvalidSpec)
	}
	for i := range spec.Commands {
		command := &spec.Commands[i]
		command.Path = strings.TrimSpace(command.Path)
		if command.Path == "" {
			return Spec{}, fmt.Errorf("%w：第 %d 步缺少 Path", ErrInvalidSpec, i+1)
		}
		if err := validateWindowsToken(command.Title); err != nil {
			return Spec{}, fmt.Errorf("第 %d 步標題：%w", i+1, err)
		}
	}
	return spec, nil
}

// sanitizeID 把 ID 清洗成安全檔名（只保留英數與 . _ -）。
func sanitizeID(id string) string {
	var b strings.Builder
	b.Grow(len(id))
	for _, r := range id {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '_', r == '-':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	name := strings.Trim(b.String(), "._-")
	if name == "" {
		return "term"
	}
	if len(name) > 80 {
		name = name[:80]
	}
	return name
}

// readMarker 讀取並解析 marker JSON；檔案不存在或尚未寫完時回傳 ok=false。
func readMarker(path string) (doneMarker, bool) {
	if strings.TrimSpace(path) == "" {
		return doneMarker{}, false
	}
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 {
		return doneMarker{}, false
	}
	var marker doneMarker
	if err := json.Unmarshal(data, &marker); err != nil {
		// 腳本可能正寫到一半：下一輪輪詢再試。
		return doneMarker{}, false
	}
	return marker, true
}

// writeFileAtomic 以同目錄臨時檔 + rename 原子寫入。
func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".termrun-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() { _ = os.Remove(tmpName) }
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		cleanup()
		return err
	}
	return nil
}

package runner

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// entry 是單一執行項目的內部狀態。所有可變欄位都由 mu 保護。
//
// 鎖順序約定（避免死鎖）：Manager.mu → entry.mu，絕不反向。
// 事件回呼（Subscriber / Events 通道）不得在持鎖時呼叫。
type entry struct {
	m    *Manager
	spec Spec
	opts Options

	ring  *ringBuffer
	sink  *logSink
	group *procGroup
	cmd   *exec.Cmd

	readers sync.WaitGroup

	mu            sync.Mutex
	info          Info
	stdin         io.WriteCloser
	stdinMu       sync.Mutex
	stopping      bool
	stopRequested bool
	stopForced    bool
	terminal      bool
	done          chan struct{}
	evSubs        map[chan Event]struct{}
	warnedDecode  map[StreamKind]bool
	urlsSeen      map[string]bool

	finishOnce sync.Once
}

// Manager 管理多個執行項目；可安全地被多個 goroutine 同時使用。
type Manager struct {
	opts   Options
	ctx    context.Context
	cancel context.CancelFunc

	mu      sync.Mutex
	entries map[string]*entry
	closed  bool

	subMu sync.Mutex
	subs  []Subscriber

	dispCh        chan Event
	dispWG        sync.WaitGroup
	droppedEvents atomic.Uint64

	closeOnce sync.Once
	closeErr  error
}

// NewManager 建立 Manager 並啟動事件分發 goroutine。
//
// opts 的零值會被補上預設值（環形緩衝 20000 行、寬限 5 秒、單行上限 64 KiB 等）。
// 呼叫端必須在程式結束前呼叫 Close，否則子進程與 goroutine 不會被回收。
func NewManager(opts Options) *Manager {
	o := opts.withDefaults()
	ctx, cancel := context.WithCancel(context.Background())
	m := &Manager{
		opts:    o,
		ctx:     ctx,
		cancel:  cancel,
		entries: make(map[string]*entry),
		dispCh:  make(chan Event, 1024),
	}
	m.dispWG.Add(1)
	go m.dispatchLoop()
	return m
}

// dispatchLoop 是唯一的事件分發 goroutine；逐個呼叫訂閱者並隔離 panic。
func (m *Manager) dispatchLoop() {
	defer m.dispWG.Done()
	for event := range m.dispCh {
		m.subMu.Lock()
		subs := make([]Subscriber, len(m.subs))
		copy(subs, m.subs)
		m.subMu.Unlock()
		for _, sub := range subs {
			if sub == nil {
				continue
			}
			func() {
				defer func() {
					if recovered := recover(); recovered != nil {
						// 單一訂閱者的 panic 不得拖垮 Manager。
						fmt.Fprintf(os.Stderr, "runner: subscriber panic: %v\n", recovered)
					}
				}()
				sub(event)
			}()
		}
	}
}

// dispatch 非阻塞地把事件送進分發佇列；佇列滿時丟棄並計數。
//
// Close 之後仍可能有最後的事件（例如強制終止後的終態事件）到達，
// 此時對已關閉通道發送會 panic，因此以 recover 吞掉並丟棄該事件。
func (m *Manager) dispatch(event Event) {
	defer func() {
		_ = recover()
	}()
	select {
	case m.dispCh <- event:
	default:
		m.droppedEvents.Add(1)
	}
}

// DroppedEvents 回傳因分發佇列滿而丟棄的事件數（除錯用）。
func (m *Manager) DroppedEvents() uint64 { return m.droppedEvents.Load() }

// Subscribe 註冊事件訂閱者；回傳的函式可重複呼叫以取消訂閱。
func (m *Manager) Subscribe(fn Subscriber) Unsubscribe {
	if fn == nil {
		return func() {}
	}
	m.subMu.Lock()
	m.subs = append(m.subs, fn)
	index := len(m.subs) - 1
	m.subMu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			m.subMu.Lock()
			if index < len(m.subs) {
				m.subs[index] = nil
			}
			m.subMu.Unlock()
		})
	}
}

// validateSpec 檢查 Spec 的必填欄位並把 Path 解析成可執行檔的實際路徑。
func validateSpec(spec *Spec, _ Options) error {
	if strings.TrimSpace(spec.ID) == "" {
		return errors.New("runner: spec.ID 不可為空")
	}
	if strings.TrimSpace(spec.Dir) == "" {
		return errors.New("runner: spec.Dir 不可為空")
	}
	if !filepath.IsAbs(spec.Dir) {
		return fmt.Errorf("runner: spec.Dir 必須是絕對路徑：%q", spec.Dir)
	}
	dirInfo, err := os.Stat(spec.Dir)
	if err != nil {
		return fmt.Errorf("runner: 工作目錄不存在或不可存取：%w", err)
	}
	if !dirInfo.IsDir() {
		return fmt.Errorf("runner: 工作目錄不是目錄：%q", spec.Dir)
	}
	if strings.TrimSpace(spec.Path) == "" {
		return errors.New("runner: spec.Path 不可為空")
	}
	if !filepath.IsAbs(spec.Path) {
		resolved, err := exec.LookPath(spec.Path)
		if err != nil {
			return fmt.Errorf("runner: 找不到可執行檔 %q：%w", spec.Path, err)
		}
		spec.Path = resolved
	} else {
		info, err := os.Stat(spec.Path)
		if err != nil {
			return fmt.Errorf("runner: 可執行檔不存在：%w", err)
		}
		if info.IsDir() {
			return fmt.Errorf("runner: 可執行檔是目錄：%q", spec.Path)
		}
	}
	if !spec.Kind.valid() {
		return fmt.Errorf("runner: 未定義的 Kind：%d", uint8(spec.Kind))
	}
	if spec.RingSize < 0 {
		spec.RingSize = 0
	}
	return nil
}

// Start 啟動一個外部命令並立即回傳（不等待結束）。
//
// 同 ID 的舊項目若仍在執行會回傳 ErrAlreadyRunning；已完成的舊項目會被替換。
// 啟動失敗時回傳的 Info.State 為 failed，並已分發 EventFailed。
func (m *Manager) Start(spec Spec) (Info, error) {
	if spec.Kind == 0 {
		spec.Kind = KindOneShot
	}
	if err := validateSpec(&spec, m.opts); err != nil {
		return Info{}, err
	}
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return Info{}, ErrClosed
	}
	if existing, ok := m.entries[spec.ID]; ok {
		existing.mu.Lock()
		live := !existing.terminal
		existing.mu.Unlock()
		if live {
			m.mu.Unlock()
			return Info{}, fmt.Errorf("%w: %s", ErrAlreadyRunning, spec.ID)
		}
	}
	e := newEntry(m, spec, m.opts)
	m.entries[spec.ID] = e
	m.mu.Unlock()

	if err := e.start(); err != nil {
		e.failStart(err)
		return e.snapshot(), err
	}
	return e.snapshot(), nil
}

// newEntry 建立 entry 並初始化環形緩衝與事件通道。
func newEntry(m *Manager, spec Spec, opts Options) *entry {
	ringSize := spec.RingSize
	if ringSize <= 0 {
		ringSize = opts.DefaultRing
	}
	return &entry{
		m:            m,
		spec:         spec,
		opts:         opts,
		ring:         newRingBuffer(ringSize),
		done:         make(chan struct{}),
		evSubs:       make(map[chan Event]struct{}),
		warnedDecode: make(map[StreamKind]bool),
		urlsSeen:     make(map[string]bool),
		info: Info{
			ID:       spec.ID,
			Title:    spec.Title,
			Kind:     spec.Kind,
			State:    StateStarting,
			ExitCode: -1,
		},
	}
}

// start 建立日誌落盤器、啟動子進程並開始採集輸出。
func (e *entry) start() error {
	// 先建立進程群組（Windows Job Object 需在子進程啟動前就存在）。
	group, groupErr := newProcGroup()
	cleanupGroup := func() {
		if group != nil {
			group.close()
		}
	}
	started := false
	defer func() {
		if !started {
			cleanupGroup()
		}
	}()

	// 日誌落盤器。
	switch {
	case e.spec.LogPath != "":
		sink, err := newLogSinkFile(e.spec.LogPath)
		if err != nil {
			return err
		}
		e.sink = sink
	case e.opts.LogDir != "":
		sink, err := newLogSink(e.opts.LogDir, e.spec.ID, time.Now())
		if err != nil {
			return err
		}
		e.sink = sink
	}

	cmd := exec.Command(e.spec.Path, e.spec.Args...)
	cmd.Dir = e.spec.Dir
	cmd.Env = mergeEnv(os.Environ(), e.spec.Env)
	cmd.SysProcAttr = sysProcAttr()

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("runner: 建立 stdout 管道失敗：%w", err)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return fmt.Errorf("runner: 建立 stderr 管道失敗：%w", err)
	}
	if e.spec.StdinPipe {
		stdin, err := cmd.StdinPipe()
		if err != nil {
			return fmt.Errorf("runner: 建立 stdin 管道失敗：%w", err)
		}
		e.mu.Lock()
		e.stdin = stdin
		e.mu.Unlock()
	}

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("runner: 啟動子進程失敗：%w", err)
	}
	e.cmd = cmd

	// 子進程啟動後立即加入群組（存在極小的賦值前窗口，見 §2.5.4 已知限制）。
	if group != nil {
		if assignErr := group.assign(cmd.Process); assignErr != nil {
			e.systemLine("[warn] 無法將子進程加入進程樹群組，停止時將改用兜底方案：" + assignErr.Error())
		}
		e.mu.Lock()
		e.group = group
		e.mu.Unlock()
	} else if groupErr != nil {
		e.systemLine("[warn] 無法建立進程樹群組，停止時將改用兜底方案：" + groupErr.Error())
	}

	e.mu.Lock()
	e.info.State = StateRunning
	e.info.PID = cmd.Process.Pid
	e.info.StartedAt = time.Now()
	if e.sink != nil {
		e.info.LogPath = e.sink.pathValue()
	}
	e.mu.Unlock()

	e.emitStatus(Event{Type: EventStarted, Info: e.snapshot()})

	maxLine := e.opts.MaxLineBytes
	e.readers.Add(2)
	go func() {
		defer e.readers.Done()
		pumpStream(e.m.ctx.Done(), stdout, maxLine, e.rawHandler(StreamStdout))
	}()
	go func() {
		defer e.readers.Done()
		pumpStream(e.m.ctx.Done(), stderr, maxLine, e.rawHandler(StreamStderr))
	}()
	go e.waitExit()
	started = true
	return nil
}

// pumpStream 從 r 讀取位元組並切成行，透過 onLine 回呼輸出。
//
// 閒置 partialLineFlush 後會把目前殘餘內容當作一行輸出（進度條等場景）；
// done 關閉時立即收尾。
func pumpStream(done <-chan struct{}, r io.Reader, maxLine int, onLine func([]byte)) {
	buffer := &lineBuffer{max: maxLine}
	chunks := make(chan []byte, 4)
	go func() {
		defer close(chunks)
		buf := make([]byte, 32*1024)
		for {
			n, err := r.Read(buf)
			if n > 0 {
				chunk := make([]byte, n)
				copy(chunk, buf[:n])
				select {
				case chunks <- chunk:
				case <-done:
					return
				}
			}
			if err != nil {
				return
			}
		}
	}()

	timer := time.NewTimer(partialLineFlush)
	if !timer.Stop() {
		<-timer.C
	}
	defer timer.Stop()

	flush := func() {
		if pending, ok := buffer.takePending(); ok {
			onLine(pending)
		}
	}
	for {
		select {
		case chunk, ok := <-chunks:
			if !ok {
				flush()
				return
			}
			for _, line := range buffer.feed(chunk) {
				onLine(line)
			}
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			timer.Reset(partialLineFlush)
		case <-timer.C:
			flush()
			timer.Reset(partialLineFlush)
		case <-done:
			flush()
			return
		}
	}
}

// rawHandler 回傳把原始位元組解碼、入緩衝、落盤並分發的處理函式。
func (e *entry) rawHandler(stream StreamKind) func([]byte) {
	return func(raw []byte) {
		text, failed := decodeLine(raw)
		e.appendLine(stream, text)
		if !failed {
			return
		}
		e.mu.Lock()
		warned := e.warnedDecode[stream]
		e.warnedDecode[stream] = true
		e.mu.Unlock()
		if !warned {
			e.systemLine("[decode] 輸出編碼無法辨識，已以替換字元顯示（" + stream.String() + "）")
		}
	}
}

// appendLine 把一行寫入環形緩衝、落盤並分發 EventLog。
func (e *entry) appendLine(stream StreamKind, text string) {
	e.mu.Lock()
	if e.terminal {
		e.mu.Unlock()
		return
	}
	line := e.ring.append(stream, time.Now(), text)
	detect := e.spec.DetectURL
	e.mu.Unlock()

	if e.sink != nil {
		e.sink.write(line)
	}
	snapshot := e.snapshot()
	e.m.dispatch(Event{Type: EventLog, Info: snapshot, Line: &line})

	if detect {
		e.maybeEmitURL(text)
	}
}

// systemLine 寫入一行 runner 產生的系統訊息。
func (e *entry) systemLine(text string) {
	e.mu.Lock()
	if e.terminal {
		e.mu.Unlock()
		return
	}
	line := e.ring.append(StreamSystem, time.Now(), text)
	e.mu.Unlock()
	if e.sink != nil {
		e.sink.write(line)
	}
	e.m.dispatch(Event{Type: EventLog, Info: e.snapshot(), Line: &line})
}

// maybeEmitURL 在一行輸出中尋找本機 URL，首次出現時分發 EventURL。
func (e *entry) maybeEmitURL(text string) {
	url, ok := detectURL(text)
	if !ok {
		return
	}
	e.mu.Lock()
	if e.terminal || e.urlsSeen[url] {
		e.mu.Unlock()
		return
	}
	e.urlsSeen[url] = true
	e.info.URL = url
	snapshot := e.info
	e.mu.Unlock()
	e.emitStatus(Event{Type: EventURL, Info: snapshot})
}

// waitExit 等待讀取器收尾與子進程結束，然後 finalize。
func (e *entry) waitExit() {
	waitErr := e.cmd.Wait()
	// 讓讀取器收尾（正常情況子進程結束後管道即 EOF）。
	waitGroupWithTimeout(&e.readers, 2*time.Second)
	e.finish(waitErr)
}

// waitGroupWithTimeout 等待 wg 完成，最多等 d；回傳是否在時限內完成。
func waitGroupWithTimeout(wg *sync.WaitGroup, d time.Duration) bool {
	complete := make(chan struct{})
	go func() {
		wg.Wait()
		close(complete)
	}()
	select {
	case <-complete:
		return true
	case <-time.After(d):
		return false
	}
}

// finish 依子進程結束結果完成狀態機遷移、落盤收尾與終態事件。
func (e *entry) finish(waitErr error) {
	e.finishOnce.Do(func() {
		exitCode := 0
		var exitErr *exec.ExitError
		switch {
		case waitErr == nil:
			exitCode = 0
		case errors.As(waitErr, &exitErr):
			exitCode = exitErr.ExitCode()
		default:
			exitCode = -1
		}

		e.mu.Lock()
		if e.terminal {
			e.mu.Unlock()
			return
		}
		userStop := e.stopRequested
		forced := e.stopForced
		e.mu.Unlock()

		if userStop {
			e.systemLine("[stopped] 已依停止請求結束")
		}
		e.systemLine(fmt.Sprintf("[exited] code=%d", exitCode))

		state := StateExited
		errKind := ""
		errMsg := ""
		switch {
		case forced && exitCode != 0:
			state = StateFailed
			errKind = ErrKindKilled
			errMsg = "子進程被強制終止"
		case userStop:
			state = StateExited
		case waitErr == nil:
			state = StateExited
		default:
			state = StateFailed
			errKind = ErrKindExit
			errMsg = fmt.Sprintf("子進程退出碼 %d", exitCode)
		}

		dropped := uint64(0)
		if e.sink != nil {
			dropped = e.sink.droppedCount()
		}
		if dropped > 0 {
			e.systemLine(fmt.Sprintf("[log] 因落盤佇列已滿丟棄 %d 行", dropped))
		}

		success := state == StateExited
		finalPath := ""
		if e.sink != nil {
			path, err := e.sink.finish(success, e.opts.KeepLogFiles, e.opts.MaxLogFiles)
			if err != nil {
				e.systemLine("[warn] 日誌落盤收尾失敗：" + err.Error())
			}
			finalPath = path
		}

		e.mu.Lock()
		e.terminal = true
		e.info.State = state
		e.info.ExitCode = exitCode
		e.info.EndedAt = time.Now()
		e.info.Err = errMsg
		e.info.ErrKind = errKind
		e.info.LogPath = finalPath
		if e.stdin != nil {
			_ = e.stdin.Close()
			e.stdin = nil
		}
		subs := e.takeSubscribersLocked()
		snapshot := e.info
		e.mu.Unlock()

		event := Event{Type: EventStopped, Info: snapshot}
		if state == StateFailed {
			event = Event{Type: EventFailed, Info: snapshot}
		}
		for ch := range subs {
			sendStatusEvent(ch, event)
			close(ch)
		}
		e.m.dispatch(event)
		e.mu.Lock()
		group := e.group
		e.group = nil
		e.mu.Unlock()
		if group != nil {
			group.close()
		}
		close(e.done)
	})
}

// failStart 處理啟動前的失敗：寫入失敗訊息、落盤、分發 EventFailed。
func (e *entry) failStart(cause error) {
	e.finishOnce.Do(func() {
		e.systemLine("[failed] 啟動失敗：" + cause.Error())
		finalPath := ""
		if e.sink != nil {
			path, _ := e.sink.finish(false, e.opts.KeepLogFiles, e.opts.MaxLogFiles)
			finalPath = path
		}
		e.mu.Lock()
		e.terminal = true
		e.info.State = StateFailed
		e.info.Err = cause.Error()
		e.info.ErrKind = ErrKindStart
		e.info.ExitCode = -1
		e.info.EndedAt = time.Now()
		e.info.LogPath = finalPath
		if e.stdin != nil {
			_ = e.stdin.Close()
			e.stdin = nil
		}
		subs := e.takeSubscribersLocked()
		snapshot := e.info
		e.mu.Unlock()

		event := Event{Type: EventFailed, Info: snapshot}
		for ch := range subs {
			sendStatusEvent(ch, event)
			close(ch)
		}
		e.m.dispatch(event)
		e.mu.Lock()
		group := e.group
		e.group = nil
		e.mu.Unlock()
		if group != nil {
			group.close()
		}
		close(e.done)
	})
}

// takeSubscribersLocked 取出並清空事件訂閱通道（呼叫端必須持有 e.mu）。
func (e *entry) takeSubscribersLocked() map[chan Event]struct{} {
	subs := e.evSubs
	e.evSubs = make(map[chan Event]struct{})
	return subs
}

// sendStatusEvent 對狀態通道做「滿了就丟最舊」的非阻塞投遞。
func sendStatusEvent(ch chan Event, event Event) {
	for attempt := 0; attempt < 8; attempt++ {
		select {
		case ch <- event:
			return
		default:
		}
		select {
		case <-ch:
		default:
		}
	}
}

// emitStatus 把狀態事件廣播給 Events 訂閱者，並分發給 Subscribe 訂閱者。
func (e *entry) emitStatus(event Event) {
	e.mu.Lock()
	subs := make([]chan Event, 0, len(e.evSubs))
	for ch := range e.evSubs {
		subs = append(subs, ch)
	}
	e.mu.Unlock()
	for _, ch := range subs {
		sendStatusEvent(ch, event)
	}
	e.m.dispatch(event)
}

// snapshot 回傳目前狀態的值拷貝。
func (e *entry) snapshot() Info {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.info
}

// grace 回傳此項目的停止寬限。
func (e *entry) grace() time.Duration {
	if e.spec.GraceTimeout > 0 {
		return e.spec.GraceTimeout
	}
	return e.opts.DefaultGrace
}

// stop 執行停止流程；force 為 true 時直接強制終止進程樹。
func (e *entry) stop(force bool) error {
	e.mu.Lock()
	if e.terminal {
		e.mu.Unlock()
		return nil
	}
	if e.stopping {
		done := e.done
		grace := e.grace()
		e.mu.Unlock()
		select {
		case <-done:
			return nil
		case <-time.After(grace + 5*time.Second):
			return fmt.Errorf("%w: %s", ErrStopTimeout, e.spec.ID)
		}
	}
	e.stopping = true
	e.stopRequested = true
	if force {
		e.stopForced = true
	}
	grace := e.grace()
	done := e.done
	e.mu.Unlock()

	go func() {
		if force {
			e.kill(true)
			return
		}
		e.kill(false)
		select {
		case <-done:
			return
		case <-time.After(grace):
		}
		e.mu.Lock()
		alreadyDone := e.terminal
		if !alreadyDone {
			e.stopForced = true
		}
		e.mu.Unlock()
		if !alreadyDone {
			e.kill(true)
		}
	}()

	select {
	case <-done:
		return nil
	case <-time.After(grace + 5*time.Second):
		e.mu.Lock()
		e.info.Err = "停止逾時，無法確認子進程已退出"
		e.info.ErrKind = ErrKindLost
		e.mu.Unlock()
		return fmt.Errorf("%w: %s", ErrStopTimeout, e.spec.ID)
	}
}

// kill 對進程樹發出終止；force 為 true 時立即強殺。
func (e *entry) kill(force bool) {
	e.mu.Lock()
	group := e.group
	pid := e.info.PID
	e.mu.Unlock()
	if group != nil {
		if err := group.kill(force); err == nil {
			return
		}
	}
	if pid > 0 {
		_ = killProcessFallback(pid, force)
	}
}

// Stop 停止指定項目並等待其結束（最多 grace+5s）。
//
// 已結束的項目回傳 nil（冪等）；不存在回傳 ErrNotFound；停止請求重入會等待同一結果。
func (m *Manager) Stop(id string, force bool) error {
	entry, ok := m.lookup(id)
	if !ok {
		return fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	return entry.stop(force)
}

// lookup 依 ID 取得 entry。
func (m *Manager) lookup(id string) (*entry, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	entry, ok := m.entries[id]
	return entry, ok
}

// StopAll 停止所有存活項目。
//
// grace 是所有項目共用的整體寬限（<=0 使用 DefaultGrace）；grace 過後仍未退出者
// 會被強制終止。force 為 true 時直接強殺。
func (m *Manager) StopAll(grace time.Duration, force bool) error {
	m.mu.Lock()
	targets := make([]*entry, 0, len(m.entries))
	for _, entry := range m.entries {
		entry.mu.Lock()
		live := !entry.terminal
		entry.mu.Unlock()
		if live {
			targets = append(targets, entry)
		}
	}
	m.mu.Unlock()
	if len(targets) == 0 {
		return nil
	}
	if grace <= 0 {
		grace = m.opts.DefaultGrace
	}
	errs := make([]error, len(targets))
	var wg sync.WaitGroup
	for i, item := range targets {
		wg.Add(1)
		go func(index int, target *entry) {
			defer wg.Done()
			errs[index] = target.stop(force)
		}(i, item)
	}
	complete := make(chan struct{})
	go func() {
		wg.Wait()
		close(complete)
	}()
	deadline := grace + 2*m.opts.DefaultGrace + 3*time.Second
	select {
	case <-complete:
	case <-time.After(deadline):
		// 逾時：強制清掃仍存活的項目，再等最多 3 秒。
		for _, entry := range targets {
			entry.mu.Lock()
			live := !entry.terminal
			entry.mu.Unlock()
			if live {
				entry.kill(true)
			}
		}
		waitGroupWithTimeout(&wg, 3*time.Second)
	}
	var joined []error
	for _, err := range errs {
		if err != nil {
			joined = append(joined, err)
		}
	}
	return errors.Join(joined...)
}

// Wait 等待指定項目進入終態；ctx 取消時回傳 ctx.Err()。
func (m *Manager) Wait(ctx context.Context, id string) (Info, error) {
	entry, ok := m.lookup(id)
	if !ok {
		return Info{}, fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	select {
	case <-entry.done:
		return entry.snapshot(), nil
	case <-ctx.Done():
		return entry.snapshot(), ctx.Err()
	}
}

// Info 回傳指定項目的狀態快照。
func (m *Manager) Info(id string) (Info, bool) {
	entry, ok := m.lookup(id)
	if !ok {
		return Info{}, false
	}
	return entry.snapshot(), true
}

// List 回傳所有項目的狀態快照，依 StartedAt 遞增排序。
func (m *Manager) List() []Info {
	m.mu.Lock()
	entries := make([]*entry, 0, len(m.entries))
	for _, entry := range m.entries {
		entries = append(entries, entry)
	}
	m.mu.Unlock()
	infos := make([]Info, 0, len(entries))
	for _, entry := range entries {
		infos = append(infos, entry.snapshot())
	}
	sort.Slice(infos, func(i, j int) bool {
		return infos[i].StartedAt.Before(infos[j].StartedAt)
	})
	return infos
}

// Logs 回傳指定項目 Seq 大於 sinceSeq 的日誌分頁；max<=0 表示全部。
func (m *Manager) Logs(id string, sinceSeq uint64, max int) LogPage {
	entry, ok := m.lookup(id)
	if !ok {
		return LogPage{}
	}
	entry.mu.Lock()
	defer entry.mu.Unlock()
	return entry.ring.page(sinceSeq, max)
}

// HeadSeq 回傳指定項目緩衝中最舊的 Seq（0 表示空或不存在）。
func (m *Manager) HeadSeq(id string) uint64 {
	entry, ok := m.lookup(id)
	if !ok {
		return 0
	}
	entry.mu.Lock()
	defer entry.mu.Unlock()
	return entry.ring.headSeq()
}

// TailSeq 回傳指定項目緩衝中最新的 Seq（0 表示空或不存在）。
func (m *Manager) TailSeq(id string) uint64 {
	entry, ok := m.lookup(id)
	if !ok {
		return 0
	}
	entry.mu.Lock()
	defer entry.mu.Unlock()
	return entry.ring.tailSeq()
}

// SendStdin 把文字寫入指定項目的 stdin（呼叫端負責換行，例如 "r\n"）。
//
// 只有 KindInteractive 且 Spec.StdinPipe=true 的項目可用，否則 ErrNoStdin。
func (m *Manager) SendStdin(id string, text string) error {
	entry, ok := m.lookup(id)
	if !ok {
		return fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	if entry.spec.Kind != KindInteractive {
		return fmt.Errorf("%w: %s", ErrNoStdin, id)
	}
	entry.stdinMu.Lock()
	defer entry.stdinMu.Unlock()
	entry.mu.Lock()
	stdin := entry.stdin
	terminal := entry.terminal
	entry.mu.Unlock()
	if stdin == nil || terminal {
		return fmt.Errorf("%w: %s", ErrNoStdin, id)
	}
	if _, err := io.WriteString(stdin, text); err != nil {
		return fmt.Errorf("runner: 寫入 stdin 失敗：%w", err)
	}
	return nil
}

// WriteStdin 是 SendStdin 的相容包裝（早期契約名稱），新程式碼請用 SendStdin。
func (m *Manager) WriteStdin(id string, data []byte) error {
	return m.SendStdin(id, string(data))
}

// Events 回傳指定項目的狀態事件通道。
//
// 通道只接收狀態事件（Started/URL/Stopped/Failed），不含逐行日誌；緩衝 32，
// 滿時丟棄最舊的非終態事件。通道在項目進入終態後關閉，呼叫端可據此結束讀取。
func (m *Manager) Events(id string) (<-chan Event, Unsubscribe) {
	out := make(chan Event, 32)
	entry, ok := m.lookup(id)
	if !ok {
		close(out)
		return out, func() {}
	}
	entry.mu.Lock()
	if entry.terminal {
		entry.mu.Unlock()
		close(out)
		return out, func() {}
	}
	entry.evSubs[out] = struct{}{}
	entry.mu.Unlock()

	var once sync.Once
	unsubscribe := func() {
		once.Do(func() {
			entry.mu.Lock()
			if _, exists := entry.evSubs[out]; exists {
				delete(entry.evSubs, out)
				close(out)
			}
			entry.mu.Unlock()
		})
	}
	return out, unsubscribe
}

// Close 關閉 Manager：停止所有項目、flush 日誌、關閉事件分發。
//
// 重複呼叫冪等並回傳相同結果。
func (m *Manager) Close() error {
	m.closeOnce.Do(func() {
		m.mu.Lock()
		m.closed = true
		entries := make([]*entry, 0, len(m.entries))
		for _, entry := range m.entries {
			entries = append(entries, entry)
		}
		m.mu.Unlock()

		m.cancel()
		m.closeErr = m.StopAll(0, true)

		// 最後清掃：確保所有 entry 收尾（含仍存活的極端情況）。
		for _, entry := range entries {
			select {
			case <-entry.done:
			case <-time.After(3 * time.Second):
				entry.kill(true)
				entry.mu.Lock()
				if entry.group != nil {
					entry.group.close()
					entry.group = nil
				}
				entry.mu.Unlock()
			}
		}
		close(m.dispCh)
		m.dispWG.Wait()
	})
	return m.closeErr
}

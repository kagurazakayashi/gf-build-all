package app

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/kagurazakayashi/gf-build-all/internal/build"
	"github.com/kagurazakayashi/gf-build-all/internal/i18n"
	"github.com/kagurazakayashi/gf-build-all/internal/runner"
)

// 應用自訂的 Job 種類（build.Kind 是 string，可容納構建以外的動作）。
const (
	// kindBackendRun 是啟動後端服務的 Job。
	kindBackendRun build.Kind = "backend-run"
	// kindInstall 是安裝自身 exe 的 Job。
	kindInstall build.Kind = "install"
)

// 日誌落盤相關常數。
const (
	// logQueueSize 是每個 Job 落盤佇列容量；滿了丟棄並累計。
	logQueueSize = 4096
	// maxKeptJobs 是記憶體中保留的已完成 Job 數量上限。
	maxKeptJobs = 64
	// hardLogFileCap 是日誌檔硬上限（超過時刪最舊，失敗任務優先保留）。
	hardLogFileCap = 500
)

// ansiPattern 用於落盤時剝離 ANSI 轉義序列（SGR 與 OSC）。
var ansiPattern = regexp.MustCompile("\x1b(?:\\[[0-9;?]*[ -/]*[@-~]|\\][^\x07]*\x07|[@-Z\\\\-_])")

// jobManager 負責把 build.Plan 映射為 runner 條目執行、聚合 Job 日誌、
// 落盤、狀態事件推送與保留策略清理。
type jobManager struct {
	mgr    *runner.Manager
	bus    *Bus
	bundle *i18n.Bundle
	lang   func() i18n.Lang
	dirs   DirInfo

	logKeep     bool
	maxLogFiles int
	ringSize    int
	onDone      func(JobInfo)
	extraEnv    func() []string

	mu         sync.Mutex
	jobs       map[string]*jobEntry
	order      []string // 新到舊
	active     map[string]*jobEntry
	nextNum    uint64
	failedLogs map[string]bool // 本次執行失敗任務的日誌檔（永久保留）
}

// jobConfig 是 jobManager 的建構參數。
type jobConfig struct {
	Runner      *runner.Manager
	Bus         *Bus
	Bundle      *i18n.Bundle
	Lang        func() i18n.Lang
	Dirs        DirInfo
	LogKeep     bool
	MaxLogFiles int
	RingSize    int
	OnDone      func(JobInfo)
	ExtraEnv    func() []string
}

// newJobManager 建立 Job 管理器並訂閱 runner 事件。
func newJobManager(cfg jobConfig) *jobManager {
	jm := &jobManager{
		mgr:         cfg.Runner,
		bus:         cfg.Bus,
		bundle:      cfg.Bundle,
		lang:        cfg.Lang,
		dirs:        cfg.Dirs,
		logKeep:     cfg.LogKeep,
		maxLogFiles: cfg.MaxLogFiles,
		ringSize:    cfg.RingSize,
		onDone:      cfg.OnDone,
		extraEnv:    cfg.ExtraEnv,
		jobs:        make(map[string]*jobEntry),
		active:      make(map[string]*jobEntry),
		failedLogs:  make(map[string]bool),
	}
	if jm.maxLogFiles <= 0 {
		jm.maxLogFiles = 50
	}
	if jm.ringSize <= 0 {
		jm.ringSize = 20000
	}
	if jm.mgr != nil {
		jm.mgr.Subscribe(jm.onRunnerEvent)
	}
	return jm
}

// tr 以當前語言取文案（lang 為 nil 時回退 key）。
func (jm *jobManager) tr(key string, args ...any) string {
	if jm.bundle == nil || jm.lang == nil {
		return key
	}
	return jm.bundle.T(jm.lang(), key, args...)
}

// jobEntry 是單一 Job 的記憶體狀態。
//
// 落盤佇列的結束採用「停止信號 + WaitGroup 式等待」而非關閉 channel：
//   - logStop 由 finishJob 經 sync.Once 關閉，代表不再接受新的落盤行；
//   - appendLine 以 select 同時監聽 logStop 與送出，確保任何時刻都不會
//     向已關閉的 channel 發送（避免 send-on-closed-channel panic）；
//   - logLoop 收到 logStop 後先把佇列中已排入的行寫完，再關檔並關閉
//     logDone，finishJob 等到 logDone 之後才進行後續收尾。
type jobEntry struct {
	mu          sync.Mutex
	manager     *jobManager
	info        JobInfo
	lines       []JobLine
	headSeq     uint64
	tailSeq     uint64
	nextSeq     uint64
	dropped     uint64
	limit       int
	stopping    bool
	cancel      context.CancelFunc
	done        chan struct{}
	logCh       chan string
	logStop     chan struct{} // 關閉 = 停止接受落盤行
	logStopOnce sync.Once     // 保證 logStop 只關一次
	logDone     chan struct{} // 關閉 = logLoop 已退出並完成 flush
	logPath     string
	runnerOf    map[string]int // runner 條目 ID → 步驟索引
	stepOf      int            // 目前步驟索引（-1 = Job 級）
}

// appendLine 追加一行日誌（限制環形上限、累計丟棄、寫入落盤佇列）。
//
// 落盤佇列可能已進入停止狀態（Job 收尾中）或已滿：兩者都只丟棄該行、
// 不阻塞行程輸出採集，也不向已停止的佇列發送。
func (j *jobEntry) appendLine(step int, stream runner.StreamKind, at time.Time, text string) JobLine {
	j.mu.Lock()
	if j.nextSeq == 0 {
		j.nextSeq = 1
	}
	seq := j.nextSeq
	j.nextSeq++
	if j.limit > 0 && len(j.lines) >= j.limit {
		// 丟棄最舊一行。
		j.lines = j.lines[1:]
		j.dropped++
	}
	line := JobLine{Seq: seq, Step: step, Stream: stream, Time: at, Text: text}
	j.lines = append(j.lines, line)
	if j.headSeq == 0 {
		j.headSeq = seq
	}
	j.tailSeq = seq
	ch := j.logCh
	stop := j.logStop
	j.mu.Unlock()
	if ch == nil || stop == nil {
		return line
	}
	// 先確認尚未停止，再嘗試非阻塞送出；避免向已停止的佇列寫入。
	select {
	case <-stop:
		return line
	default:
	}
	select {
	case ch <- formatLogLine(at, stream, step, text):
	default:
		// 落盤佇列已滿：丟棄此行（不阻塞行程輸出採集）。
	}
	return line
}

// formatLogLine 產生落盤行：`<ts>\t<STREAM>\t[step N|job] text`（已剝離 ANSI）。
func formatLogLine(at time.Time, stream runner.StreamKind, step int, text string) string {
	prefix := "[job]"
	if step >= 0 {
		prefix = "[step " + strconv.Itoa(step+1) + "]"
	}
	clean := ansiPattern.ReplaceAllString(text, "")
	clean = strings.ReplaceAll(clean, "\t", "\\t")
	return at.Format("2006-01-02T15:04:05.000Z07:00") + "\t" + stream.String() + "\t" + prefix + " " + clean
}

// logLoop 是單一 Job 的落盤 goroutine。
//
// channel 與停止信號在啟動時拷貝為區域變數，避免與 finishJob 對欄位的
// 讀寫競爭；收到停止信號後會把佇列中已排入的行排空，確保收尾前日誌完整。
func (j *jobEntry) logLoop(file *os.File) {
	defer close(j.logDone)
	w := bufio.NewWriterSize(file, 32*1024)
	ch := j.logCh
	stop := j.logStop
	writeLine := func(line string) bool {
		if _, err := w.WriteString(line); err != nil {
			return false
		}
		return w.WriteByte('\n') == nil
	}
	drain := func() {
		for {
			select {
			case line := <-ch:
				if !writeLine(line) {
					return
				}
			default:
				return
			}
		}
	}
	running := true
	for running {
		select {
		case line := <-ch:
			if !writeLine(line) {
				running = false
			}
		case <-stop:
			running = false
		}
	}
	// 停止後排空佇列（appendLine 可能已在停止前送出若干行）。
	drain()
	_ = w.Flush()
	_ = file.Sync()
	_ = file.Close()
}

// newJob 建立 Job 條目（含日誌檔）。
func (jm *jobManager) newJob(kind build.Kind, title string, plan *build.Plan) *jobEntry {
	now := time.Now()
	jm.mu.Lock()
	jm.nextNum++
	num := jm.nextNum
	jm.mu.Unlock()
	id := fmt.Sprintf("%s-%s-%d", sanitizeID(string(kind)), now.Format("20060102-150405"), num)

	j := &jobEntry{
		info: JobInfo{
			ID:        id,
			Kind:      kind,
			Title:     title,
			State:     JobRunning,
			StartedAt: now,
		},
		limit:    jm.currentRingSize(),
		done:     make(chan struct{}),
		runnerOf: make(map[string]int),
		stepOf:   -1,
		// 預設（不落盤）即為「已停止」狀態：logStop 已關閉、logDone 已關閉。
		logStop: make(chan struct{}),
		logDone: make(chan struct{}),
	}
	close(j.logStop)
	close(j.logDone)
	if plan != nil {
		j.info.Steps = make([]StepStatus, len(plan.Steps))
		for i := range plan.Steps {
			j.info.Steps[i] = StepStatus{Name: plan.Steps[i].Name, State: runner.StateIdle}
		}
	}
	if jm.dirs.LogDir != "" {
		path := filepath.Join(jm.dirs.LogDir, id+"-"+now.Format("20060102-150405")+".log")
		if file, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600); err == nil {
			j.logPath = path
			j.logCh = make(chan string, logQueueSize)
			j.logStop = make(chan struct{})
			j.logDone = make(chan struct{})
			go j.logLoop(file)
			j.mu.Lock()
			j.info.LogPath = path
			j.mu.Unlock()
		}
	}
	return j
}

// sanitizeID 清洗 ID 中的非安全字元。
func sanitizeID(id string) string {
	var b strings.Builder
	for _, r := range id {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_', r == '.':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	if b.Len() == 0 {
		return "job"
	}
	return b.String()
}

// StartPlan 非同步執行一個構建 Plan，回傳 Job ID。
func (jm *jobManager) StartPlan(plan *build.Plan) (string, error) {
	if plan == nil {
		return "", errors.New("plan 為 nil")
	}
	title := plan.Title
	if title == "" {
		title = jm.kindTitle(plan.Kind)
	}
	j := jm.newJob(plan.Kind, title, plan)
	ctx, cancel := context.WithCancel(context.Background())
	j.cancel = cancel
	jm.trackActive(j)
	go jm.runPlan(ctx, j, plan)
	return j.info.ID, nil
}

// StartSingle 以單一步驟執行一個 build.CmdSpec（服務/腳本/除錯/安裝等）。
func (jm *jobManager) StartSingle(kind build.Kind, title string, spec build.CmdSpec) (string, error) {
	plan := &build.Plan{
		Kind:  kind,
		Title: title,
		Steps: []build.Step{{Name: title, Op: build.OpCmd, Cmd: spec}},
	}
	return jm.StartPlan(plan)
}

// runnerKind 將 build.CmdKind 映射為 runner.Kind（零值視為一次性命令）。
func runnerKind(kind build.CmdKind) runner.Kind {
	switch kind {
	case build.CmdService:
		return runner.KindService
	case build.CmdInteractive:
		return runner.KindInteractive
	default:
		return runner.KindOneShot
	}
}

// runPlan 是 Job 的執行主迴圈（獨立 goroutine）。
func (jm *jobManager) runPlan(ctx context.Context, j *jobEntry, plan *build.Plan) {
	defer func() {
		if r := recover(); r != nil {
			jm.finishJob(j, JobFailed, fmt.Sprintf("panic: %v", r))
		}
	}()

	jm.publishJob(EvJobStarted, j)
	for _, warning := range plan.Warnings {
		j.appendLine(-1, runner.StreamSystem, time.Now(), "[job] "+warning)
	}

	finalState := JobDone
	finalErr := ""
	total := len(plan.Steps)
	for i := range plan.Steps {
		step := plan.Steps[i]
		if j.isStopping() {
			finalState = JobCanceled
			break
		}
		j.setStep(i, runner.StateStarting, "")
		// stepOf 會被 SendStdin 在 UI 執行緒（持 j.mu）讀取，故寫入也必須持鎖。
		j.mu.Lock()
		j.stepOf = i
		j.mu.Unlock()
		jm.writeStepHeader(j, i, total, step)

		stepErr := jm.runStep(ctx, j, i, step)
		if stepErr != nil {
			if j.isStopping() || errors.Is(stepErr, context.Canceled) {
				finalState = JobCanceled
				j.setStep(i, runner.StateExited, "")
				j.appendLine(-1, runner.StreamSystem, time.Now(), "[job] "+jm.tr("notice.taskStopped", "task", step.Name))
				break
			}
			if step.Optional {
				j.setStep(i, runner.StateFailed, stepErr.Error())
				j.appendLine(-1, runner.StreamSystem, time.Now(),
					"[job] "+jm.tr("console.processFailed", "reason", stepErr.Error()))
				continue
			}
			finalState = JobFailed
			finalErr = stepErr.Error()
			j.setStep(i, runner.StateFailed, stepErr.Error())
			j.appendLine(-1, runner.StreamSystem, time.Now(), "[job] "+jm.tr("build.stepFailed", "name", step.Name))
			break
		}
		j.setStep(i, runner.StateExited, "")
	}
	j.appendLine(-1, runner.StreamSystem, time.Now(),
		"[job] "+jm.tr("status.finishedWithDuration", "duration", formatDuration(time.Since(j.startedAt()))))
	jm.finishJob(j, finalState, finalErr)
}

// runStep 執行單一步驟並回傳錯誤（nil 表示成功）。
func (jm *jobManager) runStep(ctx context.Context, j *jobEntry, index int, step build.Step) (err error) {
	stepCtx := ctx
	if step.Timeout > 0 {
		var cancel context.CancelFunc
		stepCtx, cancel = context.WithTimeout(ctx, step.Timeout)
		defer cancel()
	}
	switch step.Op {
	case build.OpFunc:
		if step.Fn == nil {
			return errors.New("步驟缺少 OpFunc 實作")
		}
		emit := func(text string) {
			if text == "" {
				return
			}
			for _, raw := range strings.Split(strings.TrimRight(text, "\r\n"), "\n") {
				j.appendLine(index, runner.StreamSystem, time.Now(), raw)
			}
		}
		defer func() {
			if r := recover(); r != nil {
				err = fmt.Errorf("步驟發生 panic: %v", r)
			}
		}()
		return step.Fn(stepCtx, emit)
	case build.OpCmd:
		// 這裡是 build.CmdSpec → runner.Spec 的唯一映射點。
		spec := runner.Spec{
			ID:        fmt.Sprintf("%s#%d", j.info.ID, index),
			Title:     step.Name,
			Dir:       step.Cmd.Dir,
			Path:      step.Cmd.Path,
			Args:      append([]string(nil), step.Cmd.Args...),
			Env:       append(append([]string(nil), step.Cmd.Env...), jm.extraEnvList()...),
			Kind:      runnerKind(step.Cmd.Kind),
			StdinPipe: step.Cmd.StdinPipe,
			DetectURL: step.Cmd.DetectURL,
			RingSize:  jm.currentRingSize(),
		}
		j.mu.Lock()
		j.runnerOf[spec.ID] = index
		j.mu.Unlock()
		if jm.mgr == nil {
			return errors.New("runner 管理器未初始化")
		}
		if _, startErr := jm.mgr.Start(spec); startErr != nil {
			return startErr
		}
		info, waitErr := jm.mgr.Wait(stepCtx, spec.ID)
		if waitErr != nil {
			if errors.Is(waitErr, context.DeadlineExceeded) {
				_ = jm.mgr.Stop(spec.ID, true)
				return fmt.Errorf("步驟逾時：%s", step.Name)
			}
			if errors.Is(waitErr, context.Canceled) {
				_ = jm.mgr.Stop(spec.ID, false)
				return context.Canceled
			}
			// Wait 失敗但行程可能仍在：保守判定為失敗。
			return waitErr
		}
		if info.State == runner.StateFailed {
			if containsInt(step.IgnoreExitCodes, info.ExitCode) {
				j.setStep(index, runner.StateExited, "")
				return nil
			}
			errText := info.Err
			if errText == "" {
				errText = fmt.Sprintf("exit code %d", info.ExitCode)
			}
			return errors.New(errText)
		}
		return nil
	default:
		return fmt.Errorf("未知步驟種類：%d", step.Op)
	}
}

// setStep 更新步驟狀態並推送 EvJobStep。
func (j *jobEntry) setStep(index int, state runner.State, errText string) {
	j.mu.Lock()
	if index >= 0 && index < len(j.info.Steps) {
		j.info.Steps[index].State = state
		if errText != "" {
			j.info.Steps[index].Err = errText
		}
	}
	info := j.infoCopyLocked()
	j.mu.Unlock()
	if j.manager != nil {
		j.manager.publishInfo(EvJobStep, info)
	}
}

// startedAt 回傳 Job 開始時間。
func (j *jobEntry) startedAt() time.Time {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.info.StartedAt
}

// isStopping 回傳是否已請求停止。
func (j *jobEntry) isStopping() bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.stopping || j.info.State == JobStopping
}

// setStopping 標記停止中。
func (j *jobEntry) setStopping() {
	j.mu.Lock()
	j.stopping = true
	j.info.State = JobStopping
	j.mu.Unlock()
}

// infoCopyLocked 在持鎖狀態下複製 JobInfo（Steps 深拷貝）。
func (j *jobEntry) infoCopyLocked() JobInfo {
	info := j.info
	if len(j.info.Steps) > 0 {
		info.Steps = append([]StepStatus(nil), j.info.Steps...)
	}
	return info
}

// infoCopy 回傳 JobInfo 值複本。
func (j *jobEntry) infoCopy() JobInfo {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.infoCopyLocked()
}

// logs 依 sinceSeq 取增量日誌。
func (j *jobEntry) logs(sinceSeq uint64, max int) JobLogPage {
	j.mu.Lock()
	defer j.mu.Unlock()
	page := JobLogPage{HeadSeq: j.headSeq, TailSeq: j.tailSeq, Dropped: j.dropped}
	if len(j.lines) == 0 {
		return page
	}
	start := 0
	if sinceSeq > 0 {
		// lines 依 Seq 遞增；二分找第一個 Seq > sinceSeq。
		start = sort.Search(len(j.lines), func(i int) bool { return j.lines[i].Seq > sinceSeq })
	}
	lines := j.lines[start:]
	if max > 0 && len(lines) > max {
		lines = lines[:max]
	}
	page.Lines = append([]JobLine(nil), lines...)
	return page
}

// trackActive 將 Job 加入追蹤表並刷新順序。
func (jm *jobManager) trackActive(j *jobEntry) {
	jm.mu.Lock()
	jm.jobs[j.info.ID] = j
	jm.active[j.info.ID] = j
	jm.order = append([]string{j.info.ID}, jm.order...)
	jm.mu.Unlock()
	j.manager = jm
}

// extraEnvList 回傳偏好中的附加環境（PATH 前置 + 額外鍵值）。
func (jm *jobManager) extraEnvList() []string {
	if jm.extraEnv == nil {
		return nil
	}
	return jm.extraEnv()
}

// currentRingSize 回傳新 Job 使用的環形緩衝行數。
func (jm *jobManager) currentRingSize() int {
	jm.mu.Lock()
	defer jm.mu.Unlock()
	return jm.ringSize
}

// setRingSize 更新新 Job 的環形緩衝行數（不影響已存在的 Job）。
func (jm *jobManager) setRingSize(n int) {
	if n <= 0 {
		return
	}
	jm.mu.Lock()
	jm.ringSize = n
	jm.mu.Unlock()
}

// setLogKeep 更新成功任務日誌保留開關與數量上限。
func (jm *jobManager) setLogKeep(keep bool, maxFiles int) {
	jm.mu.Lock()
	jm.logKeep = keep
	if maxFiles > 0 {
		jm.maxLogFiles = maxFiles
	}
	jm.mu.Unlock()
}

// retentionConfig 回傳目前的日誌保留策略（併發安全）。
func (jm *jobManager) retentionConfig() (keep bool, maxFiles int) {
	jm.mu.Lock()
	defer jm.mu.Unlock()
	if jm.maxLogFiles <= 0 {
		return jm.logKeep, 50
	}
	return jm.logKeep, jm.maxLogFiles
}

// publishJob 推送 Job 狀態事件。
func (jm *jobManager) publishJob(typ EventType, j *jobEntry) {
	if jm.bus == nil {
		return
	}
	info := j.infoCopy()
	jm.bus.Publish(Event{Type: typ, Job: &info})
}

// publishInfo 由外部提供 Info 推送事件。
func (jm *jobManager) publishInfo(typ EventType, info JobInfo) {
	if jm.bus == nil {
		return
	}
	jm.bus.Publish(Event{Type: typ, Job: &info})
}

// finishJob 收斂 Job 終態：更新狀態、停止日志落盤、清理保留、通知回呼。
//
// 收尾順序（避免 send-on-closed-channel 與欄位讀寫競爭）：
//  1. 在 j.mu 內把狀態標記為終態（後續 appendLine 仍可安全追加記憶體行）；
//  2. 離開鎖後關閉 logStop（sync.Once）並等待 logLoop 關閉 logDone；
//  3. 之後才清理日誌檔、推送事件與回呼，確保日誌檔在收尾前已 flush。
func (jm *jobManager) finishJob(j *jobEntry, state JobState, errText string) {
	j.mu.Lock()
	if j.info.State == JobDone || j.info.State == JobFailed || j.info.State == JobCanceled {
		j.mu.Unlock()
		return
	}
	now := time.Now()
	j.info.State = state
	j.info.EndedAt = now
	j.info.Err = errText
	stop := j.logStop
	done := j.logDone
	logPath := j.info.LogPath
	j.mu.Unlock()

	// 先發出停止信號並等待落盤 goroutine 完成 flush；不關閉 logCh。
	if stop != nil {
		j.logStopOnce.Do(func() { close(stop) })
	}
	if done != nil {
		<-done
	}
	close(j.done)

	jm.mu.Lock()
	delete(jm.active, j.info.ID)
	if state == JobFailed && logPath != "" {
		// 失敗任務日誌永久保留；防禦性初始化（測試或未來直接建構 jobManager 時）。
		if jm.failedLogs == nil {
			jm.failedLogs = make(map[string]bool)
		}
		jm.failedLogs[logPath] = true
	}
	jm.mu.Unlock()

	info := j.infoCopy()
	if info.LogPath != "" {
		j.appendLineFinal(info.LogPath)
	}
	// 日誌保留策略（Q-6）。
	jm.applyRetention(info)
	jm.publishInfo(EvJobDone, info)
	if jm.onDone != nil {
		jm.onDone(info)
	}
	jm.trimHistory()
}

// appendLineFinal 在最後追加日誌檔路徑系統行（若仍可寫入則略過）。
func (j *jobEntry) appendLineFinal(logPath string) {
	j.mu.Lock()
	defer j.mu.Unlock()
	// 檔案已關閉，僅留記憶體行供 UI 顯示。
	seq := j.nextSeq
	if seq == 0 {
		seq = 1
	}
	j.nextSeq++
	if j.limit > 0 && len(j.lines) >= j.limit {
		j.lines = j.lines[1:]
		j.dropped++
	}
	j.lines = append(j.lines, JobLine{Seq: seq, Step: -1, Stream: runner.StreamSystem, Time: time.Now(), Text: "[job] log: " + logPath})
	if j.headSeq == 0 {
		j.headSeq = seq
	}
	j.tailSeq = seq
}

// applyRetention 依 Q-6 清理日誌檔。
func (jm *jobManager) applyRetention(info JobInfo) {
	if jm.dirs.LogDir == "" || info.LogPath == "" {
		return
	}
	keep, _ := jm.retentionConfig()
	if info.State != JobFailed && !keep {
		_ = os.Remove(info.LogPath)
		return
	}
	jm.pruneLogs()
}

// pruneLogs 掃描日誌目錄，刪除超出保留數量的舊成功日誌；
// 本次執行失敗任務的日誌永久保留；檔案總數硬上限 hardLogFileCap。
func (jm *jobManager) pruneLogs() {
	entries, err := os.ReadDir(jm.dirs.LogDir)
	if err != nil {
		return
	}
	type logFile struct {
		path string
		mod  time.Time
	}
	files := make([]logFile, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".log") {
			continue
		}
		info, statErr := e.Info()
		if statErr != nil {
			continue
		}
		files = append(files, logFile{path: filepath.Join(jm.dirs.LogDir, e.Name()), mod: info.ModTime()})
	}
	sort.Slice(files, func(i, k int) bool { return files[i].mod.After(files[k].mod) })
	jm.mu.Lock()
	defer jm.mu.Unlock()
	kept := 0
	_, maxFiles := jm.retentionConfigLocked()
	for _, f := range files {
		if jm.failedLogs[f.path] {
			continue
		}
		kept++
		if kept <= maxFiles && len(files) <= hardLogFileCap {
			continue
		}
		_ = os.Remove(f.path)
	}
}

// retentionConfigLocked 是已在持有 jm.mu 時的保留策略讀取。
func (jm *jobManager) retentionConfigLocked() (keep bool, maxFiles int) {
	if jm.maxLogFiles <= 0 {
		return jm.logKeep, 50
	}
	return jm.logKeep, jm.maxLogFiles
}

// trimHistory 限制記憶體中保留的 Job 數量。
func (jm *jobManager) trimHistory() {
	jm.mu.Lock()
	defer jm.mu.Unlock()
	for len(jm.order) > maxKeptJobs {
		oldest := jm.order[len(jm.order)-1]
		if _, running := jm.active[oldest]; running {
			break
		}
		jm.order = jm.order[:len(jm.order)-1]
		delete(jm.jobs, oldest)
	}
}

// onRunnerEvent 是 runner 全量事件訂閱者：聚合 Job 日誌、URL、服務狀態。
func (jm *jobManager) onRunnerEvent(ev runner.Event) {
	jobID, step, ok := splitRunnerID(ev.Info.ID)
	if !ok {
		return
	}
	j := jm.jobByID(jobID)
	if j == nil {
		return
	}
	switch ev.Type {
	case runner.EventLog:
		if ev.Line != nil {
			j.appendLine(step, ev.Line.Stream, ev.Line.Time, ev.Line.Text)
		}
	case runner.EventURL:
		j.mu.Lock()
		if j.info.URL == "" {
			j.info.URL = ev.Info.URL
		}
		info := j.infoCopyLocked()
		j.mu.Unlock()
		jm.publishInfo(EvJobURL, info)
	case runner.EventStarted, runner.EventStopped, runner.EventFailed:
		if ev.Info.Kind == runner.KindService || ev.Info.Kind == runner.KindInteractive {
			svc := ev.Info
			if jm.bus != nil {
				jm.bus.Publish(Event{Type: EvService, Service: &svc})
			}
			j.mu.Lock()
			if ev.Info.URL != "" && j.info.URL == "" {
				j.info.URL = ev.Info.URL
			}
			j.mu.Unlock()
		}
	}
}

// jobByID 依 ID 取得 Job 條目。
func (jm *jobManager) jobByID(id string) *jobEntry {
	jm.mu.Lock()
	defer jm.mu.Unlock()
	return jm.jobs[id]
}

// splitRunnerID 解析 runner 條目 ID `<jobID>#<stepIndex>`。
func splitRunnerID(id string) (jobID string, step int, ok bool) {
	i := strings.LastIndex(id, "#")
	if i <= 0 || i == len(id)-1 {
		return "", -1, false
	}
	n, err := strconv.Atoi(id[i+1:])
	if err != nil {
		return "", -1, false
	}
	return id[:i], n, true
}

// Stop 停止指定 Job（force=true 直接強制終止行程樹）。
func (jm *jobManager) Stop(jobID string, force bool) error {
	j := jm.jobByID(jobID)
	if j == nil {
		return runner.ErrNotFound
	}
	j.mu.Lock()
	if j.info.State != JobRunning && j.info.State != JobStopping {
		j.mu.Unlock()
		return nil
	}
	j.stopping = true
	j.info.State = JobStopping
	runnerIDs := make([]string, 0, len(j.runnerOf))
	for id := range j.runnerOf {
		runnerIDs = append(runnerIDs, id)
	}
	cancel := j.cancel
	j.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	jm.publishJob(EvJobStep, j)
	var errs []error
	for _, id := range runnerIDs {
		if err := jm.mgr.Stop(id, force); err != nil && !errors.Is(err, runner.ErrNotFound) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// StopAll 停止所有執行中的 Job（grace 為整體寬限）。
func (jm *jobManager) StopAll(grace time.Duration) error {
	jm.mu.Lock()
	active := make([]*jobEntry, 0, len(jm.active))
	for _, j := range jm.active {
		active = append(active, j)
	}
	jm.mu.Unlock()
	if len(active) == 0 {
		return nil
	}
	var errs []error
	for _, j := range active {
		if err := jm.Stop(j.info.ID, false); err != nil {
			errs = append(errs, err)
		}
	}
	deadline := time.NewTimer(grace)
	defer deadline.Stop()
	for _, j := range active {
		select {
		case <-j.done:
		case <-deadline.C:
			// 寬限到期：強制停止剩餘 Job。
			for _, k := range active {
				if err := jm.Stop(k.info.ID, true); err != nil && !errors.Is(err, runner.ErrNotFound) {
					errs = append(errs, err)
				}
			}
			return errors.Join(errs...)
		}
	}
	return errors.Join(errs...)
}

// Job 依 ID 回傳 JobInfo 值複本。
func (jm *jobManager) Job(jobID string) (JobInfo, bool) {
	j := jm.jobByID(jobID)
	if j == nil {
		return JobInfo{}, false
	}
	return j.infoCopy(), true
}

// Jobs 回傳所有 Job 清單（新到舊）。
func (jm *jobManager) Jobs() []JobInfo {
	jm.mu.Lock()
	ids := append([]string(nil), jm.order...)
	entries := make(map[string]*jobEntry, len(jm.jobs))
	for id, j := range jm.jobs {
		entries[id] = j
	}
	jm.mu.Unlock()
	out := make([]JobInfo, 0, len(ids))
	for _, id := range ids {
		if j := entries[id]; j != nil {
			out = append(out, j.infoCopy())
		}
	}
	return out
}

// ActiveCount 回傳執行中的 Job 數。
func (jm *jobManager) ActiveCount() int {
	jm.mu.Lock()
	defer jm.mu.Unlock()
	return len(jm.active)
}

// ActiveJobs 回傳執行中的 Job 清單。
func (jm *jobManager) ActiveJobs() []JobInfo {
	jm.mu.Lock()
	entries := make([]*jobEntry, 0, len(jm.active))
	for _, j := range jm.active {
		entries = append(entries, j)
	}
	jm.mu.Unlock()
	out := make([]JobInfo, 0, len(entries))
	for _, j := range entries {
		out = append(out, j.infoCopy())
	}
	sort.Slice(out, func(i, k int) bool { return out[i].StartedAt.Before(out[k].StartedAt) })
	return out
}

// Logs 取 Job 增量日誌。
func (jm *jobManager) Logs(jobID string, sinceSeq uint64, max int) JobLogPage {
	j := jm.jobByID(jobID)
	if j == nil {
		return JobLogPage{}
	}
	return j.logs(sinceSeq, max)
}

// SendStdin 轉發 stdin 到互動式 Job 的 runner 條目。
func (jm *jobManager) SendStdin(jobID, text string) error {
	j := jm.jobByID(jobID)
	if j == nil {
		return runner.ErrNotFound
	}
	j.mu.Lock()
	ids := make([]string, 0, len(j.runnerOf))
	for id := range j.runnerOf {
		ids = append(ids, id)
	}
	step := j.stepOf
	j.mu.Unlock()
	if len(ids) == 0 {
		return runner.ErrNoStdin
	}
	// 取目前步驟的 runner 條目（ID 後綴為步驟索引）。
	for _, id := range ids {
		if _, s, ok := splitRunnerID(id); ok && (step < 0 || s == step) {
			return jm.mgr.SendStdin(id, text)
		}
	}
	return jm.mgr.SendStdin(ids[len(ids)-1], text)
}

// kindTitle 回傳 Job 種類的預設 (翻譯) 標題。
func (jm *jobManager) kindTitle(kind build.Kind) string {
	key := "status.running"
	switch kind {
	case build.KindBackendQuick:
		key = "backend.quick.tab"
	case build.KindBackendRelease:
		key = "backend.release.tab"
	case build.KindFrontend:
		key = "frontend.build.tab"
	case build.KindWebDeploy:
		key = "frontend.build.deployWeb"
	case build.KindSyncAssets:
		key = "frontend.assets.sync"
	case build.KindSubmodule:
		key = "nav.maintenance"
	case build.KindScript:
		key = "nav.scripts"
	case build.KindFlutterRun:
		key = "frontend.debug.tab"
	case kindBackendRun:
		key = "frontend.debug.start"
	case kindInstall:
		key = "settings.install.action"
	}
	return jm.tr(key)
}

// commandEchoMaxRunes 是 exec 回顯行的字元上限；超長命令截斷中段但保留
// 頭（程式與前段參數）與尾（輸出目標、套件路徑等關鍵參數）。
const commandEchoMaxRunes = 2000

// writeStepHeader 在步驟開始時寫入日誌系統行。
//
// 對 OpCmd 步驟寫出審計所需的完整命令資訊（docs/architecture.md §8.3.4）：
//
//	[job] step 2/5: <名稱>
//	[job] exec: go build -tags a,b -o build/x.exe .
//	[job] cwd: <工作目錄>
//
// 參數中的敏感值以 *** 遮蔽；Env 一律不記錄（可能含 token/密碼）。
// OpFunc 步驟沒有外部命令，維持原本的進度行。
func (jm *jobManager) writeStepHeader(j *jobEntry, index, total int, step build.Step) {
	now := time.Now()
	if step.Op != build.OpCmd {
		j.appendLine(-1, runner.StreamSystem, now,
			"[job] "+jm.tr("build.stepProgress", "current", index+1, "total", total, "name", step.Name))
		return
	}
	j.appendLine(-1, runner.StreamSystem, now,
		fmt.Sprintf("[job] step %d/%d: %s", index+1, total, step.Name))
	j.appendLine(-1, runner.StreamSystem, now, "[job] exec: "+formatCommandEcho(step.Cmd))
	if dir := strings.TrimSpace(step.Cmd.Dir); dir != "" {
		j.appendLine(-1, runner.StreamSystem, now, "[job] cwd: "+dir)
	}
}

// formatCommandEcho 產生「程式 + argv」的可讀命令字串（供日誌與控制台）。
//
// 規則：含空白的參數加雙引號（僅顯示用途）；敏感參數值以 *** 遮蔽（含
// `--token=值` 與 `--token 值` 兩種形式）；超過 commandEchoMaxRunes 時保留
// 頭尾、中段以「 … 」省略。
func formatCommandEcho(spec build.CmdSpec) string {
	parts := make([]string, 0, len(spec.Args)+1)
	if program := strings.TrimSpace(spec.Path); program != "" {
		parts = append(parts, quotePreviewArg(program))
	}
	maskNextValue := false
	for _, arg := range spec.Args {
		shown := arg
		if maskNextValue {
			// 上一個參數是純敏感旗標（如 --auth）：整個值以 *** 取代。
			shown = "***"
		} else {
			shown = maskPreviewArg(arg)
		}
		parts = append(parts, quotePreviewArg(shown))
		maskNextValue = isSensitiveFlag(arg)
	}
	return truncateCommandEcho(strings.Join(parts, " "), commandEchoMaxRunes)
}

// isSensitiveFlag 判斷參數是否為「純敏感旗標」（值在下一個 argv 元素）。
func isSensitiveFlag(arg string) bool {
	trimmed := strings.TrimLeft(arg, "-")
	if trimmed == "" {
		return false
	}
	normalized := strings.ReplaceAll(strings.ToLower(trimmed), "-", "_")
	for _, key := range sensitiveArgKeys {
		key = strings.TrimSpace(key)
		if key != "" && normalized == key {
			return true
		}
	}
	return false
}

// truncateCommandEcho 截斷過長命令，保留頭部（約 2/3）與尾部（約 1/3）。
func truncateCommandEcho(command string, maxRunes int) string {
	runes := []rune(command)
	if maxRunes <= 0 || len(runes) <= maxRunes {
		return command
	}
	const ellipsis = " … "
	ellipsisLen := len([]rune(ellipsis))
	keep := maxRunes - ellipsisLen
	if keep < 8 {
		keep = 8
	}
	head := keep * 2 / 3
	tail := keep - head
	if tail <= 0 {
		tail = keep / 3
	}
	return string(runes[:head]) + ellipsis + string(runes[len(runes)-tail:])
}

// containsInt 判斷整數切片是否包含指定值。
func containsInt(list []int, v int) bool {
	for _, item := range list {
		if item == v {
			return true
		}
	}
	return false
}

// formatDuration 將耗時格式化為「1.2s / 1m02s」風格。
func formatDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	if d < time.Minute {
		return fmt.Sprintf("%.1fs", d.Seconds())
	}
	if d < time.Hour {
		return fmt.Sprintf("%dm%02ds", int(d.Minutes()), int(d.Seconds())%60)
	}
	return fmt.Sprintf("%dh%02dm", int(d.Hours()), int(d.Minutes())%60)
}

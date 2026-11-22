package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/kagurazakayashi/gf-build-all/internal/build"
	"github.com/kagurazakayashi/gf-build-all/internal/i18n"
	"github.com/kagurazakayashi/gf-build-all/internal/runner"
)

// 應用自訂的 Job 種類（build.Kind 是 string，可容納建置以外的動作）。
const (
	// kindBackendRun 是舊 API（RunBackend）啟動後端服務的 Job。
	kindBackendRun build.Kind = "backend-run"
	// kindBackendDebug 是後端除錯服務（外部窗口）。
	kindBackendDebug build.Kind = "backend-debug"
	// kindFrontendDebug 是前端除錯（flutter run，外部窗口）。
	kindFrontendDebug build.Kind = "frontend-debug"
	// kindInstall 是安裝自身 exe 的 Job。
	kindInstall build.Kind = "install"
	// kindScript 是專案腳本執行（與 build.KindScript 相同語意）。
	kindScript = build.KindScript
)

// maxKeptJobs 是記憶體中保留的已完成 Job 數量上限。
const maxKeptJobs = 64

// jobSummaryFileName 是 Job 摘要檔名（位於 logs 目錄）。
const jobSummaryFileName = "jobs.log"

// termFallbackTimeout 是降級為 runner 捕獲時等待單一命令的上限（0 = 無上限）。
//
// 長建置不設上限，避免誤殺；降級僅用於沒有終端窗口的環境（CI/Linux 無 GUI）。
const termFallbackTimeout = 0

// jobManager 負責把 build.Plan 編排為「外部終端窗口任務」與「應用內檔案操作」。
//
// v2 設計（使用者需求：「移除內置控制台，改為獨立 cmd 窗口」）：
//   - 連續的 OpCmd 步驟合併為同一個 terminal 窗口（一個窗口內順序執行，窗口內
//     顯示步驟標題），OpFunc 步驟在 app 內執行；遇 OpFunc 會切分窗口，順序保持。
//   - 不再於應用內擷取子行程輸出、不再有控制台資料源；JobLogs 只回傳摘要行。
//   - 每次 Job 的摘要（時間/任務/結果/窗口腳本路徑）追加寫入 <logs>/jobs.log。
//   - 沒有可用終端時（ErrNoTerminal / termRunner 未注入）降級為 runner 捕獲，
//     輸出寫入日誌檔，並在 JobInfo 標記 Degraded/Warnings。
type jobManager struct {
	mgr *runner.Manager

	mu       sync.Mutex
	tr       termRunner
	bus      *Bus
	bundle   *i18n.Bundle
	lang     func() i18n.Lang
	dirs     DirInfo
	onDone   func(JobInfo)
	extraEnv func() []string
	keepOpen func() bool

	jobs    map[string]*jobEntry
	order   []string // 新到舊
	active  map[string]*jobEntry
	nextNum uint64

	// 日誌保留（降級 runner 日誌）與 ring 大小（記憶體摘要行）。
	logKeep     bool
	maxLogFiles int
	ringSize    int
}

// jobConfig 是 jobManager 的建構參數。
type jobConfig struct {
	Runner      *runner.Manager
	Term        termRunner
	Bus         *Bus
	Bundle      *i18n.Bundle
	Lang        func() i18n.Lang
	Dirs        DirInfo
	LogKeep     bool
	MaxLogFiles int
	RingSize    int
	OnDone      func(JobInfo)
	ExtraEnv    func() []string
	// KeepOpen 回傳目前偏好「任務完成後保留終端視窗」；每次開窗時即時讀取，
	// 因此設定頁保存後對下一個窗口任務立即生效（不會滯留舊值）。
	KeepOpen func() bool
}

// newJobManager 建立 Job 管理器。
func newJobManager(cfg jobConfig) *jobManager {
	jm := &jobManager{
		mgr:         cfg.Runner,
		tr:          cfg.Term,
		bus:         cfg.Bus,
		bundle:      cfg.Bundle,
		lang:        cfg.Lang,
		dirs:        cfg.Dirs,
		onDone:      cfg.OnDone,
		extraEnv:    cfg.ExtraEnv,
		keepOpen:    cfg.KeepOpen,
		logKeep:     cfg.LogKeep,
		maxLogFiles: cfg.MaxLogFiles,
		ringSize:    cfg.RingSize,
		jobs:        make(map[string]*jobEntry),
		active:      make(map[string]*jobEntry),
	}
	if jm.maxLogFiles <= 0 {
		jm.maxLogFiles = 50
	}
	if jm.ringSize <= 0 {
		jm.ringSize = 20000
	}
	return jm
}

// setTermRunner 注入外部終端窗口管理器（nil 表示全部降級為 runner 捕獲）。
func (jm *jobManager) setTermRunner(tr termRunner) {
	jm.mu.Lock()
	jm.tr = tr
	jm.mu.Unlock()
}

// termRunner 取得目前注入的外部終端管理器（併發安全）。
func (jm *jobManager) termRunner() termRunner {
	jm.mu.Lock()
	defer jm.mu.Unlock()
	return jm.tr
}

// tr 以當前語言取文案（bundle 為 nil 時回退 key）。
func (jm *jobManager) trText(key string, args ...any) string {
	if jm.bundle == nil || jm.lang == nil {
		return key
	}
	return jm.bundle.T(jm.lang(), key, args...)
}

// jobEntry 是單一 Job 的記憶體狀態。
type jobEntry struct {
	mu       sync.Mutex
	manager  *jobManager
	info     JobInfo
	lines    []JobLine // 摘要行（非子行程輸出；供 JobLogs 相容）
	headSeq  uint64
	tailSeq  uint64
	nextSeq  uint64
	limit    int
	stopping bool
	cancel   context.CancelFunc
	done     chan struct{}
	doneFlag bool
	termIDs  []string
	runnerOf map[string]int
	stepOf   int
}

// appendNotice 追加一行摘要日誌（只保留最近 limit 行）。
func (j *jobEntry) appendNotice(step int, text string) {
	j.mu.Lock()
	j.nextSeq++
	seq := j.nextSeq
	if j.limit > 0 && len(j.lines) >= j.limit {
		j.lines = j.lines[1:]
	}
	j.lines = append(j.lines, JobLine{Seq: seq, Step: step, Stream: runner.StreamSystem, Time: time.Now(), Text: text})
	if j.headSeq == 0 {
		j.headSeq = seq
	}
	j.tailSeq = seq
	j.mu.Unlock()
}

// addWarning 追加非致命警告（Degraded 由呼叫端另行設定）。
func (j *jobEntry) addWarning(text string) {
	if strings.TrimSpace(text) == "" {
		return
	}
	j.mu.Lock()
	j.info.Warnings = append(j.info.Warnings, text)
	j.mu.Unlock()
}

// setStep 更新步驟狀態。
func (j *jobEntry) setStep(index int, state runner.State, errText string) {
	if index < 0 {
		return
	}
	j.mu.Lock()
	if index < len(j.info.Steps) {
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

// infoCopyLocked 在持鎖狀態下複製 JobInfo（Steps/Warnings 深拷貝）。
func (j *jobEntry) infoCopyLocked() JobInfo {
	info := j.info
	if len(j.info.Steps) > 0 {
		info.Steps = append([]StepStatus(nil), j.info.Steps...)
	}
	if len(j.info.Warnings) > 0 {
		info.Warnings = append([]string(nil), j.info.Warnings...)
	}
	return info
}

// infoCopy 回傳 JobInfo 值複本。
func (j *jobEntry) infoCopy() JobInfo {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.infoCopyLocked()
}

// isStopping 回傳是否已請求停止。
func (j *jobEntry) isStopping() bool {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.stopping || j.info.State == JobStopping
}

// logs 取摘要日誌分頁。
func (j *jobEntry) logs(sinceSeq uint64, max int) JobLogPage {
	j.mu.Lock()
	defer j.mu.Unlock()
	page := JobLogPage{HeadSeq: j.headSeq, TailSeq: j.tailSeq}
	if len(j.lines) == 0 {
		return page
	}
	start := 0
	if sinceSeq > 0 {
		start = sort.Search(len(j.lines), func(i int) bool { return j.lines[i].Seq > sinceSeq })
	}
	lines := j.lines[start:]
	if max > 0 && len(lines) > max {
		lines = lines[:max]
	}
	page.Lines = append([]JobLine(nil), lines...)
	return page
}

// newJob 建立 Job 條目。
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
	}
	if plan != nil {
		j.info.Steps = make([]StepStatus, len(plan.Steps))
		for i := range plan.Steps {
			j.info.Steps[i] = StepStatus{Name: plan.Steps[i].Name, State: runner.StateIdle}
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

// trackActive 將 Job 加入追蹤表。
func (jm *jobManager) trackActive(j *jobEntry) {
	j.manager = jm
	jm.mu.Lock()
	jm.jobs[j.info.ID] = j
	jm.active[j.info.ID] = j
	jm.order = append([]string{j.info.ID}, jm.order...)
	jm.mu.Unlock()
}

// publishJob 推送 Job 狀態事件。
func (jm *jobManager) publishJob(typ EventType, j *jobEntry) {
	jm.publishInfo(typ, j.infoCopy())
}

// publishInfo 推送指定 Info 的事件。
func (jm *jobManager) publishInfo(typ EventType, info JobInfo) {
	if jm.bus == nil {
		return
	}
	jm.bus.Publish(Event{Type: typ, Job: &info})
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

// StartSingle 以單一步驟執行一個 build.CmdSpec（腳本/安裝等）。
func (jm *jobManager) StartSingle(kind build.Kind, title string, spec build.CmdSpec) (string, error) {
	extraEnv := jm.extraEnvList()
	spec.Env = append(spec.Env, extraEnv...)
	plan := &build.Plan{
		Kind:  kind,
		Title: title,
		Steps: []build.Step{{Name: title, Op: build.OpCmd, Cmd: spec}},
	}
	return jm.StartPlan(plan)
}

// StartWindow 啟動一個「純外部窗口」Job（服務或互動式，如後端/前端除錯）。
func (jm *jobManager) StartWindow(kind build.Kind, title string, cmds []termCommand, tk termKind) (string, error) {
	j := jm.newJob(kind, title, nil)
	ctx, cancel := context.WithCancel(context.Background())
	j.cancel = cancel
	jm.trackActive(j)
	go jm.runWindow(ctx, j, cmds, tk)
	return j.info.ID, nil
}

// runWindow 執行單一窗口服務/互動式任務（不含 build.Plan 步驟）。
func (jm *jobManager) runWindow(ctx context.Context, j *jobEntry, cmds []termCommand, tk termKind) {
	defer func() {
		if r := recover(); r != nil {
			jm.finishJob(j, JobFailed, fmt.Sprintf("panic: %v", r))
		}
	}()
	jm.publishJob(EvJobStarted, j)
	err := jm.runWindowCommands(ctx, j, cmds, tk)
	switch {
	case err == nil:
		jm.finishJob(j, JobDone, "")
	case j.isStopping() || errors.Is(err, context.Canceled):
		jm.finishJob(j, JobCanceled, "")
	default:
		jm.finishJob(j, JobFailed, err.Error())
	}
}

// runWindowCommands 在外部窗口執行命令並等待結果（含降級）。
func (jm *jobManager) runWindowCommands(ctx context.Context, j *jobEntry, cmds []termCommand, tk termKind) error {
	tr := jm.termRunner()
	if tr == nil {
		jm.markDegraded(j, "app 未注入終端管理器")
		return jm.runCommandsFallback(ctx, j, cmds)
	}
	spec := termSpec{
		ID:       j.info.ID + "#w1",
		Title:    j.info.Title,
		Commands: cmds,
		Kind:     tk,
		KeepOpen: jm.keepOpenValue(),
		LogDir:   termLogDir(jm.dirs.LogDir),
	}
	info, err := tr.Start(spec)
	if err != nil {
		if errors.Is(err, ErrNoTerminal) {
			jm.markDegraded(j, "無法開啟外部終端窗口")
			return jm.runCommandsFallback(ctx, j, cmds)
		}
		return fmt.Errorf("啟動終端窗口失敗：%w", err)
	}
	j.mu.Lock()
	j.termIDs = append(j.termIDs, spec.ID)
	j.info.PID = info.PID
	if info.ScriptPath != "" {
		j.info.ScriptPath = info.ScriptPath
		j.info.LogPath = info.ScriptPath
	}
	j.info.State = JobRunning
	j.mu.Unlock()
	if info.ScriptPath != "" {
		j.appendNotice(-1, "終端窗口腳本："+info.ScriptPath)
	}
	res, waitErr := tr.Wait(ctx, spec.ID)
	if waitErr != nil {
		if errors.Is(waitErr, context.Canceled) || errors.Is(waitErr, context.DeadlineExceeded) {
			return waitErr
		}
		return fmt.Errorf("等待終端窗口結束失敗：%w", waitErr)
	}
	if res.ScriptPath != "" {
		j.mu.Lock()
		j.info.ScriptPath = res.ScriptPath
		j.info.LogPath = res.ScriptPath
		j.mu.Unlock()
	}
	if res.OK {
		return nil
	}
	failStep := 0
	if res.FailedStep >= 0 && res.FailedStep < len(cmds) {
		failStep = res.FailedStep
	}
	return fmt.Errorf("%s（exit code %d）", cmds[failStep].Title, res.ExitCode)
}

// runCommandsFallback 以 runner 捕獲方式執行命令（無終端窗口環境的降級路徑）。
//
// 日誌寫入 <logs>/fallback-<jobID>-<n>.log；JobInfo.Degraded=true 並附警告。
func (jm *jobManager) runCommandsFallback(ctx context.Context, j *jobEntry, cmds []termCommand) error {
	if jm.mgr == nil {
		return errors.New("runner 管理器未初始化，無法降級執行")
	}
	for i, cmd := range cmds {
		if j.isStopping() {
			return context.Canceled
		}
		runKind := runner.KindOneShot
		if i == len(cmds)-1 && j.info.Kind == kindBackendDebug || i == len(cmds)-1 && j.info.Kind == kindBackendRun {
			runKind = runner.KindService
		}
		if j.info.Kind == kindFrontendDebug {
			runKind = runner.KindInteractive
		}
		spec := runner.Spec{
			ID:        fmt.Sprintf("%s#f%d", j.info.ID, i),
			Title:     cmd.Title,
			Dir:       cmd.Dir,
			Path:      cmd.Path,
			Args:      append([]string(nil), cmd.Args...),
			Env:       append(append([]string(nil), cmd.Env...), jm.extraEnvList()...),
			Kind:      runKind,
			DetectURL: runKind != runner.KindOneShot,
			LogPath:   filepath.Join(jm.dirs.LogDir, "fallback-"+j.info.ID+"-"+fmt.Sprintf("%d", i)+".log"),
		}
		j.mu.Lock()
		j.runnerOf[spec.ID] = i
		j.stepOf = i
		j.mu.Unlock()
		if _, err := jm.mgr.Start(spec); err != nil {
			return fmt.Errorf("%s：%w", cmd.Title, err)
		}
		var waitCtx context.Context
		var cancel context.CancelFunc
		if termFallbackTimeout > 0 {
			waitCtx, cancel = context.WithTimeout(ctx, termFallbackTimeout)
		} else {
			waitCtx, cancel = context.WithCancel(ctx)
		}
		info, err := jm.mgr.Wait(waitCtx, spec.ID)
		cancel()
		if err != nil {
			if errors.Is(err, context.Canceled) && !j.isStopping() {
				// 上層取消（StopAll）；視為取消。
				return context.Canceled
			}
			return fmt.Errorf("%s：%w", cmd.Title, err)
		}
		if info.State == runner.StateFailed {
			return fmt.Errorf("%s（exit code %d）", cmd.Title, info.ExitCode)
		}
	}
	return nil
}

// markDegraded 標記降級執行（無終端窗口）。
func (jm *jobManager) markDegraded(j *jobEntry, reason string) {
	j.mu.Lock()
	j.info.Degraded = true
	j.info.Warnings = append(j.info.Warnings, reason+"：已改用內建輸出捕獲（日誌見 logs/fallback-*.log）")
	j.mu.Unlock()
}

// termLogDir 回傳要交給 termrun 的日誌根目錄。
//
// termrun 會在傳入的目錄下**自行**建立 `term` 子目錄存放窗口腳本與完成標記
// （最終路徑 <LogDir>/term/<id>.cmd）。因此 app 只傳 <logs> 根目錄，不可再
// 事先拼接 `term`，否則會出現 <logs>/term/term/ 的雙層嵌套（T49 修復）。
func termLogDir(logDir string) string {
	return strings.TrimSpace(logDir)
}

// runPlan 是 Plan 的執行主迴圈（獨立 goroutine）。
func (jm *jobManager) runPlan(ctx context.Context, j *jobEntry, plan *build.Plan) {
	defer func() {
		if r := recover(); r != nil {
			jm.finishJob(j, JobFailed, fmt.Sprintf("panic: %v", r))
		}
	}()
	jm.publishJob(EvJobStarted, j)
	for _, warning := range plan.Warnings {
		j.appendNotice(-1, warning)
	}

	finalState := JobDone
	finalErr := ""
	total := len(plan.Steps)
	windowNum := 0
	var pending []int

	flush := func() bool {
		if len(pending) == 0 {
			return true
		}
		indexes := pending
		pending = nil
		windowNum++
		if err := jm.runCmdSegment(ctx, j, indexes, plan.Steps, windowNum); err != nil {
			if j.isStopping() || errors.Is(err, context.Canceled) {
				finalState = JobCanceled
				return false
			}
			finalState = JobFailed
			finalErr = err.Error()
			return false
		}
		return true
	}

loop:
	for i := range plan.Steps {
		step := plan.Steps[i]
		if j.isStopping() {
			finalState = JobCanceled
			break loop
		}
		switch step.Op {
		case build.OpCmd:
			j.setStep(i, runner.StateStarting, "")
			pending = append(pending, i)
		case build.OpFunc:
			if !flush() {
				break loop
			}
			j.setStep(i, runner.StateStarting, "")
			if err := jm.runFuncStep(ctx, j, i, step); err != nil {
				if j.isStopping() || errors.Is(err, context.Canceled) {
					finalState = JobCanceled
					j.setStep(i, runner.StateExited, "")
					break loop
				}
				if step.Optional {
					j.setStep(i, runner.StateFailed, err.Error())
					j.addWarning(fmt.Sprintf("%s：%v", step.Name, err))
					continue
				}
				finalState = JobFailed
				finalErr = fmt.Sprintf("%s：%v", step.Name, err)
				j.setStep(i, runner.StateFailed, err.Error())
				j.appendNotice(i, finalErr)
				break loop
			}
			j.setStep(i, runner.StateExited, "")
		default:
			finalState = JobFailed
			finalErr = fmt.Sprintf("未知步驟類型：%d", step.Op)
			break loop
		}
		_ = total
	}
	if finalState == JobDone {
		flush()
	}
	jm.finishJob(j, finalState, finalErr)
}

// runCmdSegment 把一段連續 OpCmd 步驟交給同一個外部窗口執行。
func (jm *jobManager) runCmdSegment(ctx context.Context, j *jobEntry, indexes []int, steps []build.Step, windowNum int) error {
	extraEnv := jm.extraEnvList()
	cmds := make([]termCommand, 0, len(indexes))
	for _, idx := range indexes {
		cmds = append(cmds, termCommandFromBuildStep(steps[idx], extraEnv))
	}
	tr := jm.termRunner()
	if tr == nil {
		jm.markDegraded(j, "app 未注入終端管理器")
		return jm.runSegmentFallback(ctx, j, indexes, steps)
	}
	spec := termSpec{
		ID:       fmt.Sprintf("%s#w%d", j.info.ID, windowNum),
		Title:    j.info.Title,
		Commands: cmds,
		Kind:     termOneShot,
		KeepOpen: jm.keepOpenValue(),
		LogDir:   termLogDir(jm.dirs.LogDir),
	}
	info, err := tr.Start(spec)
	if err != nil {
		if errors.Is(err, ErrNoTerminal) {
			jm.markDegraded(j, "無法開啟外部終端窗口")
			return jm.runSegmentFallback(ctx, j, indexes, steps)
		}
		return fmt.Errorf("啟動終端窗口失敗：%w", err)
	}
	j.mu.Lock()
	j.termIDs = append(j.termIDs, spec.ID)
	if info.ScriptPath != "" {
		j.info.ScriptPath = info.ScriptPath
		j.info.LogPath = info.ScriptPath
	}
	j.mu.Unlock()

	res, waitErr := tr.Wait(ctx, spec.ID)
	if waitErr != nil {
		if errors.Is(waitErr, context.Canceled) || errors.Is(waitErr, context.DeadlineExceeded) {
			return waitErr
		}
		// 窗口在寫入完成標記前被關閉：視為失敗。
		for _, idx := range indexes {
			j.setStep(idx, runner.StateFailed, waitErr.Error())
		}
		return fmt.Errorf("終端窗口未回報結果：%w", waitErr)
	}
	if res.ScriptPath != "" {
		j.mu.Lock()
		j.info.ScriptPath = res.ScriptPath
		j.info.LogPath = res.ScriptPath
		j.mu.Unlock()
	}
	if res.OK {
		for _, idx := range indexes {
			j.setStep(idx, runner.StateExited, "")
		}
		return nil
	}
	failPos := 0
	if res.FailedStep >= 0 && res.FailedStep < len(indexes) {
		failPos = res.FailedStep
	}
	failIdx := indexes[failPos]
	errMsg := fmt.Sprintf("%s（exit code %d）", steps[failIdx].Name, res.ExitCode)
	for pos, idx := range indexes {
		switch {
		case pos < failPos:
			j.setStep(idx, runner.StateExited, "")
		case pos == failPos:
			j.setStep(idx, runner.StateFailed, errMsg)
		default:
			// 失敗後的步驟未執行，保持 idle。
			j.setStep(idx, runner.StateIdle, "")
		}
	}
	j.appendNotice(failIdx, errMsg)
	return errors.New(errMsg)
}

// runSegmentFallback 以降級 runner 方式執行一段 OpCmd（失敗步驟對應見回傳錯誤）。
func (jm *jobManager) runSegmentFallback(ctx context.Context, j *jobEntry, indexes []int, steps []build.Step) error {
	extraEnv := jm.extraEnvList()
	for pos, idx := range indexes {
		step := steps[idx]
		spec := runner.Spec{
			ID:        fmt.Sprintf("%s#f%d", j.info.ID, idx),
			Title:     step.Name,
			Dir:       step.Cmd.Dir,
			Path:      step.Cmd.Path,
			Args:      append([]string(nil), step.Cmd.Args...),
			Env:       append(append([]string(nil), step.Cmd.Env...), extraEnv...),
			Kind:      runnerKind(step.Cmd.Kind),
			StdinPipe: step.Cmd.StdinPipe,
			DetectURL: step.Cmd.DetectURL,
			LogPath:   filepath.Join(jm.dirs.LogDir, "fallback-"+j.info.ID+"-"+fmt.Sprintf("%d", idx)+".log"),
		}
		j.mu.Lock()
		j.runnerOf[spec.ID] = idx
		j.stepOf = idx
		j.mu.Unlock()
		if _, err := jm.mgr.Start(spec); err != nil {
			errMsg := fmt.Sprintf("%s：%v", step.Name, err)
			j.setStep(idx, runner.StateFailed, errMsg)
			return errors.New(errMsg)
		}
		var waitCtx context.Context
		var cancel context.CancelFunc
		waitCtx, cancel = context.WithCancel(ctx)
		info, err := jm.mgr.Wait(waitCtx, spec.ID)
		cancel()
		if err != nil {
			if errors.Is(err, context.Canceled) && j.isStopping() {
				return context.Canceled
			}
			errMsg := fmt.Sprintf("%s：%v", step.Name, err)
			j.setStep(idx, runner.StateFailed, errMsg)
			return errors.New(errMsg)
		}
		if info.State == runner.StateFailed && !containsInt(step.IgnoreExitCodes, info.ExitCode) {
			errMsg := fmt.Sprintf("%s（exit code %d）", step.Name, info.ExitCode)
			j.setStep(idx, runner.StateFailed, errMsg)
			return errors.New(errMsg)
		}
		j.setStep(idx, runner.StateExited, "")
		_ = pos
	}
	return nil
}

// runFuncStep 在 app 內執行 OpFunc 步驟（檔案操作）。
func (jm *jobManager) runFuncStep(ctx context.Context, j *jobEntry, index int, step build.Step) (err error) {
	if step.Fn == nil {
		return errors.New("步驟缺少 OpFunc 實作")
	}
	runCtx := ctx
	if step.Timeout > 0 {
		var cancel context.CancelFunc
		runCtx, cancel = context.WithTimeout(ctx, step.Timeout)
		defer cancel()
	}
	emit := func(text string) {
		if strings.TrimSpace(text) == "" {
			return
		}
		for _, line := range strings.Split(strings.TrimRight(text, "\r\n"), "\n") {
			j.appendNotice(index, line)
		}
	}
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("步驟發生 panic: %v", r)
		}
	}()
	err = step.Fn(runCtx, emit)
	if err != nil && !step.Optional {
		j.appendNotice(index, fmt.Sprintf("%s：%v", step.Name, err))
	}
	return err
}

// finishJob 收斂 Job 終態：更新狀態、寫摘要、推送事件、通知回呼。
func (jm *jobManager) finishJob(j *jobEntry, state JobState, errText string) {
	j.mu.Lock()
	if j.info.State == JobDone || j.info.State == JobFailed || j.info.State == JobCanceled {
		j.mu.Unlock()
		return
	}
	j.info.State = state
	j.info.EndedAt = time.Now()
	j.info.Err = errText
	if !j.doneFlag {
		j.doneFlag = true
		close(j.done)
	}
	info := j.infoCopyLocked()
	j.mu.Unlock()

	jm.mu.Lock()
	delete(jm.active, j.info.ID)
	jm.mu.Unlock()

	jm.writeJobSummary(info)
	jm.publishInfo(EvJobDone, info)
	if jm.onDone != nil {
		jm.onDone(info)
	}
	jm.trimHistory()
}

// writeJobSummary 追加一行 Job 摘要到 <logs>/jobs.log。
func (jm *jobManager) writeJobSummary(info JobInfo) {
	if strings.TrimSpace(jm.dirs.LogDir) == "" {
		return
	}
	path := filepath.Join(jm.dirs.LogDir, jobSummaryFileName)
	line := fmt.Sprintf("%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
		info.EndedAt.Format("2006-01-02T15:04:05.000Z07:00"),
		info.ID,
		info.Kind,
		info.State,
		info.Title,
		formatDuration(info.EndedAt.Sub(info.StartedAt)),
		firstNonEmpty(info.ScriptPath, info.LogPath),
	)
	jm.mu.Lock()
	defer jm.mu.Unlock()
	if err := os.MkdirAll(jm.dirs.LogDir, 0o700); err != nil {
		return
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.WriteString(line)
}

// firstNonEmpty 回傳第一個非空字串。
func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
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

// Stop 停止指定 Job（kill 整棵終端窗口進程樹與降級 runner 進程）。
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
	termIDs := append([]string(nil), j.termIDs...)
	runnerIDs := make([]string, 0, len(j.runnerOf))
	for id := range j.runnerOf {
		runnerIDs = append(runnerIDs, id)
	}
	cancel := j.cancel
	j.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	tr := jm.termRunner()
	var errs []error
	for _, id := range termIDs {
		if tr != nil {
			if err := tr.Stop(id, force); err != nil {
				errs = append(errs, err)
			}
		}
	}
	for _, id := range runnerIDs {
		if jm.mgr != nil {
			if err := jm.mgr.Stop(id, force); err != nil && !errors.Is(err, runner.ErrNotFound) {
				errs = append(errs, err)
			}
		}
	}
	// 等待 Job 進入終態（終端窗口 kill 後需要等完成標記/行程回收），
	// 讓呼叫端回傳後 Services() 能立即反映 stopped。
	waitCtx, waitCancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer waitCancel()
	if info, done := jm.waitDone(waitCtx, jobID); !done && info.Running() {
		// 逾時：再強制停一次，仍不阻塞呼叫端過久。
		for _, id := range termIDs {
			if tr != nil {
				_ = tr.Stop(id, true)
			}
		}
		for _, id := range runnerIDs {
			if jm.mgr != nil {
				_ = jm.mgr.Stop(id, true)
			}
		}
	}
	return errors.Join(errs...)
}

// StopAll 停止所有執行中的 Job（grace 內未結束則強制停止）。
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
	timer := time.NewTimer(grace)
	defer timer.Stop()
	for _, j := range active {
		select {
		case <-j.done:
		case <-timer.C:
			for _, k := range active {
				_ = jm.Stop(k.info.ID, true)
			}
			return errors.Join(errs...)
		}
	}
	return errors.Join(errs...)
}

// jobByID 依 ID 取得 Job 條目。
func (jm *jobManager) jobByID(id string) *jobEntry {
	jm.mu.Lock()
	defer jm.mu.Unlock()
	return jm.jobs[id]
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

// ActiveJobs 回傳執行中的 Job 清單（依開始時間遞增）。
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

// ActiveCount 回傳執行中的 Job 數。
func (jm *jobManager) ActiveCount() int {
	jm.mu.Lock()
	defer jm.mu.Unlock()
	return len(jm.active)
}

// Logs 取 Job 摘要日誌（v2 起不含子行程輸出，僅摘要行）。
func (jm *jobManager) Logs(jobID string, sinceSeq uint64, max int) JobLogPage {
	j := jm.jobByID(jobID)
	if j == nil {
		return JobLogPage{}
	}
	return j.logs(sinceSeq, max)
}

// SendStdin 在 v2 已不支援（輸入由外部窗口本身處理）。
func (jm *jobManager) SendStdin(jobID, text string) error {
	if jm.jobByID(jobID) == nil {
		return runner.ErrNotFound
	}
	return runner.ErrNoStdin
}

// waitDone 等待 Job 進入終態（供一鍵啟動編排使用）。
func (jm *jobManager) waitDone(ctx context.Context, jobID string) (JobInfo, bool) {
	j := jm.jobByID(jobID)
	if j == nil {
		return JobInfo{}, false
	}
	select {
	case <-j.done:
		return j.infoCopy(), true
	case <-ctx.Done():
		return j.infoCopy(), false
	}
}

// currentRingSize 回傳新 Job 的摘要行上限。
func (jm *jobManager) currentRingSize() int {
	jm.mu.Lock()
	defer jm.mu.Unlock()
	return jm.ringSize
}

// setRingSize 更新新 Job 的摘要行上限。
func (jm *jobManager) setRingSize(n int) {
	if n <= 0 {
		return
	}
	jm.mu.Lock()
	jm.ringSize = n
	jm.mu.Unlock()
}

// setLogKeep 更新降級日誌保留策略。
func (jm *jobManager) setLogKeep(keep bool, maxFiles int) {
	jm.mu.Lock()
	jm.logKeep = keep
	if maxFiles > 0 {
		jm.maxLogFiles = maxFiles
	}
	jm.mu.Unlock()
}

// retentionConfig 回傳目前的日誌保留策略。
func (jm *jobManager) retentionConfig() (keep bool, maxFiles int) {
	jm.mu.Lock()
	defer jm.mu.Unlock()
	if jm.maxLogFiles <= 0 {
		return jm.logKeep, 50
	}
	return jm.logKeep, jm.maxLogFiles
}

// pruneLogs 清理過舊的降級 runner 日誌（fallback-*.log），保留最新 N 個。
func (jm *jobManager) pruneLogs() {
	if strings.TrimSpace(jm.dirs.LogDir) == "" {
		return
	}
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
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if !strings.HasPrefix(name, "fallback-") || !strings.HasSuffix(strings.ToLower(name), ".log") {
			continue
		}
		info, statErr := e.Info()
		if statErr != nil {
			continue
		}
		files = append(files, logFile{path: filepath.Join(jm.dirs.LogDir, name), mod: info.ModTime()})
	}
	if len(files) == 0 {
		return
	}
	sort.Slice(files, func(i, k int) bool { return files[i].mod.After(files[k].mod) })
	_, maxFiles := jm.retentionConfig()
	for i := maxFiles; i < len(files); i++ {
		_ = os.Remove(files[i].path)
	}
}

// kindTitle 回傳 Job 種類的預設（翻譯）標題。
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
	case kindBackendRun, kindBackendDebug:
		key = "backend.run.tab"
	case kindFrontendDebug:
		key = "frontend.debug.tab"
	case kindInstall:
		key = "settings.install.action"
	}
	return jm.trText(key)
}

// extraEnvList 回傳偏好中的附加環境（PATH 前置 + 額外鍵值）。
func (jm *jobManager) extraEnvList() []string {
	if jm.extraEnv == nil {
		return nil
	}
	return jm.extraEnv()
}

// keepOpenValue 回傳「任務完成後保留終端視窗」的目前偏好。
//
// 每次開窗前都重新讀取（而非建立 jobManager 時快照），使設定頁保存後
// 對後續窗口任務即時生效；未注入時回退 false（完成即關窗，符合預設）。
func (jm *jobManager) keepOpenValue() bool {
	if jm.keepOpen == nil {
		return false
	}
	return jm.keepOpen()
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

// runnerKind 將 build.CmdKind 映射為 runner.Kind（降級路徑使用）。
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

// jobSummaryJSON 是 jobs.log 的可選 JSON 形式（保留給未來需要結構化摘要時）。
type jobSummaryJSON struct {
	Time       string `json:"time"`
	ID         string `json:"id"`
	Kind       string `json:"kind"`
	State      string `json:"state"`
	Title      string `json:"title"`
	Duration   string `json:"duration"`
	ScriptPath string `json:"scriptPath,omitempty"`
}

// MarshalJobSummary 回傳單一 Job 的 JSON 摘要（測試/診斷用）。
func MarshalJobSummary(info JobInfo) ([]byte, error) {
	return json.Marshal(jobSummaryJSON{
		Time:       info.EndedAt.Format(time.RFC3339),
		ID:         info.ID,
		Kind:       string(info.Kind),
		State:      string(info.State),
		Title:      info.Title,
		Duration:   formatDuration(info.EndedAt.Sub(info.StartedAt)),
		ScriptPath: firstNonEmpty(info.ScriptPath, info.LogPath),
	})
}

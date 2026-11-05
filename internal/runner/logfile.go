package runner

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// logQueueSize 是落盤佇列容量；佇列滿時丟棄日誌行並累計 dropped。
const logQueueSize = 4096

// logSink 是單一執行項目的日誌落盤器。
//
// 設計：
//   - 單一 writer goroutine 依序寫檔，避免多 goroutine 競爭；
//   - 寫入為非阻塞：佇列滿時丟棄該行並累計 dropped；
//   - 檔名為 <清洗後的 ID>-<yyyyMMdd-HHmmss>.log，重名時追加 -2、-3…；
//   - 任務結束時依結果決定保留策略（見 docs/architecture.md §2.5.7 與 Lead 決策 Q-6）：
//     失敗任務永久保留（不重新命名）；成功任務在 KeepLogFiles=false 時刪除，
//     為 true 時改名為 <base>-ok.log 並只保留最近 MaxLogFiles 個。
type logSink struct {
	dir  string
	id   string
	path string

	file *os.File
	ch   chan LogLine
	wg   sync.WaitGroup

	dropped atomic.Uint64

	once      sync.Once
	closeErr  error
	finalPath string
}

// newLogSink 在 dir 下建立新的日誌檔；dir 必須非空。
func newLogSink(dir, id string, ts time.Time) (*logSink, error) {
	if dir == "" {
		return nil, fmt.Errorf("runner: empty log dir")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("runner: create log dir: %w", err)
	}
	base := sanitizeLogName(id) + "-" + ts.Format("20060102-150405")
	path := filepath.Join(dir, base+".log")
	for i := 2; ; i++ {
		if _, err := os.Stat(path); os.IsNotExist(err) {
			break
		}
		if i > 999 {
			return nil, fmt.Errorf("runner: cannot allocate log file name for %q", id)
		}
		path = filepath.Join(dir, fmt.Sprintf("%s-%d.log", base, i))
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil, fmt.Errorf("runner: open log file: %w", err)
	}
	s := &logSink{
		dir:  dir,
		id:   id,
		path: path,
		file: file,
		ch:   make(chan LogLine, logQueueSize),
	}
	s.wg.Add(1)
	go s.run()
	return s, nil
}

// newLogSinkFile 在指定檔案路徑建立日誌檔（覆寫既有內容，供 Spec.LogPath 使用）。
func newLogSinkFile(path string) (*logSink, error) {
	if strings.TrimSpace(path) == "" {
		return nil, fmt.Errorf("runner: empty log path")
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("runner: create log dir: %w", err)
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return nil, fmt.Errorf("runner: open log file: %w", err)
	}
	s := &logSink{
		dir:  dir,
		path: path,
		file: file,
		ch:   make(chan LogLine, logQueueSize),
	}
	s.wg.Add(1)
	go s.run()
	return s, nil
}

// run 是唯一的 writer goroutine。
func (s *logSink) run() {
	defer s.wg.Done()
	for line := range s.ch {
		if _, err := fmt.Fprintf(s.file, "%s\t%s\t%s\n",
			logLineTime(line.Time), line.Stream.String(), StripANSI(line.Text)); err != nil {
			s.dropped.Add(1)
		}
	}
}

// write 非阻塞寫入一行；佇列滿時丟棄並累計 dropped。
//
// finish 關閉佇列後，仍在收尾的讀取器可能還會送來最後幾行；
// 此時對已關閉通道發送會 panic，因此以 recover 吞掉並丟棄該行。
func (s *logSink) write(line LogLine) {
	if s == nil {
		return
	}
	defer func() {
		_ = recover()
	}()
	select {
	case s.ch <- line:
	default:
		s.dropped.Add(1)
	}
}

// pathValue 回傳目前日誌檔路徑（尚未 finalize 時為執行中路徑）。
func (s *logSink) pathValue() string {
	if s == nil {
		return ""
	}
	return s.path
}

// droppedCount 回傳累計被丟棄的行數。
func (s *logSink) droppedCount() uint64 {
	if s == nil {
		return 0
	}
	return s.dropped.Load()
}

// finish 關閉落盤器並套用保留策略，回傳最終日誌路徑（空字串表示已刪除）。
//
// success 表示任務是否成功；keep 對應 Options.KeepLogFiles；
// maxFiles 是成功任務日誌的保留上限。
func (s *logSink) finish(success, keep bool, maxFiles int) (string, error) {
	if s == nil {
		return "", nil
	}
	s.once.Do(func() {
		close(s.ch)
		s.wg.Wait()
		if err := s.file.Close(); err != nil {
			s.closeErr = err
		}
		s.finalPath = s.applyRetention(success, keep, maxFiles)
	})
	return s.finalPath, s.closeErr
}

// applyRetention 依結果決定日誌檔去留，回傳最終路徑。
func (s *logSink) applyRetention(success, keep bool, maxFiles int) string {
	if !success {
		// 失敗任務：永久保留。
		return s.path
	}
	if !keep {
		if err := os.Remove(s.path); err == nil {
			return ""
		}
		return s.path
	}
	donePath := strings.TrimSuffix(s.path, ".log") + "-ok.log"
	if err := os.Rename(s.path, donePath); err != nil {
		return s.path
	}
	cleanupSuccessLogs(s.dir, maxFiles)
	return donePath
}

// cleanupSuccessLogs 只保留最近 maxFiles 個成功任務日誌（*-ok.log），刪除較舊者。
func cleanupSuccessLogs(dir string, maxFiles int) {
	if maxFiles <= 0 {
		maxFiles = 50
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	type successLog struct {
		path    string
		modTime time.Time
	}
	var logs []successLog
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasSuffix(name, "-ok.log") {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		logs = append(logs, successLog{path: filepath.Join(dir, name), modTime: info.ModTime()})
	}
	if len(logs) <= maxFiles {
		return
	}
	sort.Slice(logs, func(i, j int) bool { return logs[i].modTime.Before(logs[j].modTime) })
	for _, item := range logs[:len(logs)-maxFiles] {
		_ = os.Remove(item.path)
	}
}

// sanitizeLogName 把 ID 清洗成安全檔名：只保留英數與 . _ -，其餘換成 '_'。
func sanitizeLogName(id string) string {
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
		return "job"
	}
	if len(name) > 80 {
		name = name[:80]
	}
	return name
}

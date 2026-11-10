package runner

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// TestRingBufferAppendOverflow 驗證環形緩衝的容量覆寫、Seq 單調與增量查詢。
func TestRingBufferAppendOverflow(t *testing.T) {
	ring := newRingBuffer(3)
	base := time.Now()
	for i := 1; i <= 5; i++ {
		line := ring.append(StreamStdout, base.Add(time.Duration(i)*time.Millisecond), "line"+itoa(i))
		if line.Seq != uint64(i) {
			t.Fatalf("Seq = %d, want %d", line.Seq, i)
		}
	}
	if got := ring.length(); got != 3 {
		t.Fatalf("length = %d, want 3", got)
	}
	if got := ring.headSeq(); got != 3 {
		t.Fatalf("headSeq = %d, want 3", got)
	}
	if got := ring.tailSeq(); got != 5 {
		t.Fatalf("tailSeq = %d, want 5", got)
	}
	if got := ring.page(0, 0).Dropped; got != 2 {
		t.Fatalf("dropped = %d, want 2", got)
	}
	page := ring.page(3, 0)
	if len(page.Lines) != 2 || page.Lines[0].Text != "line4" || page.Lines[1].Text != "line5" {
		t.Fatalf("page(3) = %+v, want line4,line5", page.Lines)
	}
	limited := ring.page(0, 2)
	if len(limited.Lines) != 2 || limited.Lines[0].Seq != 3 || limited.Lines[1].Seq != 4 {
		t.Fatalf("page(0,2) = %+v, want seq3,seq4", limited.Lines)
	}
}

// TestRingBufferEmpty 驗證空緩衝的邊界值。
func TestRingBufferEmpty(t *testing.T) {
	ring := newRingBuffer(4)
	if ring.headSeq() != 0 || ring.tailSeq() != 0 || ring.since(0, 0) != nil {
		t.Fatal("empty ring should return zero values")
	}
	// 容量 <=0 應被修正為 1。
	tiny := newRingBuffer(0)
	tiny.append(StreamSystem, time.Now(), "x")
	tiny.append(StreamSystem, time.Now(), "y")
	if tiny.length() != 1 || tiny.page(0, 0).Dropped != 1 {
		t.Fatalf("capacity guard failed: %+v", tiny.page(0, 0))
	}
}

// TestLineBufferFeed 驗證切行、CRLF 與殘餘行。
func TestLineBufferFeed(t *testing.T) {
	buffer := &lineBuffer{max: 1024}
	lines := buffer.feed([]byte("alpha\r\nbeta\ngamma"))
	if len(lines) != 2 || string(lines[0]) != "alpha" || string(lines[1]) != "beta" {
		t.Fatalf("feed = %q", lines)
	}
	pending, ok := buffer.takePending()
	if !ok || string(pending) != "gamma" {
		t.Fatalf("pending = %q, ok=%v", pending, ok)
	}
	if _, ok := buffer.takePending(); ok {
		t.Fatal("pending should be empty after take")
	}
}

// TestLineBufferTruncation 驗證超長行截斷與標記。
func TestLineBufferTruncation(t *testing.T) {
	buffer := &lineBuffer{max: 4}
	lines := buffer.feed([]byte("abcdefg\n"))
	if len(lines) != 1 {
		t.Fatalf("len(lines) = %d, want 1", len(lines))
	}
	got := string(lines[0])
	want := "abcd…[truncated 3 bytes]"
	if got != want {
		t.Fatalf("truncated line = %q, want %q", got, want)
	}
}

// TestDecodeLine 驗證各種編碼的解碼路徑。
func TestDecodeLine(t *testing.T) {
	gbk := []byte{0xD6, 0xD0, 0xCE, 0xC4} // GBK「中文」
	utf16le := []byte{0xFF, 0xFE, 'h', 0x00, 'i', 0x00}

	cases := []struct {
		name   string
		raw    []byte
		want   string
		failed bool
	}{
		{"empty", nil, "", false},
		{"utf8", []byte("中文 abc"), "中文 abc", false},
		{"utf8-bom", append([]byte{0xEF, 0xBB, 0xBF}, []byte("中文")...), "中文", false},
		{"gbk", gbk, "中文", false},
		{"utf16le-bom", utf16le, "hi", false},
		{"nul", []byte("a\x00b"), "a\u2400b", false},
		// 無效位元組：連續無效序列以單一替換字元表示（strings.ToValidUTF8 行為）。
		{"invalid", []byte{0xFF, 0xFF, 0xFF, 0xFF}, "\uFFFD", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, failed := decodeLine(tc.raw)
			if got != tc.want || failed != tc.failed {
				t.Fatalf("decodeLine(% x) = (%q, %v), want (%q, %v)", tc.raw, got, failed, tc.want, tc.failed)
			}
		})
	}
}

// TestSplitANSI 驗證 ANSI SGR 切段與樣式。
func TestSplitANSI(t *testing.T) {
	spans := SplitANSI("\x1b[31mred\x1b[0m normal")
	if len(spans) != 2 {
		t.Fatalf("len(spans) = %d, want 2 (%+v)", len(spans), spans)
	}
	if spans[0].Text != "red" || spans[0].Color != ColorRed {
		t.Fatalf("span0 = %+v", spans[0])
	}
	if spans[1].Text != " normal" || spans[1].Color != ColorDefault {
		t.Fatalf("span1 = %+v", spans[1])
	}

	bold := SplitANSI("\x1b[1;32mok\x1b[22m")
	if len(bold) != 1 || !bold[0].Bold || bold[0].Color != ColorGreen || bold[0].Text != "ok" {
		t.Fatalf("bold spans = %+v", bold)
	}

	plain := SplitANSI("no color")
	if len(plain) != 1 || plain[0].Text != "no color" || plain[0].Color != ColorDefault {
		t.Fatalf("plain spans = %+v", plain)
	}
	if got := SplitANSI(""); got != nil {
		t.Fatalf("empty text spans = %+v", got)
	}
}

// TestStripANSI 驗證移除轉義序列。
func TestStripANSI(t *testing.T) {
	if got := StripANSI("\x1b[31mred\x1b[0m plain"); got != "red plain" {
		t.Fatalf("StripANSI = %q", got)
	}
	if got := StripANSI("no esc"); got != "no esc" {
		t.Fatalf("StripANSI = %q", got)
	}
	if got := StripANSI("broken \x1b[31"); got != "broken " {
		t.Fatalf("StripANSI(broken) = %q", got)
	}
}

// TestMergeEnv 驗證環境變數合併規則。
func TestMergeEnv(t *testing.T) {
	base := []string{"PATH=/usr/bin", "HOME=/home/user", "BROKEN"}
	merged := mergeEnv(base, []string{"HOME=/tmp/home", "PORT=8080", "=bad", "NOEQUALS"})
	if len(merged) < 4 {
		t.Fatalf("merged = %v", merged)
	}
	if merged[0] != "PATH=/usr/bin" {
		t.Fatalf("base order changed: %v", merged)
	}
	if merged[1] != "HOME=/tmp/home" {
		t.Fatalf("override failed: %v", merged)
	}
	joined := strings.Join(merged, "\n")
	if !strings.Contains(joined, "PORT=8080") {
		t.Fatalf("append failed: %v", merged)
	}
	if strings.Count(joined, "HOME=") != 1 {
		t.Fatalf("duplicate HOME: %v", merged)
	}
	if strings.Contains(joined, "=bad") {
		t.Fatalf("invalid entry kept: %v", merged)
	}

	if runtime.GOOS == "windows" {
		got := mergeEnv([]string{"Path=C:\\a"}, []string{"PATH=C:\\b"})
		if len(got) != 1 || got[0] != "PATH=C:\\b" {
			t.Fatalf("windows case-insensitive merge = %v", got)
		}
	}
	if got := mergeEnv(nil, []string{"A=1"}); len(got) != 1 || got[0] != "A=1" {
		t.Fatalf("mergeEnv(nil) = %v", got)
	}
}

// TestDetectURL 驗證本機 URL 擷取。
func TestDetectURL(t *testing.T) {
	cases := []struct {
		text string
		want string
		ok   bool
	}{
		{"请在浏览器打开 http://127.0.0.1:8080/config 完成配置", "http://127.0.0.1:8080/config", true},
		{"listening on http://localhost:3000", "http://localhost:3000", true},
		{"https://[::1]:8443/path", "https://[::1]:8443/path", true},
		{"see (http://127.0.0.1:9000).", "http://127.0.0.1:9000", true},
		{"https://example.com", "", false},
		{"no url here", "", false},
	}
	for _, tc := range cases {
		got, ok := detectURL(tc.text)
		if got != tc.want || ok != tc.ok {
			t.Fatalf("detectURL(%q) = (%q, %v), want (%q, %v)", tc.text, got, ok, tc.want, tc.ok)
		}
	}
}

// TestSanitizeLogName 驗證日誌檔名清洗。
func TestSanitizeLogName(t *testing.T) {
	cases := map[string]string{
		"build#1":        "build_1",
		"a b/c":          "a_b_c",
		"":               "job",
		"../../etc/pass": "etc_pass",
	}
	for in, want := range cases {
		if got := sanitizeLogName(in); got != want {
			t.Fatalf("sanitizeLogName(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestLogSinkRetention 驗證成功/失敗日誌的保留策略。
func TestLogSinkRetention(t *testing.T) {
	dir := testTempDir(t, "logs")
	now := time.Now()

	// 失敗任務：保留原檔名。
	failedSink, err := newLogSink(dir, "failed job", now)
	if err != nil {
		t.Fatalf("newLogSink: %v", err)
	}
	failedSink.write(LogLine{Seq: 1, Stream: StreamStderr, Time: now, Text: "\x1b[31mboom\x1b[0m"})
	failedPath, err := failedSink.finish(false, true, 50)
	if err != nil {
		t.Fatalf("finish(failed): %v", err)
	}
	if failedPath == "" || !strings.HasSuffix(failedPath, ".log") || strings.HasSuffix(failedPath, "-ok.log") {
		t.Fatalf("failed log path = %q", failedPath)
	}
	data, err := os.ReadFile(failedPath)
	if err != nil {
		t.Fatalf("read failed log: %v", err)
	}
	if !bytes.Contains(data, []byte("\tSTDERR\tboom\n")) {
		t.Fatalf("failed log content = %q", data)
	}
	if bytes.Contains(data, []byte("\x1b[")) {
		t.Fatalf("failed log should strip ANSI: %q", data)
	}

	// 成功任務且 keep=false：刪除。
	droppedSink, err := newLogSink(dir, "ok-drop", now)
	if err != nil {
		t.Fatalf("newLogSink: %v", err)
	}
	droppedSink.write(LogLine{Seq: 1, Stream: StreamStdout, Time: now, Text: "bye"})
	droppedPath, err := droppedSink.finish(true, false, 50)
	if err != nil {
		t.Fatalf("finish(true,false): %v", err)
	}
	if droppedPath != "" {
		t.Fatalf("success log should be removed, got %q", droppedPath)
	}

	// 成功任務且 keep=true：改名為 -ok.log 並裁切到上限。
	for i := 0; i < 3; i++ {
		old := filepath.Join(dir, "old-"+itoa(i)+"-ok.log")
		if err := os.WriteFile(old, []byte("old"), 0o600); err != nil {
			t.Fatalf("write old log: %v", err)
		}
		oldTime := now.Add(-time.Duration(i+1) * time.Hour)
		if err := os.Chtimes(old, oldTime, oldTime); err != nil {
			t.Fatalf("chtimes: %v", err)
		}
	}
	keepSink, err := newLogSink(dir, "ok-keep", now)
	if err != nil {
		t.Fatalf("newLogSink: %v", err)
	}
	keepSink.write(LogLine{Seq: 1, Stream: StreamStdout, Time: now, Text: "done"})
	keptPath, err := keepSink.finish(true, true, 2)
	if err != nil {
		t.Fatalf("finish(true,true): %v", err)
	}
	if keptPath == "" || !strings.HasSuffix(keptPath, "-ok.log") {
		t.Fatalf("kept log path = %q", keptPath)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir: %v", err)
	}
	okCount := 0
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), "-ok.log") {
			okCount++
		}
	}
	if okCount != 2 {
		t.Fatalf("ok logs = %d, want 2", okCount)
	}
}

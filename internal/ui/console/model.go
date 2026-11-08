package console

import (
	"strings"
	"time"
	"unicode"
)

// Stream 是日誌行的來源種類。
//
// 數值刻意與 internal/runner.StreamKind 對齊（stdout=1、stderr=2、
// system=3），shell 直接轉型即可；StreamStep 是本套件額外提供的顯示用
// 來源（步驟邊界訊息），shell 可把帶 Step 編號的系統行標成此值以使用
// 不同預設色。未知數值一律視為 stdout。
type Stream int

// 支援的日誌來源種類。
const (
	// StreamStdout 是子進程標準輸出；數值與 runner.StreamStdout 一致。
	StreamStdout Stream = 1 + iota
	// StreamStderr 是子進程標準錯誤；數值與 runner.StreamStderr 一致。
	StreamStderr
	// StreamSystem 是應用程式產生的系統訊息；數值與 runner.StreamSystem 一致。
	StreamSystem
	// StreamStep 是步驟邊界訊息（顯示用，runner 沒有對應值）。
	StreamStep
)

// String 回傳來源的技術名稱（不翻譯，供除錯與匯出使用）。
func (s Stream) String() string {
	switch s {
	case StreamStdout:
		return "stdout"
	case StreamStderr:
		return "stderr"
	case StreamSystem:
		return "system"
	case StreamStep:
		return "step"
	default:
		return "stdout"
	}
}

// normalizeStream 把未知來源收斂為 StreamStdout。
func normalizeStream(s Stream) Stream {
	switch s {
	case StreamStdout, StreamStderr, StreamSystem, StreamStep:
		return s
	default:
		return StreamStdout
	}
}

// Line 是一行日誌。
//
// Seq 必須在同一資料來源內單調遞增（runner 的 ring 從 1 開始配發）；
// Time 可為零值（顯示時省略時間戳）；Text 保留 ANSI 轉義碼，由檢視層
// 解析著色，也允許含 '\t'。
type Line struct {
	// Seq 是單調遞增的行號，用於增量輪詢。
	Seq uint64
	// Stream 是輸出來源。
	Stream Stream
	// Text 是原始文字（可含 ANSI 轉義碼，不含結尾換行）。
	Text string
	// Time 是這一行產生的時間；零值表示不顯示時間。
	Time time.Time
}

// Source 是控制台檢視的日誌資料來源。
//
// 檢視層以固定頻率（建議 50ms）呼叫 Poll 拉取增量，避免逐行事件洪水。
// Poll 必須是併發安全的：shell 會在同一個 goroutine 內依序呼叫，但可能
// 與 UI 主執行緒的其他操作並行。
//
// 回傳值：
//   - lines：Seq 大於 afterSeq 的行，最多 max 行；max<=0 表示「全部」。
//   - head：目前緩衝中最舊的 Seq（0 表示空）。
//   - tail：目前緩衝中最新的 Seq（0 表示空）。
//   - dropped：因超過緩衝上限而被來源丟棄的累計行數。
type Source interface {
	Poll(afterSeq uint64, max int) (lines []Line, head, tail uint64, dropped int)
}

// SourceFunc 讓一般函式可直接當 Source 使用（測試與 shell 的簡易轉接）。
type SourceFunc func(afterSeq uint64, max int) (lines []Line, head, tail uint64, dropped int)

// Poll 實作 Source 介面。
func (f SourceFunc) Poll(afterSeq uint64, max int) (lines []Line, head, tail uint64, dropped int) {
	return f(afterSeq, max)
}

// FilterMode 是過濾模式。
type FilterMode int

const (
	// FilterHighlight 保留全部行，只把符合關鍵字的片段加上背景色。
	FilterHighlight FilterMode = iota
	// FilterOnly 只顯示符合關鍵字的行（過濾視圖）。
	FilterOnly
)

// Filter 是搜尋/過濾條件。
type Filter struct {
	// Keyword 是搜尋字串；空字串代表不過濾也不高亮。
	Keyword string
	// Mode 是過濾模式（只影響「僅顯示匹配行」與「高亮」的差異）。
	Mode FilterMode
	// CaseSensitive 為 true 時區分大小寫。
	CaseSensitive bool
}

// Active 回報是否設定了關鍵字。
func (f Filter) Active() bool { return f.Keyword != "" }

// Match 回報 text 是否包含關鍵字；未設定關鍵字時一律回報 true。
//
// 大小寫不敏感模式使用 Unicode 簡單大小寫折疊（strings.ToLower），對中文、
// 日文與 emoji 沒有影響。
func (f Filter) Match(text string) bool {
	if f.Keyword == "" {
		return true
	}
	if f.CaseSensitive {
		return strings.Contains(text, f.Keyword)
	}
	return strings.Contains(strings.ToLower(text), strings.ToLower(f.Keyword))
}

// matchRanges 找出 text 中所有符合關鍵字的 rune 區間 [start, end)。
//
// 大小寫不敏感模式逐 rune 做 unicode.ToLower 比較，足以處理一般 UI 搜尋；
// text 可以是含 '\t' 的純文字。回傳的區間依 start 升序且互不重疊。
func matchRanges(text []rune, keyword string, caseSensitive bool) [][2]int {
	if keyword == "" {
		return nil
	}
	pattern := []rune(keyword)
	if len(pattern) == 0 || len(pattern) > len(text) {
		return nil
	}
	fold := func(r rune) rune {
		if caseSensitive {
			return r
		}
		return unicode.ToLower(r)
	}
	folded := make([]rune, len(pattern))
	for i, r := range pattern {
		folded[i] = fold(r)
	}
	var out [][2]int
	for i := 0; i+len(pattern) <= len(text); {
		match := true
		for j := range pattern {
			if fold(text[i+j]) != folded[j] {
				match = false
				break
			}
		}
		if match {
			out = append(out, [2]int{i, i + len(pattern)})
			i += len(pattern)
			continue
		}
		i++
	}
	return out
}

// entry 是環形緩衝中的一行（不可變）。
//
// spans 是解析後的樣式片段，供檢視層建立 TextGrid 儲存格；text 是移除
// ANSI/控制碼後的純文字，供過濾、複製與匯出使用。兩者共用同一份原始
// 字串，不重複配置。
type entry struct {
	seq       uint64
	stream    Stream
	at        time.Time
	spans     []Span
	text      string
	truncated bool
}

// newEntry 由 Line 建立緩衝項目，並依 maxRunes 截斷超長行。
func newEntry(line Line, maxRunes int) *entry {
	spans, truncated := truncateSpans(ParseANSI(line.Text), maxRunes)
	plain := plainText(spans)
	if truncated {
		plain += " …"
	}
	return &entry{
		seq:       line.Seq,
		stream:    normalizeStream(line.Stream),
		at:        line.Time,
		spans:     spans,
		text:      plain,
		truncated: truncated,
	}
}

// plainText 把樣式片段接回純文字。
func plainText(spans []Span) string {
	if len(spans) == 0 {
		return ""
	}
	if len(spans) == 1 {
		return spans[0].Text
	}
	var b strings.Builder
	total := 0
	for _, s := range spans {
		total += len(s.Text)
	}
	b.Grow(total)
	for _, s := range spans {
		b.WriteString(s.Text)
	}
	return b.String()
}

// ringBuffer 是固定容量的環形日誌緩衝。
//
// 設計重點：
//   - 固定容量，滿了之後覆蓋最舊一行並累計 dropped；
//   - 儲存 *entry，快照只需複製指標，成本低；
//   - 不加鎖，由 View.mu 保護。
type ringBuffer struct {
	buf     []*entry
	head    int
	count   int
	dropped int
}

// newRingBuffer 建立指定容量的環形緩衝；容量小於 1 時視為 1。
func newRingBuffer(capacity int) *ringBuffer {
	if capacity < 1 {
		capacity = 1
	}
	return &ringBuffer{buf: make([]*entry, capacity)}
}

// capacity 回傳環形緩衝容量。
func (r *ringBuffer) capacity() int { return len(r.buf) }

// append 寫入一行；緩衝已滿時覆蓋最舊一行並增加 dropped。
func (r *ringBuffer) append(e *entry) {
	if r.count < len(r.buf) {
		r.buf[(r.head+r.count)%len(r.buf)] = e
		r.count++
		return
	}
	r.buf[r.head] = e
	r.head = (r.head + 1) % len(r.buf)
	r.dropped++
}

// len 回傳目前行數。
func (r *ringBuffer) len() int { return r.count }

// at 回傳第 i 行（0 = 最舊）；越界回傳 nil。
func (r *ringBuffer) at(i int) *entry {
	if i < 0 || i >= r.count {
		return nil
	}
	return r.buf[(r.head+i)%len(r.buf)]
}

// snapshotRecent 由新到舊收集符合條件的行，最多 limit 行，最後反轉為
// 時間順序（舊→新）回傳。keep 為 nil 表示全部接受。
func (r *ringBuffer) snapshotRecent(limit int, keep func(*entry) bool) []*entry {
	if limit <= 0 || limit > r.count {
		limit = r.count
	}
	out := make([]*entry, 0, limit)
	for i := r.count - 1; i >= 0 && len(out) < limit; i-- {
		e := r.at(i)
		if e == nil {
			continue
		}
		if keep != nil && !keep(e) {
			continue
		}
		out = append(out, e)
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out
}

// newest 回傳最新一行；空緩衝回傳 nil。
func (r *ringBuffer) newest() *entry {
	return r.at(r.count - 1)
}

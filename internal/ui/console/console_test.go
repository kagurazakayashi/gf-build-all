package console

import (
	"image/color"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"

	"github.com/kagurazakayashi/gf-build-all/internal/i18n"
)

// ---- 測試輔助 ----

// newTestApp 建立測試用 Fyne 應用（軟體驅動，不需要真實視窗）。
func newTestApp(t *testing.T) fyne.App {
	t.Helper()
	a := test.NewApp()
	t.Cleanup(func() { a.Quit() })
	return a
}

// newTestBundle 載入內嵌四語訊息包。
func newTestBundle(t *testing.T) *i18n.Bundle {
	t.Helper()
	b, err := i18n.New()
	if err != nil {
		t.Fatalf("i18n.New: %v", err)
	}
	return b
}

// newTestView 建立測試用檢視（會先建立測試 App）。
func newTestView(t *testing.T, opts Options) (*View, fyne.App) {
	t.Helper()
	a := newTestApp(t)
	if opts.Bundle == nil {
		opts.Bundle = newTestBundle(t)
	}
	if opts.Lang == "" {
		opts.Lang = i18n.ZhHans
	}
	v := New(opts)
	if v.CanvasObject() == nil {
		t.Fatal("CanvasObject() 為 nil")
	}
	return v, a
}

// fakeSource 是記憶體中的日誌來源（Seq 從 1 單調遞增）。
type fakeSource struct {
	mu      sync.Mutex
	lines   []Line
	dropped int
}

// add 追加一行純文字日誌。
func (f *fakeSource) add(stream Stream, text string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lines = append(f.lines, Line{
		Seq:    uint64(len(f.lines)) + 1,
		Stream: stream,
		Text:   text,
		Time:   time.Date(2026, 12, 1, 10, 20, 30, 0, time.UTC),
	})
}

// addAt 追加一行指定時間的日誌。
func (f *fakeSource) addAt(stream Stream, text string, at time.Time) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lines = append(f.lines, Line{
		Seq:    uint64(len(f.lines)) + 1,
		Stream: stream,
		Text:   text,
		Time:   at,
	})
}

// addN 追加 n 行一般輸出。
func (f *fakeSource) addN(n int, prefix string) {
	for i := 0; i < n; i++ {
		f.add(StreamStdout, prefix+" line "+itoa(i))
	}
}

// Poll 實作 Source。
func (f *fakeSource) Poll(afterSeq uint64, max int) (lines []Line, head, tail uint64, dropped int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, line := range f.lines {
		if line.Seq > afterSeq {
			lines = append(lines, line)
		}
	}
	if max > 0 && len(lines) > max {
		lines = lines[:max]
	}
	if len(f.lines) > 0 {
		head = f.lines[0].Seq
		tail = f.lines[len(f.lines)-1].Seq
	}
	return lines, head, tail, f.dropped
}

// itoa 是測試用的簡單整數字串轉換（避免額外 import 造成的雜訊）。
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	neg := n < 0
	if neg {
		n = -n
	}
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

// drain 反覆 Refresh 直到來源排空（以緩衝行數不再增加判斷；緩衝已滿時
// 行數會停在上限，因此不能直接比對來源行數）。
func drain(t *testing.T, v *View, src *fakeSource) {
	t.Helper()
	_ = src
	prev := -1
	for i := 0; i < 500; i++ {
		v.Refresh()
		cur := v.Total()
		if cur == prev {
			return
		}
		prev = cur
	}
	t.Fatalf("drain 未在期限內完成：total=%d", v.Total())
}

// rowRunes 回傳某一列所有儲存格的 rune 串。
func rowRunes(v *View, row int) string {
	if row < 0 || row >= len(v.grid.Rows) {
		return ""
	}
	var b strings.Builder
	for _, c := range v.grid.Rows[row].Cells {
		b.WriteRune(c.Rune)
	}
	return b.String()
}

// hasHighlight 回報某一列是否含高亮背景的儲存格。
func hasHighlight(v *View, row int) bool {
	if row < 0 || row >= len(v.grid.Rows) {
		return false
	}
	for _, c := range v.grid.Rows[row].Cells {
		if c.Style != nil && c.Style.BackgroundColor() != nil {
			return true
		}
	}
	return false
}

// rowCellColors 回傳某一列每個儲存格的前景顏色字串序列。
func rowCellColors(v *View, row int) []string {
	if row < 0 || row >= len(v.grid.Rows) {
		return nil
	}
	out := make([]string, 0, len(v.grid.Rows[row].Cells))
	for _, c := range v.grid.Rows[row].Cells {
		if c.Style == nil {
			out = append(out, "<nil>")
			continue
		}
		out = append(out, colorKey(c.Style.TextColor()))
	}
	return out
}

// colorKey 把顏色轉成可比較字串。
func colorKey(c color.Color) string {
	if c == nil {
		return "<nil>"
	}
	n := toNRGBA(c)
	return strings.Join([]string{itoa(int(n.R)), itoa(int(n.G)), itoa(int(n.B)), itoa(int(n.A))}, ",")
}

// ---- ANSI 解析 ----

func TestParseANSI(t *testing.T) {
	tests := []struct {
		name string
		in   string
		want []Span
	}{
		{name: "empty", in: "", want: nil},
		{name: "plain", in: "plain text", want: []Span{{Text: "plain text"}}},
		{name: "cjk emoji", in: "中文🙂內容", want: []Span{{Text: "中文🙂內容"}}},
		{
			name: "red text",
			in:   "\x1b[31mred\x1b[0m",
			want: []Span{{Text: "red", FG: ColorRed}},
		},
		{
			name: "bold red combined",
			in:   "a\x1b[1;31mb\x1b[22m c",
			want: []Span{
				{Text: "a"},
				{Text: "b", FG: ColorRed, Bold: true},
				{Text: " c", FG: ColorRed},
			},
		},
		{
			name: "reset via empty params",
			in:   "\x1b[1m\x1b[mZ",
			want: []Span{{Text: "Z"}},
		},
		{
			name: "background and reset",
			in:   "\x1b[41mX\x1b[49mY",
			want: []Span{
				{Text: "X", BG: ColorRed},
				{Text: "Y"},
			},
		},
		{
			name: "bright foreground",
			in:   "\x1b[91mR\x1b[97mW",
			want: []Span{
				{Text: "R", FG: ColorBrightRed},
				{Text: "W", FG: ColorBrightWhite},
			},
		},
		{
			name: "fg 39 resets only fg",
			in:   "\x1b[1;31mA\x1b[39mB",
			want: []Span{
				{Text: "A", FG: ColorRed, Bold: true},
				{Text: "B", Bold: true},
			},
		},
		{
			name: "faint",
			in:   "\x1b[2mf\x1b[22mn",
			want: []Span{
				{Text: "f", Faint: true},
				{Text: "n"},
			},
		},
		{
			name: "unknown sgr keeps text",
			in:   "\x1b[99mZ",
			want: []Span{{Text: "Z"}},
		},
		{
			name: "non sgr csi dropped",
			in:   "a\x1b[Kb\x1b[2Jc",
			want: []Span{{Text: "abc"}},
		},
		{
			name: "extended palette skipped",
			in:   "\x1b[38;5;31mX",
			want: []Span{{Text: "X"}},
		},
		{
			name: "truecolor skipped",
			in:   "\x1b[38;2;31;2;3mX",
			want: []Span{{Text: "X"}},
		},
		{
			name: "background extended skipped",
			in:   "\x1b[48;5;196mX",
			want: []Span{{Text: "X"}},
		},
		{
			name: "osc title dropped",
			in:   "\x1b]0;title\x07text",
			want: []Span{{Text: "text"}},
		},
		{
			name: "incomplete escape drops only esc",
			in:   "a\x1b[31",
			want: []Span{{Text: "a[31"}},
		},
		{
			name: "cr and bel dropped tab kept",
			in:   "a\rb\x07c\td",
			want: []Span{{Text: "abc\td"}},
		},
		{
			name: "adjacent same style merged",
			in:   "\x1b[31ma\x1b[31mb",
			want: []Span{{Text: "ab", FG: ColorRed}},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ParseANSI(tt.in)
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("ParseANSI(%q) = %#v, want %#v", tt.in, got, tt.want)
			}
		})
	}
}

func TestStripANSI(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{"empty", "", ""},
		{"plain", "hello", "hello"},
		{"color", "\x1b[31mred\x1b[0m text", "red text"},
		{"control", "a\rb\x00c\x7fd", "abcd"},
		{"tab kept", "a\tb", "a\tb"},
		{"csi dropped", "\x1b[2Jclear", "clear"},
		{"cjk", "\x1b[32m中文🙂\x1b[0m", "中文🙂"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := StripANSI(tt.in); got != tt.want {
				t.Fatalf("StripANSI(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestTruncateSpans(t *testing.T) {
	spans := []Span{{Text: "abc", FG: ColorRed}, {Text: "defgh"}}
	got, truncated := truncateSpans(spans, 4)
	if !truncated {
		t.Fatal("預期發生截斷")
	}
	if plainText(got) != "abcd" {
		t.Fatalf("截斷結果 = %q, want %q", plainText(got), "abcd")
	}
	if len(got) != 2 || got[1].FG != ColorDefault {
		t.Fatalf("截斷後片段 = %#v", got)
	}
	// 剛好等於上限：不截斷。
	if got, truncated = truncateSpans(spans, 8); truncated || plainText(got) != "abcdefgh" {
		t.Fatalf("等於上限時不應截斷：truncated=%v text=%q", truncated, plainText(got))
	}
	// 非正數：不截斷。
	if _, truncated = truncateSpans(spans, 0); truncated {
		t.Fatal("maxRunes=0 不應截斷")
	}
	// 多位元字元需落在 rune 邊界。
	got, truncated = truncateSpans([]Span{{Text: "中文測試"}}, 2)
	if !truncated || plainText(got) != "中文" {
		t.Fatalf("CJK 截斷 = %q, truncated=%v", plainText(got), truncated)
	}
}

// ---- 過濾 ----

func TestFilterMatch(t *testing.T) {
	tests := []struct {
		name   string
		filter Filter
		text   string
		want   bool
	}{
		{"empty keyword matches all", Filter{}, "anything", true},
		{"case insensitive", Filter{Keyword: "error"}, "an ERROR here", true},
		{"case sensitive hit", Filter{Keyword: "error", CaseSensitive: true}, "an error here", true},
		{"case sensitive miss", Filter{Keyword: "error", CaseSensitive: true}, "an ERROR here", false},
		{"cjk", Filter{Keyword: "編譯"}, "開始編譯中", true},
		{"unicode fold", Filter{Keyword: "über"}, "ÜBER", true},
		{"no match", Filter{Keyword: "zzz"}, "abc", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.filter.Match(tt.text); got != tt.want {
				t.Fatalf("Match(%q) = %v, want %v", tt.text, got, tt.want)
			}
		})
	}
}

func TestMatchRanges(t *testing.T) {
	text := []rune("ERROR error ErRoR")
	got := matchRanges(text, "error", false)
	want := [][2]int{{0, 5}, {6, 11}, {12, 17}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("matchRanges 大小寫不敏感 = %v, want %v", got, want)
	}
	if got := matchRanges(text, "error", true); !reflect.DeepEqual(got, [][2]int{{6, 11}}) {
		t.Fatalf("matchRanges 大小寫敏感 = %v", got)
	}
	// 不重疊前進：aa 在 aaaa 中只有 0、2。
	if got := matchRanges([]rune("aaaa"), "aa", false); !reflect.DeepEqual(got, [][2]int{{0, 2}, {2, 4}}) {
		t.Fatalf("滑動視窗結果 = %v", got)
	}
	if got := matchRanges([]rune("ab"), "abcdef", false); got != nil {
		t.Fatalf("關鍵字比文字長應回 nil，得到 %v", got)
	}
	if got := matchRanges([]rune("abc"), "", false); got != nil {
		t.Fatalf("空關鍵字應回 nil，得到 %v", got)
	}
}

// ---- 環形緩衝 ----

func TestRingBuffer(t *testing.T) {
	r := newRingBuffer(3)
	if r.capacity() != 3 || r.len() != 0 || r.newest() != nil {
		t.Fatalf("初始狀態不正確：cap=%d len=%d newest=%v", r.capacity(), r.len(), r.newest())
	}
	for i := 1; i <= 5; i++ {
		r.append(&entry{seq: uint64(i), text: "line" + itoa(i)})
	}
	if r.len() != 3 {
		t.Fatalf("len = %d, want 3", r.len())
	}
	if r.dropped != 2 {
		t.Fatalf("dropped = %d, want 2", r.dropped)
	}
	if got := r.at(0).seq; got != 3 {
		t.Fatalf("最舊 seq = %d, want 3", got)
	}
	if got := r.newest().seq; got != 5 {
		t.Fatalf("最新 seq = %d, want 5", got)
	}
	snap := r.snapshotRecent(0, nil)
	if len(snap) != 3 || snap[0].seq != 3 || snap[2].seq != 5 {
		t.Fatalf("snapshotRecent 順序錯誤：%+v", snap)
	}
	even := r.snapshotRecent(0, func(e *entry) bool { return e.seq%2 == 0 })
	if len(even) != 1 || even[0].seq != 4 {
		t.Fatalf("snapshotRecent 過濾錯誤：%+v", even)
	}
	// 容量小於 1 時視為 1。
	if c := newRingBuffer(0).capacity(); c != 1 {
		t.Fatalf("newRingBuffer(0).capacity = %d, want 1", c)
	}
}

func TestNewEntry(t *testing.T) {
	e := newEntry(Line{Seq: 7, Stream: 99, Text: "\x1b[31merr\x1b[0m\tok", Time: time.Unix(0, 0)}, 0)
	if e.seq != 7 {
		t.Fatalf("seq = %d", e.seq)
	}
	if e.stream != StreamStdout {
		t.Fatalf("未知來源應收斂為 stdout，得到 %v", e.stream)
	}
	if e.text != "err\tok" {
		t.Fatalf("text = %q", e.text)
	}
	if e.truncated {
		t.Fatal("不應截斷")
	}
	long := newEntry(Line{Seq: 1, Text: strings.Repeat("a", 100)}, 10)
	if !long.truncated {
		t.Fatal("預期截斷")
	}
	if got := runeLen(long.text); got != 12 { // 10 + " …"
		t.Fatalf("截斷後 rune 數 = %d, text=%q", got, long.text)
	}
}

func TestRuneWidth(t *testing.T) {
	tests := []struct {
		r    rune
		want int
	}{
		{'a', 1},
		{'0', 1},
		{'…', 1}, // 省略號屬 East Asian Ambiguous，按半寬處理
		{'中', 2},
		{'あ', 2},
		{'ア', 2},
		{'한', 2},
		{'，', 2}, // 全形逗號
		{'（', 2},
		{'🙂', 2},
		{'😀', 2},
		{'🇨', 2}, // 區域指示符
	}
	for _, tt := range tests {
		if got := runeWidth(tt.r); got != tt.want {
			t.Errorf("runeWidth(%q) = %d, want %d", tt.r, got, tt.want)
		}
	}
}

func TestViewWideRunePadding(t *testing.T) {
	v, _ := newTestView(t, Options{Variant: theme.VariantDark})
	e := newEntry(Line{Seq: 1, Stream: StreamStdout, Text: "中a🙂"}, 0)
	row := v.buildRow(e, Filter{})
	var b strings.Builder
	for _, c := range row.Cells {
		b.WriteRune(c.Rune)
	}
	// 每個雙寬字元後面要補一個空白儲存格：中(2) a(1) 🙂(2) => 5 個儲存格。
	got := b.String()
	if !strings.HasSuffix(got, "中 a🙂 ") {
		t.Fatalf("雙寬字元未補齊欄位：%q", got)
	}
	if len(row.Cells) != len([]rune(got)) {
		t.Fatalf("儲存格數 = %d", len(row.Cells))
	}
	// 內容列（去掉前綴）應為 5 個儲存格。
	cells := row.Cells
	if n := len(cells); n < 5 {
		t.Fatalf("cells = %d", n)
	}
	// 高亮命中雙寬字元時，補位儲存格也要帶高亮背景。
	e2 := newEntry(Line{Seq: 2, Stream: StreamStdout, Text: "中文錯誤"}, 0)
	row2 := v.buildRow(e2, Filter{Keyword: "中文", Mode: FilterHighlight})
	highlighted := 0
	for _, c := range row2.Cells {
		if c.Style != nil && c.Style.BackgroundColor() != nil {
			highlighted++
		}
	}
	if highlighted < 4 {
		t.Fatalf("高亮儲存格數 = %d, 期望 >= 4（兩個雙寬字元各兩格）", highlighted)
	}
}

// ---- 檢視（需要測試 App） ----

func TestViewConstruction(t *testing.T) {
	v, _ := newTestView(t, Options{Variant: theme.VariantDark})
	if v.CanvasObject() == nil {
		t.Fatal("CanvasObject 為 nil")
	}
	if v.Lines() != 0 || v.Total() != 0 || v.Dropped() != 0 {
		t.Fatalf("初始計數錯誤：lines=%d total=%d dropped=%d", v.Lines(), v.Total(), v.Dropped())
	}
	b := newTestBundle(t)
	want := b.T(i18n.ZhHans, "console.lineStats", "shown", 0, "total", 0)
	if !strings.Contains(v.statsLabel.Text, want) {
		t.Fatalf("統計列 %q 未含 %q", v.statsLabel.Text, want)
	}
	if !v.emptyLabel.Visible() {
		t.Fatal("空狀態提示應可見")
	}
	if v.emptyLabel.Text != b.T(i18n.ZhHans, "console.empty") {
		t.Fatalf("空狀態文字 = %q", v.emptyLabel.Text)
	}
}

func TestViewIngestAndRender(t *testing.T) {
	src := &fakeSource{}
	src.add(StreamStdout, "build started")
	src.add(StreamStderr, "\x1b[31merror:\x1b[0m boom")
	src.add(StreamSystem, "job done")
	v, _ := newTestView(t, Options{Source: src, Variant: theme.VariantDark})

	v.Refresh()
	if v.Total() != 3 || v.Lines() != 3 {
		t.Fatalf("total=%d lines=%d, want 3/3", v.Total(), v.Lines())
	}
	if v.Dropped() != 0 {
		t.Fatalf("dropped = %d", v.Dropped())
	}
	// 第一列應含時間戳與 stdout 標記。
	first := rowRunes(v, 0)
	if !strings.Contains(first, "stdout") || !strings.Contains(first, "build started") {
		t.Fatalf("第一列內容 = %q", first)
	}
	if !strings.Contains(first, "10:20:30.000") {
		t.Fatalf("第一列缺少時間戳：%q", first)
	}
	second := rowRunes(v, 1)
	if !strings.Contains(second, "stderr") || !strings.Contains(second, "error:") {
		t.Fatalf("第二列內容 = %q", second)
	}
	if strings.ContainsAny(first+second, "\x1b") {
		t.Fatal("畫面不應殘留 ANSI 控制碼")
	}
	// 空狀態應隱藏。
	if v.emptyLabel.Visible() {
		t.Fatal("有內容時空狀態應隱藏")
	}
}

func TestViewBatchLimit(t *testing.T) {
	src := &fakeSource{}
	v, _ := newTestView(t, Options{Source: src, BatchSize: 200, Variant: theme.VariantDark})
	// 第一次 Refresh 是切換來源後的全量補齊（此時來源為空）。
	v.Refresh()
	src.addN(450, "line")

	v.Refresh()
	if v.Total() != 200 {
		t.Fatalf("第一次增量 Refresh total = %d, want 200（批次上限）", v.Total())
	}
	v.Refresh()
	if v.Total() != 400 {
		t.Fatalf("第二次增量 Refresh total = %d, want 400", v.Total())
	}
	drain(t, v, src)
	if v.Total() != 450 || v.Lines() != 450 {
		t.Fatalf("完成後 total=%d lines=%d, want 450", v.Total(), v.Lines())
	}
}

func TestViewMaxRowsAndDropped(t *testing.T) {
	src := &fakeSource{}
	src.addN(260, "line")
	v, _ := newTestView(t, Options{
		Source:    src,
		MaxLines:  100,
		MaxRows:   20,
		BatchSize: 50,
		Variant:   theme.VariantDark,
	})
	drain(t, v, src)
	if v.Total() != 100 {
		t.Fatalf("緩衝 total = %d, want 100", v.Total())
	}
	if v.Dropped() != 160 {
		t.Fatalf("dropped = %d, want 160", v.Dropped())
	}
	if v.Lines() != 20 {
		t.Fatalf("渲染列數 = %d, want 20", v.Lines())
	}
	// 最舊的行應已被丟棄：畫面最後一行是最新行。
	last := rowRunes(v, v.Lines()-1)
	if !strings.Contains(last, "line 259") {
		t.Fatalf("最後一列 = %q, 應為最新行", last)
	}
	// 統計列需出現丟棄提示。
	b := newTestBundle(t)
	wantDropped := b.T(i18n.ZhHans, "console.discardedRows", "count", 160)
	if !strings.Contains(v.statsLabel.Text, wantDropped) {
		t.Fatalf("統計列 %q 未含 %q", v.statsLabel.Text, wantDropped)
	}
}

func TestViewFilterModes(t *testing.T) {
	src := &fakeSource{}
	src.add(StreamStdout, "step 1 ok")
	src.add(StreamStderr, "ERROR: failed")
	src.add(StreamStdout, "step 2 ok")
	src.add(StreamStderr, "error again")
	v, _ := newTestView(t, Options{Source: src, Variant: theme.VariantDark})
	v.Refresh()
	if v.Lines() != 4 {
		t.Fatalf("初始 lines = %d, want 4", v.Lines())
	}

	// 僅顯示匹配行（大小寫不敏感）；過濾視圖仍會標記命中的片段。
	v.SetFilter(Filter{Keyword: "error", Mode: FilterOnly})
	if v.Lines() != 2 {
		t.Fatalf("過濾模式 lines = %d, want 2", v.Lines())
	}
	if v.Total() != 4 {
		t.Fatalf("過濾不應影響緩衝 total = %d", v.Total())
	}
	if !hasHighlight(v, 0) {
		t.Fatal("過濾視圖仍應標記命中片段")
	}

	// 大小寫敏感：只剩小寫 error。
	v.SetCaseSensitive(true)
	if v.Lines() != 1 {
		t.Fatalf("大小寫敏感 lines = %d, want 1", v.Lines())
	}

	// 高亮模式：保留全部行並標記命中片段。
	v.SetFilter(Filter{Keyword: "error", Mode: FilterHighlight})
	if v.Lines() != 4 {
		t.Fatalf("高亮模式 lines = %d, want 4", v.Lines())
	}
	if !hasHighlight(v, 1) {
		t.Fatalf("第 2 列應有高亮背景：%q", rowRunes(v, 1))
	}
	if hasHighlight(v, 0) {
		t.Fatal("未命中的列不應高亮")
	}

	// 清空過濾後恢復全部。
	v.SetFilter(Filter{})
	if v.Lines() != 4 {
		t.Fatalf("清除過濾 lines = %d, want 4", v.Lines())
	}
	for i := 0; i < v.Lines(); i++ {
		if hasHighlight(v, i) {
			t.Fatalf("清除過濾後第 %d 列仍有高亮", i)
		}
	}
}

func TestViewEmptyStateAfterFilter(t *testing.T) {
	src := &fakeSource{}
	src.add(StreamStdout, "hello")
	v, _ := newTestView(t, Options{Source: src, Variant: theme.VariantDark})
	v.Refresh()
	v.SetFilter(Filter{Keyword: "zzz", Mode: FilterOnly})
	if v.Lines() != 0 {
		t.Fatalf("lines = %d, want 0", v.Lines())
	}
	if !v.emptyLabel.Visible() {
		t.Fatal("過濾無結果時應顯示提示")
	}
	b := newTestBundle(t)
	if v.emptyLabel.Text != b.T(i18n.ZhHans, "console.filterNoMatch")+"\n"+b.T(i18n.ZhHans, "console.filterNoMatchHelp") {
		t.Fatalf("過濾無結果文字 = %q", v.emptyLabel.Text)
	}
}

func TestViewClearKeepsSourceCursor(t *testing.T) {
	src := &fakeSource{}
	src.addN(5, "old")
	v, _ := newTestView(t, Options{Source: src, Variant: theme.VariantDark})
	drain(t, v, src)
	if v.Total() != 5 {
		t.Fatalf("total = %d, want 5", v.Total())
	}
	v.Clear()
	if v.Total() != 0 || v.Lines() != 0 {
		t.Fatalf("清空後 total=%d lines=%d", v.Total(), v.Lines())
	}
	// 新行仍會進來，且不會重播舊行。
	src.addN(2, "new")
	v.Refresh()
	if v.Total() != 2 {
		t.Fatalf("清空後新增 total = %d, want 2（舊行不應重播）", v.Total())
	}
	if got := rowRunes(v, 0); !strings.Contains(got, "new line 0") {
		t.Fatalf("第一列 = %q, want 新行", got)
	}
}

func TestViewSetSourceAndReload(t *testing.T) {
	src1 := &fakeSource{}
	src1.addN(3, "one")
	v, _ := newTestView(t, Options{Source: src1, Variant: theme.VariantDark})
	drain(t, v, src1)
	if v.Total() != 3 {
		t.Fatalf("第一個來源 total = %d, want 3", v.Total())
	}
	src2 := &fakeSource{}
	src2.addN(2, "two")
	v.SetSource(src2)
	v.Refresh()
	if v.Total() != 2 {
		t.Fatalf("切換來源後 total = %d, want 2", v.Total())
	}
	if got := rowRunes(v, 0); !strings.Contains(got, "two line 0") {
		t.Fatalf("切換後第一列 = %q", got)
	}
	// Reload 應重新全量拉取（內容不變，但不應重複）。
	v.Reload()
	v.Refresh()
	if v.Total() != 2 {
		t.Fatalf("Reload 後 total = %d, want 2", v.Total())
	}
}

func TestViewTabExpansion(t *testing.T) {
	v, _ := newTestView(t, Options{Variant: theme.VariantDark, TabWidth: 4})
	e := newEntry(Line{Seq: 1, Stream: StreamStdout, Text: "a\tb"}, 0)
	row := v.buildRow(e, Filter{})
	var b strings.Builder
	for _, c := range row.Cells {
		b.WriteRune(c.Rune)
	}
	got := b.String()
	if strings.ContainsRune(got, '\t') {
		t.Fatalf("畫面不應含 tab：%q", got)
	}
	idx := strings.Index(got, "a")
	if idx < 0 {
		t.Fatalf("找不到 a：%q", got)
	}
	rest := got[idx+1:]
	spaces := 0
	for spaces < len(rest) && rest[spaces] == ' ' {
		spaces++
	}
	if spaces == 0 || spaces > 4 || !strings.HasPrefix(rest[spaces:], "b") {
		t.Fatalf("tab 展開結果不正確：%q（空格 %d）", got, spaces)
	}
}

func TestViewTruncation(t *testing.T) {
	src := &fakeSource{}
	src.add(StreamStdout, strings.Repeat("x", 200))
	v, _ := newTestView(t, Options{Source: src, MaxLineRunes: 20, Variant: theme.VariantDark})
	v.Refresh()
	if v.Truncated() != 1 {
		t.Fatalf("truncated = %d, want 1", v.Truncated())
	}
	text := v.AllText()
	if !strings.Contains(text, strings.Repeat("x", 20)+" …") {
		t.Fatalf("匯出文字應為 20 個 x 加截斷標記：%q", text)
	}
	if strings.Contains(text, strings.Repeat("x", 21)) {
		t.Fatalf("匯出文字未截斷：%q", text)
	}
	// 畫面最後應有截斷標記。
	row := v.grid.Rows[0]
	var b strings.Builder
	for _, c := range row.Cells {
		b.WriteRune(c.Rune)
	}
	if !strings.HasSuffix(b.String(), "…") {
		t.Fatalf("畫面結尾應為截斷標記：%q", b.String())
	}
}

func TestViewThemeVariantRepaint(t *testing.T) {
	src := &fakeSource{}
	src.add(StreamStderr, "boom")
	v, _ := newTestView(t, Options{Source: src, Variant: theme.VariantDark})
	v.Refresh()
	dark := rowCellColors(v, 0)
	v.SetVariant(theme.VariantLight)
	light := rowCellColors(v, 0)
	if reflect.DeepEqual(dark, light) {
		t.Fatalf("切換主題後顏色未改變（dark=%v light=%v）", dark, light)
	}
	if v.Lines() != 1 {
		t.Fatalf("切換主題後 lines = %d, want 1", v.Lines())
	}
}

func TestViewSetMaxLines(t *testing.T) {
	src := &fakeSource{}
	src.addN(300, "line")
	v, _ := newTestView(t, Options{Source: src, MaxLines: 1000, BatchSize: 100, Variant: theme.VariantDark})
	drain(t, v, src)
	if v.Total() != 300 {
		t.Fatalf("total = %d, want 300", v.Total())
	}
	v.SetMaxLines(100)
	if v.Total() != 100 {
		t.Fatalf("縮小緩衝後 total = %d, want 100", v.Total())
	}
	if v.Dropped() != 200 {
		t.Fatalf("縮小緩衝後 dropped = %d, want 200", v.Dropped())
	}
	// 小於下限時夾到 minBufferLines。
	v.SetMaxLines(1)
	if v.Total() != minBufferLines {
		t.Fatalf("小於下限後 total = %d, want %d", v.Total(), minBufferLines)
	}
}

func TestViewAutoScrollToggle(t *testing.T) {
	src := &fakeSource{}
	v, _ := newTestView(t, Options{Source: src, Variant: theme.VariantDark})
	if !v.AutoScroll() {
		t.Fatal("預設應開啟自動滾動")
	}
	v.SetAutoScroll(false)
	if v.AutoScroll() {
		t.Fatal("SetAutoScroll(false) 未生效")
	}
	src.add(StreamStdout, "line")
	v.Refresh()
	if v.autoCheck.Checked {
		t.Fatal("自動滾動勾選狀態應同步為 false")
	}
}

func TestViewExportAndSave(t *testing.T) {
	src := &fakeSource{}
	src.addAt(StreamStdout, "hello", time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC))
	src.addAt(StreamStderr, "boom", time.Date(2026, 12, 1, 10, 0, 1, 0, time.UTC))
	v, _ := newTestView(t, Options{Source: src, Variant: theme.VariantDark})
	v.Refresh()

	all := v.AllText()
	if !strings.Contains(all, "10:00:00.000 stdout hello") {
		t.Fatalf("AllText = %q", all)
	}
	if !strings.Contains(all, "10:00:01.000 stderr boom") {
		t.Fatalf("AllText 缺少 stderr 行：%q", all)
	}
	if strings.Contains(all, "\x1b") {
		t.Fatal("AllText 不應含 ANSI")
	}

	v.SetFilter(Filter{Keyword: "hello", Mode: FilterOnly})
	vis := v.VisibleText()
	if !strings.Contains(vis, "hello") || strings.Contains(vis, "boom") {
		t.Fatalf("VisibleText = %q", vis)
	}

	path := filepath.Join(t.TempDir(), "log.txt")
	if err := v.SaveToFile(path); err != nil {
		t.Fatalf("SaveToFile: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("讀取匯出檔: %v", err)
	}
	if string(data) != v.AllText() {
		t.Fatalf("匯出內容與 AllText 不一致")
	}
}

func TestViewProgrammaticFilterSyncsControls(t *testing.T) {
	src := &fakeSource{}
	src.add(StreamStdout, "ERROR one")
	src.add(StreamStdout, "ok line")
	v, _ := newTestView(t, Options{Source: src, Variant: theme.VariantDark})
	v.Refresh()

	v.SetFilter(Filter{Keyword: "error", Mode: FilterOnly, CaseSensitive: true})
	if v.search.Text != "error" {
		t.Fatalf("搜尋框未同步：%q", v.search.Text)
	}
	if v.modeSelect.SelectedIndex() != 1 {
		t.Fatalf("模式下拉未同步：index=%d", v.modeSelect.SelectedIndex())
	}
	if !v.caseCheck.Checked {
		t.Fatal("大小寫敏感勾選未同步")
	}
	// 同步控制項不應把條件改回舊值。
	if f := v.Filter(); f.Keyword != "error" || f.Mode != FilterOnly || !f.CaseSensitive {
		t.Fatalf("過濾條件被同步流程覆寫：%+v", f)
	}

	// 模擬使用者輸入（OnChanged 路徑）。
	v.search.SetText("ok")
	v.applyFilterFromUI()
	if f := v.Filter(); f.Keyword != "ok" || f.Mode != FilterOnly || !f.CaseSensitive {
		t.Fatalf("使用者輸入後條件錯誤：%+v", f)
	}
	if v.Lines() != 1 {
		t.Fatalf("使用者輸入過濾後 lines = %d, want 1", v.Lines())
	}
}

func TestViewCopyButtons(t *testing.T) {
	src := &fakeSource{}
	src.add(StreamStdout, "copy me")
	v, a := newTestView(t, Options{Source: src, Variant: theme.VariantDark})
	v.Refresh()
	v.copyAll()
	if got := a.Clipboard().Content(); got != v.AllText() {
		t.Fatalf("剪貼簿內容 = %q, want %q", got, v.AllText())
	}
	// 空檢視時複製應提示而不再更動剪貼簿。
	v.Clear()
	a.Clipboard().SetContent("sentinel")
	v.copyAll()
	if got := a.Clipboard().Content(); got != "sentinel" {
		t.Fatalf("空檢視複製不應覆寫剪貼簿，得到 %q", got)
	}
	b := newTestBundle(t)
	if v.notice.Text != b.T(i18n.ZhHans, "console.copyEmpty") {
		t.Fatalf("空檢視提示 = %q", v.notice.Text)
	}
}

func TestViewStopButton(t *testing.T) {
	stopped := 0
	v, _ := newTestView(t, Options{
		Variant:   theme.VariantDark,
		OnStop:    func() { stopped++ },
		StopLabel: "停止後端",
	})
	if !v.stopBtn.Visible() {
		t.Fatal("有 OnStop 時停止按鈕應可見")
	}
	v.onStopTapped()
	if stopped != 1 {
		t.Fatalf("停止回呼次數 = %d, want 1", stopped)
	}
	v.SetStopHandler(nil, "")
	if v.stopBtn.Visible() {
		t.Fatal("清除後停止按鈕應隱藏")
	}
}

func TestViewSaveHandler(t *testing.T) {
	var (
		mu         sync.Mutex
		gotName    string
		gotContent string
		done       = make(chan struct{})
	)
	src := &fakeSource{}
	src.add(StreamStdout, "save me")
	v, _ := newTestView(t, Options{
		Source:  src,
		Variant: theme.VariantDark,
		SaveFile: func(name, content string) error {
			mu.Lock()
			gotName, gotContent = name, content
			mu.Unlock()
			close(done)
			return nil
		},
		DefaultFileName: "custom.txt",
	})
	v.Refresh()
	v.onSaveTapped()
	// 儲存回呼在背景 goroutine 執行，等它完成。
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("儲存回呼未在期限內執行")
	}
	mu.Lock()
	defer mu.Unlock()
	if gotName != "custom.txt" {
		t.Fatalf("預設檔名 = %q, want custom.txt", gotName)
	}
	if !strings.Contains(gotContent, "save me") {
		t.Fatalf("儲存內容 = %q", gotContent)
	}
}

func TestViewSetLang(t *testing.T) {
	v, _ := newTestView(t, Options{Variant: theme.VariantDark})
	b := newTestBundle(t)
	v.SetLang(i18n.En)
	if v.copyVisBtn.Text != b.T(i18n.En, "console.copyFiltered") {
		t.Fatalf("英文複製按鈕文字 = %q", v.copyVisBtn.Text)
	}
	v.SetLang(i18n.ZhHans)
	if v.copyVisBtn.Text != b.T(i18n.ZhHans, "console.copyFiltered") {
		t.Fatalf("簡中複製按鈕文字 = %q", v.copyVisBtn.Text)
	}
}

// TestViewAppend200RowsPerformance 驗證「5000 列累積時，一次 200 行追加的
// 主執行緒套用時間 < 100ms」（FR-C-3）。渲染器需先建立才會量到實際版面成本。
func TestViewAppend200RowsPerformance(t *testing.T) {
	if testing.Short() {
		t.Skip("短模式跳過效能測試")
	}
	src := &fakeSource{}
	v, _ := newTestView(t, Options{
		Source:    src,
		MaxLines:  defaultMaxLines,
		MaxRows:   defaultMaxRows,
		BatchSize: 200,
		Variant:   theme.VariantDark,
	})
	// 建立渲染器並給定視窗大小，讓 Refresh 走真實的版面計算。
	renderer := test.WidgetRenderer(v.grid)
	if renderer == nil {
		t.Fatal("TextGrid 渲染器建立失敗")
	}
	v.grid.Resize(fyne.NewSize(1000, 600))

	var worst time.Duration
	for filled := 0; filled < 5000; filled += 200 {
		for i := 0; i < 200; i++ {
			switch filled % 3 {
			case 1:
				src.add(StreamStderr, "\x1b[31m[ERR]\x1b[0m 編譯失敗 module"+itoa(filled+i)+".go")
			case 2:
				src.add(StreamStdout, "\x1b[33m[WARN]\x1b[0m 未使用變數 unused"+itoa(i))
			default:
				src.add(StreamStdout, "[INFO] step "+itoa(filled+i)+"/5000: 編譯 package 內檔案 … ok")
			}
		}
		v.Refresh()
		d := v.LastAppendDuration()
		if d > worst {
			worst = d
		}
		if v.Lines() > defaultMaxRows {
			t.Fatalf("渲染列數超過上限：%d", v.Lines())
		}
	}
	if v.Total() != 5000 {
		t.Fatalf("total = %d, want 5000", v.Total())
	}
	t.Logf("5000 行累積，單次 200 行追加最差主執行緒耗時：%v（最後一次 %v）", worst, v.LastAppendDuration())
	if worst >= 100*time.Millisecond {
		t.Fatalf("200 行追加耗時 %v 超過 100ms 目標", worst)
	}
}

// BenchmarkParseANSI 量測 ANSI 解析（含 CJK 與控制碼）的成本。
func BenchmarkParseANSI(b *testing.B) {
	line := "\x1b[32m[ OK ]\x1b[0m go build ./... => 0 錯誤，耗時 \x1b[33m%dms\x1b[0m"
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ParseANSI(line)
	}
}

// BenchmarkViewAppend200Rows 量測 5000 列累積後，追加 200 行的完整成本
// （資料層 + 主執行緒套用；測試驅動會同步執行 fyne.Do）。
func BenchmarkViewAppend200Rows(b *testing.B) {
	a := test.NewApp()
	defer a.Quit()
	bundle, err := i18n.New()
	if err != nil {
		b.Fatalf("i18n.New: %v", err)
	}
	src := &fakeSource{}
	v := New(Options{
		Bundle:    bundle,
		Lang:      i18n.ZhHans,
		Variant:   theme.VariantDark,
		Source:    src,
		BatchSize: 200,
	})
	if r := test.WidgetRenderer(v.grid); r == nil {
		b.Fatal("TextGrid 渲染器建立失敗")
	}
	v.grid.Resize(fyne.NewSize(1000, 600))
	for filled := 0; filled < 5000; filled += 200 {
		src.addN(200, "prefill")
		v.Refresh()
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		src.addN(200, "bench")
		v.Refresh()
	}
	b.StopTimer()
	if v.Total() == 0 {
		b.Fatal("未累積任何行")
	}
}

// ---- 顏色與樣式 ----

func TestPaletteVariants(t *testing.T) {
	dark := newPalette(theme.VariantDark)
	light := newPalette(theme.VariantLight)
	if colorKey(dark.fg[ColorRed]) == colorKey(light.fg[ColorRed]) &&
		colorKey(dark.background) == colorKey(light.background) {
		t.Fatal("深淺主題的顏色表不應完全相同")
	}
	if dark.streams[StreamStderr] == nil || light.streams[StreamStderr] == nil {
		t.Fatal("串流預設色不可為 nil")
	}
	if colorKey(dark.streams[StreamStderr]) == colorKey(dark.streams[StreamStdout]) {
		t.Fatal("stderr 與 stdout 預設色應不同")
	}
	if colorKey(dark.fg[ColorBrightRed]) == colorKey(dark.fg[ColorRed]) {
		t.Fatal("高亮紅應與一般紅不同")
	}
	if colorKey(dark.bg[ColorRed]) == colorKey(dark.bg[ColorGreen]) {
		t.Fatal("不同 ANSI 背景色應不同")
	}
}

func TestStyleKeyDistinct(t *testing.T) {
	v, _ := newTestView(t, Options{Variant: theme.VariantDark})
	a := v.styleFor(styleKey{fg: ColorRed})
	b := v.styleFor(styleKey{fg: ColorRed, bold: true})
	c := v.styleFor(styleKey{fg: ColorRed, highlight: true})
	if a == b || a == c || b == c {
		t.Fatal("不同樣式鍵應取得不同樣式物件")
	}
	if again := v.styleFor(styleKey{fg: ColorRed}); again != a {
		t.Fatal("相同樣式鍵應快取同一物件")
	}
}

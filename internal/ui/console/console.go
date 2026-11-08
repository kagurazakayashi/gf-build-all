// Package console 提供可重用的 Fyne 控制台日誌檢視元件。
//
// 本套件只依賴 Fyne、標準庫與本專案的 internal/i18n，不依賴 internal/app
// 或 internal/ui 其它檔案，方便 shell 與未來的其它檢視重用。
//
// # 使用方式
//
//	v := console.New(console.Options{
//	    Bundle:  bundle,
//	    Lang:    i18n.ZhHans,
//	    Variant: theme.VariantDark,
//	    Source:  adapter,
//	    Window:  win,
//	})
//	content := v.CanvasObject()
//
// 之後由 shell 建立一個固定頻率的 goroutine（建議 50ms）反覆呼叫 v.Refresh()；
// Refresh 內部會輪詢資料來源、批次合併，並且只在主執行緒執行一次 fyne.Do
// 套用變更，不會逐行呼叫。所有畫面操作（建構、SetLang、SetVariant、按鈕
// 回呼）必須在 Fyne 主執行緒；Refresh、SetSource、Clear、SetFilter、
// SetAutoScroll 可在任意 goroutine 呼叫。
//
// # 效能策略
//
//   - 記憶體緩衝（Options.MaxLines，預設 20000）與畫面渲染列數
//     （Options.MaxRows，預設 5000）分開：超過緩衝上限時丟棄最舊行並累計
//     「已丟棄」計數；畫面只保留最新 MaxRows 行，避免 TextGrid 每幀掃描
//     過多行造成卡頓。
//   - 每次 Refresh 最多向來源拉取 Options.BatchSize 行（預設 200），其餘
//     留到後續 tick，保持 UI 回應。
//   - 增量行在 Refresh 執行緒只做資料層處理；TextGrid 儲存格建立與
//     Refresh/ScrollToBottom 全部合併在單一 fyne.Do 內完成。
package console

import (
	"fmt"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/widget"

	"github.com/kagurazakayashi/gf-build-all/internal/i18n"
)

// timeFormat 是畫面與匯出使用的時間戳格式（24 小時制、毫秒）。
const timeFormat = "15:04:05.000"

// 預設值（Options 對應欄位為 0 或負值時採用）。
const (
	defaultMaxLines     = 20000 // 記憶體緩衝上限（config.Limits.LogLines 預設）
	defaultMaxRows      = 5000  // 畫面渲染列上限（spike 已驗證流暢）
	defaultBatchSize    = 200   // 每次 Refresh 最多拉取/追加的行數
	defaultTabWidth     = 4     // 製表符展開寬度
	defaultMaxLineRunes = 4096  // 單行顯示/記憶體上限（rune）
	minBufferLines      = 100   // SetMaxLines 的下限
)

// Options 是建立檢視的參數。
//
// 只有 CanvasObject 相關欄位需要在 Fyne 主執行緒使用；其餘為資料來源與
// 行為設定。Bundle 可為 nil（介面文案會退回顯示原始鍵名，僅供測試/除錯）。
type Options struct {
	// Bundle 是 i18n 訊息包；通常由 shell 的 ui.New 傳入。
	Bundle *i18n.Bundle
	// Lang 是介面語言；空字串視為 i18n.ZhHans。
	Lang i18n.Lang
	// Variant 是主題變體（theme.VariantLight / theme.VariantDark）。
	Variant fyne.ThemeVariant
	// Source 是日誌資料來源，可稍後以 SetSource 設定。
	Source Source
	// MaxLines 是記憶體保留行數上限；0 表示預設 20000。
	MaxLines int
	// MaxRows 是畫面最多渲染列數；0 表示預設 5000。
	MaxRows int
	// BatchSize 是每次 Refresh 最多處理的行數；0 表示預設 200。
	BatchSize int
	// TabWidth 是 '\t' 展開寬度；0 表示預設 4。
	TabWidth int
	// MaxLineRunes 是單行 rune 上限；0 表示預設 4096。
	MaxLineRunes int

	// Window 用於「儲存日誌」的另存對話框；可為 nil（改由 SaveFile 處理）。
	Window fyne.Window
	// SaveFile 是自訂儲存回呼（defaultName, content）。非 nil 時優先於
	// Window 的內建對話框；回呼可能被背景 goroutine 呼叫。
	SaveFile func(defaultName, content string) error
	// DefaultFileName 是另存對話框的預設檔名；空字串時以
	// console-YYYYMMDD-HHMMSS.txt 產生。
	DefaultFileName string
	// OnStop 是工具列「停止」按鈕的回呼；nil 時按鈕隱藏。
	OnStop func()
	// StopLabel 是「停止」按鈕文字（由 shell 依頁面提供，例如
	// backend.run.stop 的譯文）；為空時按鈕隱藏。
	StopLabel string
	// OnClear 是「清空視圖」後的回呼（僅清本元件記憶體顯示，不刪日誌檔）。
	OnClear func()
	// Now 是取得目前時間的函式（測試可覆寫）；nil 表示 time.Now。
	Now func() time.Time
}

// View 是控制台日誌檢視元件。
//
// View 建立後應由 shell 以固定頻率呼叫 Refresh；所有 Fyne 物件操作都在
// 元件內部透過 fyne.Do 排入主執行緒，呼叫端不需要自行包 fyne.Do。
type View struct {
	// 唯讀設定
	bundle        *i18n.Bundle
	window        fyne.Window
	saveFile      func(defaultName, content string) error
	defaultName   string
	onStop        func()
	onClear       func()
	now           func() time.Time
	batchSize     int
	maxRows       int
	tabWidth      int
	maxLineRunes  int
	stopLabelText string

	// 併發保護狀態
	mu           sync.Mutex
	lang         i18n.Lang
	src          Source
	ring         *ringBuffer
	maxLines     int
	filter       Filter
	lastSeq      uint64
	needFull     bool
	pendingFull  bool
	pending      []*entry
	srcDropped   int
	lastPollDrop int
	truncated    int
	lastAppend   time.Duration
	lastRefresh  time.Duration

	// 跨 goroutine 旗標
	autoScroll  atomic.Bool
	flushQueued atomic.Bool
	visibleRows atomic.Int64
	ready       atomic.Bool

	// Fyne 主執行緒狀態
	variant    fyne.ThemeVariant
	pal        palette
	styles     map[styleKey]*widget.CustomTextGridStyle
	syncingUI  bool // 由程式同步工具列狀態時避免回呼遞迴
	grid       *widget.TextGrid
	root       fyne.CanvasObject
	search     *widget.Entry
	modeSelect *widget.Select
	caseCheck  *widget.Check
	autoCheck  *widget.Check
	copyAllBtn *widget.Button
	copyVisBtn *widget.Button
	saveBtn    *widget.Button
	clearBtn   *widget.Button
	stopBtn    *widget.Button
	statsLabel *widget.Label
	notice     *widget.Label
	emptyLabel *widget.Label
}

// New 建立控制台檢視元件。必須在 Fyne 應用建立後、於主執行緒呼叫。
func New(opts Options) *View {
	v := &View{
		bundle:        opts.Bundle,
		window:        opts.Window,
		saveFile:      opts.SaveFile,
		defaultName:   opts.DefaultFileName,
		onStop:        opts.OnStop,
		onClear:       opts.OnClear,
		now:           opts.Now,
		batchSize:     opts.BatchSize,
		maxRows:       opts.MaxRows,
		tabWidth:      opts.TabWidth,
		maxLineRunes:  opts.MaxLineRunes,
		stopLabelText: opts.StopLabel,
		lang:          opts.Lang,
		src:           opts.Source,
		maxLines:      opts.MaxLines,
		needFull:      true,
		pendingFull:   true,
		variant:       opts.Variant,
		styles:        make(map[styleKey]*widget.CustomTextGridStyle),
	}
	if v.lang == "" {
		v.lang = i18n.ZhHans
	}
	if v.batchSize <= 0 {
		v.batchSize = defaultBatchSize
	}
	if v.maxRows < 0 {
		v.maxRows = 0
	}
	if v.maxRows == 0 {
		v.maxRows = defaultMaxRows
	}
	if v.tabWidth <= 0 {
		v.tabWidth = defaultTabWidth
	}
	if v.maxLineRunes <= 0 {
		v.maxLineRunes = defaultMaxLineRunes
	}
	if v.maxLines <= 0 {
		v.maxLines = defaultMaxLines
	} else if v.maxLines < minBufferLines {
		v.maxLines = minBufferLines
	}
	if v.now == nil {
		v.now = time.Now
	}
	v.ring = newRingBuffer(v.maxLines)
	v.pal = newPalette(v.variant)
	v.autoScroll.Store(true)
	v.buildUI()
	return v
}

// CanvasObject 回傳可直接放進版面配置的根物件。
func (v *View) CanvasObject() fyne.CanvasObject { return v.root }

// SetSource 設定/切換資料來源。
//
// 傳入非 nil 來源時會清空目前檢視、重置輪詢游標，下一次 Refresh 會從
// Seq 0 全量補齊（切換頁籤時使用）。傳入 nil 只解除來源，保留目前內容。
func (v *View) SetSource(src Source) {
	v.mu.Lock()
	v.src = src
	if src != nil {
		v.ring = newRingBuffer(v.maxLines)
		v.lastSeq = 0
		v.needFull = true
		v.pending = nil
		v.pendingFull = true
		v.srcDropped = 0
		v.lastPollDrop = 0
		v.truncated = 0
	}
	v.mu.Unlock()
	v.requestFlush()
}

// Reload 丟棄已渲染進度，下一次 Refresh 重新從 Seq 0 全量拉取並重建。
func (v *View) Reload() {
	v.mu.Lock()
	v.lastSeq = 0
	v.needFull = true
	v.pending = nil
	v.pendingFull = true
	v.mu.Unlock()
	v.requestFlush()
}

// SetMaxLines 調整記憶體緩衝上限；保留最新的行，超出者計入丟棄數。
func (v *View) SetMaxLines(n int) {
	if n < minBufferLines {
		n = minBufferLines
	}
	v.mu.Lock()
	if n == v.maxLines && v.ring.capacity() == n {
		v.mu.Unlock()
		return
	}
	entries := v.ring.snapshotRecent(0, nil)
	nr := newRingBuffer(n)
	for _, e := range entries {
		nr.append(e)
	}
	v.ring = nr
	v.maxLines = n
	v.pending = nil
	v.pendingFull = true
	v.mu.Unlock()
	v.requestFlush()
}

// Clear 清空元件的記憶體檢視（含環形緩衝與畫面），不影響資料來源與落盤
// 日誌。清空後來源的新行仍會正常出現。
func (v *View) Clear() {
	v.mu.Lock()
	v.ring = newRingBuffer(v.maxLines)
	v.pending = nil
	v.pendingFull = true
	v.truncated = 0
	v.srcDropped = 0
	v.lastPollDrop = 0
	v.mu.Unlock()
	v.requestFlush()
	if v.onClear != nil {
		v.onClear()
	}
}

// Filter 回傳目前的過濾條件。
func (v *View) Filter() Filter {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.filter
}

// SetFilter 設定過濾條件並重建可見行集。
func (v *View) SetFilter(f Filter) {
	v.mu.Lock()
	v.filter = f
	v.pending = nil
	v.pendingFull = true
	v.mu.Unlock()
	v.requestFlush()
}

// SetFilterMode 只切換過濾模式（保留關鍵字與大小寫設定）。
func (v *View) SetFilterMode(mode FilterMode) {
	f := v.Filter()
	f.Mode = mode
	v.SetFilter(f)
}

// SetCaseSensitive 只切換大小寫敏感（保留關鍵字與模式）。
func (v *View) SetCaseSensitive(sensitive bool) {
	f := v.Filter()
	f.CaseSensitive = sensitive
	v.SetFilter(f)
}

// SetAutoScroll 設定是否在新行到達時自動滾到底部。
func (v *View) SetAutoScroll(enabled bool) { v.autoScroll.Store(enabled) }

// AutoScroll 回報自動滾動是否開啟。
func (v *View) AutoScroll() bool { return v.autoScroll.Load() }

// SetLang 切換介面語言；必須在 Fyne 主執行緒呼叫。
func (v *View) SetLang(lang i18n.Lang) {
	if lang == "" {
		lang = i18n.ZhHans
	}
	v.mu.Lock()
	v.lang = lang
	v.mu.Unlock()
	v.applyTexts()
	v.requestFlush()
}

// SetVariant 切換淺色/深色主題並重建著色；必須在 Fyne 主執行緒呼叫。
//
// shell 在主題變更時呼叫即可，元件會依新變體重新對應 ANSI 與串流語意色。
func (v *View) SetVariant(variant fyne.ThemeVariant) {
	v.mu.Lock()
	v.variant = variant
	v.pending = nil
	v.pendingFull = true
	v.mu.Unlock()
	v.pal = newPalette(variant)
	v.styles = make(map[styleKey]*widget.CustomTextGridStyle)
	v.requestFlush()
}

// SetWindow 設定「儲存日誌」另存對話框的視窗；必須在主執行緒呼叫。
func (v *View) SetWindow(w fyne.Window) { v.window = w }

// SetSaveHandler 設定自訂儲存回呼；非 nil 時不顯示內建另存對話框。
func (v *View) SetSaveHandler(fn func(defaultName, content string) error) { v.saveFile = fn }

// SetDefaultFileName 設定另存對話框的預設檔名。
func (v *View) SetDefaultFileName(name string) { v.defaultName = name }

// SetStopHandler 設定「停止」按鈕回呼並指定按鈕文字（空字串隱藏按鈕）。
//
// 必須在 Fyne 主執行緒呼叫。
func (v *View) SetStopHandler(fn func(), label string) {
	v.onStop = fn
	v.stopLabelText = label
	if label == "" || fn == nil {
		v.stopBtn.Hide()
	} else {
		v.stopBtn.SetText(label)
		v.stopBtn.Show()
	}
	v.stopBtn.Refresh()
}

// SetClearHandler 設定「清空視圖」後的回呼。
func (v *View) SetClearHandler(fn func()) { v.onClear = fn }

// Lines 回傳目前畫面渲染的列數（可能小於 Total，受 MaxRows 與過濾影響）。
func (v *View) Lines() int { return int(v.visibleRows.Load()) }

// Total 回傳記憶體緩衝中的原始行數（不受過濾影響）。
func (v *View) Total() int {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.ring.len()
}

// Dropped 回傳累計被丟棄的行數（來源端 + 本元件環形緩衝）。
func (v *View) Dropped() int {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.ring.dropped + v.srcDropped
}

// Truncated 回傳被截斷的超長行數。
func (v *View) Truncated() int {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.truncated
}

// LastAppendDuration 回傳最近一次在 Fyne 主執行緒套用增量（建立儲存格 +
// TextGrid.Refresh + 視需要 ScrollToBottom）的耗時。
func (v *View) LastAppendDuration() time.Duration {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.lastAppend
}

// LastRefreshDuration 回傳最近一次 Refresh 的整體耗時（含向來源輪詢、資料
// 層處理與排入 fyne.Do 的時間，不含稍後才執行的畫面套用）。
func (v *View) LastRefreshDuration() time.Duration {
	v.mu.Lock()
	defer v.mu.Unlock()
	return v.lastRefresh
}

// AllText 匯出緩衝中的全部日誌（忽略目前過濾），每行含時間戳與來源標記，
// 不含 ANSI 控制碼與結尾換行。
func (v *View) AllText() string {
	v.mu.Lock()
	entries := v.ring.snapshotRecent(0, nil)
	v.mu.Unlock()
	return v.joinEntries(entries)
}

// VisibleText 匯出目前可見的日誌（套用過濾與 MaxRows），格式同 AllText。
func (v *View) VisibleText() string {
	f := v.Filter()
	v.mu.Lock()
	entries := v.ring.snapshotRecent(v.maxRows, filterKeep(f))
	v.mu.Unlock()
	return v.joinEntries(entries)
}

// SaveToFile 把全部日誌以 UTF-8 純文字寫入指定檔案（覆蓋）。
func (v *View) SaveToFile(path string) error {
	return writeFile(path, v.AllText())
}

// joinEntries 把緩衝項目轉為匯出文字。
func (v *View) joinEntries(entries []*entry) string {
	if len(entries) == 0 {
		return ""
	}
	var b strings.Builder
	for _, e := range entries {
		b.WriteString(v.lineText(e))
		b.WriteByte('\n')
	}
	return b.String()
}

// Refresh 輪詢資料來源並把增量排入主執行緒套用。
//
// 必須由 shell 的固定頻率 goroutine 呼叫（建議 50ms）。內部最多向來源拉
// 取 BatchSize 行，且一次 Refresh 最多排入一次 fyne.Do（不逐行呼叫）。
func (v *View) Refresh() {
	start := time.Now()

	v.mu.Lock()
	src := v.src
	full := v.needFull
	after := v.lastSeq
	batch := v.batchSize
	maxLines := v.maxLines
	v.mu.Unlock()

	var (
		lines   []Line
		tail    uint64
		dropped int
	)
	if src != nil {
		if full {
			lines, _, tail, dropped = src.Poll(0, 0)
		} else {
			lines, _, tail, dropped = src.Poll(after, batch)
		}
	}

	changed := false
	v.mu.Lock()
	if src != nil {
		if full {
			v.ring = newRingBuffer(maxLines)
			v.pending = nil
			v.pendingFull = true
			v.lastSeq = 0
			v.truncated = 0
			v.srcDropped = 0
			v.lastPollDrop = 0
			v.needFull = false
			changed = true
		}
		if dropped != v.lastPollDrop {
			v.srcDropped += dropped - v.lastPollDrop
			if v.srcDropped < 0 {
				v.srcDropped = 0
			}
			v.lastPollDrop = dropped
			changed = true
		}
		keep := filterKeep(v.filter)
		for i := range lines {
			line := lines[i]
			if line.Seq == 0 {
				line.Seq = v.lastSeq + 1
			}
			if line.Seq > v.lastSeq {
				v.lastSeq = line.Seq
			}
			e := newEntry(line, v.maxLineRunes)
			if e.truncated {
				v.truncated++
			}
			v.ring.append(e)
			if keep == nil || keep(e) {
				if !full {
					v.pending = append(v.pending, e)
				}
			}
		}
		if len(lines) > 0 {
			changed = true
		}
		if tail > 0 && tail > v.lastSeq && tail-v.lastSeq > uint64(maxLines) {
			// 落後超過緩衝容量：下一次改成全量重建，避免長時間追趕。
			v.needFull = true
		}
	}
	v.mu.Unlock()

	if changed {
		v.requestFlush()
	}
	v.mu.Lock()
	v.lastRefresh = time.Since(start)
	v.mu.Unlock()
}

// requestFlush 以 coalesce 方式排入一次主執行緒套用。
func (v *View) requestFlush() {
	if v.flushQueued.Swap(true) {
		return
	}
	if fyne.CurrentApp() == nil {
		// 沒有 Fyne 應用（例如尚未建立視窗的單元測試）：直接同步套用。
		v.flush()
		return
	}
	fyne.Do(func() { v.flush() })
}

// flush 在 Fyne 主執行緒套用待處理的增量或整表重建。
func (v *View) flush() {
	v.flushQueued.Store(false)
	if !v.ready.Load() {
		// 建構期間（例如 Select 初始化觸發 OnChanged）還沒有完整工具列，
		// 先擱置；初始 pendingFull 會在第一次 Refresh 時套用。
		return
	}

	v.mu.Lock()
	full := v.pendingFull
	pending := v.pending
	v.pending = nil
	v.pendingFull = false
	filter := v.filter
	total := v.ring.len()
	dropped := v.ring.dropped + v.srcDropped
	truncated := v.truncated
	var rebuild []*entry
	if full {
		rebuild = v.ring.snapshotRecent(v.maxRows, filterKeep(filter))
	}
	v.mu.Unlock()

	start := time.Now()
	rowsChanged := false
	switch {
	case full:
		rows := make([]widget.TextGridRow, 0, len(rebuild))
		for _, e := range rebuild {
			rows = append(rows, v.buildRow(e, filter))
		}
		v.grid.Rows = rows
		v.visibleRows.Store(int64(len(rows)))
		rowsChanged = true
	case len(pending) > 0:
		rows := make([]widget.TextGridRow, 0, len(pending))
		for _, e := range pending {
			rows = append(rows, v.buildRow(e, filter))
		}
		v.appendRows(rows)
		v.visibleRows.Store(int64(len(v.grid.Rows)))
		rowsChanged = true
	}
	if rowsChanged {
		v.grid.Refresh()
		if v.autoScroll.Load() {
			v.grid.ScrollToBottom()
		}
	}
	v.mu.Lock()
	v.lastAppend = time.Since(start)
	v.mu.Unlock()

	v.syncAutoCheck()
	v.syncFilterControls()
	v.updateStatus(int64(total), dropped, truncated)
}

// syncFilterControls 把程式設定的過濾條件同步到工具列控制項。
//
// shell 可能以 SetFilter 程式化設定條件（例如從錯誤橫幅跳到控制台並帶入
// 關鍵字）；工具列必須反映目前條件，否則使用者會看到不一致的狀態。
func (v *View) syncFilterControls() {
	if v.search == nil || v.modeSelect == nil || v.caseCheck == nil {
		return
	}
	f := v.Filter()
	v.syncingUI = true
	defer func() { v.syncingUI = false }()
	if v.search.Text != f.Keyword {
		v.search.SetText(f.Keyword)
	}
	idx := 0
	if f.Mode == FilterOnly {
		idx = 1
	}
	if v.modeSelect.SelectedIndex() != idx {
		v.modeSelect.SetSelectedIndex(idx)
	}
	if v.caseCheck.Checked != f.CaseSensitive {
		v.caseCheck.SetChecked(f.CaseSensitive)
	}
}

// syncAutoCheck 讓工具列勾選狀態與實際自動滾動設定一致。
func (v *View) syncAutoCheck() {
	if v.autoCheck == nil {
		return
	}
	want := v.autoScroll.Load()
	if v.autoCheck.Checked != want {
		v.autoCheck.SetChecked(want)
	}
}

// appendRows 追加渲染列並裁剪到 MaxRows。
func (v *View) appendRows(rows []widget.TextGridRow) {
	limit := v.maxRows
	if limit <= 0 {
		v.grid.Rows = append(v.grid.Rows, rows...)
		return
	}
	if len(rows) >= limit {
		trimmed := make([]widget.TextGridRow, limit)
		copy(trimmed, rows[len(rows)-limit:])
		v.grid.Rows = trimmed
		return
	}
	if over := len(v.grid.Rows) + len(rows) - limit; over > 0 {
		n := copy(v.grid.Rows, v.grid.Rows[over:])
		for i := n; i < len(v.grid.Rows); i++ {
			v.grid.Rows[i] = widget.TextGridRow{}
		}
		v.grid.Rows = v.grid.Rows[:n]
	}
	v.grid.Rows = append(v.grid.Rows, rows...)
}

// updateStatus 更新底部統計與空狀態提示。
func (v *View) updateStatus(total int64, dropped, truncated int) {
	shown := v.Lines()
	parts := []string{v.t("console.lineStats", "shown", shown, "total", total)}
	if dropped > 0 {
		parts = append(parts, v.t("console.discardedRows", "count", dropped))
	}
	if truncated > 0 {
		parts = append(parts, fmt.Sprintf("%s (%d)", v.t("console.lineTruncated"), truncated))
	}
	v.statsLabel.SetText(strings.Join(parts, " · "))

	if shown <= 0 {
		if total <= 0 {
			v.emptyLabel.SetText(v.t("console.empty"))
		} else {
			v.emptyLabel.SetText(v.t("console.filterNoMatch") + "\n" + v.t("console.filterNoMatchHelp"))
		}
		v.emptyLabel.Show()
		v.emptyLabel.Refresh()
	} else {
		v.emptyLabel.Hide()
	}
}

// buildRow 把緩衝項目轉成一列 TextGrid 儲存格。
//
// 只在 Fyne 主執行緒呼叫（會使用樣式快取）。列內容為「時間 來源 文字」，
// 文字部分逐片段套用 ANSI 樣式；'\t' 依目前欄寬展開為空白；CJK/emoji 等
// 雙寬字元後面補一個空白儲存格（終端機的寬字元兩欄慣例），避免 TextGrid
// 固定欄寬造成重疊；符合過濾條件的片段加上高亮背景。
func (v *View) buildRow(e *entry, f Filter) widget.TextGridRow {
	cells := make([]widget.TextGridCell, 0, len(e.text)+32)
	appendText := func(text string, key styleKey) {
		st := v.styleFor(key)
		for _, r := range text {
			cells = append(cells, widget.TextGridCell{Rune: r, Style: st})
			if runeWidth(r) == 2 {
				cells = append(cells, widget.TextGridCell{Rune: ' ', Style: st})
			}
		}
	}

	prefix := styleKey{fg: ColorBrightBlack}
	if !e.at.IsZero() {
		appendText(e.at.Format(timeFormat)+" ", prefix)
	}
	appendText(v.streamTag(e.stream)+" ", styleKey{stream: e.stream, bold: true})

	var (
		ranges [][2]int
		ri     int
	)
	if f.Active() {
		ranges = matchRanges([]rune(e.text), f.Keyword, f.CaseSensitive)
	}
	highlightAt := func(idx int) bool {
		for ri < len(ranges) && ranges[ri][1] <= idx {
			ri++
		}
		return ri < len(ranges) && ranges[ri][0] <= idx && idx < ranges[ri][1]
	}

	idx := 0
	for _, sp := range e.spans {
		key := styleKey{fg: sp.FG, bg: sp.BG, stream: e.stream, bold: sp.Bold, faint: sp.Faint}
		for _, r := range sp.Text {
			if r == '\t' {
				n := v.tabWidth - len(cells)%v.tabWidth
				st := v.styleFor(key)
				for k := 0; k < n; k++ {
					cells = append(cells, widget.TextGridCell{Rune: ' ', Style: st})
				}
				idx++
				continue
			}
			k := key
			if highlightAt(idx) {
				k.highlight = true
			}
			st := v.styleFor(k)
			cells = append(cells, widget.TextGridCell{Rune: r, Style: st})
			if runeWidth(r) == 2 {
				cells = append(cells, widget.TextGridCell{Rune: ' ', Style: st})
			}
			idx++
		}
	}
	if e.truncated {
		appendText(" …", prefix)
	}
	return widget.TextGridRow{Cells: cells, Style: v.styleFor(styleKey{stream: e.stream})}
}

// streamTag 回傳來源標記文字（stdout/stderr 為技術名稱不翻譯；system 取
// console.source.system 譯文）。
func (v *View) streamTag(s Stream) string {
	switch s {
	case StreamStderr:
		return "stderr"
	case StreamSystem:
		return v.t("console.source.system")
	case StreamStep:
		return "step"
	default:
		return "stdout"
	}
}

// lineText 回傳單行的純文字匯出形式。
func (v *View) lineText(e *entry) string {
	tag := v.streamTag(e.stream)
	if e.at.IsZero() {
		return tag + " " + e.text
	}
	return e.at.Format(timeFormat) + " " + tag + " " + e.text
}

// t 查詢介面文案；Bundle 為 nil 時退回鍵名（測試/除錯用）。
//
// 注意：不可在持有 v.mu 時呼叫（本方法會短暫上鎖讀取語言）。
func (v *View) t(key string, args ...any) string {
	v.mu.Lock()
	lang := v.lang
	bundle := v.bundle
	v.mu.Unlock()
	if bundle == nil {
		return key
	}
	return bundle.T(lang, key, args...)
}

// buildUI 建立工具列、日誌區與狀態列。
func (v *View) buildUI() {
	v.grid = widget.NewTextGrid()
	v.grid.ShowLineNumbers = false
	v.grid.ShowWhitespace = false
	v.grid.TabWidth = v.tabWidth
	// 允許水平捲動：超長行會被裁到單行上限（MaxLineRunes），但仍可能比視窗
	// 寬，需要能水平捲動查看；垂直方向仍支援自動滾到底部。
	v.grid.Scroll = fyne.ScrollBoth
	v.grid.Resize(fyne.NewSize(800, 320))

	v.emptyLabel = widget.NewLabel("")
	v.emptyLabel.Alignment = fyne.TextAlignCenter
	v.emptyLabel.Hide()

	v.search = widget.NewEntry()
	// 先建立全部控制項再掛回呼：SetSelectedIndex 會同步觸發 OnChanged，
	// 此時 caseCheck 等控制項必須已存在。
	v.modeSelect = widget.NewSelect([]string{
		v.t("console.searchMode.highlight"),
		v.t("console.searchMode.filter"),
	}, func(string) {})
	v.modeSelect.SetSelectedIndex(0)
	v.caseCheck = widget.NewCheck("Aa", func(bool) {})
	v.search.OnChanged = func(string) { v.applyFilterFromUI() }
	v.modeSelect.OnChanged = func(string) { v.applyFilterFromUI() }
	v.caseCheck.OnChanged = func(bool) { v.applyFilterFromUI() }

	searchRow := container.NewBorder(nil, nil, nil,
		container.NewHBox(
			widget.NewLabel(v.t("console.searchMode.label")),
			v.modeSelect,
			v.caseCheck,
		), v.search)

	v.autoCheck = widget.NewCheck(v.t("console.autoScroll"), func(enabled bool) {
		v.SetAutoScroll(enabled)
	})
	v.autoCheck.SetChecked(true)

	v.copyAllBtn = widget.NewButton(v.t("action.copy"), v.copyAll)
	v.copyVisBtn = widget.NewButton(v.t("console.copyFiltered"), v.copyVisible)
	v.saveBtn = widget.NewButton(v.t("console.saveLog"), v.onSaveTapped)
	v.clearBtn = widget.NewButton(v.t("console.clearView"), v.onClearTapped)
	v.stopBtn = widget.NewButton(v.stopLabelText, v.onStopTapped)
	if v.stopLabelText == "" || v.onStop == nil {
		v.stopBtn.Hide()
	}

	buttonRow := container.NewHBox(
		v.autoCheck,
		layout.NewSpacer(),
		v.copyAllBtn,
		v.copyVisBtn,
		v.saveBtn,
		v.clearBtn,
		v.stopBtn,
	)

	toolbar := container.NewVBox(searchRow, buttonRow)

	v.statsLabel = widget.NewLabel("")
	v.notice = widget.NewLabel("")
	v.notice.Alignment = fyne.TextAlignTrailing
	statusBar := container.NewBorder(nil, nil, nil, v.notice, v.statsLabel)

	content := container.NewStack(v.grid, container.NewCenter(v.emptyLabel))
	v.root = container.NewBorder(toolbar, statusBar, nil, nil, content)

	v.ready.Store(true)
	v.updateStatus(0, 0, 0)
}

// applyTexts 依目前語言更新所有靜態文案；必須在主執行緒呼叫。
func (v *View) applyTexts() {
	v.search.PlaceHolder = v.t("console.search.placeholder")
	v.modeSelect.SetOptions([]string{
		v.t("console.searchMode.highlight"),
		v.t("console.searchMode.filter"),
	})
	v.autoCheck.SetText(v.t("console.autoScroll"))
	v.copyAllBtn.SetText(v.t("action.copy"))
	v.copyVisBtn.SetText(v.t("console.copyFiltered"))
	v.saveBtn.SetText(v.t("console.saveLog"))
	v.clearBtn.SetText(v.t("console.clearView"))
}

// applyFilterFromUI 把工具列的控制項狀態套用為過濾條件。
func (v *View) applyFilterFromUI() {
	if v.syncingUI {
		// 由 syncFilterControls 程式化設定控制項時不要回寫條件。
		return
	}
	mode := FilterHighlight
	if v.modeSelect.SelectedIndex() == 1 {
		mode = FilterOnly
	}
	v.SetFilter(Filter{
		Keyword:       v.search.Text,
		Mode:          mode,
		CaseSensitive: v.caseCheck.Checked,
	})
}

// copyAll 複製全部日誌（忽略過濾）。
func (v *View) copyAll() {
	count := v.Total()
	text := v.AllText()
	if count == 0 || text == "" {
		v.setNotice(v.t("console.copyEmpty"))
		return
	}
	if !v.setClipboard(text) {
		v.setNotice(v.t("console.copyFailed"))
		return
	}
	v.setNotice(v.t("console.copyAllSucceeded", "count", count))
}

// copyVisible 複製目前可見（過濾後）的日誌。
func (v *View) copyVisible() {
	text := v.VisibleText()
	count := 0
	if text != "" {
		count = strings.Count(text, "\n")
	}
	if text == "" {
		v.setNotice(v.t("console.copyEmpty"))
		return
	}
	if !v.setClipboard(text) {
		v.setNotice(v.t("console.copyFailed"))
		return
	}
	v.setNotice(v.t("console.copyFilteredSucceeded", "count", count))
}

// setClipboard 把文字放進系統剪貼簿；無 Fyne 應用時回報失敗。
func (v *View) setClipboard(text string) bool {
	app := fyne.CurrentApp()
	if app == nil || app.Clipboard() == nil {
		return false
	}
	app.Clipboard().SetContent(text)
	return true
}

// onSaveTapped 處理「儲存日誌」按鈕。
func (v *View) onSaveTapped() {
	content := v.AllText()
	if content == "" {
		v.setNotice(v.t("console.copyEmpty"))
		return
	}
	name := v.defaultName
	if name == "" {
		name = "console-" + v.now().Format("20060102-150405") + ".txt"
	}
	if v.saveFile != nil {
		save := v.saveFile
		go func() {
			err := save(name, content)
			fyne.Do(func() {
				if err != nil {
					v.setNotice(v.t("console.saveFailed") + " " + err.Error())
					return
				}
				v.setNotice(v.t("console.saveSucceeded", "path", name))
			})
		}()
		return
	}
	if v.window == nil {
		v.setNotice(v.t("console.saveFailed"))
		return
	}
	d := dialog.NewFileSave(func(w fyne.URIWriteCloser, err error) {
		if err != nil {
			v.setNotice(v.t("console.saveFailed"))
			return
		}
		if w == nil {
			return
		}
		path := ""
		if u := w.URI(); u != nil {
			path = u.Path()
		}
		go func() {
			defer w.Close()
			_, werr := io.WriteString(w, content)
			fyne.Do(func() {
				if werr != nil {
					v.setNotice(v.t("console.saveFailed") + " " + werr.Error())
					return
				}
				v.setNotice(v.t("console.saveSucceeded", "path", path))
			})
		}()
	}, v.window)
	d.SetFileName(name)
	d.Show()
}

// onClearTapped 處理「清空視圖」按鈕。
func (v *View) onClearTapped() {
	v.Clear()
	v.setNotice(v.t("console.clearSucceeded"))
}

// onStopTapped 轉呼叫 shell 提供的停止回呼。
func (v *View) onStopTapped() {
	if v.onStop != nil {
		v.onStop()
	}
}

// setNotice 更新狀態列右側的提示文字；必須在主執行緒呼叫。
func (v *View) setNotice(text string) {
	v.notice.SetText(text)
}

// filterKeep 依過濾條件回傳「哪些行需要渲染」的判斷函式；nil 表示全部。
func filterKeep(f Filter) func(*entry) bool {
	if !f.Active() || f.Mode != FilterOnly {
		return nil
	}
	return func(e *entry) bool { return f.Match(e.text) }
}

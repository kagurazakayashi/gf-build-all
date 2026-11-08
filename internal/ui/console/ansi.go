package console

import (
	"strings"
)

// ANSIColor 是 ANSI SGR 顏色的語意化索引。
//
// 前景色使用 1..8（對應 30-37）、9..16（對應 90-97）；背景色只使用 1..8
// （對應 40-47）。0 表示「未設定」：前景為 0 代表沿用來源串流的預設色，
// 背景為 0 代表透明。這個型別刻意不帶實際 RGB 值，讓 console 依主題變體
// （淺色/深色）各自對應到 Fyne 的語意色。
type ANSIColor uint8

// ANSI 前景／背景色的語意索引。
const (
	// ColorDefault 表示未指定顏色（前景沿用串流預設色、背景透明）。
	ColorDefault ANSIColor = 0
	// ColorBlack 對應 SGR 30／背景 40。
	ColorBlack ANSIColor = 1
	// ColorRed 對應 SGR 31／背景 41。
	ColorRed ANSIColor = 2
	// ColorGreen 對應 SGR 32／背景 42。
	ColorGreen ANSIColor = 3
	// ColorYellow 對應 SGR 33／背景 43。
	ColorYellow ANSIColor = 4
	// ColorBlue 對應 SGR 34／背景 44。
	ColorBlue ANSIColor = 5
	// ColorMagenta 對應 SGR 35／背景 45。
	ColorMagenta ANSIColor = 6
	// ColorCyan 對應 SGR 36／背景 46。
	ColorCyan ANSIColor = 7
	// ColorWhite 對應 SGR 37／背景 47。
	ColorWhite ANSIColor = 8
	// ColorBrightBlack 對應 SGR 90。
	ColorBrightBlack ANSIColor = 9
	// ColorBrightRed 對應 SGR 91。
	ColorBrightRed ANSIColor = 10
	// ColorBrightGreen 對應 SGR 92。
	ColorBrightGreen ANSIColor = 11
	// ColorBrightYellow 對應 SGR 93。
	ColorBrightYellow ANSIColor = 12
	// ColorBrightBlue 對應 SGR 94。
	ColorBrightBlue ANSIColor = 13
	// ColorBrightMagenta 對應 SGR 95。
	ColorBrightMagenta ANSIColor = 14
	// ColorBrightCyan 對應 SGR 96。
	ColorBrightCyan ANSIColor = 15
	// ColorBrightWhite 對應 SGR 97。
	ColorBrightWhite ANSIColor = 16
)

// maxANSIColor 是 ANSIColor 的有效上界（含）。
const maxANSIColor = ColorBrightWhite

// Span 是一段樣式相同的文字。
//
// Text 一律是「已移除 ANSI/控制碼、保留 '\t'」的純文字切片；未指定顏色時
// FG/BG 為 ColorDefault。Bold 對應 SGR 1、Faint 對應 SGR 2（兩者互斥，
// 22 會同時取消）。
type Span struct {
	// Text 是這一段的文字內容（可含 '\t'，不含其它控制字元）。
	Text string
	// FG 是前景色語意索引；ColorDefault 表示沿用串流預設色。
	FG ANSIColor
	// BG 是背景色語意索引；ColorDefault 表示透明。
	BG ANSIColor
	// Bold 表示 SGR 1 粗體。
	Bold bool
	// Faint 表示 SGR 2 淡色。
	Faint bool
}

// sameStyle 判斷兩個片段是否可合併（文字以外完全相同）。
func (s Span) sameStyle(other Span) bool {
	return s.FG == other.FG && s.BG == other.BG && s.Bold == other.Bold && s.Faint == other.Faint
}

// ParseANSI 把含 ANSI 轉義碼的一行文字解析為樣式片段。
//
// 處理範圍：
//   - SGR（ESC [ ... m）：0 全部重設、1 粗體、2 淡色、22 取消粗體/淡色、
//     30-37 前景、39 預設前景、40-47 背景、49 預設背景、90-97 高亮前景。
//   - 其餘 CSI 序列（游標移動、清屏、38/48 的 256 色或真彩等）與 OSC/DCS
//     等控制序列一律丟棄，不讓控制碼出現在畫面上；38/48 的後續參數會被
//     正確跳過，不會誤判成 30-37 或 90-97。
//   - 無法辨識或遭截斷的 ESC 序列：丟棄 ESC 本身，其餘文字保留。
//   - '\r'、BEL 等 C0 控制字元丟棄；'\t' 保留，由檢視層展開為空白。
//
// 相鄰且樣式相同的片段會合併；整行沒有樣式且沒有控制碼時回傳單一片段
// （文字為原文），方便呼叫端以 Span 為單位處理。空字串回傳 nil。
func ParseANSI(text string) []Span {
	if text == "" {
		return nil
	}
	var (
		spans []Span
		cur   Span
	)
	flush := func() {
		if cur.Text == "" {
			return
		}
		if n := len(spans); n > 0 && spans[n-1].sameStyle(cur) {
			spans[n-1].Text += cur.Text
			cur.Text = ""
			return
		}
		spans = append(spans, cur)
		cur.Text = ""
	}
	for i := 0; i < len(text); {
		c := text[i]
		switch {
		case c == 0x1b:
			consumed, sgr, params, ok := parseEscape(text[i:])
			if !ok {
				// 不完整或無法辨識：丟棄 ESC，後續文字照常處理。
				i++
				continue
			}
			if sgr {
				flush()
				applySGR(&cur, params)
			}
			i += consumed
		case c == '\t':
			cur.Text += "\t"
			i++
		case c < 0x20 || c == 0x7f:
			// 其他控制字元（\r、BEL、BS、NUL 等）丟棄，避免破壞版面。
			i++
		default:
			start := i
			for i < len(text) {
				b := text[i]
				if b == 0x1b || b == '\t' || b < 0x20 || b == 0x7f {
					break
				}
				i++
			}
			cur.Text += text[start:i]
		}
	}
	flush()
	return spans
}

// StripANSI 移除所有 ANSI 轉義碼與控制字元，回傳純文字。
//
// '\t' 會保留（落盤時由寫入端決定是否展開）；純文字輸入會原樣回傳，不做
// 額外配置。
func StripANSI(text string) string {
	if text == "" {
		return ""
	}
	if strings.IndexByte(text, 0x1b) < 0 && !containsControl(text) {
		return text
	}
	spans := ParseANSI(text)
	if len(spans) == 0 {
		return ""
	}
	if len(spans) == 1 {
		return spans[0].Text
	}
	var b strings.Builder
	b.Grow(len(text))
	for _, s := range spans {
		b.WriteString(s.Text)
	}
	return b.String()
}

// parseEscape 解析以 ESC（0x1b）起頭的控制序列。
//
// 回傳消耗的位元組數、是否為 SGR、SGR 參數字串（不含結尾 'm'）、以及序列
// 是否完整可辨識。ok 為 false 時呼叫端只丟棄 ESC 這一個位元組。
func parseEscape(s string) (consumed int, sgr bool, params string, ok bool) {
	if len(s) < 2 {
		return 0, false, "", false
	}
	switch s[1] {
	case '[': // CSI：ESC [ 參數 中介字元 終結字元
		j := 2
		paramStart := j
		for j < len(s) && s[j] >= 0x30 && s[j] <= 0x3f {
			j++
		}
		paramEnd := j
		for j < len(s) && s[j] >= 0x20 && s[j] <= 0x2f {
			j++
		}
		if j >= len(s) || s[j] < 0x40 || s[j] > 0x7e {
			return 0, false, "", false
		}
		final := s[j]
		return j + 1, final == 'm', s[paramStart:paramEnd], true
	case ']', 'P', 'X', '^', '_':
		// OSC/DCS/SOS/PM/APC：內容直到 BEL 或 ST（ESC \）。
		for j := 2; j < len(s); j++ {
			if s[j] == 0x07 {
				return j + 1, false, "", true
			}
			if s[j] == 0x1b {
				if j+1 < len(s) && s[j+1] == '\\' {
					return j + 2, false, "", true
				}
				// 序列內出現孤立 ESC：視為序列結束，讓它重新被解析。
				return j, false, "", true
			}
		}
		// 沒有結束符：吞掉整個剩餘字串，避免控制碼外洩。
		return len(s), false, "", true
	default:
		// 兩字元 escape（ESC c、ESC 7 等）直接丟棄。
		return 2, false, "", true
	}
}

// applySGR 依 SGR 參數字串更新樣式。
//
// 參數以 ';' 分隔；空參數視為 0。未知參數忽略，但 38/48 的擴展顏色
// 參數會整段跳過（含後續的 5;n 或 2;r;g;b），避免把顏色索引誤判成
// 30-37／90-97 的顏色碼。
func applySGR(span *Span, params string) {
	if params == "" {
		params = "0"
	}
	fields := strings.Split(params, ";")
	for i := 0; i < len(fields); i++ {
		code, ok := parseSGRNumber(fields[i])
		if !ok {
			continue
		}
		switch {
		case code == 0:
			*span = Span{}
		case code == 1:
			span.Bold = true
			span.Faint = false
		case code == 2:
			span.Faint = true
			span.Bold = false
		case code == 22:
			span.Bold = false
			span.Faint = false
		case code >= 30 && code <= 37:
			span.FG = ColorBlack + ANSIColor(code-30)
		case code == 39:
			span.FG = ColorDefault
		case code >= 40 && code <= 47:
			span.BG = ColorBlack + ANSIColor(code-40)
		case code == 49:
			span.BG = ColorDefault
		case code >= 90 && code <= 97:
			span.FG = ColorBrightBlack + ANSIColor(code-90)
		case code == 38 || code == 48:
			// 擴展顏色：38;5;n 或 38;2;r;g;b，整段跳過。
			if i+1 < len(fields) {
				switch fields[i+1] {
				case "5":
					i += 2
				case "2":
					i += 4
				default:
					i++
				}
			}
		}
	}
}

// parseSGRNumber 把單一 SGR 參數轉為整數；非純數字（如冒號分隔的
// 真彩寫法）視為無法辨識。
func parseSGRNumber(field string) (int, bool) {
	if field == "" {
		return 0, true
	}
	n := 0
	for i := 0; i < len(field); i++ {
		c := field[i]
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + int(c-'0')
		if n > 1<<20 {
			return 0, false
		}
	}
	return n, true
}

// runeWidth 回傳 rune 在等寬網格中佔用的欄數（1 或 2）。
//
// TextGrid 的每個儲存格固定為一個「M」寬（主題等寬字型的半角寬度），而
// CJK、全形標點、假名、諺文與 emoji 的字形寬度約為兩倍；若只放一個儲存格，
// 下一個字元會與它重疊。因此這些字元之後要補一個空白儲存格（終端機的
// 「寬字元佔兩欄」慣例）。
//
// 這裡用 Unicode 區塊近似 East Asian Width 的 W/F 屬性（不引入 x/text，
// 維持本套件只依賴 Fyne + 標準庫）：區塊邊界對常見中日韓文字、全形符號、
// 假名、諺文與 emoji 足夠；少數較新的字元可能被歸為半寬而略微擁擠，
// 但不影響文字內容或匯出結果。
func runeWidth(r rune) int {
	switch {
	case r < 0x1100:
		return 1
	case r <= 0x115f, // 諺文字母（Jamo）
		r == 0x2329, r == 0x232a,
		r >= 0x2e80 && r <= 0x303e,   // CJK 部首、康熙字典、CJK 符號與標點
		r >= 0x3041 && r <= 0x33ff,   // 平假名、片假名、注音、CJK 相容
		r >= 0x3400 && r <= 0x4dbf,   // CJK 擴充 A
		r >= 0x4e00 && r <= 0x9fff,   // CJK 統一表意文字
		r >= 0xa000 && r <= 0xa4cf,   // 彝文
		r >= 0xa960 && r <= 0xa97f,   // 諺文字母擴充 A
		r >= 0xac00 && r <= 0xd7a3,   // 諺文音節
		r >= 0xf900 && r <= 0xfaff,   // CJK 相容表意文字
		r >= 0xfe10 && r <= 0xfe19,   // 直排標點
		r >= 0xfe30 && r <= 0xfe6f,   // CJK 相容形式
		r >= 0xff00 && r <= 0xff60,   // 全形 ASCII 與半形片假名
		r >= 0xffe0 && r <= 0xffe6,   // 全形符號
		r >= 0x1b000 && r <= 0x1b2ff, // 假名補充、假名擴充
		r >= 0x1f000 && r <= 0x1faff, // 麻將、骨牌、emoji 與繪文字
		r >= 0x1f1e6 && r <= 0x1f1ff, // 區域指示符（國旗）
		r >= 0x20000 && r <= 0x3fffd: // CJK 擴充 B 以後
		return 2
	}
	return 1
}

// containsControl 判斷字串是否含 ASCII 控制字元（含 DEL）；'\t' 不算。
func containsControl(s string) bool {
	for i := 0; i < len(s); i++ {
		b := s[i]
		if b == '\t' {
			continue
		}
		if b < 0x20 || b == 0x7f {
			return true
		}
	}
	return false
}

// truncateSpans 把片段序列截斷到最多 maxRunes 個 rune（'\t' 以 1 個 rune
// 計），回傳截斷後的片段與是否發生截斷。maxRunes 小於等於 0 表示不截斷。
//
// 截斷只影響單行的記憶體與顯示；檢視層另會顯示截斷標記與統計。
func truncateSpans(spans []Span, maxRunes int) ([]Span, bool) {
	if maxRunes <= 0 {
		return spans, false
	}
	remaining := maxRunes
	out := make([]Span, 0, len(spans))
	for _, sp := range spans {
		runes := runeLen(sp.Text)
		if runes <= remaining {
			out = append(out, sp)
			remaining -= runes
			continue
		}
		// 需要切在中間：找到第 remaining+1 個 rune 的位元組起點。
		count := 0
		cut := len(sp.Text)
		for idx := range sp.Text {
			if count == remaining {
				cut = idx
				break
			}
			count++
		}
		part := sp
		part.Text = sp.Text[:cut]
		out = append(out, part)
		return out, true
	}
	return out, false
}

// runeLen 回傳字串的 rune 數量。
func runeLen(s string) int {
	n := 0
	for range s {
		n++
	}
	return n
}

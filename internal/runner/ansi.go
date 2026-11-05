package runner

import (
	"strings"
	"time"
)

// Color 是 ANSI SGR 前景色的語意化表示，供 UI 對應主題色。
type Color uint8

const (
	// ColorDefault 表示預設前景色。
	ColorDefault Color = iota
	ColorBlack
	ColorRed
	ColorGreen
	ColorYellow
	ColorBlue
	ColorMagenta
	ColorCyan
	ColorWhite
	// ColorBrightBlack 等為高亮（90-97）色。
	ColorBrightBlack
	ColorBrightRed
	ColorBrightGreen
	ColorBrightYellow
	ColorBrightBlue
	ColorBrightMagenta
	ColorBrightCyan
	ColorBrightWhite
)

// Span 是一段具相同樣式的文字。
type Span struct {
	Text  string
	Color Color
	Bold  bool
	Faint bool
}

// SplitANSI 把含 ANSI SGR 轉義碼的字串切成帶樣式的片段。
//
// 只處理常見的 SGR 序列（\x1b[...m）：0 重設、1 粗體、2 淡色、22 取消粗體/淡色、
// 30-37 前景色、39 預設前景、90-97 高亮前景。其餘 CSI 序列（游標移動、清屏、
// 38/48 的 256 色或真彩等）會被略過但不影響後續文字；未知碼忽略。
//
// 沒有轉義碼時回傳單一 ColorDefault 片段，方便呼叫端統一處理。
func SplitANSI(text string) []Span {
	if !strings.ContainsRune(text, 0x1b) {
		if text == "" {
			return nil
		}
		return []Span{{Text: text, Color: ColorDefault}}
	}
	var (
		spans    []Span
		current  Span
		hasState bool
	)
	current.Color = ColorDefault
	flush := func() {
		if current.Text != "" {
			spans = append(spans, current)
			current.Text = ""
		}
	}
	i := 0
	for i < len(text) {
		if text[i] != 0x1b {
			start := i
			for i < len(text) && text[i] != 0x1b {
				i++
			}
			current.Text += text[start:i]
			hasState = true
			continue
		}
		// 解析 CSI：ESC [ ... 終結字元（0x40-0x7e）
		j := i + 1
		if j >= len(text) || text[j] != '[' {
			// 非 CSI（例如單一 ESC），視為可見文字的一部分保留。
			current.Text += string(text[i])
			i++
			hasState = true
			continue
		}
		j++
		paramStart := j
		for j < len(text) && text[j] >= 0x30 && text[j] <= 0x3f {
			j++
		}
		params := text[paramStart:j]
		if j >= len(text) {
			// 不完整的序列：吞掉剩餘部分，避免外洩控制碼到畫面。
			flush()
			break
		}
		final := text[j]
		i = j + 1
		if final != 'm' {
			continue
		}
		flush()
		applySGR(&current, params)
		hasState = true
	}
	flush()
	if !hasState {
		return nil
	}
	return spans
}

// applySGR 依 SGR 參數更新目前樣式。
func applySGR(span *Span, params string) {
	if params == "" {
		params = "0"
	}
	for _, part := range strings.Split(params, ";") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		code := 0
		for _, c := range part {
			if c < '0' || c > '9' {
				code = -1
				break
			}
			code = code*10 + int(c-'0')
		}
		switch code {
		case -1, 0:
			*span = Span{Color: ColorDefault}
		case 1:
			span.Bold = true
		case 2:
			span.Faint = true
		case 22:
			span.Bold = false
			span.Faint = false
		case 30, 31, 32, 33, 34, 35, 36, 37:
			span.Color = Color(code - 30 + 1)
		case 39:
			span.Color = ColorDefault
		case 90, 91, 92, 93, 94, 95, 96, 97:
			span.Color = Color(code - 90 + int(ColorBrightBlack))
		}
	}
}

// StripANSI 移除所有 ANSI CSI 轉義序列，回傳純文字（落盤日誌使用）。
func StripANSI(text string) string {
	if !strings.ContainsRune(text, 0x1b) {
		return text
	}
	var b strings.Builder
	b.Grow(len(text))
	i := 0
	for i < len(text) {
		if text[i] != 0x1b {
			b.WriteByte(text[i])
			i++
			continue
		}
		j := i + 1
		if j >= len(text) || text[j] != '[' {
			// 非 CSI：保留原字元。
			b.WriteByte(text[i])
			i++
			continue
		}
		j++
		for j < len(text) && (text[j] < 0x40 || text[j] > 0x7e) {
			j++
		}
		if j >= len(text) {
			break
		}
		i = j + 1 // 跳過終結字元
	}
	return b.String()
}

// logLineTime 回傳落盤用的時間格式（集中在此，方便測試與格式統一）。
func logLineTime(t time.Time) string {
	return t.Format("2006-01-02T15:04:05.000Z07:00")
}

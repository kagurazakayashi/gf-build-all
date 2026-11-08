package console

import (
	"image/color"
	"os"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

// palette 是某一主題變體下的實際顏色表。
//
// 所有顏色都從 Fyne 主題的語意色出發（錯誤/成功/警告/主要/前景/背景），
// 再依淺色或深色做亮度調整，讓 ANSI 顏色在兩種主題下都保持可讀；只有
// 洋紅與青色在主題中沒有對應語意色，使用固定值。
type palette struct {
	variant    fyne.ThemeVariant
	background color.Color
	fg         [17]color.Color // 索引 = ANSIColor；[0] 不使用
	bg         [9]color.Color  // 索引 = 背景 ANSIColor（1..8）；[0] 不使用
	streams    [5]color.Color  // 索引 = Stream；[0] 不使用
	prefix     color.Color     // 時間戳等次要文字
	highlight  color.Color     // 搜尋高亮背景
}

// newPalette 依主題變體建立顏色表。
func newPalette(variant fyne.ThemeVariant) palette {
	th := theme.DefaultTheme()
	semantic := func(name fyne.ThemeColorName) color.Color {
		if th != nil {
			if c := th.Color(name, variant); c != nil {
				return c
			}
		}
		return theme.ForegroundColor()
	}

	foreground := semantic(theme.ColorNameForeground)
	background := semantic(theme.ColorNameBackground)
	red := semantic(theme.ColorNameError)
	green := semantic(theme.ColorNameSuccess)
	yellow := semantic(theme.ColorNameWarning)
	blue := semantic(theme.ColorNamePrimary)
	disabled := semantic(theme.ColorNameDisabled)
	selectionTint := semantic(theme.ColorNameWarning)

	var magenta, cyan color.Color
	if variant == theme.VariantLight {
		magenta = color.NRGBA{R: 0x8e, G: 0x24, B: 0xaa, A: 0xff}
		cyan = color.NRGBA{R: 0x00, G: 0x83, B: 0x8f, A: 0xff}
	} else {
		magenta = color.NRGBA{R: 0xd6, G: 0x8a, B: 0xf6, A: 0xff}
		cyan = color.NRGBA{R: 0x5a, G: 0xd8, B: 0xd8, A: 0xff}
	}

	// brightColor 產生高亮（90-97）版本：深色主題往白偏移，淺色主題略往黑
	// 偏移，維持可讀性。
	brightColor := func(c color.Color) color.Color {
		if variant == theme.VariantLight {
			return blend(c, color.NRGBA{A: 0xff}, 0.22)
		}
		return blend(c, color.NRGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}, 0.30)
	}

	p := palette{
		variant:    variant,
		background: background,
		prefix:     disabled,
		highlight:  blend(selectionTint, background, 0.35),
	}
	p.fg[ColorBlack] = disabled
	p.fg[ColorRed] = red
	p.fg[ColorGreen] = green
	p.fg[ColorYellow] = yellow
	p.fg[ColorBlue] = blue
	p.fg[ColorMagenta] = magenta
	p.fg[ColorCyan] = cyan
	p.fg[ColorWhite] = foreground
	p.fg[ColorBrightBlack] = blend(foreground, background, 0.62)
	p.fg[ColorBrightRed] = brightColor(red)
	p.fg[ColorBrightGreen] = brightColor(green)
	p.fg[ColorBrightYellow] = brightColor(yellow)
	p.fg[ColorBrightBlue] = brightColor(blue)
	p.fg[ColorBrightMagenta] = brightColor(magenta)
	p.fg[ColorBrightCyan] = brightColor(cyan)
	p.fg[ColorBrightWhite] = brightColor(foreground)

	// ANSI 背景以半透明語意色疊加，避免整行反白造成前景色失去對比。
	p.bg[ColorBlack] = withAlpha(foreground, 0x1c)
	p.bg[ColorRed] = withAlpha(red, 0x38)
	p.bg[ColorGreen] = withAlpha(green, 0x38)
	p.bg[ColorYellow] = withAlpha(yellow, 0x38)
	p.bg[ColorBlue] = withAlpha(blue, 0x38)
	p.bg[ColorMagenta] = withAlpha(magenta, 0x38)
	p.bg[ColorCyan] = withAlpha(cyan, 0x38)
	p.bg[ColorWhite] = withAlpha(foreground, 0x30)

	p.streams[StreamStdout] = foreground
	p.streams[StreamStderr] = red
	p.streams[StreamSystem] = blue
	p.streams[StreamStep] = green
	return p
}

// styleKey 是 TextGrid 樣式快取的鍵。
//
// fg 為 ColorDefault 時依 stream 決定預設色；faint 表示 SGR 2 淡色；
// highlight 表示搜尋命中的背景高亮（FG/BG 仍保留原本樣式）。
type styleKey struct {
	fg        ANSIColor
	bg        ANSIColor
	stream    Stream
	bold      bool
	faint     bool
	highlight bool
}

// styleFor 取得（並快取）對應樣式的 TextGrid 樣式物件。
//
// 只在 Fyne 主執行緒呼叫；SetVariant 會清空快取並重建可見列。
func (v *View) styleFor(key styleKey) *widget.CustomTextGridStyle {
	if st, ok := v.styles[key]; ok {
		return st
	}
	fg := v.pal.streams[clampStream(key.stream)]
	if key.fg != ColorDefault && int(key.fg) < len(v.pal.fg) {
		fg = v.pal.fg[key.fg]
	}
	if key.faint {
		fg = blend(fg, v.pal.background, 0.55)
	}
	var bg color.Color
	switch {
	case key.highlight:
		bg = v.pal.highlight
	case key.bg != ColorDefault && int(key.bg) < len(v.pal.bg):
		bg = v.pal.bg[key.bg]
	}
	st := &widget.CustomTextGridStyle{
		FGColor:   fg,
		BGColor:   bg,
		TextStyle: fyne.TextStyle{Monospace: true, Bold: key.bold},
	}
	v.styles[key] = st
	return st
}

// clampStream 把未知來源收斂到檔內合法索引。
func clampStream(s Stream) Stream {
	switch s {
	case StreamStdout, StreamStderr, StreamSystem, StreamStep:
		return s
	default:
		return StreamStdout
	}
}

// toNRGBA 把任意 color.Color 轉為 NRGBA（nil 視為全透明黑）。
func toNRGBA(c color.Color) color.NRGBA {
	if c == nil {
		return color.NRGBA{}
	}
	if n, ok := c.(color.NRGBA); ok {
		return n
	}
	return color.NRGBAModel.Convert(c).(color.NRGBA)
}

// blend 以 weight（0..1）把 a 疊在 b 上，回傳不透明結果。
func blend(a, b color.Color, weight float32) color.NRGBA {
	if weight < 0 {
		weight = 0
	}
	if weight > 1 {
		weight = 1
	}
	an := toNRGBA(a)
	bn := toNRGBA(b)
	lerp := func(x, y uint8) uint8 {
		return uint8(float32(x)*weight + float32(y)*(1-weight) + 0.5)
	}
	return color.NRGBA{R: lerp(an.R, bn.R), G: lerp(an.G, bn.G), B: lerp(an.B, bn.B), A: 0xff}
}

// withAlpha 回傳帶指定透明度的顏色（RGB 不變）。
func withAlpha(c color.Color, alpha uint8) color.NRGBA {
	n := toNRGBA(c)
	n.A = alpha
	return n
}

// writeFile 以 UTF-8 覆蓋寫入檔案（日誌匯出用）。
func writeFile(path, content string) error {
	return os.WriteFile(path, []byte(content), 0o644)
}

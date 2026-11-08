package ui

import (
	"image/color"
	"math"
	"testing"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/theme"

	"github.com/kagurazakayashi/gf-build-all/internal/config"
)

// relativeLuminance 依 WCAG 定義計算相對亮度。
func relativeLuminance(c color.NRGBA) float64 {
	lin := func(v uint8) float64 {
		s := float64(v) / 255
		if s <= 0.03928 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(c.R) + 0.7152*lin(c.G) + 0.0722*lin(c.B)
}

// contrastRatio 回傳 WCAG 對比度。
func contrastRatio(a, b color.NRGBA) float64 {
	la, lb := relativeLuminance(a), relativeLuminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

// TestPaletteTokensMatchDesign 檢查語意色與 docs/ui-design.md §7.1 一致。
func TestPaletteTokensMatchDesign(t *testing.T) {
	cases := []struct {
		name string
		got  color.NRGBA
		want color.NRGBA
	}{
		{"淺色 BGApp", lightPalette.BGApp, color.NRGBA{R: 0xF4, G: 0xF6, B: 0xF8, A: 0xFF}},
		{"淺色 Primary", lightPalette.Primary, color.NRGBA{R: 0x17, G: 0x5C, B: 0xD3, A: 0xFF}},
		{"深色 TextPrimary", darkPalette.TextPrimary, color.NRGBA{R: 0xE8, G: 0xED, B: 0xF2, A: 0xFF}},
		{"深色 Danger", darkPalette.Danger, color.NRGBA{R: 0xFF, G: 0x9B, B: 0x92, A: 0xFF}},
		{"深色 BGConsole", darkPalette.BGConsole, color.NRGBA{R: 0x0B, G: 0x10, B: 0x16, A: 0xFF}},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("%s = %v, want %v", c.name, c.got, c.want)
		}
	}
}

// TestPaletteContrastAA 驗證設計稿 §7.2 的正文與徽章對比度達 WCAG AA（≥4.5:1）。
func TestPaletteContrastAA(t *testing.T) {
	cases := []struct {
		name string
		fg   color.NRGBA
		bg   color.NRGBA
	}{
		{"淺色正文", lightPalette.TextPrimary, lightPalette.BGSurface},
		{"淺色次要文字", lightPalette.TextSecondary, lightPalette.BGSurface},
		{"淺色主按鈕", lightPalette.OnPrimary, lightPalette.Primary},
		{"淺色成功徽章", lightPalette.SuccessOnBG, lightPalette.SuccessBG},
		{"淺色警告徽章", lightPalette.WarningOnBG, lightPalette.WarningBG},
		{"淺色錯誤徽章", lightPalette.DangerOnBG, lightPalette.DangerBG},
		{"淺色資訊徽章", lightPalette.InfoOnBG, lightPalette.InfoBG},
		{"深色正文", darkPalette.TextPrimary, darkPalette.BGSurface},
		{"深色次要文字", darkPalette.TextSecondary, darkPalette.BGSurface},
		{"深色主按鈕", darkPalette.OnPrimary, darkPalette.Primary},
		{"深色成功徽章", darkPalette.SuccessOnBG, darkPalette.SuccessBG},
		{"深色警告徽章", darkPalette.WarningOnBG, darkPalette.WarningBG},
		{"深色錯誤徽章", darkPalette.DangerOnBG, darkPalette.DangerBG},
		{"深色資訊徽章", darkPalette.InfoOnBG, darkPalette.InfoBG},
	}
	for _, c := range cases {
		if got := contrastRatio(c.fg, c.bg); got < 4.5 {
			t.Errorf("%s 對比度 %.2f 低於 4.5（fg=%v bg=%v）", c.name, got, c.fg, c.bg)
		}
	}
}

// TestThemeVariantOverride 驗證淺色/深色強制模式與跟隨系統模式。
func TestThemeVariantOverride(t *testing.T) {
	dark := NewTheme(config.ThemeDark)
	if got, want := dark.Color(theme.ColorNameBackground, theme.VariantLight), color.Color(darkPalette.BGApp); got != want {
		t.Errorf("深色模式在淺色變體下應輸出深色背景，got %v want %v", got, want)
	}
	light := NewTheme(config.ThemeLight)
	if got, want := light.Color(theme.ColorNameBackground, theme.VariantDark), color.Color(lightPalette.BGApp); got != want {
		t.Errorf("淺色模式在深色變體下應輸出淺色背景，got %v want %v", got, want)
	}
	system := NewTheme(config.ThemeSystem)
	if got, want := system.Color(theme.ColorNameBackground, theme.VariantDark), color.Color(darkPalette.BGApp); got != want {
		t.Errorf("跟隨系統應使用 Fyne 傳入的深色變體，got %v want %v", got, want)
	}
	if got, want := system.Color(theme.ColorNameBackground, theme.VariantLight), color.Color(lightPalette.BGApp); got != want {
		t.Errorf("跟隨系統應使用 Fyne 傳入的淺色變體，got %v want %v", got, want)
	}
	if got, want := system.Color(theme.ColorNameError, theme.VariantDark), color.Color(darkPalette.Danger); got != want {
		t.Errorf("ColorNameError 應映射到 Danger，got %v want %v", got, want)
	}
	if got, want := system.Color(theme.ColorNameInputBorder, theme.VariantLight), color.Color(lightPalette.BorderControl); got != want {
		t.Errorf("ColorNameInputBorder 應映射到 BorderControl，got %v want %v", got, want)
	}
}

// TestThemeSizeAndFont 驗證尺寸令牌與字型回退。
func TestThemeSizeAndFont(t *testing.T) {
	th := NewTheme(config.ThemeSystem)
	if got := th.Size(theme.SizeNameHeadingText); got != 22 {
		t.Errorf("HeadingText = %v, want 22", got)
	}
	if got := th.Size(theme.SizeNameText); got != 14 {
		t.Errorf("Text = %v, want 14", got)
	}
	if got := th.Size(theme.SizeNamePadding); got != Space2 {
		t.Errorf("Padding = %v, want %v", got, Space2)
	}
	if got := th.Size(theme.SizeNameSeparatorThickness); got != BorderWidth {
		t.Errorf("SeparatorThickness = %v, want %v", got, BorderWidth)
	}
	if got := th.Font(fyne.TextStyle{}); got == nil {
		t.Error("Font(一般) 不應為 nil")
	}
	if got := th.Font(fyne.TextStyle{Monospace: true}); got == nil {
		t.Error("Font(等寬) 不應為 nil")
	}
	if got := th.Icon(theme.IconNameHome); got == nil {
		t.Error("Icon(home) 不應為 nil")
	}
}

// TestThemeVariantSystemMarker 驗證跟隨系統標記不是 Light/Dark。
func TestThemeVariantSystemMarker(t *testing.T) {
	if ThemeVariantSystem == theme.VariantLight || ThemeVariantSystem == theme.VariantDark {
		t.Fatal("ThemeVariantSystem 不可等於 Light/Dark")
	}
}

// TestTruncateMiddle 驗證路徑中間省略。
func TestTruncateMiddle(t *testing.T) {
	if got := truncateMiddle("short", 10); got != "short" {
		t.Errorf("短字串不應截斷，got %q", got)
	}
	got := truncateMiddle("C:\\very\\long\\path\\to\\project", 16)
	runes := []rune(got)
	if len(runes) != 16 {
		t.Errorf("截斷後長度 = %d, want 16（got %q）", len(runes), got)
	}
	if runes[7] != '…' {
		t.Errorf("截斷後應在第 8 個字元為省略號，got %q", got)
	}
	if got := truncateMiddle("abc", 2); got == "" {
		t.Error("極小上限仍應回傳非空字串")
	}
}

// TestShortDuration 驗證任務耗時格式（mm:ss / h:mm:ss）。
func TestShortDuration(t *testing.T) {
	cases := []struct {
		in   time.Duration
		want string
	}{
		{0, "00:00"},
		{14 * time.Second, "00:14"},
		{2*time.Minute + 14*time.Second, "02:14"},
		{time.Hour + 5*time.Minute + 3*time.Second, "1:05:03"},
		{-5 * time.Second, "00:00"},
	}
	for _, c := range cases {
		if got := shortDuration(c.in); got != c.want {
			t.Errorf("shortDuration(%v) = %q, want %q", c.in, got, c.want)
		}
	}
}

// TestSeverityImportance 驗證等級到 Fyne 語意的映射互不相同。
func TestSeverityImportance(t *testing.T) {
	seen := map[interface{}]Severity{}
	for _, sev := range []Severity{SevNeutral, SevInfo, SevSuccess, SevWarning, SevDanger} {
		imp := sev.importance()
		if other, ok := seen[imp]; ok && other != sev {
			t.Errorf("等級 %v 與 %v 對應相同的 Importance %v", sev, other, imp)
		}
		seen[imp] = sev
	}
}

// TestBadgeAndInfoBar 建立徽章與資訊條，確認不會 panic 且可更新。
func TestBadgeAndInfoBar(t *testing.T) {
	a := test.NewApp()
	defer a.Quit()
	pal := func() Palette { return lightPalette }
	b := newBadge(pal)
	if b.Object() == nil {
		t.Fatal("Badge.Object 不應為 nil")
	}
	b.Set(SevSuccess, "成功")
	if b.Text() != "成功" {
		t.Errorf("Badge.Text = %q, want 成功", b.Text())
	}
	ib := newInfoBar(pal)
	if ib.Object() == nil {
		t.Fatal("InfoBar.Object 不應為 nil")
	}
	ib.Show(SevWarning, "警告訊息", 0)
	if !ib.Object().Visible() {
		t.Error("顯示後資訊條應可見")
	}
	ib.Hide()
	if ib.Object().Visible() {
		t.Error("隱藏後資訊條應不可見")
	}
}

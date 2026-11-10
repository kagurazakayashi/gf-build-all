package ui

import (
	"image/color"
	"os"
	"sync"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/theme"

	"github.com/kagurazakayashi/gf-build-all/internal/config"
)

// Palette 是 docs/ui-design.md §7.1 定義的語意色集合。
//
// 頁面與自訂控件只使用本結構或 Fyne 的語意色名（theme.ColorName*），
// 不直接寫死 Hex 值。淺色與深色兩套值皆取自設計文件，未在此重新調色。
type Palette struct {
	// 表面色。
	BGApp     color.NRGBA // color.bg.app：應用背景、導覽底
	BGSurface color.NRGBA // color.bg.surface：卡片、表單、彈窗
	BGSubtle  color.NRGBA // color.bg.subtle：選中/懸停、次級表面
	BGConsole color.NRGBA // color.bg.console：控制台背景

	// 文字色。
	TextPrimary   color.NRGBA // color.text.primary
	TextSecondary color.NRGBA // color.text.secondary
	TextDisabled  color.NRGBA // color.text.disabled

	// 邊界色。
	BorderSubtle  color.NRGBA // color.border.subtle：分隔線
	BorderControl color.NRGBA // color.border.control：輸入框、按鈕邊界

	// 主色與其衍生色。
	Primary        color.NRGBA // color.primary
	PrimaryHover   color.NRGBA // color.primary.hover
	PrimaryPressed color.NRGBA // color.primary.pressed
	OnPrimary      color.NRGBA // color.onPrimary：主色填充上的文字

	// 狀態色。
	Success  color.NRGBA // color.success
	Warning  color.NRGBA // color.warning
	Danger   color.NRGBA // color.danger
	Info     color.NRGBA // color.info
	OnDanger color.NRGBA // color.onDanger：危險填充按鈕文字

	// 徽章與資訊條底／字組合。
	SuccessBG   color.NRGBA // color.success.bg
	SuccessOnBG color.NRGBA // color.success.onBg
	WarningBG   color.NRGBA // color.warning.bg
	WarningOnBG color.NRGBA // color.warning.onBg
	DangerBG    color.NRGBA // color.danger.bg
	DangerOnBG  color.NRGBA // color.danger.onBg
	InfoBG      color.NRGBA // color.info.bg
	InfoOnBG    color.NRGBA // color.info.onBg

	// Scrim 是模態遮罩色。
	Scrim color.NRGBA // color.scrim
}

// lightPalette 是淺色主題的語意色（docs/ui-design.md §7.1）。
var lightPalette = Palette{
	BGApp:          color.NRGBA{R: 0xF4, G: 0xF6, B: 0xF8, A: 0xFF},
	BGSurface:      color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF},
	BGSubtle:       color.NRGBA{R: 0xEE, G: 0xF1, B: 0xF4, A: 0xFF},
	BGConsole:      color.NRGBA{R: 0xF8, G: 0xFA, B: 0xFC, A: 0xFF},
	TextPrimary:    color.NRGBA{R: 0x18, G: 0x22, B: 0x30, A: 0xFF},
	TextSecondary:  color.NRGBA{R: 0x52, G: 0x60, B: 0x6D, A: 0xFF},
	TextDisabled:   color.NRGBA{R: 0x66, G: 0x71, B: 0x7C, A: 0xFF},
	BorderSubtle:   color.NRGBA{R: 0xD5, G: 0xDC, B: 0xE3, A: 0xFF},
	BorderControl:  color.NRGBA{R: 0x66, G: 0x75, B: 0x85, A: 0xFF},
	Primary:        color.NRGBA{R: 0x17, G: 0x5C, B: 0xD3, A: 0xFF},
	PrimaryHover:   color.NRGBA{R: 0x12, G: 0x48, B: 0xA6, A: 0xFF},
	PrimaryPressed: color.NRGBA{R: 0x0D, G: 0x37, B: 0x7A, A: 0xFF},
	OnPrimary:      color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF},
	Success:        color.NRGBA{R: 0x13, G: 0x73, B: 0x33, A: 0xFF},
	Warning:        color.NRGBA{R: 0x8A, G: 0x4B, B: 0x00, A: 0xFF},
	Danger:         color.NRGBA{R: 0xB4, G: 0x23, B: 0x18, A: 0xFF},
	Info:           color.NRGBA{R: 0x17, G: 0x5C, B: 0xD3, A: 0xFF},
	OnDanger:       color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF},
	SuccessBG:      color.NRGBA{R: 0xE9, G: 0xF7, B: 0xEE, A: 0xFF},
	SuccessOnBG:    color.NRGBA{R: 0x11, G: 0x66, B: 0x3B, A: 0xFF},
	WarningBG:      color.NRGBA{R: 0xFF, G: 0xF4, B: 0xD6, A: 0xFF},
	WarningOnBG:    color.NRGBA{R: 0x7A, G: 0x3E, B: 0x00, A: 0xFF},
	DangerBG:       color.NRGBA{R: 0xFD, G: 0xEC, B: 0xEA, A: 0xFF},
	DangerOnBG:     color.NRGBA{R: 0xA6, G: 0x1B, B: 0x14, A: 0xFF},
	InfoBG:         color.NRGBA{R: 0xEA, G: 0xF1, B: 0xFF, A: 0xFF},
	InfoOnBG:       color.NRGBA{R: 0x17, G: 0x50, B: 0xB8, A: 0xFF},
	Scrim:          color.NRGBA{R: 0x00, G: 0x00, B: 0x00, A: 0x80},
}

// darkPalette 是深色主題的語意色（docs/ui-design.md §7.1）。
var darkPalette = Palette{
	BGApp:          color.NRGBA{R: 0x10, G: 0x14, B: 0x18, A: 0xFF},
	BGSurface:      color.NRGBA{R: 0x17, G: 0x1D, B: 0x24, A: 0xFF},
	BGSubtle:       color.NRGBA{R: 0x20, G: 0x28, B: 0x32, A: 0xFF},
	BGConsole:      color.NRGBA{R: 0x0B, G: 0x10, B: 0x16, A: 0xFF},
	TextPrimary:    color.NRGBA{R: 0xE8, G: 0xED, B: 0xF2, A: 0xFF},
	TextSecondary:  color.NRGBA{R: 0xAA, G: 0xB6, B: 0xC2, A: 0xFF},
	TextDisabled:   color.NRGBA{R: 0x7F, G: 0x8B, B: 0x97, A: 0xFF},
	BorderSubtle:   color.NRGBA{R: 0x30, G: 0x3B, B: 0x47, A: 0xFF},
	BorderControl:  color.NRGBA{R: 0x8C, G: 0x99, B: 0xA6, A: 0xFF},
	Primary:        color.NRGBA{R: 0x8F, G: 0xB8, B: 0xFF, A: 0xFF},
	PrimaryHover:   color.NRGBA{R: 0xA9, G: 0xCB, B: 0xFF, A: 0xFF},
	PrimaryPressed: color.NRGBA{R: 0xC4, G: 0xDA, B: 0xFF, A: 0xFF},
	OnPrimary:      color.NRGBA{R: 0x10, G: 0x18, B: 0x28, A: 0xFF},
	Success:        color.NRGBA{R: 0x82, G: 0xD9, B: 0xA5, A: 0xFF},
	Warning:        color.NRGBA{R: 0xF2, G: 0xC1, B: 0x4E, A: 0xFF},
	Danger:         color.NRGBA{R: 0xFF, G: 0x9B, B: 0x92, A: 0xFF},
	Info:           color.NRGBA{R: 0x8F, G: 0xB8, B: 0xFF, A: 0xFF},
	OnDanger:       color.NRGBA{R: 0x3A, G: 0x0B, B: 0x0E, A: 0xFF},
	SuccessBG:      color.NRGBA{R: 0x15, G: 0x3B, B: 0x2A, A: 0xFF},
	SuccessOnBG:    color.NRGBA{R: 0x9C, G: 0xE5, B: 0xB9, A: 0xFF},
	WarningBG:      color.NRGBA{R: 0x3D, G: 0x30, B: 0x12, A: 0xFF},
	WarningOnBG:    color.NRGBA{R: 0xF6, G: 0xD4, B: 0x78, A: 0xFF},
	DangerBG:       color.NRGBA{R: 0x43, G: 0x1D, B: 0x22, A: 0xFF},
	DangerOnBG:     color.NRGBA{R: 0xFF, G: 0xB4, B: 0xAC, A: 0xFF},
	InfoBG:         color.NRGBA{R: 0x17, G: 0x2E, B: 0x4D, A: 0xFF},
	InfoOnBG:       color.NRGBA{R: 0xA9, G: 0xCB, B: 0xFF, A: 0xFF},
	Scrim:          color.NRGBA{R: 0x00, G: 0x00, B: 0x00, A: 0x99},
}

// 間距與尺寸令牌（docs/ui-design.md §6.1），單位為 Fyne 邏輯像素（dp）。
const (
	Space1 float32 = 4  // 圖示與短文字
	Space2 float32 = 8  // 同組欄位
	Space3 float32 = 12 // 表單欄位間距
	Space4 float32 = 16 // 卡片內距、頁面區塊
	Space5 float32 = 20 // 寬窗頁面外距
	Space6 float32 = 24 // 大區塊分隔

	ControlHeight       float32 = 32 // Button/Entry/Select 最小高度
	ControlHeightMain   float32 = 36 // 頁面主操作
	NavItemHeight       float32 = 40 // 一級導覽
	TabHeight           float32 = 36 // 子標籤與行程標籤
	ToolbarHeight       float32 = 40 // 控制台工具區
	TopBarHeight        float32 = 56 // 頂部欄
	StatusBarHeight     float32 = 28 // 狀態列（本專案補充，設計稿未含）
	BadgeHeight         float32 = 24 // 狀態徽章
	IconSmall           float32 = 16 // 狀態徽章、行內狀態
	IconMedium          float32 = 20 // 按鈕與導覽圖示
	BorderWidth         float32 = 1
	NavWidth            float32 = 184 // 左側導覽固定寬
	ConsoleDockMinH     float32 = 248 // 寬窗控制台預設高度
	ConsoleDockTitleH   float32 = 36  // 控制台標題列高度
	PageMargin          float32 = 20  // 頁面內容外距
	NarrowWindowWidth   float32 = 1100
	StatusBarHeightHint float32 = 32
)

// PaletteFor 回傳指定主題變體對應的語意色。
func PaletteFor(v fyne.ThemeVariant) Palette {
	if v == theme.VariantDark {
		return darkPalette
	}
	return lightPalette
}

// Theme 是 GF Build All 的自訂 Fyne 主題。
//
// 顏色與尺寸依 docs/ui-design.md 的語意令牌覆寫；未覆寫的顏色、圖示與
// 尺寸一律委派給 Fyne 內建主題，避免自繪一套控件。
//
// 主題切換策略（本次選擇並文件化的方案）：
//   - 「跟隨系統」時 forced 為 ThemeVariantSystem，Color 直接使用 Fyne 傳入
//     的變體（Fyne 會依作業系統深淺色偏好決定該值）；
//   - 「淺色/深色」時 forced 為對應變體，Color 忽略傳入值、固定輸出該套色。
//
// 因此切換主題只需 app.Settings().SetTheme(NewTheme(mode))，不需重建視窗
// 或控件樹，也不會有重建造成的頁面狀態遺失。
type Theme struct {
	base   fyne.Theme
	forced fyne.ThemeVariant
	mode   string

	fontOnce sync.Once
	font     fyne.Resource // FYNE_FONT 指定的外部字型（可為 nil）
	monoOnce sync.Once
	mono     fyne.Resource // FYNE_MONO_FONT 指定的外部等寬字型（可為 nil）
}

// ThemeVariantSystem 代表「跟隨系統」的內部標記值。
//
// 由於 Fyne 未提供「使用呼叫端變體」的常數，這裡用一個非 Light/Dark 的
// 值（VariantLight 與 VariantDark 之外的值）表示跟隨系統；Color 見到
// 非 Light/Dark 的值即直接使用 Fyne 傳入的變體。
const ThemeVariantSystem fyne.ThemeVariant = 0xFFFF

// NewTheme 依設定檔的主題模式建立主題。
//
// mode 取 config.ThemeSystem、config.ThemeLight、config.ThemeDark；
// 其他值一律視為跟隨系統。
func NewTheme(mode string) *Theme {
	t := &Theme{base: theme.DefaultTheme(), mode: mode}
	switch mode {
	case config.ThemeLight:
		t.forced = theme.VariantLight
	case config.ThemeDark:
		t.forced = theme.VariantDark
	default:
		t.forced = ThemeVariantSystem
	}
	return t
}

// Mode 回傳建立本主題時使用的模式字串。
func (t *Theme) Mode() string { return t.mode }

// variant 決定實際輸出的變體：強制模式使用 forced，否則用 Fyne 傳入值。
func (t *Theme) variant(v fyne.ThemeVariant) fyne.ThemeVariant {
	if t.forced == theme.VariantLight || t.forced == theme.VariantDark {
		return t.forced
	}
	if v != theme.VariantLight && v != theme.VariantDark {
		return theme.VariantLight
	}
	return v
}

// Palette 回傳本主題目前使用的語意色集合。
func (t *Theme) Palette(v fyne.ThemeVariant) Palette { return PaletteFor(t.variant(v)) }

// resolveThemeVariant 依「Fyne 回報的系統/呼叫端變體」與「目前實際套用的主題」
// 求出最終要使用的變體。
//
// 這是主題取色的唯一判斷入口：若目前套用的是本專案的 *Theme（不論淺色、
// 深色或跟隨系統），以它為準；否則退回 Fyne 回報的變體（例如測試或內建主題）。
func resolveThemeVariant(systemVariant fyne.ThemeVariant, applied fyne.Theme) fyne.ThemeVariant {
	if th, ok := applied.(*Theme); ok {
		return th.variant(systemVariant)
	}
	if systemVariant != theme.VariantLight && systemVariant != theme.VariantDark {
		return theme.VariantLight
	}
	return systemVariant
}

// CurrentVariant 回傳「目前畫面實際使用」的主題變體（含強制淺色/深色）。
//
// 注意與 fyne.Settings().ThemeVariant() 的差異：後者只反映作業系統偏好，
// 例如 Linux 的 Adwaita-dark 會回報深色，即使應用設定為淺色。頁面自繪控件
// 取色必須使用本函式，否則會拿到與實際繪製主題相反的配色。
func CurrentVariant() fyne.ThemeVariant {
	app := fyne.CurrentApp()
	if app == nil || app.Settings() == nil {
		return theme.VariantLight
	}
	return resolveThemeVariant(app.Settings().ThemeVariant(), app.Settings().Theme())
}

// CurrentPalette 回傳與目前實際套用主題一致的語意色。
//
// 頁面與自繪控件應以本函式（或傳入的 palette 回呼，其值來自本函式）在
// 每次重繪時即時取色，不要在構造期把顏色快照成常數。
func CurrentPalette() Palette { return PaletteFor(CurrentVariant()) }

// Color 回傳語意色；未列於設計令牌的色名委派給 Fyne 內建主題。
func (t *Theme) Color(name fyne.ThemeColorName, v fyne.ThemeVariant) color.Color {
	pal := t.Palette(v)
	switch name {
	case theme.ColorNameBackground:
		return pal.BGApp
	case theme.ColorNameButton:
		return pal.BGSurface
	case theme.ColorNameDisabledButton:
		return pal.BGSubtle
	case theme.ColorNameForeground:
		return pal.TextPrimary
	case theme.ColorNameForegroundOnPrimary:
		return pal.OnPrimary
	case theme.ColorNameForegroundOnError:
		return pal.OnDanger
	case theme.ColorNameForegroundOnSuccess:
		return pal.SuccessOnBG
	case theme.ColorNameForegroundOnWarning:
		return pal.WarningOnBG
	case theme.ColorNameDisabled:
		return pal.TextDisabled
	case theme.ColorNamePlaceHolder:
		return pal.TextSecondary
	case theme.ColorNameError:
		return pal.Danger
	case theme.ColorNameSuccess:
		return pal.Success
	case theme.ColorNameWarning:
		return pal.Warning
	case theme.ColorNameFocus:
		return pal.Primary
	case theme.ColorNameHover:
		return pal.BGSubtle
	case theme.ColorNamePressed:
		// 設計稿未定義通用按下色，以次級表面再壓暗一階維持可見差異。
		return blend(pal.BGSubtle, pal.TextPrimary, 0x14)
	case theme.ColorNamePrimary:
		return pal.Primary
	case theme.ColorNameHyperlink:
		return pal.Primary
	case theme.ColorNameInputBackground:
		return pal.BGSurface
	case theme.ColorNameInputBorder:
		return pal.BorderControl
	case theme.ColorNameMenuBackground:
		return pal.BGSurface
	case theme.ColorNameOverlayBackground:
		return pal.Scrim
	case theme.ColorNameScrollBar:
		return pal.BorderControl
	case theme.ColorNameScrollBarBackground:
		return pal.BGApp
	case theme.ColorNameSelection:
		return blend(pal.Primary, pal.BGSurface, 0x3C)
	case theme.ColorNameSeparator:
		return pal.BorderSubtle
	case theme.ColorNameShadow:
		return color.NRGBA{R: 0x00, G: 0x00, B: 0x00, A: 0x28}
	case theme.ColorNameHeaderBackground:
		return pal.BGApp
	}
	return t.base.Color(name, t.variant(v))
}

// Font 回傳字型資源。
//
// CJK 字形由 Fyne v2.8 的系統字型回退（fontscan）提供，spike 已在 Windows
// 驗證簡繁中與日文可正常顯示；未內嵌字型資產以控制二進位體積。若使用者
// 設定 FYNE_FONT / FYNE_MONO_FONT 環境變數，則以該外部字型覆蓋。
func (t *Theme) Font(style fyne.TextStyle) fyne.Resource {
	if style.Symbol {
		return t.base.Font(style)
	}
	if style.Monospace {
		t.monoOnce.Do(func() { t.mono = loadFontEnv("FYNE_MONO_FONT") })
		if t.mono != nil {
			return t.mono
		}
		return t.base.Font(style)
	}
	t.fontOnce.Do(func() { t.font = loadFontEnv("FYNE_FONT") })
	if t.font != nil {
		return t.font
	}
	return t.base.Font(style)
}

// Icon 回傳圖示，全部委派給 Fyne 內建主題。
func (t *Theme) Icon(name fyne.ThemeIconName) fyne.Resource { return t.base.Icon(name) }

// Size 回傳尺寸令牌；字級與內距依設計稿調整，其餘委派內建主題。
func (t *Theme) Size(name fyne.ThemeSizeName) float32 {
	switch name {
	case theme.SizeNameText:
		return 14
	case theme.SizeNameHeadingText:
		return 22
	case theme.SizeNameSubHeadingText:
		return 16
	case theme.SizeNameCaptionText:
		return 12
	case theme.SizeNamePadding:
		return Space2
	case theme.SizeNameInnerPadding:
		return Space2
	case theme.SizeNameLineSpacing:
		return Space1
	case theme.SizeNameSeparatorThickness:
		return BorderWidth
	case theme.SizeNameInputBorder:
		return BorderWidth
	case theme.SizeNameInlineIcon:
		return IconSmall
	case theme.SizeNameScrollBar:
		return 12
	case theme.SizeNameScrollBarSmall:
		return 4
	case theme.SizeNameInputRadius, theme.SizeNameButtonRadius, theme.SizeNameSelectionRadius:
		return 4
	case theme.SizeNameCardRadius:
		return 6
	case theme.SizeNameDialogRadius:
		return 8
	case theme.SizeNamePopupRadius, theme.SizeNameMenuRadius:
		return 6
	}
	return t.base.Size(name)
}

// loadFontEnv 讀取環境變數指定的字型檔並包成 Fyne 資源；讀取失敗回傳 nil。
func loadFontEnv(envName string) fyne.Resource {
	path := os.Getenv(envName)
	if path == "" {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		fyne.LogError("讀取字型檔失敗："+path, err)
		return nil
	}
	return fyne.NewStaticResource(envName+".font", data)
}

// ApplyTheme 立即套用指定主題模式（淺色/深色/跟隨系統）到 Fyne 應用。
//
// 只更換主題物件，不重建視窗與控件，切換後由 Fyne 重繪；頁面中若有自繪
// 顏色（狀態徽章、導覽選中列）會透過 UI.refreshChrome 主動更新。
func ApplyTheme(a fyne.App, mode string) *Theme {
	t := NewTheme(mode)
	if a != nil && a.Settings() != nil {
		a.Settings().SetTheme(t)
	}
	return t
}

// blend 將 over 以 alpha 疊加在 base 上，回傳不透明結果。
//
// alpha 為 0 表示完全使用 base，0xFF 表示完全使用 over。
func blend(base, over color.NRGBA, alpha uint8) color.NRGBA {
	a := float32(alpha) / 255
	lerp := func(b, o uint8) uint8 {
		return uint8(float32(b)*(1-a) + float32(o)*a)
	}
	return color.NRGBA{R: lerp(base.R, over.R), G: lerp(base.G, over.G), B: lerp(base.B, over.B), A: 0xFF}
}

package termrun

import (
	"regexp"
	"strings"
)

// windowTitlePrefix 是外部終端視窗標題的固定前綴，讓多個建置視窗在工作列可辨識。
const windowTitlePrefix = "GF Build All"

// windowTitleMaxRunes 是標題長度上限（避免超長 job title 撐爆工作列/標題列）。
const windowTitleMaxRunes = 160

// sanitizeWindowTitle 清理任意文字作為視窗標題。
//
// 規則：
//   - 去除前後空白；
//   - 控制字元（含 ESC/BEL/CR/LF/Tab）一律改為空白，避免注入終端控制序號；
//   - 連續空白合併為單一空白；
//   - 超過 windowTitleMaxRunes 個 rune 時截斷（不切斷多位元組字元）。
func sanitizeWindowTitle(title string) string {
	title = strings.TrimSpace(title)
	if title == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(len(title))
	lastSpace := false
	count := 0
	for _, r := range title {
		if r < 0x20 || r == 0x7f {
			r = ' '
		}
		if r == ' ' {
			if lastSpace {
				continue
			}
			lastSpace = true
		} else {
			lastSpace = false
		}
		if count >= windowTitleMaxRunes {
			break
		}
		b.WriteRune(r)
		count++
	}
	return strings.TrimSpace(b.String())
}

// ansiCSIRegexp 匹配 ANSI CSI 序列（顏色、游標移動等），例如 "\x1b[31m"、"\x1b[2J"。
//
// 只匹配 ESC "[" 開頭的 CSI；OSC（ESC "]"）等其它序列不在此剝離，交由後續
// 控制字元清理把 ESC/BEL 變成空白（其可讀文字仍保留）。
var ansiCSIRegexp = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]`)

// sanitizeScriptText 清理要寫入包裝腳本 echo/標題行的文字。
//
// 比 sanitizeWindowTitle 多一步：先剝離 ANSI CSI 轉義序列（如 `\x1b[31m`），
// 避免「顏色碼」被當成普通文字寫進腳本（既有測試要求 `步驟\x07一\x1b[31m`
// 清理後恰好為 `步驟 一`）；之後再走控制字元→空白、合併空白、trim、長度上限。
// 只用於腳本輸出（echo/title/OSC）；視窗標題函式本身維持原行為。
func sanitizeScriptText(text string) string {
	return sanitizeWindowTitle(ansiCSIRegexp.ReplaceAllString(text, ""))
}

// windowTitleFor 產生完整的視窗標題：`GF Build All - <job title>`。
//
// job title 清理後為空時只回傳固定前綴，避免出現「GF Build All - 」。
func windowTitleFor(title string) string {
	cleaned := sanitizeWindowTitle(title)
	if cleaned == "" {
		return windowTitlePrefix
	}
	return windowTitlePrefix + " - " + cleaned
}

// escapeWindowsTitle 把標題轉義成批次 `title` 命令可安全使用的形式。
//
// `& | < > ^` 以 `^` 轉義、`%` 以 `%%` 表示（批次檔展開規則），
// `"` 直接移除（title 命令不需要引號，保留反而顯示出來）。
// 輸入應先經 windowTitleFor/sanitizeWindowTitle 清理。
func escapeWindowsTitle(title string) string {
	replacer := strings.NewReplacer(
		"^", "^^",
		"&", "^&",
		"|", "^|",
		"<", "^<",
		">", "^>",
		"%", "%%",
		"\"", "",
	)
	return replacer.Replace(title)
}

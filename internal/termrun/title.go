package termrun

import (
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

// sanitizeScriptText 清理要寫入包裝腳本 echo/標題行的文字。
//
// 與 sanitizeWindowTitle 使用相同規則（控制字元→空白、合併空白、trim、長度上限），
// 但語意獨立：Windows 的 echo 行、Unix 的 echo/OSC 行都必須先經過這裡，避免
// ESC/BEL 等控制字元被寫進腳本、進而在終端注入控制序列（Linux 側審計發現的缺口）。
func sanitizeScriptText(text string) string {
	return sanitizeWindowTitle(text)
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

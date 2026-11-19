package termrun

import (
	"strings"
)

// ensureUTF8Locale 為終端模擬器子進程補上預設 UTF-8 locale。
//
// 背景（Linux v2 實測）：從沒有 LANG 的 SSH 會話啟動 GUI 時，終端模擬器會繼承
// POSIX/C locale，視窗標題與包裝腳本輸出的中文會變成 U+FFFD。此函式只在呼叫方
// 環境「沒有指定可用 locale」時補 `LC_ALL=C.UTF-8`：
//   - 已有非空、非 C/POSIX 的 LANG 或 LC_ALL（例如 en_US.UTF-8、zh_CN.UTF-8）→ 原樣返回，不覆蓋；
//   - LC_ALL 存在但值為 C/POSIX（大小寫不敏感）→ 就地改為 C.UTF-8；
//   - 兩者皆缺、或 LANG 為 C/POSIX → 追加 `LC_ALL=C.UTF-8`（LC_ALL 優先於 LANG，
//     因此不需改寫既有 LANG）。
//
// 傳入切片不會被修改（回傳可能是新切片）；Windows 不需要呼叫此函式。
func ensureUTF8Locale(env []string) []string {
	langIndex, lcAllIndex := -1, -1
	for index, entry := range env {
		key, _, found := strings.Cut(entry, "=")
		if !found {
			continue
		}
		switch key {
		case "LANG":
			langIndex = index
		case "LC_ALL":
			lcAllIndex = index
		}
	}

	langValue := envValueAt(env, langIndex)
	lcAllValue := envValueAt(env, lcAllIndex)
	if isUsableLocale(langValue) || isUsableLocale(lcAllValue) {
		return env
	}

	out := make([]string, len(env), len(env)+1)
	copy(out, env)
	if lcAllIndex >= 0 {
		// 已有 LC_ALL 但是 C/POSIX：直接替換成 UTF-8 版本。
		out[lcAllIndex] = "LC_ALL=C.UTF-8"
		return out
	}
	return append(out, "LC_ALL=C.UTF-8")
}

// envValueAt 回傳 env[index] 的等號後值；index 無效時回傳空字串。
func envValueAt(env []string, index int) string {
	if index < 0 || index >= len(env) {
		return ""
	}
	_, value, found := strings.Cut(env[index], "=")
	if !found {
		return ""
	}
	return strings.TrimSpace(value)
}

// isUsableLocale 判斷 locale 值是否可視為「已指定且非純 C/POSIX」。
//
// 空值不可用；C 與 POSIX（大小寫不敏感，含前後空白）不可用；其餘非空值
// （包含 C.UTF-8、en_US.UTF-8、zh_CN.UTF-8 等）一律視為呼叫方已指定，不覆蓋。
func isUsableLocale(value string) bool {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return false
	}
	if strings.EqualFold(trimmed, "C") || strings.EqualFold(trimmed, "POSIX") {
		return false
	}
	return true
}

package config

import (
	"os"
	"strings"
)

// DetectLanguage 依系統語系推斷介面語言，回傳 LanguageZhHans、
// LanguageZhHant、LanguageEn 或 LanguageJa 之一。
//
// 判斷順序為：Windows 使用者介面語言 API → 環境變數
// （LC_ALL、LC_MESSAGES、LANG、LANGUAGE）→ 預設 zh-Hans。
func DetectLanguage() string {
	if lang := detectSystemLang(); lang != "" {
		return lang
	}
	if lang := langFromEnv(); lang != "" {
		return lang
	}
	return LanguageZhHans
}

// langFromEnv 依環境變數推斷介面語言；無法辨識時回傳空字串。
//
// LANGUAGE 變數可能是以冒號分隔的優先清單，只取第一個可辨識的項目。
func langFromEnv() string {
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG", "LANGUAGE"} {
		raw := strings.TrimSpace(os.Getenv(key))
		if raw == "" {
			continue
		}
		candidates := []string{raw}
		if key == "LANGUAGE" && strings.Contains(raw, ":") {
			candidates = strings.Split(raw, ":")
		}
		for _, candidate := range candidates {
			if lang := parseLocale(candidate); lang != "" {
				return lang
			}
		}
	}
	return ""
}

// parseLocale 將 POSIX 風格的語系字串轉為介面語言代碼。
//
// 支援例如 "zh_TW.UTF-8"、"zh_CN.UTF-8@modifier"、"ja_JP.utf8"、
// "en_US"；"C" 與 "POSIX" 視為無法辨識。
func parseLocale(raw string) string {
	locale := strings.ToLower(strings.TrimSpace(raw))
	if locale == "" || locale == "c" || locale == "posix" {
		return ""
	}
	if i := strings.IndexAny(locale, ".@"); i >= 0 {
		locale = locale[:i]
	}
	locale = strings.ReplaceAll(locale, "_", "-")
	switch {
	case locale == "ja" || strings.HasPrefix(locale, "ja-"):
		return LanguageJa
	case locale == "en" || strings.HasPrefix(locale, "en-"):
		return LanguageEn
	case strings.HasPrefix(locale, "zh"):
		if strings.Contains(locale, "hant") ||
			strings.Contains(locale, "-tw") ||
			strings.Contains(locale, "-hk") ||
			strings.Contains(locale, "-mo") {
			return LanguageZhHant
		}
		return LanguageZhHans
	default:
		return ""
	}
}

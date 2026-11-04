//go:build windows

package config

import "syscall"

// procGetUserDefaultUILanguage 對應 kernel32.dll 的 GetUserDefaultUILanguage，
// 可取得目前登入使用者介面語言的 LANGID。
var procGetUserDefaultUILanguage = syscall.NewLazyDLL("kernel32.dll").NewProc("GetUserDefaultUILanguage")

// detectSystemLang 透過 Windows 使用者介面語言 API 判斷介面語言；
// 無法辨識時回傳空字串，由呼叫端改用環境變數推斷。
func detectSystemLang() string {
	if err := procGetUserDefaultUILanguage.Find(); err != nil {
		return ""
	}
	langID, _, _ := procGetUserDefaultUILanguage.Call()
	return mapWindowsLangID(uint32(langID))
}

// mapWindowsLangID 將 Windows LANGID 對應到支援的介面語言代碼。
//
// LANGID 的低 10 位元為主語言識別碼，次高 6 位元為子語言識別碼：
//   - 中文（0x04）的繁體子語言為 1（台灣）、3（香港）、5（澳門）；
//     簡體子語言為 2（中國）、4（新加坡）。
//   - 日文主語言為 0x11，英文為 0x09。
//
// 其他語言回傳空字串（介面僅支援四種語言）。
func mapWindowsLangID(langID uint32) string {
	primary := langID & 0x3FF
	sublang := (langID >> 10) & 0x3F
	switch primary {
	case 0x04: // LANG_CHINESE
		switch sublang {
		case 1, 3, 5: // LANG_CHINESE_TRADITIONAL / HONGKONG / MACAU
			return LanguageZhHant
		default: // 2 = 中國簡體、4 = 新加坡簡體，其餘子語言視為簡體
			return LanguageZhHans
		}
	case 0x11: // LANG_JAPANESE
		return LanguageJa
	case 0x09: // LANG_ENGLISH
		return LanguageEn
	default:
		return ""
	}
}

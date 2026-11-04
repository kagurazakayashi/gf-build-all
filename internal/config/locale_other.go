//go:build !windows

package config

// detectSystemLang 在非 Windows 平台不使用系統 API，介面語言改由環境變數
// （LC_ALL、LC_MESSAGES、LANG、LANGUAGE）推斷。
func detectSystemLang() string {
	return ""
}

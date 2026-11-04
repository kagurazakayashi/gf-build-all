//go:build windows

package config

import "testing"

func TestMapWindowsLangID(t *testing.T) {
	cases := map[uint32]string{
		0x0404: LanguageZhHant, // 台灣繁體
		0x0C04: LanguageZhHant, // 香港繁體
		0x1404: LanguageZhHant, // 澳門繁體
		0x0804: LanguageZhHans, // 中國簡體
		0x1004: LanguageZhHans, // 新加坡簡體
		0x0411: LanguageJa,     // 日文
		0x0409: LanguageEn,     // 美國英文
		0x0809: LanguageEn,     // 英國英文
		0x0412: "",             // 韓文（不支援）
		0x0000: "",             // 未設定（主語言為 0x00）
	}
	for langID, want := range cases {
		if got := mapWindowsLangID(langID); got != want {
			t.Errorf("mapWindowsLangID(0x%04X) = %q，期待 %q", langID, got, want)
		}
	}
	// 未支援的主語言應回傳空字串，讓呼叫端改用環境變數推斷。
	if got := mapWindowsLangID(0x040C); got != "" { // 法文
		t.Errorf("法文應回傳空字串，得到 %q", got)
	}
}

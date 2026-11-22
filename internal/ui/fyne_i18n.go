package ui

import (
	"errors"
	"fmt"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/lang"
)

// selectOnePlaceholderKey 是 Fyne widget.Select 預設佔位符的文案鍵。
//
// Fyne 2.8.3 的 widget.Select 以 lang.L("(Select one)") 取得預設 PlaceHolder，
// 但 Fyne 內建翻譯包（lang/translations/base.*.json）沒有這個鍵；當作業系統
// locale 命中某個已支援語言（例如 zh-CN → zh-Hans）時，go-i18n 會回傳
// MessageNotFoundErr，Fyne 再以 fyne.LogError 印出「Translation failure」，造成
// 啟動 stderr 噪音（UI 本身會回退英文，功能不受影響）。
const selectOnePlaceholderKey = "(Select one)"

// fynePlaceholderTranslations 是四語的 Select 預設佔位符翻譯。
//
// 語言與本應用 i18n 支援的四語一致；JSON 為 Fyne 支援的扁平格式。
var fynePlaceholderTranslations = []struct {
	locale fyne.Locale
	json   string
}{
	{"en", `{"(Select one)":"Select one"}`},
	{"zh-Hans", `{"(Select one)":"请选择"}`},
	{"zh-Hant", `{"(Select one)":"請選擇"}`},
	{"ja", `{"(Select one)":"選択してください"}`},
}

// registerFynePlaceholderTranslations 在 Fyne 全域語言包註冊 Select 佔位符翻譯。
//
// 這是針對 Fyne 2.8.3 內建翻譯缺鍵的應用側補丁：必須在建立任何 widget.Select
// 之前呼叫（本應用於 ui.New 中、newShell 建立頂欄／操作面板之前），否則 Select
// 建構時查詢預設佔位符就會觸發「Translation failure」的 stderr 錯誤。逐語註冊，
// 任何一語失敗都會彙總回傳；呼叫端只記錄、不阻塞啟動。
//
// 若日後升級 Fyne 且上游已補上 "(Select one)" 鍵，可連同呼叫一併移除本檔。
func registerFynePlaceholderTranslations() error {
	var errs []error
	for _, tr := range fynePlaceholderTranslations {
		if err := lang.AddTranslationsForLocale([]byte(tr.json), tr.locale); err != nil {
			errs = append(errs, fmt.Errorf("註冊 Fyne %s 翻譯失敗：%w", tr.locale, err))
		}
	}
	return errors.Join(errs...)
}

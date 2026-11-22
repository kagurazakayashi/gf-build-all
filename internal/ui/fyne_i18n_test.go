package ui

import (
	"testing"

	"fyne.io/fyne/v2/lang"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"
)

// TestRegisterFynePlaceholderTranslations 驗證應用側 Fyne 翻譯註冊：
// 註冊成功、可重複呼叫，且 widget.Select 的預設佔位符不再回退原始鍵。
func TestRegisterFynePlaceholderTranslations(t *testing.T) {
	a := test.NewApp()
	t.Cleanup(a.Quit)

	if err := registerFynePlaceholderTranslations(); err != nil {
		t.Fatalf("registerFynePlaceholderTranslations() 失敗：%v", err)
	}
	// 重複註冊應為冪等（同一 locale/鍵覆寫，不應報錯）。
	if err := registerFynePlaceholderTranslations(); err != nil {
		t.Fatalf("重複註冊應成功，得到：%v", err)
	}

	// 依執行環境 locale，實際取值可能是四語之一；不可為空、也不可回退原始鍵。
	allowed := map[string]bool{
		"Select one": true,
		"请选择":        true,
		"請選擇":        true,
		"選択してください":   true,
	}
	got := lang.L(selectOnePlaceholderKey)
	if got == "" || got == selectOnePlaceholderKey || !allowed[got] {
		t.Errorf("lang.L(%q) = %q，未取得四語翻譯（空字串或回退原始鍵皆視為失敗）",
			selectOnePlaceholderKey, got)
	}

	// Select 建構時的預設 PlaceHolder 走同一條翻譯路徑。
	sel := widget.NewSelect([]string{"a", "b"}, nil)
	if sel.PlaceHolder != got {
		t.Errorf("Select.PlaceHolder = %q，want %q", sel.PlaceHolder, got)
	}
}

package ui

import (
	"context"
	"testing"

	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/kagurazakayashi/gf-build-all/internal/app"
	"github.com/kagurazakayashi/gf-build-all/internal/config"
	"github.com/kagurazakayashi/gf-build-all/internal/i18n"
)

// fakeHost 是只供頂部欄測試用的最小 AppHost；記錄 SetTheme/SetLanguage 呼叫次數。
type fakeHost struct {
	snap      app.Snapshot
	themeCall int
	langCall  int
}

// Snapshot 回傳測試用快照。
func (f *fakeHost) Snapshot() app.Snapshot { return f.snap }

// Bus 回傳 nil（測試不需事件匯流排）。
func (f *fakeHost) Bus() *app.Bus { return nil }

// OpenProject 模擬成功開啟專案。
func (f *fakeHost) OpenProject(string) app.Result { return app.Result{OK: true} }

// RemoveRecent 模擬移除最近專案。
func (f *fakeHost) RemoveRecent(string) app.Result { return app.Result{OK: true} }

// RefreshTools 模擬重新偵測工具鏈。
func (f *fakeHost) RefreshTools() app.Result { return app.Result{OK: true} }

// SetLanguage 記錄呼叫並更新快照語言。
func (f *fakeHost) SetLanguage(lang string) app.Result {
	f.langCall++
	f.snap.Lang = lang
	return app.Result{OK: true}
}

// SetTheme 記錄呼叫並更新快照主題模式。
func (f *fakeHost) SetTheme(mode string) app.Result {
	f.themeCall++
	f.snap.Theme = mode
	return app.Result{OK: true}
}

// SaveWindowState 模擬儲存視窗狀態。
func (f *fakeHost) SaveWindowState(config.WindowState) app.Result { return app.Result{OK: true} }

// StopAll 模擬停止全部任務。
func (f *fakeHost) StopAll() app.Result { return app.Result{OK: true} }

// Shutdown 模擬關閉。
func (f *fakeHost) Shutdown(context.Context) error { return nil }

// newTopBarForTest 建立一個可測的頂部欄（Fyne 測試 app，不開真實視窗）。
func newTopBarForTest(t *testing.T, host AppHost) (*UI, *topBar) {
	t.Helper()
	a := test.NewApp()
	t.Cleanup(a.Quit)

	bundle, err := i18n.New()
	if err != nil {
		t.Fatalf("載入 i18n 失敗：%v", err)
	}
	u := &UI{
		host:           host,
		bundle:         bundle,
		fyneApp:        a,
		lang:           i18n.ZhHans,
		themeMode:      config.ThemeSystem,
		version:        "test",
		consoleVariant: ThemeVariantSystem,
	}
	u.theme = NewTheme(config.ThemeSystem)
	a.Settings().SetTheme(u.theme)
	u.window = a.NewWindow("topbar-test")
	tb := newTopBar(u)
	tb.applyLang()
	return u, tb
}

// selectAt 回傳下拉第 index 個選項文字（越界回傳空字串）。
func selectAt(sel *widget.Select, index int) string {
	if sel == nil || index < 0 || index >= len(sel.Options) {
		return ""
	}
	return sel.Options[index]
}

// TestTopBarSyncThemeFromSettingsPage 回歸測試：從設定頁改主題（EvPrefs 帶回
// 新主題）後，頂部欄主題下拉必須同步顯示新值，且不得回寫設定。
func TestTopBarSyncThemeFromSettingsPage(t *testing.T) {
	host := &fakeHost{}
	u, tb := newTopBarForTest(t, host)

	if want := u.tr(themeLabelKey(config.ThemeSystem)); tb.themeSel.Selected != want {
		t.Fatalf("初始主題下拉 = %q, want %q", tb.themeSel.Selected, want)
	}

	// 模擬設定頁呼叫 app.SetTheme(config.ThemeDark)，EvPrefs 送出新快照。
	host.snap.Theme = config.ThemeDark
	tb.applySnapshot(host.snap)
	if want := u.tr(themeLabelKey(config.ThemeDark)); tb.themeSel.Selected != want {
		t.Errorf("設定頁改深色後，頂部欄主題下拉 = %q, want %q", tb.themeSel.Selected, want)
	}
	if host.themeCall != 0 {
		t.Errorf("同步下拉不應回寫設定，SetTheme 被呼叫 %d 次", host.themeCall)
	}

	// 再改為淺色，仍應同步。
	host.snap.Theme = config.ThemeLight
	tb.applySnapshot(host.snap)
	if want := u.tr(themeLabelKey(config.ThemeLight)); tb.themeSel.Selected != want {
		t.Errorf("設定頁改淺色後，頂部欄主題下拉 = %q, want %q", tb.themeSel.Selected, want)
	}
	if host.themeCall != 0 {
		t.Errorf("同步下拉不應回寫設定，SetTheme 被呼叫 %d 次", host.themeCall)
	}
}

// TestTopBarSyncLanguageFromSettingsPage 語言由設定頁切換後同樣要同步。
func TestTopBarSyncLanguageFromSettingsPage(t *testing.T) {
	host := &fakeHost{}
	u, tb := newTopBarForTest(t, host)

	host.snap.Lang = string(i18n.Ja)
	tb.applySnapshot(host.snap)
	if want := u.tr("language.ja"); tb.langSel.Selected != want {
		t.Errorf("設定頁改日文後，頂部欄語言下拉 = %q, want %q", tb.langSel.Selected, want)
	}
	if host.langCall != 0 {
		t.Errorf("同步下拉不應回寫設定，SetLanguage 被呼叫 %d 次", host.langCall)
	}
}

// TestTopBarSyncPrefsTable 四語三主題的組合都應正確同步（不回寫）。
func TestTopBarSyncPrefsTable(t *testing.T) {
	host := &fakeHost{}
	u, tb := newTopBarForTest(t, host)

	themes := []string{config.ThemeSystem, config.ThemeLight, config.ThemeDark}
	langs := []i18n.Lang{i18n.ZhHans, i18n.ZhHant, i18n.En, i18n.Ja}
	for _, mode := range themes {
		for _, lang := range langs {
			host.snap.Theme = mode
			host.snap.Lang = string(lang)
			tb.applySnapshot(host.snap)
			if want := u.tr(themeLabelKey(mode)); tb.themeSel.Selected != want {
				t.Errorf("主題 %q：下拉 = %q, want %q", mode, tb.themeSel.Selected, want)
			}
			if want := u.tr(langLabelKey(lang)); tb.langSel.Selected != want {
				t.Errorf("語言 %q：下拉 = %q, want %q", lang, tb.langSel.Selected, want)
			}
		}
	}
	if host.themeCall != 0 || host.langCall != 0 {
		t.Errorf("同步過程不應回寫設定（SetTheme=%d, SetLanguage=%d）", host.themeCall, host.langCall)
	}
}

// TestTopBarUserSelectionWritesOnce 使用者主動選擇時仍應恰好寫入一次，
// 且後續快照同步不會造成重複寫入（防回環）。
func TestTopBarUserSelectionWritesOnce(t *testing.T) {
	host := &fakeHost{}
	host.snap.Theme = config.ThemeSystem
	host.snap.Lang = string(i18n.ZhHans)
	_, tb := newTopBarForTest(t, host)

	// 使用者從下拉選「深色」。
	darkIndex := -1
	for i, mode := range tb.themeCodes {
		if mode == config.ThemeDark {
			darkIndex = i
		}
	}
	if darkIndex < 0 {
		t.Fatal("找不到深色選項")
	}
	tb.onThemeChanged(selectAt(tb.themeSel, darkIndex))
	if host.themeCall != 1 {
		t.Fatalf("使用者選深色應寫入一次，實際 %d 次", host.themeCall)
	}

	// app 回送 EvPrefs 快照（使用者路徑後的正常同步）。
	tb.applySnapshot(host.snap)
	if host.themeCall != 1 {
		t.Errorf("快照同步不應再次寫入，實際 %d 次", host.themeCall)
	}
	if want := tb.themeSel.Options[darkIndex]; tb.themeSel.Selected != want {
		t.Errorf("快照同步後下拉 = %q, want %q", tb.themeSel.Selected, want)
	}
}

// TestSyncSelectByCodeEdgeCases 驗證邊界：未知代碼、空值、空選項都不改動。
func TestSyncSelectByCodeEdgeCases(t *testing.T) {
	sel := widget.NewSelect([]string{"A", "B"}, nil)
	sel.SetSelected("A")

	syncSelectByCode(sel, []string{"a", "b"}, "")
	if sel.Selected != "A" {
		t.Errorf("空 want 不應改動，got %q", sel.Selected)
	}
	syncSelectByCode(sel, []string{"a", "b"}, "unknown")
	if sel.Selected != "A" {
		t.Errorf("未知代碼不應改動，got %q", sel.Selected)
	}
	syncSelectByCode(sel, []string{"a", "b"}, "b")
	if sel.Selected != "B" {
		t.Errorf("應同步為 B，got %q", sel.Selected)
	}
	syncSelectByCode(nil, nil, "b") // 不可 panic
	syncSelectByCode(widget.NewSelect(nil, nil), []string{"a"}, "a")
}

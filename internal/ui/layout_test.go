package ui

import (
	"math"
	"testing"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/test"
	"fyne.io/fyne/v2/widget"

	"github.com/kagurazakayashi/gf-build-all/internal/project"
)

// absOffset 遞迴求 target 相對 root 左上角的絕對位移（測試用的座標斷言）。
//
// 一般容器（*fyne.Container）走 Objects；自訂控件（minSizeBox、tapBox 等）
// 走 WidgetRenderer.Objects()。兩者的 Position 都是相對父層座標，逐層相加
// 即得絕對座標。
func absOffset(root, target fyne.CanvasObject) (fyne.Position, bool) {
	if root == nil || target == nil {
		return fyne.Position{}, false
	}
	if root == target {
		return fyne.NewPos(0, 0), true
	}
	switch obj := root.(type) {
	case *fyne.Container:
		for _, child := range obj.Objects {
			if offset, ok := absOffset(child, target); ok {
				return child.Position().Add(offset), true
			}
		}
	case fyne.Widget:
		renderer := test.WidgetRenderer(obj)
		if renderer == nil {
			return fyne.Position{}, false
		}
		for _, child := range renderer.Objects() {
			if offset, ok := absOffset(child, target); ok {
				return child.Position().Add(offset), true
			}
		}
	}
	return fyne.Position{}, false
}

// verticalCenter 回傳 target 在 root 版面中的垂直中心絕對座標。
func verticalCenter(t *testing.T, root, target fyne.CanvasObject) float32 {
	t.Helper()
	offset, ok := absOffset(root, target)
	if !ok {
		t.Fatalf("在 %T 版面中找不到目標 %T", root, target)
	}
	return offset.Y + target.Size().Height/2
}

// labelTextCenterY 回傳 Label 實際文字（而非被拉高後的控件）的垂直中心。
//
// widget.Label 的 RichText 從控件頂端開始繪製，文字高度等於其 MinSize 高度；
// 若 Label 被 HBox 拉高（未包 Center），控件中心與文字中心會出現落差，因此
// 對齊斷言必須以「文字中心」為準，才能抓到使用者回報的偏高問題。
func labelTextCenterY(t *testing.T, root fyne.CanvasObject, label *widget.Label) float32 {
	t.Helper()
	offset, ok := absOffset(root, label)
	if !ok {
		t.Fatalf("在 %T 版面中找不到目標 Label", root)
	}
	return offset.Y + label.MinSize().Height/2
}

// assertCenterWithin 斷言兩個垂直中心相差不超過 1dp（容許 Fyne 像素取整）。
func assertCenterWithin(t *testing.T, name string, got, want float32) {
	t.Helper()
	if diff := math.Abs(float64(got - want)); diff > 1 {
		t.Errorf("%s 垂直中心 = %.2f，與同排控件 %.2f 相差 %.2f dp（上限 1dp）", name, got, want, diff)
	}
}

// TestTopBarVerticalAlignment 頂部欄「選擇項目按鈕 / 專案名 / 應用名 / 最近
// 專案 / 狀態徽章」必須在同一條垂直中線上（使用者回報 backend 專案名偏高）。
func TestTopBarVerticalAlignment(t *testing.T) {
	host := &fakeHost{}
	host.snap.Project = &project.Project{Root: "P:\\demo", Name: "backend"}
	_, tb := newTopBarForTest(t, host)
	tb.applySnapshot(host.snap)
	// 模擬 1280 寬主視窗配置頂部欄（56dp）。
	tb.object.Resize(fyne.NewSize(1280, TopBarHeight))

	// 「選擇項目」按鈕是列內基準：Button 的文字在按鈕高度內垂直置中。
	ref := verticalCenter(t, tb.object, tb.project)
	assertCenterWithin(t, "專案名", labelTextCenterY(t, tb.object, tb.name), ref)
	assertCenterWithin(t, "應用名", labelTextCenterY(t, tb.object, tb.appName), ref)
	assertCenterWithin(t, "最近專案按鈕", verticalCenter(t, tb.object, tb.recent), ref)
	assertCenterWithin(t, "狀態徽章", verticalCenter(t, tb.object, tb.badge), ref)
}

// TestStatusBarVerticalAlignment 狀態列的專案路徑、工具鏈、任務數、版本文字
// 與右側複製按鈕必須垂直對齊（28dp 狀態列內行高 28dp > 文字高度）。
func TestStatusBarVerticalAlignment(t *testing.T) {
	host := &fakeHost{}
	host.snap.Project = &project.Project{Root: "P:\\demo", Name: "demo"}
	u, _ := newTopBarForTest(t, host)
	u.refresh() // 讓後續建立的狀態列以快照初始化（含專案路徑與複製按鈕）
	st := newStatusBar(u)
	// 刻意配置高於文字最小高度的列高（實際列高＝內容 MinSize，≥28dp），
	// 才能驗證 HBox 拉滿高度後 Label 是否仍與按鈕同中線。
	st.object.Resize(fyne.NewSize(1280, 48))

	ref := verticalCenter(t, st.object, st.copyBtn)
	cases := []struct {
		name  string
		label *widget.Label
	}{
		{"專案路徑", st.path},
		{"工具鏈", st.tools},
		{"任務數", st.jobs},
		{"版本", st.version},
	}
	for _, cse := range cases {
		assertCenterWithin(t, cse.name, labelTextCenterY(t, st.object, cse.label), ref)
	}
}

// TestNavItemVerticalAlignment 導覽項 40dp 列高內，文字與圖示應垂直置中。
func TestNavItemVerticalAlignment(t *testing.T) {
	host := &fakeHost{}
	u, _ := newTopBarForTest(t, host)
	item := newNavItem(u, "操作面板", nil, 0)
	item.object.Resize(fyne.NewSize(NavWidth, NavItemHeight))

	want := item.object.Size().Height / 2
	got := labelTextCenterY(t, item.object, item.label)
	assertCenterWithin(t, "導覽文字", got, want)
	assertCenterWithin(t, "導覽圖示", verticalCenter(t, item.object, item.icon), want)
}

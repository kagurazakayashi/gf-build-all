package ui

import (
	"testing"
	"time"

	"github.com/kagurazakayashi/gf-build-all/internal/app"
	"github.com/kagurazakayashi/gf-build-all/internal/build"
)

// 服務型 Job 的 Kind 字面值。
//
// 對應 internal/app/jobmanager.go 的未匯出常數（backend-run / backend-debug /
// frontend-debug）；其 Transient() 映射由 internal/app/model_test.go 鎖定。
const (
	testKindBackendRun    build.Kind = "backend-run"
	testKindBackendDebug  build.Kind = "backend-debug"
	testKindFrontendDebug build.Kind = "frontend-debug"
)

// newBusyBarForTest 以 Fyne 測試 app 建立可測的忙碌提示條。
//
// 共用 topbar_test.go 的 fakeHost + newTopBarForTest（同一測試 app 與 UI 外殼
// 依賴），不開真實視窗。
func newBusyBarForTest(t *testing.T, host AppHost) (*UI, *busyBar) {
	t.Helper()
	u, _ := newTopBarForTest(t, host)
	return u, newBusyBar(u)
}

// assertBusyHidden 檢查提示條為隱藏狀態。
func assertBusyHidden(t *testing.T, bar *busyBar) {
	t.Helper()
	if bar.visible || bar.object.Visible() {
		t.Fatalf("忙碌提示條應隱藏，得到 visible=%v objectVisible=%v",
			bar.visible, bar.object.Visible())
	}
}

// assertBusyShown 檢查提示條為顯示狀態。
func assertBusyShown(t *testing.T, bar *busyBar) {
	t.Helper()
	if !bar.visible || !bar.object.Visible() {
		t.Fatalf("忙碌提示條應顯示，得到 visible=%v objectVisible=%v",
			bar.visible, bar.object.Visible())
	}
}

// TestBusyBarHiddenWithoutTasks 無任務時不顯示。
func TestBusyBarHiddenWithoutTasks(t *testing.T) {
	host := &fakeHost{}
	_, bar := newBusyBarForTest(t, host)

	if changed := bar.applySnapshot(app.Snapshot{}); changed {
		t.Error("無任務時不應回報可見性改變")
	}
	assertBusyHidden(t, bar)
}

// TestBusyBarPreparing 只有 BuildBusy（尚無執行中 Job）時顯示準備中文案。
func TestBusyBarPreparing(t *testing.T) {
	host := &fakeHost{}
	u, bar := newBusyBarForTest(t, host)

	if changed := bar.applySnapshot(app.Snapshot{BuildBusy: true}); !changed {
		t.Error("顯示提示條時應回報可見性改變")
	}
	assertBusyShown(t, bar)
	if want := u.tr("busy.preparing"); bar.label.Text != want {
		t.Errorf("準備中文案 = %q，want %q", bar.label.Text, want)
	}
}

// TestBusyBarSingleRunningJob 單一執行中 Job：顯示標題與 mm:ss elapsed。
func TestBusyBarSingleRunningJob(t *testing.T) {
	host := &fakeHost{}
	u, bar := newBusyBarForTest(t, host)

	snap := app.Snapshot{Jobs: []app.JobInfo{{
		Title:     "後端快速建置",
		Kind:      build.KindBackendQuick,
		State:     app.JobRunning,
		StartedAt: time.Now().Add(-65 * time.Second),
	}}}
	bar.applySnapshot(snap)
	assertBusyShown(t, bar)

	want := u.tr("busy.waiting", "task", "後端快速建置", "elapsed", "01:05")
	if bar.label.Text != want {
		t.Errorf("單任務文案 = %q，want %q", bar.label.Text, want)
	}

	// 500ms loop 的 refresh 以最近快照重算 elapsed（任務變久一分鐘）。
	host.snap = app.Snapshot{Jobs: []app.JobInfo{{
		Title:     "後端快速建置",
		Kind:      build.KindBackendQuick,
		State:     app.JobRunning,
		StartedAt: time.Now().Add(-125 * time.Second),
	}}}
	u.refresh()
	if changed := bar.refresh(); changed {
		t.Error("elapsed 更新不應回報可見性改變")
	}
	want = u.tr("busy.waiting", "task", "後端快速建置", "elapsed", "02:05")
	if bar.label.Text != want {
		t.Errorf("刷新後文案 = %q，want %q", bar.label.Text, want)
	}
}

// TestBusyBarMultipleRunningJobs 多個執行中 Job：文案含數量與代表任務標題。
func TestBusyBarMultipleRunningJobs(t *testing.T) {
	host := &fakeHost{}
	u, bar := newBusyBarForTest(t, host)

	snap := app.Snapshot{Jobs: []app.JobInfo{
		{
			Title:     "任務A",
			Kind:      build.KindBackendQuick,
			State:     app.JobRunning,
			StartedAt: time.Now().Add(-95 * time.Second),
		},
		{
			Title:     "任務B",
			Kind:      build.KindFrontend,
			State:     app.JobStopping, // stopping 也視為執行中
			StartedAt: time.Now().Add(-200 * time.Second),
		},
	}}
	bar.applySnapshot(snap)
	assertBusyShown(t, bar)

	want := u.tr("busy.waitingMultiple", "task", "任務A", "count", 2, "elapsed", "01:35")
	if bar.label.Text != want {
		t.Errorf("多任務文案 = %q，want %q", bar.label.Text, want)
	}
}

// TestBusyBarHidesAfterJobDone Job 結束後收起提示條。
func TestBusyBarHidesAfterJobDone(t *testing.T) {
	host := &fakeHost{}
	host.snap = app.Snapshot{Jobs: []app.JobInfo{{
		Title:     "後端快速建置",
		Kind:      build.KindBackendQuick,
		State:     app.JobRunning,
		StartedAt: time.Now().Add(-10 * time.Second),
	}}}
	u, bar := newBusyBarForTest(t, host)
	u.refresh()

	if changed := bar.refresh(); !changed {
		t.Fatal("有執行中 Job 時應顯示並回報可見性改變")
	}
	assertBusyShown(t, bar)

	host.snap = app.Snapshot{Jobs: []app.JobInfo{{
		Title: "後端快速建置",
		Kind:  build.KindBackendQuick,
		State: app.JobDone,
	}}}
	u.refresh()
	if changed := bar.refresh(); !changed {
		t.Error("Job 結束時應隱藏並回報可見性改變")
	}
	assertBusyHidden(t, bar)
}

// TestBusyBarIgnoresServiceJobs 只有常駐服務型任務時不顯示忙碌提示條，
// 視窗標題也不加「（執行中）」後綴。
func TestBusyBarIgnoresServiceJobs(t *testing.T) {
	kinds := []struct {
		name string
		kind build.Kind
	}{
		{"後端服務", testKindBackendRun},
		{"後端除錯", testKindBackendDebug},
		{"前端除錯", testKindFrontendDebug},
	}
	for _, cse := range kinds {
		t.Run(cse.name, func(t *testing.T) {
			host := &fakeHost{}
			u, bar := newBusyBarForTest(t, host)

			snap := app.Snapshot{Jobs: []app.JobInfo{{
				Title:     cse.name,
				Kind:      cse.kind,
				State:     app.JobRunning,
				StartedAt: time.Now().Add(-time.Hour),
			}}}
			if changed := bar.applySnapshot(snap); changed {
				t.Error("只有常駐任務時不應顯示忙碌提示條")
			}
			assertBusyHidden(t, bar)

			host.snap = snap
			u.refresh()
			if got, want := u.windowTitle(), u.tr("app.windowTitle.noProject"); got != want {
				t.Errorf("只有常駐任務時視窗標題 = %q，want %q", got, want)
			}
		})
	}
}

// TestBusyBarCountsOnlyTransientJobs 一次性任務與常駐任務同時執行時，
// 忙碌提示條顯示且數量只計一次性任務（常駐任務不列入 count 與代表標題）。
func TestBusyBarCountsOnlyTransientJobs(t *testing.T) {
	host := &fakeHost{}
	u, bar := newBusyBarForTest(t, host)

	snap := app.Snapshot{Jobs: []app.JobInfo{
		{
			Title:     "後端除錯",
			Kind:      testKindBackendDebug,
			State:     app.JobRunning,
			StartedAt: time.Now().Add(-time.Hour),
		},
		{
			Title:     "後端快速建置",
			Kind:      build.KindBackendQuick,
			State:     app.JobRunning,
			StartedAt: time.Now().Add(-65 * time.Second),
		},
		{
			Title:     "前端除錯",
			Kind:      testKindFrontendDebug,
			State:     app.JobRunning,
			StartedAt: time.Now().Add(-time.Hour),
		},
	}}
	bar.applySnapshot(snap)
	assertBusyShown(t, bar)

	// 只有 1 個一次性任務 → 使用單任務文案（不是「等 3 個任務」）。
	want := u.tr("busy.waiting", "task", "後端快速建置", "elapsed", "01:05")
	if bar.label.Text != want {
		t.Errorf("混合任務文案 = %q，want %q", bar.label.Text, want)
	}

	// 再加一個一次性任務後才變多任務文案（count=2）。
	snap.Jobs = append(snap.Jobs, app.JobInfo{
		Title:     "前端 Web 建置",
		Kind:      build.KindFrontend,
		State:     app.JobRunning,
		StartedAt: time.Now().Add(-30 * time.Second),
	})
	bar.applySnapshot(snap)
	assertBusyShown(t, bar)
	want = u.tr("busy.waitingMultiple", "task", "後端快速建置", "count", 2, "elapsed", "01:05")
	if bar.label.Text != want {
		t.Errorf("混合多任務文案 = %q，want %q", bar.label.Text, want)
	}
}

// TestServiceJobsStayVisibleInStatusCounters 校準口徑：忙碌提示條忽略常駐任務，
// 但頂欄徽章與狀態列的「N 項執行中」仍須計入常駐任務（服務狀態需可見）。
func TestServiceJobsStayVisibleInStatusCounters(t *testing.T) {
	host := &fakeHost{}
	host.snap = app.Snapshot{Jobs: []app.JobInfo{{
		Title: "後端除錯",
		Kind:  testKindBackendDebug,
		State: app.JobRunning,
	}}}
	u, tb := newTopBarForTest(t, host)
	u.refresh()
	tb.applySnapshot(host.snap)

	want := u.tr("status.runningCount", "count", 1)
	if tb.badge.Text() != want {
		t.Errorf("頂欄徽章 = %q，want %q（常駐任務仍應計入運行數）", tb.badge.Text(), want)
	}
	st := newStatusBar(u)
	if st.jobs.Text != want {
		t.Errorf("狀態列任務數 = %q，want %q（常駐任務仍應計入運行數）", st.jobs.Text, want)
	}
}

// TestShellBusyBarIntegration shell.applySnapshot 驅動忙碌提示條顯示/隱藏。
//
// 只有完整外殼才能驗證「任務事件 → refresh → applySnapshot → busyBar」的接線；
// 這裡以最小外殼（無頁面）搭配測試 app 驗證可見性切換。
func TestShellBusyBarIntegration(t *testing.T) {
	host := &fakeHost{}
	u, _ := newTopBarForTest(t, host)
	sh := newShell(u)
	u.shell = sh

	sh.applySnapshot(app.Snapshot{})
	if sh.busy.object.Visible() {
		t.Fatal("無任務時外殼不應顯示忙碌提示條")
	}

	sh.applySnapshot(app.Snapshot{Jobs: []app.JobInfo{{
		Title:     "後端快速建置",
		Kind:      build.KindBackendQuick,
		State:     app.JobRunning,
		StartedAt: time.Now(),
	}}})
	if !sh.busy.object.Visible() {
		t.Fatal("有執行中 Job 時外殼應顯示忙碌提示條")
	}

	sh.applySnapshot(app.Snapshot{})
	if sh.busy.object.Visible() {
		t.Fatal("Job 結束後外殼應隱藏忙碌提示條")
	}
}

// TestWindowTitleBusySuffix 有任務時視窗標題追加「執行中」後綴，結束後恢復。
func TestWindowTitleBusySuffix(t *testing.T) {
	host := &fakeHost{}
	u, _ := newBusyBarForTest(t, host)

	if got, want := u.windowTitle(), u.tr("app.windowTitle.noProject"); got != want {
		t.Errorf("無任務時視窗標題 = %q，want %q", got, want)
	}

	host.snap = app.Snapshot{Jobs: []app.JobInfo{{
		Title: "後端快速建置",
		Kind:  build.KindBackendQuick,
		State: app.JobRunning,
	}}}
	u.refresh()
	wantBusy := u.tr("app.windowTitle.busy", "title", u.tr("app.windowTitle.noProject"))
	if got := u.windowTitle(); got != wantBusy {
		t.Errorf("忙碌時視窗標題 = %q，want %q", got, wantBusy)
	}

	host.snap = app.Snapshot{}
	u.refresh()
	if got, want := u.windowTitle(), u.tr("app.windowTitle.noProject"); got != want {
		t.Errorf("結束後視窗標題 = %q，want %q", got, want)
	}
}

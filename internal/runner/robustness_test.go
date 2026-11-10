package runner

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// TestSendStatusEventClosedChannel 驗證對已關閉通道發送/重複關閉都不會 panic（T31 修復）。
func TestSendStatusEventClosedChannel(t *testing.T) {
	sub := newStatusChannel()
	sub.close()
	// 不得 panic（send 內部檢查 closed）。
	sendStatusEvent(sub, Event{Type: EventStarted})
	closeStatusEventChannel(sub) // 重複關閉亦不得 panic
	if _, open := <-sub.ch; open {
		t.Fatal("已關閉通道不應再有資料")
	}
}

// TestSendStatusEventConcurrentClose 以多 goroutine 併發發送與關閉做壓力測試。
//
// statusChannel 以互斥鎖保證 send/close 不併發，因此 -race 下不得報 data race
// （這正是 T31 修復的核心：單純 recover 不足以通過 race detector）。
func TestSendStatusEventConcurrentClose(t *testing.T) {
	for i := 0; i < 200; i++ {
		sub := newStatusChannel()
		stop := make(chan struct{})
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
					sendStatusEvent(sub, Event{Type: EventLog})
				}
			}
		}()
		go func() {
			defer wg.Done()
			closeStatusEventChannel(sub)
			close(stop)
		}()
		wg.Wait()
	}
}

// TestEventsUnsubscribeConcurrentWithStop 驗證 Events 訂閱/取消與終態廣播並發時不會
// 出現 send-on-closed-channel panic（T31 迴歸測試）。
func TestEventsUnsubscribeConcurrentWithStop(t *testing.T) {
	manager := newTestManager(t, Options{})
	spec := helperSpec(t, "sleep", KindService)
	if _, err := manager.Start(spec); err != nil {
		t.Fatalf("Start: %v", err)
	}
	waitRunning(t, manager, spec.ID)

	stop := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				ch, unsubscribe := manager.Events(spec.ID)
				select {
				case <-ch:
				default:
				}
				unsubscribe()
				unsubscribe() // 冪等
			}
		}()
	}
	// 同時進行 Subscribe/Unsubscribe 循環，覆蓋 app 層的事件聚合路徑。
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				unsubscribe := manager.Subscribe(func(Event) {})
				unsubscribe()
				unsubscribe()
			}
		}()
	}

	time.Sleep(50 * time.Millisecond)
	if err := manager.Stop(spec.ID, true); err != nil {
		t.Fatalf("Stop(force): %v", err)
	}
	close(stop)
	wg.Wait()
}

// TestCloseConcurrentWithEventSends 驗證 Manager.Close 與事件發送/訂閱並發安全。
func TestCloseConcurrentWithEventSends(t *testing.T) {
	manager := NewManager(Options{LogDir: testTempDir(t, "logs"), DefaultGrace: 300 * time.Millisecond})
	ids := make([]string, 0, 3)
	for i := 0; i < 3; i++ {
		spec := helperSpec(t, "sleep", KindService)
		spec.ID = "close-race-" + itoa(i)
		if _, err := manager.Start(spec); err != nil {
			t.Fatalf("Start(%d): %v", i, err)
		}
		ids = append(ids, spec.ID)
	}
	for _, id := range ids {
		waitRunning(t, manager, id)
	}

	stop := make(chan struct{})
	var wg sync.WaitGroup
	for _, id := range ids {
		wg.Add(1)
		go func(entryID string) {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				ch, unsubscribe := manager.Events(entryID)
				select {
				case <-ch:
				default:
				}
				unsubscribe()
			}
		}(id)
	}
	time.Sleep(50 * time.Millisecond)
	if err := manager.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	close(stop)
	wg.Wait()

	if infos := manager.List(); len(infos) != 0 {
		t.Fatalf("Close 後 entries 應被清理，List 得到 %d 條：%+v", len(infos), infos)
	}
}

// TestStopForceEscalatesWhenFirstKillIgnored 驗證 Stop(force=true) 首次強殺無效時，
// 會在 forceEscalateDelay 後升級為整樹強殺，且在 Info.ErrKind 區分（T31）。
func TestStopForceEscalatesWhenFirstKillIgnored(t *testing.T) {
	oldDelay := escalateDelay()
	setForceEscalateDelayForTest(150 * time.Millisecond)
	defer setForceEscalateDelayForTest(oldDelay)

	var ignored atomic.Int32
	setKillTreeHookForTest(func(e *entry, force bool) bool {
		if force {
			ignored.Add(1)
			return true // 吞掉首次強殺，模擬「殺不死」讓流程必須升級
		}
		return false
	})
	defer setKillTreeHookForTest(nil)

	manager := newTestManager(t, Options{})
	spec := helperSpec(t, "sleep", KindService)
	if _, err := manager.Start(spec); err != nil {
		t.Fatalf("Start: %v", err)
	}
	waitRunning(t, manager, spec.ID)

	started := time.Now()
	if err := manager.Stop(spec.ID, true); err != nil {
		t.Fatalf("Stop(force) 應在升級後成功，得到：%v", err)
	}
	if elapsed := time.Since(started); elapsed > 10*time.Second {
		t.Fatalf("Stop 耗時過長：%v", elapsed)
	}
	if ignored.Load() == 0 {
		t.Fatal("測試注入的首殺攔截未被呼叫")
	}

	info, ok := manager.Info(spec.ID)
	if !ok {
		t.Fatal("Info 找不到項目")
	}
	if !info.State.Terminal() {
		t.Fatalf("升級強殺後應為終態：%+v", info)
	}
	if info.ErrKind != ErrKindEscalated {
		t.Fatalf("Info.ErrKind = %q，期望 %q（升級強殺）", info.ErrKind, ErrKindEscalated)
	}
}

// TestFinishedEntryRetention 驗證已完成條目只保留最近 N 條，List 語義不變（T31）。
func TestFinishedEntryRetention(t *testing.T) {
	const limit = 3
	manager := newTestManager(t, Options{MaxFinishedEntries: limit})

	ids := make([]string, 0, 6)
	for i := 0; i < 6; i++ {
		spec := helperSpec(t, "echo", KindOneShot)
		spec.ID = fmt.Sprintf("retain-%d", i)
		if _, err := manager.Start(spec); err != nil {
			t.Fatalf("Start(%d): %v", i, err)
		}
		waitInfo(t, manager, spec.ID, 15*time.Second)
		ids = append(ids, spec.ID)
	}

	infos := manager.List()
	if len(infos) != limit {
		t.Fatalf("List 長度 = %d，期望保留上限 %d（%+v）", len(infos), limit, infos)
	}
	retained := make(map[string]bool, len(infos))
	for _, info := range infos {
		retained[info.ID] = true
	}
	for _, oldID := range ids[:len(ids)-limit] {
		if retained[oldID] {
			t.Fatalf("最舊條目 %s 不應被保留", oldID)
		}
		if _, ok := manager.Info(oldID); ok {
			t.Fatalf("已裁剪條目 %s 的 Info 仍存在", oldID)
		}
	}
	for _, newID := range ids[len(ids)-limit:] {
		if !retained[newID] {
			t.Fatalf("最近條目 %s 應被保留", newID)
		}
	}
	// 保留的條目仍可讀取日誌（List 語義不變的一部分）。
	if page := manager.Logs(ids[len(ids)-1], 0, 0); page.TailSeq == 0 {
		t.Fatalf("保留條目應仍可讀取日誌：%+v", page)
	}
}

// TestRunningEntryNeverPruned 驗證執行中的條目不受歷史裁剪影響。
func TestRunningEntryNeverPruned(t *testing.T) {
	manager := newTestManager(t, Options{MaxFinishedEntries: 1})

	for i := 0; i < 2; i++ {
		spec := helperSpec(t, "echo", KindOneShot)
		spec.ID = fmt.Sprintf("prune-echo-%d", i)
		if _, err := manager.Start(spec); err != nil {
			t.Fatalf("Start(echo %d): %v", i, err)
		}
		waitInfo(t, manager, spec.ID, 15*time.Second)
	}

	runningSpec := helperSpec(t, "sleep", KindService)
	runningSpec.ID = "prune-running"
	if _, err := manager.Start(runningSpec); err != nil {
		t.Fatalf("Start(sleep): %v", err)
	}
	waitRunning(t, manager, runningSpec.ID)

	infos := manager.List()
	foundRunning := false
	for _, info := range infos {
		if info.ID == runningSpec.ID && info.State == StateRunning {
			foundRunning = true
		}
	}
	if !foundRunning {
		t.Fatalf("執行中條目不應被裁剪：%+v", infos)
	}
	// 執行中 + 1 條已完成 = 2 條。
	if len(infos) != 2 {
		t.Fatalf("List 長度 = %d，期望 2（執行中 + 1 已完成）：%+v", len(infos), infos)
	}
}

// waitRunning 等待項目進入 running 狀態（測試輔助）。
func waitRunning(t *testing.T, manager *Manager, id string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		if info, ok := manager.Info(id); ok && info.State == StateRunning {
			return
		}
		if time.Now().After(deadline) {
			info, _ := manager.Info(id)
			t.Fatalf("項目 %s 未進入 running：%+v", id, info)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

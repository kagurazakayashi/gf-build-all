package app

import (
	"sync"
	"sync/atomic"

	"github.com/kagurazakayashi/gf-build-all/internal/env"
	"github.com/kagurazakayashi/gf-build-all/internal/project"
	"github.com/kagurazakayashi/gf-build-all/internal/runner"
)

// EventType 是 Bus 推送的事件種類（與 docs/architecture.md §2.9.2 一致）。
type EventType string

// 事件種類列舉。
const (
	// EvJobStarted 表示 Job 已開始。
	EvJobStarted EventType = "job-started"
	// EvJobStep 表示 Job 的步驟狀態變化。
	EvJobStep EventType = "job-step"
	// EvJobLine 表示有新的日誌行（僅供「有新輸出」指示，UI 實際用 JobLogs 輪詢）。
	EvJobLine EventType = "job-line"
	// EvJobURL 表示從行程輸出擷取到本機 URL。
	EvJobURL EventType = "job-url"
	// EvJobDone 表示 Job 已進入終態。
	EvJobDone EventType = "job-done"
	// EvProject 表示目前專案變更（開啟/重新探測/清除）。
	EvProject EventType = "project"
	// EvTools 表示工具鏈探測結果更新。
	EvTools EventType = "tools"
	// EvPrefs 表示語言/主題/限制等偏好變更。
	EvPrefs EventType = "prefs"
	// EvHealth 表示啟動自檢問題清單變更。
	EvHealth EventType = "health"
	// EvService 表示常駐服務（後端/除錯）狀態變化。
	EvService EventType = "service"
)

// Event 是 Bus 推送的事件載荷；不同 Type 只填寫相關欄位。
type Event struct {
	// Type 是事件種類。
	Type EventType
	// Job 是 Job 相關事件（開始/步驟/完成）的狀態快照。
	Job *JobInfo
	// Line 是日誌行（EvJobLine 使用）。
	Line *JobLine
	// Project 是專案變更事件的結果（EvProject）。
	Project *project.Project
	// Tools 是工具鏈探測結果（EvTools）。
	Tools *env.Tools
	// Service 是目前常駐服務的狀態快照（EvService）。
	Service *runner.Info
	// Problem 是自檢問題（EvHealth）。
	Problem *Problem
	// Raw 是可選的原始附加資料。
	Raw any
}

// Bus 是應用層事件匯流排：所有訂閱者在獨立 dispatch goroutine 中被串行呼叫，
// 保證事件順序；單一訂閱者 panic 會被 recover，不會拖垮其他訂閱者或發布者。
//
// 設計依據 docs/architecture.md §2.9.2：回呼內只允許「更新本地快照 +
// fyne.Do 刷新」，不得阻塞；逐行日誌不經本匯流排，避免事件洪水。
type Bus struct {
	mu     sync.RWMutex
	subs   map[int]func(Event)
	nextID int

	events    chan Event
	done      chan struct{}
	closeOnce sync.Once
	wg        sync.WaitGroup
	dropped   atomic.Uint64
}

// busBufferSize 是事件佇列容量。事件量很低（只有狀態變化，不含逐行日誌），
// 一般不會排滿；排滿時丟棄最舊事件並累計 dropped。
const busBufferSize = 512

// newBus 建立並啟動事件匯流排。
func newBus() *Bus {
	b := &Bus{
		subs:   make(map[int]func(Event)),
		events: make(chan Event, busBufferSize),
		done:   make(chan struct{}),
	}
	b.wg.Add(1)
	go b.loop()
	return b
}

// loop 是唯一的分派 goroutine，依序呼叫所有訂閱者。
func (b *Bus) loop() {
	defer b.wg.Done()
	for {
		select {
		case ev := <-b.events:
			b.dispatch(ev)
		case <-b.done:
			// 關閉前排空剩餘事件，確保終態事件不遺失。
			for {
				select {
				case ev := <-b.events:
					b.dispatch(ev)
				default:
					return
				}
			}
		}
	}
}

// dispatch 依序呼叫所有訂閱者；每個回呼獨立 recover。
func (b *Bus) dispatch(ev Event) {
	b.mu.RLock()
	callbacks := make([]func(Event), 0, len(b.subs))
	for _, fn := range b.subs {
		callbacks = append(callbacks, fn)
	}
	b.mu.RUnlock()
	for _, fn := range callbacks {
		func() {
			defer func() { _ = recover() }()
			fn(ev)
		}()
	}
}

// Subscribe 註冊訂閱者，回傳幂等的取消函式。
func (b *Bus) Subscribe(fn func(Event)) (cancel func()) {
	if fn == nil {
		return func() {}
	}
	b.mu.Lock()
	id := b.nextID
	b.nextID++
	b.subs[id] = fn
	b.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			b.mu.Lock()
			delete(b.subs, id)
			b.mu.Unlock()
		})
	}
}

// Publish 非阻塞地發布事件；佇列已滿時丟棄最舊事件，優先保留較新狀態。
func (b *Bus) Publish(ev Event) {
	select {
	case <-b.done:
		return
	default:
	}
	select {
	case b.events <- ev:
	default:
		// 佇列已滿：丟棄最舊的一筆，為新事件騰出位置。
		select {
		case <-b.events:
			b.dropped.Add(1)
		default:
		}
		select {
		case b.events <- ev:
		default:
			b.dropped.Add(1)
		}
	}
}

// Dropped 回傳因佇列滿而丟棄的事件數（診斷用）。
func (b *Bus) Dropped() uint64 { return b.dropped.Load() }

// Close 關閉匯流排：等待分派 goroutine 退出；重複呼叫幂等。
func (b *Bus) Close() {
	b.closeOnce.Do(func() {
		close(b.done)
		b.wg.Wait()
	})
}

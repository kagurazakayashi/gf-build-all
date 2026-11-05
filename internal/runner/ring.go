package runner

import "time"

// ringBuffer 是單一執行項目的日誌環形緩衝。
//
// 設計重點：
//   - 固定容量，滿了之後覆蓋最舊的一行，並累計 dropped；
//   - Seq 由 ring 配發，從 1 開始單調遞增且永不重用，stdout/stderr/system 共用；
//   - HeadSeq/TailSeq 讓 UI 判斷「視圖落後多少」與「是否已被裁剪」；
//   - 所有方法都由呼叫端的鎖保護（entry.mu），本型別本身不加鎖。
type ringBuffer struct {
	buf     []LogLine
	head    int    // 最舊一行在 buf 中的索引
	count   int    // 目前行數
	seq     uint64 // 最後配發的 Seq
	dropped uint64 // 因容量不足被丟棄的累計行數
}

// newRingBuffer 建立指定容量的環形緩衝；容量小於 1 時視為 1。
func newRingBuffer(capacity int) *ringBuffer {
	if capacity < 1 {
		capacity = 1
	}
	return &ringBuffer{buf: make([]LogLine, capacity)}
}

// append 配發 Seq 並寫入一行，回傳帶 Seq 的完整 LogLine。
// 當緩衝已滿時覆蓋最舊一行並增加 dropped 計數。
func (r *ringBuffer) append(stream StreamKind, at time.Time, text string) LogLine {
	r.seq++
	line := LogLine{Seq: r.seq, Stream: stream, Time: at, Text: text}
	if r.count < len(r.buf) {
		idx := (r.head + r.count) % len(r.buf)
		r.buf[idx] = line
		r.count++
		return line
	}
	// 已滿：覆蓋最舊一行，head 前進。
	r.buf[r.head] = line
	r.head = (r.head + 1) % len(r.buf)
	r.dropped++
	return line
}

// capacity 回傳緩衝容量。
func (r *ringBuffer) capacity() int { return len(r.buf) }

// len 回傳目前行數。
func (r *ringBuffer) length() int { return r.count }

// headSeq 回傳目前最舊一行的 Seq；空緩衝回傳 0。
func (r *ringBuffer) headSeq() uint64 {
	if r.count == 0 {
		return 0
	}
	return r.buf[r.head].Seq
}

// tailSeq 回傳目前最新一行的 Seq；空緩衝回傳 0。
func (r *ringBuffer) tailSeq() uint64 {
	if r.count == 0 {
		return 0
	}
	idx := (r.head + r.count - 1) % len(r.buf)
	return r.buf[idx].Seq
}

// since 回傳 Seq 大於 sinceSeq 的最多 max 行（max<=0 表示全部）。
func (r *ringBuffer) since(sinceSeq uint64, max int) []LogLine {
	if r.count == 0 {
		return nil
	}
	out := make([]LogLine, 0, r.count)
	for i := 0; i < r.count; i++ {
		line := r.buf[(r.head+i)%len(r.buf)]
		if line.Seq <= sinceSeq {
			continue
		}
		out = append(out, line)
		if max > 0 && len(out) >= max {
			break
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// page 回傳 since 的增量行，並附上目前 HeadSeq/TailSeq/Dropped 快照。
func (r *ringBuffer) page(sinceSeq uint64, max int) LogPage {
	return LogPage{
		Lines:   r.since(sinceSeq, max),
		HeadSeq: r.headSeq(),
		TailSeq: r.tailSeq(),
		Dropped: r.dropped,
	}
}

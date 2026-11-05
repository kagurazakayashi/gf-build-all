package runner

import (
	"strings"
	"time"
	"unicode/utf8"
)

// partialLineFlush 是「半行」閒置多久後強制當作一行輸出的時間。
//
// 目的：某些工具（進度條、互動提示）輸出沒有換行，若一直等到 EOF 才顯示，
// UI 會看起來像卡住；因此閒置超過此時間就把目前緩衝當作一行輸出。
const partialLineFlush = 250 * time.Millisecond

// lineBuffer 負責把位元組串流切成「行」，並在單行超過上限時截斷。
//
// 切行規則：以 '\n' 為界；行尾的 '\r'（Windows CRLF）會移除。
// 超長處理：保留前 max 位元組，其餘計入 truncated，輸出時附加
// "…[truncated N bytes]" 標記（N 為被丟棄的位元組數）。
type lineBuffer struct {
	max       int
	buf       []byte
	truncated int
}

// feed 餵入一段位元組，回傳其中已完整（以 '\n' 結尾）的行。
func (b *lineBuffer) feed(chunk []byte) [][]byte {
	var lines [][]byte
	for _, c := range chunk {
		if c == '\n' {
			lines = append(lines, b.takeComplete())
			continue
		}
		if len(b.buf) < b.max {
			b.buf = append(b.buf, c)
		} else {
			b.truncated++
		}
	}
	return lines
}

// takeComplete 取出目前緩衝作為一行（含截斷標記），並清空緩衝。
func (b *lineBuffer) takeComplete() []byte {
	line := b.buf
	if n := len(line); n > 0 && line[n-1] == '\r' {
		line = line[:n-1]
	}
	out := make([]byte, 0, len(line)+32)
	out = append(out, line...)
	if b.truncated > 0 {
		out = append(out, []byte("…[truncated "+itoa(b.truncated)+" bytes]")...)
	}
	b.buf = b.buf[:0]
	b.truncated = 0
	return out
}

// takePending 取出目前尚未換行的殘餘內容（供閒置刷新與 EOF 使用）。
// 回傳 ok=false 表示目前沒有殘餘內容。
func (b *lineBuffer) takePending() ([]byte, bool) {
	if len(b.buf) == 0 && b.truncated == 0 {
		return nil, false
	}
	return b.takeComplete(), true
}

// decodeLine 把一行原始位元組解碼成 UTF-8 字串，並回報是否解碼失敗。
//
// 解碼順序（見 docs/architecture.md §2.5.5）：
//  1. UTF-8 BOM → 去掉後以 UTF-8 解碼；
//  2. UTF-16LE/BE BOM → 以 UTF-16 解碼器轉 UTF-8；
//  3. utf8.Valid 成立 → 原樣返回；
//  4. 否則以 GB18030 解碼（涵蓋 GBK/GB2312/GB18030）；
//  5. 都失敗 → 以替換字元顯示並回報 failed=true。
//
// 另外把 NUL（0x00）可視化為 U+2400（SYMBOL FOR NULL），避免 UI 截斷。
func decodeLine(raw []byte) (text string, failed bool) {
	if len(raw) == 0 {
		return "", false
	}
	if len(raw) >= 3 && raw[0] == 0xEF && raw[1] == 0xBB && raw[2] == 0xBF {
		raw = raw[3:]
		if len(raw) == 0 {
			return "", false
		}
		text = string(raw)
		return replaceNUL(text), !utf8.Valid(raw)
	}
	if len(raw) >= 2 {
		if raw[0] == 0xFF && raw[1] == 0xFE {
			if s, ok := decodeUTF16(raw[2:], true); ok {
				return replaceNUL(s), false
			}
		}
		if raw[0] == 0xFE && raw[1] == 0xFF {
			if s, ok := decodeUTF16(raw[2:], false); ok {
				return replaceNUL(s), false
			}
		}
	}
	if utf8.Valid(raw) {
		return replaceNUL(string(raw)), false
	}
	if s, ok := decodeGB18030(raw); ok {
		return replaceNUL(s), false
	}
	return replaceNUL(strings.ToValidUTF8(string(raw), "\uFFFD")), true
}

// replaceNUL 把 NUL 位元組可視化為 U+2400。
func replaceNUL(text string) string {
	if !strings.ContainsRune(text, 0) {
		return text
	}
	return strings.ReplaceAll(text, "\x00", "\u2400")
}

// itoa 是簡單的非負整數轉字串（避免為此 import strconv 到熱路徑）。
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

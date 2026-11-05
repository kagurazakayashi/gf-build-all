package runner

import (
	"strings"

	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/unicode"
	"golang.org/x/text/transform"
)

// decodeGB18030 以 GB18030 解碼位元組（涵蓋 GBK/GB2312）。
//
// 回傳 ok=false 表示位元組不是合法的 GB18030 序列。
// 這是 Windows 中文主控台（cmd.exe、部分 MSYS2 工具）常見的輸出編碼。
//
// 注意：x/text 的解碼器對無法映射的位元組會替換成 U+FFFD 而不回傳 error，
// 因此以「輸出是否含 U+FFFD」作為失敗判定（GB18030 本身無法編碼 U+FFFD，
// 合法輸入不會解出此字元）。
func decodeGB18030(raw []byte) (string, bool) {
	if len(raw) == 0 {
		return "", true
	}
	decoded, _, err := transform.Bytes(simplifiedchinese.GB18030.NewDecoder(), raw)
	if err != nil {
		return "", false
	}
	text := string(decoded)
	if strings.ContainsRune(text, '\uFFFD') {
		return "", false
	}
	return text, true
}

// decodeUTF16 以 UTF-16 解碼位元組（不含 BOM，呼叫端已剝除）。
//
// littleEndian 為 true 表示 UTF-16LE。採用 ExpectBOM=false 的固定端序解碼器，
// 因為端序已由 BOM 判定。
func decodeUTF16(raw []byte, littleEndian bool) (string, bool) {
	if len(raw) == 0 {
		return "", true
	}
	if len(raw)%2 != 0 {
		return "", false
	}
	order := unicode.BigEndian
	if littleEndian {
		order = unicode.LittleEndian
	}
	decoder := unicode.UTF16(order, unicode.IgnoreBOM).NewDecoder()
	decoded, _, err := transform.Bytes(decoder, raw)
	if err != nil {
		return "", false
	}
	return string(decoded), true
}

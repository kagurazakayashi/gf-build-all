package runner

import (
	"regexp"
	"strings"
)

// localURLPattern 匹配本機位址的 URL（後端啟動時的 http://127.0.0.1:<port> 等）。
//
// 只匹配 loopback，避免把子進程輸出中的外部網址誤當成本機服務入口。
var localURLPattern = regexp.MustCompile(`https?://(?:127\.0\.0\.1|localhost|\[::1\])(?::[0-9]{1,5})?(?:/[^\s"'<>]*)?`)

// detectURL 從一行輸出中擷取第一個本機 URL。
//
// 回傳的 URL 會去掉結尾常見標點（`.,;:!?)]}>"'`），避免把句子標點併入網址。
// 沒有匹配時 ok=false。
func detectURL(text string) (url string, ok bool) {
	match := localURLPattern.FindString(text)
	if match == "" {
		return "", false
	}
	trimmed := strings.TrimRight(match, `.,;:!?)]}>"'`)
	if trimmed == "" {
		return "", false
	}
	return trimmed, true
}

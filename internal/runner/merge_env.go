package runner

import "strings"

// mergeEnv 把 add 合併到 base 環境變數清單，回傳新的清單。
//
// 規則（見 docs/architecture.md §2.5.4）：
//   - 保留 base 的原始順序；
//   - add 中出現的鍵若 base 已有，原位覆蓋（不產生重複項）；
//   - add 中新增的鍵追加到結尾；
//   - 非法項目（沒有 '=' 或鍵為空）被忽略；
//   - Windows 的環境變數鍵不區分大小寫，其他平台區分大小寫。
func mergeEnv(base, add []string) []string {
	if len(add) == 0 {
		return append([]string(nil), base...)
	}
	out := make([]string, 0, len(base)+len(add))
	out = append(out, base...)
	index := make(map[string]int, len(out))
	for i, entry := range out {
		if key, _, ok := splitEnv(entry); ok {
			index[envKeyFold(key)] = i
		}
	}
	for _, entry := range add {
		key, _, ok := splitEnv(entry)
		if !ok {
			continue
		}
		folded := envKeyFold(key)
		if i, exists := index[folded]; exists {
			out[i] = entry
			continue
		}
		index[folded] = len(out)
		out = append(out, entry)
	}
	return out
}

// splitEnv 把 "K=V" 拆成 key/value；key 不可為空。
func splitEnv(entry string) (key, value string, ok bool) {
	idx := strings.IndexByte(entry, '=')
	if idx <= 0 {
		return "", "", false
	}
	return entry[:idx], entry[idx+1:], true
}

// envKeyFold 依平台把環境變數鍵正規化，供合併與比對使用。
//
// Windows 的環境變數鍵不區分大小寫；其他平台維持原樣（區分大小寫）。
func envKeyFold(key string) string {
	if envCaseInsensitive {
		return strings.ToUpper(key)
	}
	return key
}

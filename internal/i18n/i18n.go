// Package i18n 提供 gf-build-all 的介面文案載入、語言正規化與訊息查詢。
//
// 四種語系的訊息以扁平 JSON 存放於 locales/ 目錄，建置時透過 go:embed
// 一併嵌入執行檔，啟動時由 New 一次性載入；之後 Bundle 為唯讀，可安全
// 供多個 goroutine 同時查詢（缺鍵警告的計數以互斥鎖保護）。
//
// 訊息鍵以 docs/ui-strings.md 為唯一來源，zh-Hans 語系檔由
// tools/i18n-extract 自動產生，請勿手工編輯：
//
//	go run ./tools/i18n-extract
//
// 佔位符採命名形式 {name}，由 T／TF 以字串替換方式填入；不使用 fmt 的
// %s 格式化，避免文案本身含百分比符號時出錯。T 可接收成對參數或單一
// map（map[string]any／map[string]string），TF 則是只收 map 的簡便形式。
// 連續兩個大括號（{{ 與 }}）代表字面大括號，不視為佔位符。
package i18n

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"sort"
	"strings"
	"sync"
)

// Lang 是介面語言代碼。
type Lang string

// 支援的四種介面語言。
const (
	ZhHans Lang = "zh-Hans" // 簡體中文（預設與翻譯基準）
	ZhHant Lang = "zh-Hant" // 繁體中文
	En     Lang = "en"      // 英文
	Ja     Lang = "ja"      // 日文
)

// languages 是固定順序的語言清單，供 Languages 與 New 使用。
var languages = []Lang{ZhHans, ZhHant, En, Ja}

// Languages 回傳支援的語言清單，順序固定為 zh-Hans、zh-Hant、en、ja。
func Languages() []Lang {
	out := make([]Lang, len(languages))
	copy(out, languages)
	return out
}

// String 回傳語言代碼字串。
func (l Lang) String() string { return string(l) }

// ParseLang 把各種語言標記正規化為四個支援的 Lang 之一。
//
// 規則：zh_CN / zh-CN / zh_SG 等簡體地區 → ZhHans；zh_TW / zh_HK / zh_MO
// 與含 Hant 的標記 → ZhHant；ja 開頭 → Ja；en 開頭 → En；空字串、無法
// 辨識或其它語言 → ZhHans。比較時忽略大小寫，會先去除 POSIX 語系的
// 「.UTF-8」「@modifier」尾綴，底線視同連字號。
func ParseLang(s string) Lang {
	raw := strings.ToLower(strings.TrimSpace(s))
	if raw == "" {
		return ZhHans
	}
	if i := strings.IndexAny(raw, ".@"); i >= 0 {
		raw = raw[:i]
	}
	raw = strings.ReplaceAll(raw, "_", "-")
	switch {
	case strings.HasPrefix(raw, "zh"):
		if strings.Contains(raw, "hant") ||
			strings.Contains(raw, "-tw") ||
			strings.Contains(raw, "-hk") ||
			strings.Contains(raw, "-mo") {
			return ZhHant
		}
		return ZhHans
	case raw == "ja" || strings.HasPrefix(raw, "ja-"):
		return Ja
	case raw == "en" || strings.HasPrefix(raw, "en-"):
		return En
	default:
		return ZhHans
	}
}

// localesFS 內嵌 locales 目錄下的語系 JSON。
//
//go:embed locales/*.json
var localesFS embed.FS

// Bundle 持有四語訊息表；由 New 載入後唯讀使用。
type Bundle struct {
	locales map[Lang]map[string]string // 語言 → 鍵 → 文案
	keys    []string                   // zh-Hans 的鍵集合（升序）
	mu      sync.Mutex                 // 保護 warned
	warned  map[string]bool            // 已警告過的缺鍵，同一鍵只警告一次
}

// New 載入內嵌的四語訊息並建立 Bundle。
//
// zh-Hans.json 必須存在且有效；若 zh-Hant/en/ja 尚未提供（檔案不存在）
// 則該語言視為空表，不視為錯誤，可由 Missing 回報缺口；但只要檔案存在
// 而內容不是合法的扁平 JSON 字串物件（含重複鍵、非字串值）即回傳錯誤。
func New() (*Bundle, error) {
	b := &Bundle{
		locales: make(map[Lang]map[string]string, len(languages)),
		warned:  make(map[string]bool),
	}
	for _, lang := range languages {
		name := localeFile(lang)
		data, err := localesFS.ReadFile(name)
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				// 尚未提供翻譯：保留空表，讓回退鏈與 Missing 正常運作。
				b.locales[lang] = make(map[string]string)
				continue
			}
			return nil, fmt.Errorf("i18n: 讀取語系檔 %s 失敗: %w", name, err)
		}
		messages, err := decodeLocale(data)
		if err != nil {
			return nil, fmt.Errorf("i18n: 語系檔 %s 無效: %w", name, err)
		}
		b.locales[lang] = messages
	}

	base := b.locales[ZhHans]
	if len(base) == 0 {
		return nil, errors.New("i18n: 缺少 zh-Hans 語系訊息（請執行 go run ./tools/i18n-extract 產生）")
	}
	b.keys = make([]string, 0, len(base))
	for key := range base {
		b.keys = append(b.keys, key)
	}
	sort.Strings(b.keys)
	return b, nil
}

// localeFile 回傳語言對應的內嵌檔案路徑。
func localeFile(lang Lang) string {
	return "locales/" + string(lang) + ".json"
}

// decodeLocale 解析扁平 JSON 訊息表，並拒絕重複鍵、非字串值與非物件頂層。
func decodeLocale(data []byte) (map[string]string, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	token, err := dec.Token()
	if err != nil {
		return nil, err
	}
	if delim, ok := token.(json.Delim); !ok || delim != '{' {
		return nil, errors.New("頂層必須是 JSON 物件")
	}

	messages := make(map[string]string)
	for dec.More() {
		keyToken, err := dec.Token()
		if err != nil {
			return nil, err
		}
		key, ok := keyToken.(string)
		if !ok {
			return nil, fmt.Errorf("鍵必須是字串，實際為 %T", keyToken)
		}
		if _, exists := messages[key]; exists {
			return nil, fmt.Errorf("重複鍵 %q", key)
		}
		var value string
		if err := dec.Decode(&value); err != nil {
			return nil, fmt.Errorf("鍵 %q 的值必須是字串: %w", key, err)
		}
		messages[key] = value
	}
	if _, err := dec.Token(); err != nil { // 消耗收尾的 '}'
		return nil, err
	}
	if dec.More() {
		return nil, errors.New("JSON 物件後仍有殘餘內容")
	}
	return messages, nil
}

// T 回傳指定語言下 key 的文案，並以 args 替換 {name} 佔位符。
//
// args 支援兩種形式：成對的名稱／值（"name", "值", "count", 3），或單一
// map[string]any／map[string]string（一次傳入全部具名參數）。兩者混用時
// 成對參數優先，亦即同名佔位符以成對值為準，其餘名稱取自 map。值可以是
// 任意型別，非字串會以 fmt.Sprint 轉字串；找不到對應參數的佔位符原樣
// 保留。查詢順序為 lang → en → zh-Hans；三處皆缺時回傳 key 本身，並在
// stderr 對同一鍵只警告一次。
func (b *Bundle) T(lang Lang, key string, args ...any) string {
	template, ok := b.lookup(lang, key)
	if !ok {
		b.warnMissing(lang, key)
		return key
	}
	return expand(template, resolveArgs(args))
}

// TF 是 T 的具名參數版本：TF(lang, key, m) 等價於 T(lang, key, m)。
// 佔位符名稱不存在於 m 時原樣保留；其餘行為與 T 相同。
func (b *Bundle) TF(lang Lang, key string, values map[string]any) string {
	template, ok := b.lookup(lang, key)
	if !ok {
		b.warnMissing(lang, key)
		return key
	}
	return expand(template, resolveArgs([]any{values}))
}

// lookup 依回退鏈尋找文案；空字串視為尚未翻譯，繼續往下一層找。
func (b *Bundle) lookup(lang Lang, key string) (string, bool) {
	for _, candidate := range fallbackChain(lang) {
		messages, ok := b.locales[candidate]
		if !ok {
			continue
		}
		if value, ok := messages[key]; ok && value != "" {
			return value, true
		}
	}
	return "", false
}

// fallbackChain 回傳查詢鏈：lang → en → zh-Hans（去重、保序）。
func fallbackChain(lang Lang) []Lang {
	chain := make([]Lang, 0, len(languages))
	seen := make(map[Lang]bool, len(languages))
	for _, candidate := range []Lang{lang, En, ZhHans} {
		if seen[candidate] {
			continue
		}
		seen[candidate] = true
		chain = append(chain, candidate)
	}
	return chain
}

// warnMissing 對缺鍵在 stderr 警告一次；同一鍵之後不再重複警告。
func (b *Bundle) warnMissing(lang Lang, key string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.warned[key] {
		return
	}
	b.warned[key] = true
	fmt.Fprintf(os.Stderr, "i18n: 缺少訊息鍵 %q（語言 %s）\n", key, lang)
}

// Keys 回傳 zh-Hans 的鍵集合（升序）；呼叫者可任意修改回傳切片。
func (b *Bundle) Keys() []string {
	out := make([]string, len(b.keys))
	copy(out, b.keys)
	return out
}

// Missing 回傳指定語言相對 zh-Hans 缺少的鍵（升序）。
func (b *Bundle) Missing(lang Lang) []string {
	messages := b.locales[lang]
	missing := make([]string, 0)
	for _, key := range b.keys {
		if _, ok := messages[key]; !ok {
			missing = append(missing, key)
		}
	}
	return missing
}

// Has 回報 zh-Hans 基準鍵集中是否存在 key。
func (b *Bundle) Has(key string) bool {
	_, ok := b.locales[ZhHans][key]
	return ok
}

// resolveArgs 把 T 的 args 轉為 名稱→字串 的映射。
//
// 先吸收傳入的 map[string]any／map[string]string，再掃描成對參數；
// 因此混用時同名以成對值優先。map 參數不佔用成對配對的位置；其餘參數
// 仍依位置兩兩配對，非字串的名稱會被跳過但不打亂後續配對，落單的
// 最後一個參數則忽略。
func resolveArgs(args []any) map[string]string {
	values := make(map[string]string, len(args)/2+1)
	for _, arg := range args {
		switch m := arg.(type) {
		case map[string]any:
			for name, value := range m {
				if name != "" {
					values[name] = formatArg(value)
				}
			}
		case map[string]string:
			for name, value := range m {
				if name != "" {
					values[name] = value
				}
			}
		}
	}
	pairs := make([]any, 0, len(args))
	for _, arg := range args {
		if isArgMap(arg) {
			continue
		}
		pairs = append(pairs, arg)
	}
	for i := 0; i+1 < len(pairs); i += 2 {
		name, ok := pairs[i].(string)
		if !ok || name == "" {
			continue
		}
		values[name] = formatArg(pairs[i+1])
	}
	if len(values) == 0 {
		return nil
	}
	return values
}

// isArgMap 回報參數是否為支援的 map 形式。
func isArgMap(arg any) bool {
	switch arg.(type) {
	case map[string]any, map[string]string:
		return true
	default:
		return false
	}
}

// formatArg 把佔位符參數轉成字串。
func formatArg(value any) string {
	switch v := value.(type) {
	case string:
		return v
	case nil:
		return ""
	default:
		return fmt.Sprint(v)
	}
}

// expand 以 values 替換 template 中的 {name} 佔位符。
//
// 單次由左至右掃描：替換進去的值不會再被展開；無法對應的佔位符原樣
// 保留；{{ 與 }} 輸出字面大括號；落單的 } 原樣輸出。
func expand(template string, values map[string]string) string {
	if !strings.ContainsAny(template, "{}") {
		return template
	}
	var out strings.Builder
	out.Grow(len(template))
	for i := 0; i < len(template); {
		c := template[i]
		if c != '{' && c != '}' {
			out.WriteByte(c)
			i++
			continue
		}
		if c == '{' && i+1 < len(template) && template[i+1] == '{' {
			out.WriteByte('{')
			i += 2
			continue
		}
		if c == '}' && i+1 < len(template) && template[i+1] == '}' {
			out.WriteByte('}')
			i += 2
			continue
		}
		if c == '{' {
			if end := strings.IndexByte(template[i+1:], '}'); end >= 0 {
				name := template[i+1 : i+1+end]
				if value, ok := values[name]; ok && name != "" {
					out.WriteString(value)
					i += end + 2
					continue
				}
			}
		}
		out.WriteByte(c)
		i++
	}
	return out.String()
}

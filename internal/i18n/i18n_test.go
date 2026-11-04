package i18n

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"sort"
	"strings"
	"testing"
)

// TestParseLang 以表驅動方式檢查語言標記正規化。
func TestParseLang(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want Lang
	}{
		{"empty", "", ZhHans},
		{"hans", "zh-Hans", ZhHans},
		{"hans lowercase", "zh-hans", ZhHans},
		{"cn dash", "zh-CN", ZhHans},
		{"cn underscore", "zh_CN", ZhHans},
		{"cn posix", "zh_CN.UTF-8", ZhHans},
		{"sg", "zh-SG", ZhHans},
		{"zh only", "zh", ZhHans},
		{"sg modifier", "zh_SG@modifier", ZhHans},
		{"hant", "zh-Hant", ZhHant},
		{"tw dash", "zh-TW", ZhHant},
		{"tw underscore", "zh_TW", ZhHant},
		{"tw posix", "zh_TW.UTF-8", ZhHant},
		{"hk", "zh_HK", ZhHant},
		{"mo", "zh-MO", ZhHant},
		{"hant region", "zh-Hant-HK", ZhHant},
		{"upper hant", "ZH-HANT", ZhHant},
		{"ja", "ja", Ja},
		{"ja jp posix", "ja_JP.UTF-8", Ja},
		{"ja dash", "ja-JP", Ja},
		{"en", "en", En},
		{"en us", "en_US", En},
		{"en gb", "en-GB", En},
		{"en with spaces", "  en  ", En},
		{"other fr", "fr-FR", ZhHans},
		{"other ko", "ko", ZhHans},
		{"c locale", "C", ZhHans},
		{"posix locale", "POSIX", ZhHans},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := ParseLang(tc.in); got != tc.want {
				t.Errorf("ParseLang(%q) = %q，期望 %q", tc.in, got, tc.want)
			}
		})
	}
}

// TestLanguagesFixedOrder 檢查語言清單的內容、順序與防禦性複製。
func TestLanguagesFixedOrder(t *testing.T) {
	want := []Lang{ZhHans, ZhHant, En, Ja}
	got := Languages()
	if len(got) != len(want) {
		t.Fatalf("Languages() 長度 = %d，期望 %d", len(got), len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("Languages()[%d] = %q，期望 %q", i, got[i], want[i])
		}
	}
	got[0] = Ja
	if Languages()[0] != ZhHans {
		t.Error("修改 Languages() 回傳值影響了內部清單")
	}
}

// TestNewZhHansBaseline 檢查內嵌的 zh-Hans 基準語系可載入、鍵集有序且可查詢。
func TestNewZhHansBaseline(t *testing.T) {
	bundle, err := New()
	if err != nil {
		t.Fatalf("New() 失敗: %v", err)
	}
	keys := bundle.Keys()
	if len(keys) < 400 {
		t.Errorf("zh-Hans 鍵數 = %d，明顯少於文件規模（預期 400 以上），請檢查抽取結果", len(keys))
	}
	if !sort.StringsAreSorted(keys) {
		t.Error("Keys() 未依升序排列")
	}
	if !bundle.Has(keys[0]) {
		t.Errorf("Has(%q) = false，期望 true", keys[0])
	}
	if bundle.Has("no.such.key.exists") {
		t.Error("Has(no.such.key.exists) = true，期望 false")
	}
	if missing := bundle.Missing(ZhHans); len(missing) != 0 {
		t.Errorf("zh-Hans 相對於自身缺少 %d 個鍵：%v", len(missing), head(missing, 10))
	}
	// 回傳切片必須是複本。
	if len(keys) > 0 {
		keys[0] = "tampered"
		if bundle.Keys()[0] == "tampered" {
			t.Error("修改 Keys() 回傳值影響了 Bundle 內部鍵集")
		}
	}
}

// TestLocaleJSONFiles 檢查每份已提供的語系檔：無 BOM、無 CRLF、
// 是合法 JSON 物件、值皆為非空字串、且無重複鍵。
func TestLocaleJSONFiles(t *testing.T) {
	for _, lang := range Languages() {
		lang := lang
		t.Run(string(lang), func(t *testing.T) {
			path := localeFile(lang)
			data, err := localesFS.ReadFile(path)
			if errors.Is(err, fs.ErrNotExist) {
				t.Skipf("語系檔 %s 尚未提供（由翻譯人員負責）；待四語齊備後此檢查才會全數執行", path)
			}
			if err != nil {
				t.Fatalf("讀取 %s 失敗: %v", path, err)
			}
			if bytes.HasPrefix(data, []byte{0xEF, 0xBB, 0xBF}) {
				t.Errorf("%s 帶 UTF-8 BOM", path)
			}
			if bytes.Contains(data, []byte("\r")) {
				t.Errorf("%s 含 CRLF，應統一使用 LF", path)
			}
			if !json.Valid(data) {
				t.Fatalf("%s 不是合法 JSON", path)
			}
			var decoded map[string]string
			if err := json.Unmarshal(data, &decoded); err != nil {
				t.Fatalf("%s 無法解碼為扁平字串物件: %v", path, err)
			}
			messages, err := decodeLocale(data)
			if err != nil {
				t.Fatalf("%s 未通過嚴格解碼（重複鍵或非字串值）: %v", path, err)
			}
			var empty []string
			for key, value := range messages {
				if value == "" {
					empty = append(empty, key)
				}
			}
			if len(empty) > 0 {
				sort.Strings(empty)
				t.Errorf("%s 有 %d 個空值鍵：%v", path, len(empty), head(empty, 10))
			}
		})
	}
}

// TestLocaleDirectory 檢查內嵌 locales 目錄的檔案清單。
//
// 四語語系檔在最終驗收時必須齊備；若出現未識別的 JSON 檔，代表檔名打錯
// 或新增語系卻未同步更新 Languages()，New 會靜默忽略它，因此這裡明確報錯。
func TestLocaleDirectory(t *testing.T) {
	entries, err := fs.ReadDir(localesFS, "locales")
	if err != nil {
		t.Fatalf("讀取內嵌 locales 目錄失敗: %v", err)
	}
	present := make(map[string]bool, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			t.Errorf("locales 目錄不應包含子目錄: %s", entry.Name())
			continue
		}
		present[entry.Name()] = true
	}
	known := make(map[string]bool, len(languages))
	for _, lang := range Languages() {
		name := string(lang) + ".json"
		known[name] = true
		if !present[name] {
			t.Errorf("缺少語系檔 locales/%s：四語（zh-Hans、zh-Hant、en、ja）在最終驗收時必須齊備", name)
		}
	}
	for name := range present {
		if !known[name] {
			t.Errorf("發現未識別的語系檔 locales/%s；請確認檔名或同步更新 Languages()", name)
		}
	}
}

// TestKeySetsConsistent 檢查 zh-Hant/en/ja 的鍵集合與 zh-Hans 完全一致。
//
// 翻譯檔尚未提供時以 t.Skip 略過該語言並說明原因；最終驗收需四語齊備
// 後重跑才能完整通過。
func TestKeySetsConsistent(t *testing.T) {
	bundle, err := New()
	if err != nil {
		t.Fatalf("New() 失敗: %v", err)
	}
	baseline := make(map[string]bool, len(bundle.Keys()))
	for _, key := range bundle.Keys() {
		baseline[key] = true
	}
	for _, lang := range Languages() {
		lang := lang
		t.Run(string(lang), func(t *testing.T) {
			path := localeFile(lang)
			if _, err := localesFS.ReadFile(path); errors.Is(err, fs.ErrNotExist) {
				t.Skipf("語系檔 %s 尚未提供；請翻譯人員完成後重跑本測試（缺鍵清單可用 Missing 取得）", path)
			} else if err != nil {
				t.Fatalf("讀取 %s 失敗: %v", path, err)
			}
			t.Logf("%s 鍵數 = %d，zh-Hans 基準鍵數 = %d", lang, len(bundle.locales[lang]), len(bundle.Keys()))
			if missing := bundle.Missing(lang); len(missing) > 0 {
				t.Errorf("%s 缺少 %d 個鍵，前 10 個：%v", lang, len(missing), head(missing, 10))
			}
			var extra []string
			for key := range bundle.locales[lang] {
				if !baseline[key] {
					extra = append(extra, key)
				}
			}
			if len(extra) > 0 {
				sort.Strings(extra)
				t.Errorf("%s 多出 %d 個 zh-Hans 沒有的鍵：%v", lang, len(extra), head(extra, 10))
			}
			var empty []string
			for _, key := range bundle.Keys() {
				if value, ok := bundle.locales[lang][key]; ok && value == "" {
					empty = append(empty, key)
				}
			}
			if len(empty) > 0 {
				t.Errorf("%s 有 %d 個空值鍵：%v", lang, len(empty), head(empty, 10))
			}
		})
	}
}

// TestPlaceholdersConsistent 檢查四語每條文案的 {name} 佔位符集合
// （含出現次數）與 zh-Hans 一致；翻譯可調整順序但不得增刪。
func TestPlaceholdersConsistent(t *testing.T) {
	bundle, err := New()
	if err != nil {
		t.Fatalf("New() 失敗: %v", err)
	}
	base := bundle.locales[ZhHans]
	for _, lang := range Languages() {
		if lang == ZhHans {
			continue
		}
		lang := lang
		t.Run(string(lang), func(t *testing.T) {
			if _, err := localesFS.ReadFile(localeFile(lang)); errors.Is(err, fs.ErrNotExist) {
				t.Skipf("語系檔 %s 尚未提供，略過佔位符一致性檢查", localeFile(lang))
			}
			messages := bundle.locales[lang]
			for key, wantValue := range base {
				gotValue, ok := messages[key]
				if !ok {
					continue // 缺鍵由 TestKeySetsConsistent 回報
				}
				want := placeholderNames(wantValue)
				got := placeholderNames(gotValue)
				if strings.Join(want, ",") != strings.Join(got, ",") {
					t.Errorf("鍵 %q 的佔位符不一致：zh-Hans %v，%s %v", key, want, lang, got)
				}
			}
		})
	}
}

// TestFallbackChain 使用人工建構的 Bundle 檢查 lang → en → zh-Hans → key 回退鏈。
func TestFallbackChain(t *testing.T) {
	bundle := newTestBundle(map[Lang]map[string]string{
		ZhHans: {
			"only.hans": "簡中",
			"common":    "簡中通用",
			"empty.key": "",
		},
		En: {
			"only.en":   "english",
			"common":    "english common",
			"empty.key": "english empty",
		},
		Ja: {
			"only.ja": "日本語",
		},
	})
	cases := []struct {
		name string
		lang Lang
		key  string
		want string
	}{
		{"ja 自身", Ja, "only.ja", "日本語"},
		{"ja 回退 en", Ja, "only.en", "english"},
		{"ja 回退 zh-Hans", Ja, "only.hans", "簡中"},
		{"ja 優先 en 而非 zh-Hans", Ja, "common", "english common"},
		{"zh-Hant 回退 en", ZhHant, "only.en", "english"},
		{"zh-Hant 回退 zh-Hans", ZhHant, "only.hans", "簡中"},
		{"en 回退 zh-Hans", En, "only.hans", "簡中"},
		{"zh-Hans 自身", ZhHans, "only.hans", "簡中"},
		{"zh-Hans 缺鍵回退 en", ZhHans, "only.en", "english"},
		{"空值視為缺翻譯，回退 en", ZhHans, "empty.key", "english empty"},
		{"zh-Hant 缺鍵回退 zh-Hans", ZhHant, "empty.key", "english empty"},
		{"全部缺鍵回傳 key", Ja, "missing.key", "missing.key"},
		{"未知語言視同缺鍵", Lang("xx"), "missing.key", "missing.key"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := bundle.T(tc.lang, tc.key); got != tc.want {
				t.Errorf("T(%q, %q) = %q，期望 %q", tc.lang, tc.key, got, tc.want)
			}
		})
	}
}

// TestExpand 檢查佔位符替換、字面大括號、缺失參數與不重複展開。
func TestExpand(t *testing.T) {
	bundle := newTestBundle(map[Lang]map[string]string{
		ZhHans: {
			"greet":    "你好，{name}！",
			"count":    "共 {count} 項",
			"pair":     "{a}-{b}",
			"escaped":  "{{literal}} 與 {name}",
			"braces":   "{}{{}}",
			"unclosed": "{name",
			"stray":    "a}b",
			"inject":   "{value}",
			"percent":  "100% 完成",
		},
	})
	cases := []struct {
		name string
		key  string
		args []any
		want string
	}{
		{"一般替換", "greet", []any{"name", "小肥魚"}, "你好，小肥魚！"},
		{"整數參數", "count", []any{"count", 3}, "共 3 項"},
		{"非字串名稱被忽略", "greet", []any{1, "x", "name", "Y"}, "你好，Y！"},
		{"落單參數被忽略", "greet", []any{"name"}, "你好，{name}！"},
		{"無參數保留佔位符", "greet", nil, "你好，{name}！"},
		{"nil 值轉空字串", "greet", []any{"name", nil}, "你好，！"},
		{"雙大括號轉義", "escaped", []any{"name", "X"}, "{literal} 與 X"},
		{"空佔位符與轉義", "braces", nil, "{}{}"},
		{"未閉合大括號原樣", "unclosed", []any{"name", "X"}, "{name"},
		{"落單右大括號原樣", "stray", nil, "a}b"},
		{"替換值不二次展開", "inject", []any{"value", "{name}"}, "{name}"},
		{"百分比符號不觸發格式化", "percent", nil, "100% 完成"},
		{"單一 map[string]any", "greet", []any{map[string]any{"name": "小明"}}, "你好，小明！"},
		{"單一 map[string]string", "count", []any{map[string]string{"count": "7"}}, "共 7 項"},
		{"map 補足全部名稱", "pair", []any{map[string]any{"a": "1", "b": "2"}}, "1-2"},
		{"map 與成對混用（成對優先）", "pair", []any{map[string]any{"a": "1", "b": "2"}, "b", "B"}, "1-B"},
		{"map 與成對混用（互補）", "pair", []any{"a", "A", map[string]any{"b": "2"}}, "A-2"},
		{"nil map 保留佔位符", "greet", []any{map[string]any(nil)}, "你好，{name}！"},
		{"map 缺少的名稱保留原樣", "pair", []any{map[string]any{"a": "1"}}, "1-{b}"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := bundle.T(ZhHans, tc.key, tc.args...); got != tc.want {
				t.Errorf("T(%q, %q) = %q，期望 %q", tc.key, tc.args, got, tc.want)
			}
		})
	}
}

// TestTF 檢查 TF 的 map 專用形式與 T 等價。
func TestTF(t *testing.T) {
	bundle := newTestBundle(map[Lang]map[string]string{
		ZhHans: {
			"greet": "你好，{name}！",
			"pair":  "{a}-{b}",
			"plain": "純文字",
		},
		En: {
			"greet": "Hello, {name}!",
		},
	})
	cases := []struct {
		name   string
		lang   Lang
		key    string
		values map[string]any
		want   string
	}{
		{"一般 map", ZhHans, "greet", map[string]any{"name": "TF"}, "你好，TF！"},
		{"多個名稱", ZhHans, "pair", map[string]any{"a": "1", "b": "2"}, "1-2"},
		{"nil map 保留佔位符", ZhHans, "greet", nil, "你好，{name}！"},
		{"缺名稱保留原樣", ZhHans, "pair", map[string]any{"a": "1"}, "1-{b}"},
		{"無佔位符文案", ZhHans, "plain", map[string]any{"name": "X"}, "純文字"},
		{"回退 en", Ja, "greet", map[string]any{"name": "TF"}, "Hello, TF!"},
		{"全部缺鍵回傳 key", Ja, "missing.key", map[string]any{"a": "1"}, "missing.key"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := bundle.TF(tc.lang, tc.key, tc.values); got != tc.want {
				t.Errorf("TF(%q, %q, %v) = %q，期望 %q", tc.lang, tc.key, tc.values, got, tc.want)
			}
		})
	}
	// TF 與 T 傳入單一 map 的結果必須一致。
	if got, want := bundle.TF(ZhHans, "greet", map[string]any{"name": "同"}), bundle.T(ZhHans, "greet", map[string]any{"name": "同"}); got != want {
		t.Errorf("TF 與 T(map) 結果不同：%q vs %q", got, want)
	}
}

// TestMissingWarnOnce 檢查缺鍵只警告一次（以 warned 狀態觀察）。
func TestMissingWarnOnce(t *testing.T) {
	bundle := newTestBundle(map[Lang]map[string]string{
		ZhHans: {"known": "已知"},
	})
	for i := 0; i < 3; i++ {
		if got := bundle.T(Ja, "unknown.key"); got != "unknown.key" {
			t.Fatalf("第 %d 次缺鍵查詢 = %q，期望 key 本身", i+1, got)
		}
	}
	bundle.mu.Lock()
	count := len(bundle.warned)
	bundle.mu.Unlock()
	if count != 1 {
		t.Errorf("缺鍵警告記錄數 = %d，期望 1（同一鍵只警告一次）", count)
	}
}

// TestKeysMissingSorted 檢查 Keys 升序、Missing 升序且不混入他語多出的鍵。
func TestKeysMissingSorted(t *testing.T) {
	bundle := newTestBundle(map[Lang]map[string]string{
		ZhHans: {"b.key": "乙", "a.key": "甲"},
		En:     {"a.key": "A", "extra.key": "X"},
	})
	if got, want := strings.Join(bundle.Keys(), ","), "a.key,b.key"; got != want {
		t.Errorf("Keys() = %q，期望 %q", got, want)
	}
	if got, want := strings.Join(bundle.Missing(En), ","), "b.key"; got != want {
		t.Errorf("Missing(en) = %q，期望 %q", got, want)
	}
	if got := bundle.Missing(Ja); len(got) != 2 {
		t.Errorf("Missing(ja) 長度 = %d，期望 2", len(got))
	}
}

// TestDecodeLocaleRejectsInvalid 檢查嚴格解碼拒絕非法輸入。
func TestDecodeLocaleRejectsInvalid(t *testing.T) {
	cases := []struct {
		name string
		in   string
	}{
		{"頂層陣列", `["a"]`},
		{"缺重複鍵", `{"a":"1","a":"2"}`},
		{"非字串值", `{"a":1}`},
		{"物件值", `{"a":{"b":"c"}}`},
		{"殘餘內容", `{"a":"1"} {"b":"2"}`},
		{"語法錯誤", `{"a":}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := decodeLocale([]byte(tc.in)); err == nil {
				t.Errorf("decodeLocale(%s) 未回報錯誤", tc.in)
			}
		})
	}
	if messages, err := decodeLocale([]byte(`{"a":"甲","b":"乙"}`)); err != nil {
		t.Errorf("合法輸入被拒絕: %v", err)
	} else if len(messages) != 2 {
		t.Errorf("合法輸入解析出 %d 個鍵，期望 2", len(messages))
	}
}

// newTestBundle 以指定語系表建構測試用 Bundle（鍵集取自 zh-Hans）。
func newTestBundle(locales map[Lang]map[string]string) *Bundle {
	for _, lang := range languages {
		if _, ok := locales[lang]; !ok {
			locales[lang] = make(map[string]string)
		}
	}
	keys := make([]string, 0, len(locales[ZhHans]))
	for key := range locales[ZhHans] {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return &Bundle{locales: locales, keys: keys, warned: make(map[string]bool)}
}

// placeholderNames 取出一段文案中的 {name} 佔位符名稱（排序後回傳，
// 供跨語言比較；{{ 與 }} 視為字面大括號）。
func placeholderNames(template string) []string {
	var names []string
	for i := 0; i < len(template); {
		c := template[i]
		if c == '{' && i+1 < len(template) && template[i+1] == '{' {
			i += 2
			continue
		}
		if c == '}' && i+1 < len(template) && template[i+1] == '}' {
			i += 2
			continue
		}
		if c == '{' {
			if end := strings.IndexByte(template[i+1:], '}'); end >= 0 {
				if name := template[i+1 : i+1+end]; name != "" {
					names = append(names, name)
				}
				i += end + 2
				continue
			}
		}
		i++
	}
	sort.Strings(names)
	return names
}

// head 回傳切片前 n 個元素，避免錯誤訊息過長。
func head(values []string, n int) []string {
	if len(values) <= n {
		return values
	}
	return values[:n]
}

// Command i18n-extract 從 tools/i18n-extract/ui-strings.md 抽取 zh-Hans 訊息鍵表，
// 產生 internal/i18n/locales/zh-Hans.json。
//
// 用法（於倉庫根目錄執行）：
//
//	go run ./tools/i18n-extract            # 重新產生 zh-Hans.json
//	go run ./tools/i18n-extract -check     # 僅檢查現有檔案是否與文案源稿一致（不一致時離開碼 1）
//	go run ./tools/i18n-extract -lint      # 比對 locales 目錄四語的鍵集合、鍵順序、空值與佔位符
//	go run ./tools/i18n-extract -src tools/i18n-extract/ui-strings.md -out internal/i18n/locales/zh-Hans.json
//
// 只解析標頭為「| key | zh-Hans 原文 | 使用位置/備註 |」的 Markdown 表格，
// 因此 §1.1 的佔位符說明表不會被誤收。表格中出現的 \| 轉義直線、
// 反引號程式碼片段與 Windows 路徑反斜線都會正確處理；輸出為扁平
// JSON 物件（鍵依文件出現順序、2 空格縮排、UTF-8 無 BOM、LF 換行），
// 可重複執行且結果穩定。
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const (
	defaultSrc        = "tools/i18n-extract/ui-strings.md"
	defaultOut        = "internal/i18n/locales/zh-Hans.json"
	defaultLocalesDir = "internal/i18n/locales"
	baseLocaleName    = "zh-Hans.json"
)

// entry 是一筆訊息鍵：key 為扁平鍵名，value 為 zh-Hans 原文。
type entry struct {
	key   string
	value string
}

func main() {
	src := flag.String("src", defaultSrc, "Markdown 來源檔（zh-Hans 文案鍵表）")
	out := flag.String("out", defaultOut, "輸出 JSON 路徑")
	check := flag.Bool("check", false, "只檢查輸出路徑是否與文件一致，不寫檔")
	lint := flag.Bool("lint", false, "比對語系目錄中各語系的鍵集合、鍵順序、空值與佔位符（不寫檔）")
	localesDir := flag.String("locales", defaultLocalesDir, "lint 模式下要檢查的語系目錄")
	quiet := flag.Bool("quiet", false, "不輸出摘要")
	flag.Parse()

	if *lint {
		ok, report, err := lintLocales(*localesDir)
		if err != nil {
			fail(err)
		}
		fmt.Print(report)
		if !ok {
			os.Exit(1)
		}
		return
	}

	entries, err := extract(*src)
	if err != nil {
		fail(err)
	}
	content, err := renderJSON(entries)
	if err != nil {
		fail(err)
	}

	if *check {
		current, err := os.ReadFile(*out)
		if err != nil {
			fail(fmt.Errorf("無法讀取 %s：%w", *out, err))
		}
		if !bytes.Equal(current, content) {
			fail(fmt.Errorf("%s 已過期，請執行 go run ./tools/i18n-extract 重新產生", *out))
		}
		if !*quiet {
			fmt.Printf("OK：%s 與 %s 一致（%d 個鍵）\n", *out, *src, len(entries))
		}
		return
	}

	if err := writeAtomic(*out, content); err != nil {
		fail(err)
	}
	if !*quiet {
		fmt.Printf("已產生 %s（%d 個鍵）\n", *out, len(entries))
	}
}

// fail 印出錯誤並以離開碼 1 結束。
func fail(err error) {
	fmt.Fprintln(os.Stderr, "i18n-extract:", err)
	os.Exit(1)
}

// extract 解析來源文件中所有訊息鍵表，回傳依文件順序排列的鍵值。
//
// 表格之外的段落（標題、說明文字、檢查清單）一律略過；表格內的鍵
// 必須是單一程式碼片段（反引號包住），值不得為空，鍵不得重複，
// 格式不符時回報含行號的錯誤，避免文件改動後靜默產生錯誤內容。
func extract(path string) ([]entry, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("無法讀取來源檔：%w", err)
	}
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf")) // 容忍來源檔帶 UTF-8 BOM

	lines := strings.Split(string(data), "\n")
	var entries []entry
	seen := make(map[string]int) // 鍵 → 首次出現的行號
	inTable := false
	for i, line := range lines {
		lineNo := i + 1
		line = strings.TrimRight(line, "\r")
		trimmed := strings.TrimSpace(line)
		if !inTable {
			if isKeyTableHeader(trimmed) {
				inTable = true
			}
			continue
		}
		if strings.HasPrefix(trimmed, "|") {
			if isSeparatorRow(trimmed) {
				continue
			}
			e, err := parseRow(trimmed)
			if err != nil {
				return nil, fmt.Errorf("%s:%d: %w", path, lineNo, err)
			}
			if firstLine, dup := seen[e.key]; dup {
				return nil, fmt.Errorf("%s:%d: 重複鍵 %q（首次出現於第 %d 行）", path, lineNo, e.key, firstLine)
			}
			seen[e.key] = lineNo
			entries = append(entries, e)
			continue
		}
		inTable = false // 表格結束（空行、標題或說明段落）
	}
	if len(entries) == 0 {
		return nil, fmt.Errorf("%s: 未找到任何訊息鍵表", path)
	}
	return entries, nil
}

// isKeyTableHeader 判斷一行是否為訊息鍵表標頭。
func isKeyTableHeader(line string) bool {
	cells := splitCells(line)
	if len(cells) != 3 {
		return false
	}
	return strings.TrimSpace(cells[0]) == "key" &&
		strings.HasPrefix(strings.TrimSpace(cells[1]), "zh-Hans")
}

// isSeparatorRow 判斷一行是否為 Markdown 表格分隔列（| --- | --- | --- |）。
func isSeparatorRow(line string) bool {
	cells := splitCells(line)
	if len(cells) == 0 {
		return false
	}
	for _, cell := range cells {
		cell = strings.TrimSpace(cell)
		if cell == "" {
			return false
		}
		if strings.Trim(cell, "-:") != "" {
			return false
		}
	}
	return true
}

// parseRow 解析一列訊息鍵：| `key` | 原文 | 備註 |。
func parseRow(line string) (entry, error) {
	cells := splitCells(line)
	if len(cells) != 3 {
		return entry{}, fmt.Errorf("表格列必須有 3 欄，實際 %d 欄：%s", len(cells), line)
	}
	keyCell := strings.TrimSpace(cells[0])
	if len(keyCell) < 3 || !strings.HasPrefix(keyCell, "`") || !strings.HasSuffix(keyCell, "`") {
		return entry{}, fmt.Errorf("鍵必須是單一反引號程式碼片段：%q", keyCell)
	}
	key := keyCell[1 : len(keyCell)-1]
	if strings.Contains(key, "`") {
		return entry{}, fmt.Errorf("鍵不得含反引號：%q", key)
	}
	if !validKey(key) {
		return entry{}, fmt.Errorf("鍵格式不合法（僅允許 ASCII 字母、數字、點、底線、連字號）：%q", key)
	}
	value := strings.TrimSpace(cells[1])
	if value == "" {
		return entry{}, fmt.Errorf("鍵 %q 的原文為空", key)
	}
	return entry{key: key, value: value}, nil
}

// validKey 檢查鍵是否為點分層的 ASCII 識別字（例如 nav.backend、console.copyAllSucceeded）。
func validKey(key string) bool {
	if key == "" {
		return false
	}
	for i := 0; i < len(key); i++ {
		c := key[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z':
		case i > 0 && (c >= '0' && c <= '9' || c == '.' || c == '_' || c == '-'):
		default:
			return false
		}
	}
	return true
}

// splitCells 依未轉義的直線切分表格列，去掉首尾外框後解除 \| 與 \\ 轉義。
func splitCells(line string) []string {
	line = strings.TrimSpace(line)
	var cells []string
	var cur strings.Builder
	escaped := false
	for i := 0; i < len(line); i++ {
		c := line[i]
		if escaped {
			cur.WriteByte(c)
			escaped = false
			continue
		}
		if c == '\\' {
			cur.WriteByte(c)
			escaped = true
			continue
		}
		if c == '|' {
			cells = append(cells, cur.String())
			cur.Reset()
			continue
		}
		cur.WriteByte(c)
	}
	cells = append(cells, cur.String())
	if len(cells) > 0 && cells[0] == "" {
		cells = cells[1:]
	}
	if len(cells) > 0 && cells[len(cells)-1] == "" {
		cells = cells[:len(cells)-1]
	}
	for i := range cells {
		cells[i] = unescapeCell(cells[i])
	}
	return cells
}

// unescapeCell 解除表格內的 \| 與 \\ 轉義；其它反斜線（例如 Windows 路徑）原樣保留。
func unescapeCell(s string) string {
	if !strings.Contains(s, "\\") {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) && (s[i+1] == '|' || s[i+1] == '\\') {
			b.WriteByte(s[i+1])
			i++
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// renderJSON 產生扁平 JSON 物件（保留文件順序、2 空格縮排、結尾換行）。
func renderJSON(entries []entry) ([]byte, error) {
	var out bytes.Buffer
	out.WriteString("{\n")
	for i, e := range entries {
		key, err := quoteJSON(e.key)
		if err != nil {
			return nil, err
		}
		value, err := quoteJSON(e.value)
		if err != nil {
			return nil, err
		}
		fmt.Fprintf(&out, "  %s: %s", key, value)
		if i != len(entries)-1 {
			out.WriteString(",")
		}
		out.WriteString("\n")
	}
	out.WriteString("}\n")
	return out.Bytes(), nil
}

// quoteJSON 將字串編碼為 JSON 字串字面量（不轉義 HTML 特殊字元，保留中文原樣）。
func quoteJSON(s string) (string, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(s); err != nil {
		return "", err
	}
	return strings.TrimRight(buf.String(), "\n"), nil
}

// writeAtomic 先寫同目錄暫存檔再改名，避免中途失敗破壞既有輸出。
func writeAtomic(path string, content []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("無法建立輸出目錄 %s：%w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, ".i18n-extract-*.tmp")
	if err != nil {
		return fmt.Errorf("無法建立暫存檔：%w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // 改名成功後此呼叫失敗，屬預期行為

	if _, err := tmp.Write(content); err != nil {
		tmp.Close()
		return fmt.Errorf("無法寫入暫存檔：%w", err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("無法同步暫存檔：%w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("無法關閉暫存檔：%w", err)
	}
	if err := os.Chmod(tmpName, 0o644); err != nil {
		return fmt.Errorf("無法設定檔案權限：%w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("無法改名為 %s：%w", path, err)
	}
	return nil
}

// lintLocales 比對語系目錄內所有 JSON 與 zh-Hans 基準的一致性：
// 四語檔案是否齊備、鍵集合是否相同、共同鍵順序是否一致、是否有空值、
// 以及每條文案的 {name} 佔位符集合（含出現次數）是否相同。
//
// 回傳是否全部通過與人類可讀報告；檔案無法解析等致命問題以 error 回報。
func lintLocales(dir string) (bool, string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false, "", fmt.Errorf("無法讀取語系目錄 %s：%w", dir, err)
	}
	var names []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		names = append(names, entry.Name())
	}
	sort.Strings(names)

	var report strings.Builder
	ok := true
	fmt.Fprintf(&report, "語系目錄 %s\n", dir)

	present := make(map[string]bool, len(names))
	for _, name := range names {
		present[name] = true
	}
	for _, name := range []string{baseLocaleName, "zh-Hant.json", "en.json", "ja.json"} {
		if !present[name] {
			ok = false
			fmt.Fprintf(&report, "  缺少語系檔 %s\n", name)
		}
	}
	if !present[baseLocaleName] {
		return false, report.String(), fmt.Errorf("%s 缺少基準語系檔 %s", dir, baseLocaleName)
	}

	baseKeys, baseMessages, err := readLocaleFile(filepath.Join(dir, baseLocaleName))
	if err != nil {
		return false, "", err
	}
	fmt.Fprintf(&report, "  基準：%s（%d 鍵）\n", baseLocaleName, len(baseKeys))

	for _, name := range names {
		keys, messages, err := readLocaleFile(filepath.Join(dir, name))
		if err != nil {
			return false, "", err
		}
		lang := strings.TrimSuffix(name, ".json")
		if name == baseLocaleName {
			empty := keysNotIn(keys, nonEmptyMessages(messages))
			if len(empty) > 0 {
				ok = false
				fmt.Fprintf(&report, "  %-8s %d 鍵；空值 %d 個：%s\n", lang, len(keys), len(empty), joinHead(empty, 10))
			} else {
				fmt.Fprintf(&report, "  %-8s %d 鍵；空值 0\n", lang, len(keys))
			}
			continue
		}

		missing := keysNotIn(baseKeys, messages)
		extra := keysNotIn(keys, baseMessages)
		empty := keysNotIn(keys, nonEmptyMessages(messages))
		orderIssues := orderIssues(baseKeys, keys, baseMessages, messages)
		placeholderIssues := placeholderIssues(baseKeys, baseMessages, messages)

		failed := len(missing)+len(extra)+len(empty)+len(orderIssues)+len(placeholderIssues) > 0
		if failed {
			ok = false
		}
		fmt.Fprintf(&report, "  %-8s %d 鍵", lang, len(keys))
		if len(missing) > 0 {
			fmt.Fprintf(&report, "；缺 %d", len(missing))
		}
		if len(extra) > 0 {
			fmt.Fprintf(&report, "；多 %d", len(extra))
		}
		if len(empty) > 0 {
			fmt.Fprintf(&report, "；空值 %d", len(empty))
		}
		if len(orderIssues) > 0 {
			fmt.Fprintf(&report, "；順序不符 %d", len(orderIssues))
		}
		if len(placeholderIssues) > 0 {
			fmt.Fprintf(&report, "；佔位符不符 %d", len(placeholderIssues))
		}
		if !failed {
			report.WriteString("；與基準一致 ✓")
		}
		report.WriteString("\n")
		printIssues(&report, "缺鍵", missing)
		printIssues(&report, "多餘鍵", extra)
		printIssues(&report, "空值", empty)
		printIssues(&report, "順序不符", orderIssues)
		printIssues(&report, "佔位符不符", placeholderIssues)
	}

	if ok {
		report.WriteString("結果：四語一致 ✓\n")
	} else {
		report.WriteString("結果：存在不一致，請依上方清單修正\n")
	}
	return ok, report.String(), nil
}

// nonEmptyMessages 回傳只含非空值的鍵集合，供「空值」檢查使用。
func nonEmptyMessages(messages map[string]string) map[string]string {
	nonEmpty := make(map[string]string, len(messages))
	for key, value := range messages {
		if value != "" {
			nonEmpty[key] = value
		}
	}
	return nonEmpty
}

// keysNotIn 回傳 order 中不存在於 set 的鍵（保持 order 順序）。
func keysNotIn(order []string, set map[string]string) []string {
	var missing []string
	for _, key := range order {
		if _, ok := set[key]; !ok {
			missing = append(missing, key)
		}
	}
	return missing
}

// orderIssues 比較兩份鍵順序在共同鍵上的相對順序，回傳不符位置的描述。
func orderIssues(baseKeys, otherKeys []string, baseMessages, otherMessages map[string]string) []string {
	expected := make([]string, 0, len(baseKeys))
	for _, key := range baseKeys {
		if _, ok := otherMessages[key]; ok {
			expected = append(expected, key)
		}
	}
	actual := make([]string, 0, len(otherKeys))
	for _, key := range otherKeys {
		if _, ok := baseMessages[key]; ok {
			actual = append(actual, key)
		}
	}
	var issues []string
	for i := range expected {
		if i < len(actual) && expected[i] == actual[i] {
			continue
		}
		actualKey := "<缺>"
		if i < len(actual) {
			actualKey = actual[i]
		}
		issues = append(issues, fmt.Sprintf("第 %d 個鍵：期望 %q，實際 %q", i, expected[i], actualKey))
	}
	return issues
}

// placeholderIssues 比較共同鍵的 {name} 佔位符集合（含出現次數）。
func placeholderIssues(baseKeys []string, baseMessages, otherMessages map[string]string) []string {
	var issues []string
	for _, key := range baseKeys {
		baseValue, ok := baseMessages[key]
		if !ok {
			continue
		}
		otherValue, ok := otherMessages[key]
		if !ok {
			continue // 缺鍵由 keysNotIn 回報
		}
		want := strings.Join(placeholderNames(baseValue), ",")
		got := strings.Join(placeholderNames(otherValue), ",")
		if want != got {
			issues = append(issues, fmt.Sprintf("%s：zh-Hans [%s]，本語 [%s]", key, want, got))
		}
	}
	return issues
}

// placeholderNames 取出文案中的 {name} 佔位符名稱（排序後回傳，供比較）。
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

// readLocaleFile 讀取並嚴格解析一份語系 JSON，同時保留鍵的檔案順序。
func readLocaleFile(path string) ([]string, map[string]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, fmt.Errorf("無法讀取 %s：%w", path, err)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	token, err := dec.Token()
	if err != nil {
		return nil, nil, fmt.Errorf("%s 不是合法 JSON：%w", path, err)
	}
	if delim, ok := token.(json.Delim); !ok || delim != '{' {
		return nil, nil, fmt.Errorf("%s 的頂層必須是 JSON 物件", path)
	}
	order := make([]string, 0, 256)
	messages := make(map[string]string, 256)
	for dec.More() {
		keyToken, err := dec.Token()
		if err != nil {
			return nil, nil, fmt.Errorf("%s 解析失敗：%w", path, err)
		}
		key, ok := keyToken.(string)
		if !ok {
			return nil, nil, fmt.Errorf("%s 的鍵不是字串：%v", path, keyToken)
		}
		if _, exists := messages[key]; exists {
			return nil, nil, fmt.Errorf("%s 有重複鍵 %q", path, key)
		}
		var value string
		if err := dec.Decode(&value); err != nil {
			return nil, nil, fmt.Errorf("%s 的鍵 %q 不是字串值：%w", path, key, err)
		}
		order = append(order, key)
		messages[key] = value
	}
	if _, err := dec.Token(); err != nil { // 消耗收尾的 '}'
		return nil, nil, fmt.Errorf("%s 物件未正確結束：%w", path, err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, nil, fmt.Errorf("%s 在 JSON 物件後仍有殘餘內容", path)
	}
	return order, messages, nil
}

// printIssues 在報告中以縮排列出前 10 個問題。
func printIssues(report *strings.Builder, label string, issues []string) {
	if len(issues) == 0 {
		return
	}
	fmt.Fprintf(report, "      %s：%s\n", label, joinHead(issues, 10))
}

// joinHead 以逗號連接前 n 個元素，超過時附上總數提示。
func joinHead(values []string, n int) string {
	if len(values) <= n {
		return strings.Join(values, ", ")
	}
	return fmt.Sprintf("%s …（共 %d 個）", strings.Join(values[:n], ", "), len(values))
}

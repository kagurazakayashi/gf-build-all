// Package ini 提供輕量 INI 設定檔的解析、查詢與覆寫能力。
//
// 本套件只依賴標準函式庫，支援下列語法與特性：
//   - [section] 區段標題（同名區段可重複出現，內容會合併）；
//   - key = value 鍵值對，值的內容可以再包含等號；
//   - 以 ";" 或 "#" 開頭（含行首空白）的註解行；
//   - UTF-8 BOM 與 CRLF、LF 換行；
//   - 查詢時區段名稱與鍵名皆不區分大小寫。
//
// File.Sections 內部一律以小寫形式儲存區段名稱與鍵名，方便不區分大小寫
// 的查詢；原始檔案的排版（註解、空白、未知鍵）只在 OverrideFile 中逐行
// 保留，Parse 解析後不保留。
package ini

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// File 表示一個已解析的 INI 設定檔。
//
// Sections 以「小寫區段名稱 →（小寫鍵名 → 原始值）」的兩層映射儲存；
// 未屬於任何區段的鍵（全域鍵）會放在以空字串為名的區段中。Order 依檔案
// 出現順序記錄區段名稱（保留原始大小寫，同名區段只記一次），供介面顯示
// 或除錯使用。
type File struct {
	Path     string
	Sections map[string]map[string]string
	Order    []string
}

// Parse 讀取並解析指定路徑的 INI 設定檔。
//
// 檔案不存在或無法讀取時回傳錯誤；語法上無法辨識的行（缺少區段、缺少
// 分隔符號或鍵名為空）會被忽略，不會中斷解析。
func Parse(path string) (*File, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("讀取 INI 設定檔失敗：%w", err)
	}

	f := &File{
		Path:     path,
		Sections: make(map[string]map[string]string),
	}
	seen := make(map[string]bool)

	current := "" // 目前所在區段的小寫名稱；空字串代表全域。
	for _, raw := range splitLines(stripBOM(string(data))) {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, ";") || strings.HasPrefix(line, "#") {
			continue
		}

		if name, ok := parseSectionHeader(line); ok {
			current = strings.ToLower(name)
			if !seen[current] {
				seen[current] = true
				f.Order = append(f.Order, name)
			}
			if f.Sections[current] == nil {
				f.Sections[current] = make(map[string]string)
			}
			continue
		}

		key, value, ok := splitKeyValue(line)
		if !ok {
			continue
		}
		if f.Sections[current] == nil {
			f.Sections[current] = make(map[string]string)
		}
		f.Sections[current][strings.ToLower(key)] = value
	}
	return f, nil
}

// Get 取得指定區段與鍵的值；查詢不區分大小寫，找不到時回傳空字串。
// 對 nil 的 File 呼叫會安全地回傳空字串。
func (f *File) Get(section, key string) string {
	if f == nil {
		return ""
	}
	sec, ok := f.Sections[strings.ToLower(strings.TrimSpace(section))]
	if !ok {
		return ""
	}
	return sec[strings.ToLower(strings.TrimSpace(key))]
}

// OnOff 將指定鍵的值解讀為開關旗標。
//
// 可接受的值為 on/1/true/yes/enable/enabled（真）與
// off/0/false/no/disable/disabled（假）；鍵不存在、值為空或無法辨識時
// 回傳 def。
func (f *File) OnOff(section, key string, def bool) bool {
	switch strings.ToLower(strings.TrimSpace(f.Get(section, key))) {
	case "on", "1", "true", "yes", "enable", "enabled":
		return true
	case "off", "0", "false", "no", "disable", "disabled":
		return false
	default:
		return def
	}
}

// Int 將指定鍵的值解讀為整數；鍵不存在、值為空或不是合法整數時回傳 def。
func (f *File) Int(section, key string, def int) int {
	text := strings.TrimSpace(f.Get(section, key))
	if text == "" {
		return def
	}
	n, err := strconv.Atoi(text)
	if err != nil {
		return def
	}
	return n
}

// Subsections 依檔案出現順序回傳所有區段名稱（保留原始大小寫，不含全域
// 區段）。回傳的是副本，呼叫端可以任意修改而不影響 File。
func (f *File) Subsections() []string {
	if f == nil || len(f.Order) == 0 {
		return nil
	}
	return append([]string(nil), f.Order...)
}

// ParseTags 將以逗號分隔的標籤字串拆成切片：去除前後空白、忽略空項目，
// 並保留第一次出現的順序去重。輸入為空時回傳空切片。
func ParseTags(text string) []string {
	tags := make([]string, 0)
	seen := make(map[string]bool)
	for _, part := range strings.Split(text, ",") {
		tag := strings.TrimSpace(part)
		if tag == "" || seen[tag] {
			continue
		}
		seen[tag] = true
		tags = append(tags, tag)
	}
	return tags
}

// OverrideFile 將 srcPath 的原文複製到 dstPath，並套用 overrides 中的覆寫
// 值；srcPath 指向的檔案不會被修改（若兩者指向同一檔案則回傳錯誤）。
//
// overrides 的鍵格式為 "section.key"（例如 "project.name"），區段名稱與
// 鍵名皆不區分大小寫；不含點號的鍵視為全域鍵（不屬於任何區段）。覆寫值
// 不得包含換行字元。
//
// 行為規則：
//   - 原檔的註解、空白行、未知鍵與排版一律保留，只有被覆寫的鍵值行會以
//     「鍵 = 值」的標準格式重寫；
//   - 若鍵已存在於對應區段，會替換該區段中所有同名鍵（確保解析後生效的
//     是最後一次出現的值）；
//   - 若鍵不存在，會追加到對應區段最後一個鍵值行之後；區段不存在時，在
//     檔尾新增該區段；全域鍵不存在時，會插入到第一個區段標題之前。
func OverrideFile(srcPath, dstPath string, overrides map[string]string) error {
	if strings.TrimSpace(srcPath) == "" || strings.TrimSpace(dstPath) == "" {
		return errors.New("來源與目的路徑皆不得為空字串")
	}
	if isSamePath(srcPath, dstPath) {
		return errors.New("來源與目的路徑相同，拒絕覆寫來源檔案")
	}

	srcData, err := os.ReadFile(srcPath)
	if err != nil {
		return fmt.Errorf("讀取來源 INI 設定檔失敗：%w", err)
	}
	entries, err := parseOverrides(overrides)
	if err != nil {
		return err
	}

	text := stripBOM(string(srcData))
	hasBOM := strings.HasPrefix(string(srcData), "\ufeff")
	newline := "\n"
	if strings.Contains(text, "\r\n") {
		newline = "\r\n"
	}
	lines := splitLines(text)

	// 第一階段：找出各區段區塊的位置，供追加時定位使用。
	blocks := collectBlocks(lines)

	// 第二階段：逐行套用「已存在鍵」的覆寫。
	applied := make(map[string]bool)
	current := ""
	for i, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, ";") || strings.HasPrefix(line, "#") {
			continue
		}
		if name, ok := parseSectionHeader(line); ok {
			current = strings.ToLower(name)
			continue
		}
		key, _, ok := splitKeyValue(line)
		if !ok {
			continue
		}
		keyLower := strings.ToLower(key)
		for idx := range entries {
			e := &entries[idx]
			if e.section != current || e.key != keyLower {
				continue
			}
			lines[i] = key + " = " + e.value
			applied[e.rawKey] = true
		}
	}

	// 第三階段：追加尚未出現的鍵。
	if err := appendMissingOverrides(&lines, entries, applied, blocks); err != nil {
		return err
	}

	out := strings.Join(lines, newline)
	if hasBOM {
		out = "\ufeff" + out
	}

	perm := os.FileMode(0o644)
	if info, statErr := os.Stat(srcPath); statErr == nil {
		perm = info.Mode().Perm()
	}
	return writeFileAtomic(dstPath, []byte(out), perm)
}

// overrideEntry 表示一條待套用的覆寫設定。
type overrideEntry struct {
	rawKey      string // 呼叫端提供的原始鍵（用於追蹤是否已套用）。
	sectionText string // 原始大小寫的區段名稱；空字串表示全域鍵。
	section     string // 小寫區段名稱。
	keyText     string // 原始大小寫的鍵名。
	key         string // 小寫鍵名。
	value       string // 覆寫值。
}

// parseOverrides 解析並驗證覆寫表，回傳依鍵排序的項目，確保輸出穩定。
func parseOverrides(overrides map[string]string) ([]overrideEntry, error) {
	rawKeys := make([]string, 0, len(overrides))
	for k := range overrides {
		rawKeys = append(rawKeys, k)
	}
	sort.Strings(rawKeys)

	entries := make([]overrideEntry, 0, len(rawKeys))
	for _, raw := range rawKeys {
		value := overrides[raw]
		if strings.ContainsAny(value, "\r\n") {
			return nil, fmt.Errorf("覆寫值不得包含換行字元（鍵 %q）", raw)
		}
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" {
			return nil, errors.New("覆寫鍵不得為空字串")
		}
		sectionText, keyText := "", trimmed
		if before, after, found := strings.Cut(trimmed, "."); found {
			sectionText = strings.TrimSpace(before)
			keyText = strings.TrimSpace(after)
		}
		if keyText == "" {
			return nil, fmt.Errorf("覆寫鍵格式錯誤：%q（應為 section.key）", raw)
		}
		entries = append(entries, overrideEntry{
			rawKey:      raw,
			sectionText: sectionText,
			section:     strings.ToLower(sectionText),
			keyText:     keyText,
			key:         strings.ToLower(keyText),
			value:       value,
		})
	}
	return entries, nil
}

// sectionBlock 描述一個區段區塊在行陣列中的範圍，end 為不包含的上界。
type sectionBlock struct {
	section string
	start   int
	end     int
}

// collectBlocks 掃描行陣列，回傳所有區段區塊（同名區段可能有多個）。
func collectBlocks(lines []string) []sectionBlock {
	blocks := make([]sectionBlock, 0)
	current := -1
	currentName := ""
	for i, raw := range lines {
		line := strings.TrimSpace(raw)
		if name, ok := parseSectionHeader(line); ok {
			if current >= 0 {
				blocks = append(blocks, sectionBlock{section: currentName, start: current, end: i})
			}
			current = i
			currentName = strings.ToLower(name)
		}
	}
	if current >= 0 {
		blocks = append(blocks, sectionBlock{section: currentName, start: current, end: len(lines)})
	}
	return blocks
}

// appendMissingOverrides 將尚未套用的覆寫鍵插入行陣列。
//
// 已存在的區段會插在該區段最後一個鍵值行之後（同名區段以最後一個區塊為
// 準，符合「後者覆蓋前者」的解析語意）；不存在的區段會在檔尾新增；全域
// 鍵則插入第一個區段標題之前。
func appendMissingOverrides(lines *[]string, entries []overrideEntry, applied map[string]bool, blocks []sectionBlock) error {
	type insertion struct {
		index int
		lines []string
	}
	insertions := make([]insertion, 0)
	newSections := make(map[string][]overrideEntry)
	newSectionOrder := make([]string, 0)
	globals := make([]overrideEntry, 0)
	var globalFallback []overrideEntry

	lastBlock := make(map[string]sectionBlock)
	for _, b := range blocks {
		lastBlock[b.section] = b
	}

	for _, e := range entries {
		if applied[e.rawKey] {
			continue
		}
		if e.section == "" {
			globals = append(globals, e)
			continue
		}
		if b, ok := lastBlock[e.section]; ok {
			at := lastKeyLineIndex(*lines, b) + 1
			insertions = append(insertions, insertion{
				index: at,
				lines: []string{e.keyText + " = " + e.value},
			})
			continue
		}
		key := strings.ToLower(e.sectionText)
		if _, ok := newSections[key]; !ok {
			newSectionOrder = append(newSectionOrder, e.sectionText)
		}
		newSections[key] = append(newSections[key], e)
	}

	if len(globals) > 0 {
		firstSection := -1
		for i := range *lines {
			if _, ok := parseSectionHeader(strings.TrimSpace((*lines)[i])); ok {
				firstSection = i
				break
			}
		}
		globalLines := make([]string, 0, len(globals)+1)
		for _, e := range globals {
			globalLines = append(globalLines, e.keyText+" = "+e.value)
		}
		if firstSection >= 0 {
			globalLines = append(globalLines, "")
			insertions = append(insertions, insertion{index: firstSection, lines: globalLines})
			globals = nil
		} else {
			globalFallback = globals
		}
	}

	// 由後往前插入，避免索引位移。
	sort.SliceStable(insertions, func(i, j int) bool { return insertions[i].index > insertions[j].index })
	for _, ins := range insertions {
		if ins.index < 0 || ins.index > len(*lines) {
			return fmt.Errorf("內部錯誤：覆寫插入位置 %d 超出範圍", ins.index)
		}
		*lines = insertAt(*lines, ins.index, ins.lines)
	}

	if len(globalFallback) > 0 {
		chunk := make([]string, 0, len(globalFallback))
		for _, e := range globalFallback {
			chunk = append(chunk, e.keyText+" = "+e.value)
		}
		*lines = appendTail(*lines, chunk)
	}

	for _, name := range newSectionOrder {
		chunk := []string{"", "[" + name + "]"}
		for _, e := range newSections[strings.ToLower(name)] {
			chunk = append(chunk, e.keyText+" = "+e.value)
		}
		*lines = appendTail(*lines, chunk)
	}
	return nil
}

// lastKeyLineIndex 回傳指定區段區塊中最後一個鍵值行的索引；若區段內沒有
// 鍵值行，則回傳區段標題的索引（呼叫端會在其後插入）。
func lastKeyLineIndex(lines []string, b sectionBlock) int {
	for i := b.end - 1; i > b.start; i-- {
		line := strings.TrimSpace(lines[i])
		if line == "" || strings.HasPrefix(line, ";") || strings.HasPrefix(line, "#") {
			continue
		}
		if _, ok := parseSectionHeader(line); ok {
			continue
		}
		if _, _, ok := splitKeyValue(line); ok {
			return i
		}
	}
	return b.start
}

// insertAt 在 index 位置插入 chunk，回傳新的行陣列（不修改輸入）。
func insertAt(lines []string, index int, chunk []string) []string {
	out := make([]string, 0, len(lines)+len(chunk))
	out = append(out, lines[:index]...)
	out = append(out, chunk...)
	out = append(out, lines[index:]...)
	return out
}

// appendTail 將 chunk 追加到行陣列尾部，並確保輸出以換行結尾。
//
// lines 若以代表檔尾換行的空字串結尾，會先把該空字串移出再追加，最後再
// 補回一個空字串，讓 Join 後仍保有檔尾換行。
func appendTail(lines []string, chunk []string) []string {
	if len(lines) == 0 {
		return append(append([]string(nil), chunk...), "")
	}
	trimmed := lines
	if trimmed[len(trimmed)-1] == "" {
		trimmed = trimmed[:len(trimmed)-1]
	}
	out := make([]string, 0, len(trimmed)+len(chunk)+1)
	out = append(out, trimmed...)
	out = append(out, chunk...)
	return append(out, "")
}

// parseSectionHeader 判斷一行是否為區段標題，並回傳去除括號與空白後的名稱。
func parseSectionHeader(line string) (string, bool) {
	if len(line) < 3 || line[0] != '[' || line[len(line)-1] != ']' {
		return "", false
	}
	name := strings.TrimSpace(line[1 : len(line)-1])
	if name == "" {
		return "", false
	}
	return name, true
}

// splitKeyValue 依第一個等號（沒有等號時退回第一個冒號）切分鍵與值。
// 值內容中的等號或冒號不會被切分，且值的前後空白會被去除。
func splitKeyValue(line string) (string, string, bool) {
	sep := strings.IndexByte(line, '=')
	if sep < 0 {
		sep = strings.IndexByte(line, ':')
	}
	if sep < 0 {
		return "", "", false
	}
	key := strings.TrimSpace(line[:sep])
	if key == "" {
		return "", "", false
	}
	return key, strings.TrimSpace(line[sep+1:]), true
}

// splitLines 將文字切成行，同時相容 CRLF 與單獨的 CR 換行。
// 回傳結果不含換行字元；檔尾若有換行，最後一個元素會是空字串。
func splitLines(text string) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	return strings.Split(text, "\n")
}

// stripBOM 移除字串開頭的 UTF-8 BOM。
func stripBOM(text string) string {
	return strings.TrimPrefix(text, "\ufeff")
}

// isSamePath 判斷兩個路徑是否指向同一個檔案。
func isSamePath(a, b string) bool {
	if infoA, err := os.Stat(a); err == nil {
		if infoB, err := os.Stat(b); err == nil {
			return os.SameFile(infoA, infoB)
		}
	}
	absA, errA := filepath.Abs(a)
	absB, errB := filepath.Abs(b)
	if errA != nil || errB != nil {
		return false
	}
	return strings.EqualFold(filepath.Clean(absA), filepath.Clean(absB))
}

// writeFileAtomic 先寫入同目錄的暫存檔，再以重新命名方式原子替換目的檔。
func writeFileAtomic(dstPath string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(dstPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("建立目的目錄失敗：%w", err)
	}
	tmp, err := os.CreateTemp(dir, ".ini-override-*.tmp")
	if err != nil {
		return fmt.Errorf("建立暫存檔失敗：%w", err)
	}
	tmpName := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return fmt.Errorf("寫入暫存檔失敗：%w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("關閉暫存檔失敗：%w", err)
	}
	if err := os.Chmod(tmpName, perm); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("設定檔案權限失敗：%w", err)
	}
	if err := os.Rename(tmpName, dstPath); err != nil {
		_ = os.Remove(tmpName)
		return fmt.Errorf("替換目的檔失敗：%w", err)
	}
	return nil
}

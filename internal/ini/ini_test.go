package ini

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeTestFile 在臨時目錄寫入測試檔案並回傳路徑。
func writeTestFile(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("寫入測試檔案失敗：%v", err)
	}
	return path
}

// mustParse 解析檔案，失敗時直接結束測試。
func mustParse(t *testing.T, path string) *File {
	t.Helper()
	f, err := Parse(path)
	if err != nil {
		t.Fatalf("Parse(%q) 失敗：%v", path, err)
	}
	return f
}

func TestParseBasic(t *testing.T) {
	content := "\ufeff" + strings.Join([]string{
		"; 這是註解",
		"# 這也是註解",
		"global = 全域值",
		"",
		"[project]",
		"; 名稱",
		"name = tongdy-backend-single",
		"tags = mqtt,mqttedit",
		"desc = 中文描述 = 含等號",
		"",
		"[build]",
		"jobs = 0",
		"analyze = on",
		"[PROJECT]",
		"name = 後者覆蓋前者",
		"",
	}, "\r\n")
	path := writeTestFile(t, "build.ini", content)

	f := mustParse(t, path)
	if f.Path != path {
		t.Errorf("Path = %q，期待 %q", f.Path, path)
	}
	if got := f.Get("project", "name"); got != "後者覆蓋前者" {
		t.Errorf("重複區段應以後者為準，得到 %q", got)
	}
	if got := f.Get("Project", "NAME"); got != "後者覆蓋前者" {
		t.Errorf("查詢應不區分大小寫，得到 %q", got)
	}
	if got := f.Get("", "global"); got != "全域值" {
		t.Errorf("全域鍵 = %q，期待 %q", got, "全域值")
	}
	if got := f.Get("project", "desc"); got != "中文描述 = 含等號" {
		t.Errorf("值內的等號應保留，得到 %q", got)
	}
	if got := f.Get("project", "missing"); got != "" {
		t.Errorf("不存在的鍵應回傳空字串，得到 %q", got)
	}

	wantOrder := []string{"project", "build"}
	gotOrder := f.Subsections()
	if len(gotOrder) != len(wantOrder) {
		t.Fatalf("Subsections() = %v，期待 %v", gotOrder, wantOrder)
	}
	for i := range wantOrder {
		if gotOrder[i] != wantOrder[i] {
			t.Errorf("Subsections()[%d] = %q，期待 %q", i, gotOrder[i], wantOrder[i])
		}
	}
}

func TestParseMissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "not-exist.ini")
	if _, err := Parse(path); err == nil {
		t.Fatal("解析不存在的檔案應回傳錯誤")
	}
}

func TestParseEmptyAndUnparsableLines(t *testing.T) {
	content := strings.Join([]string{
		"no separator line",
		"=沒有鍵",
		"[]",
		"key = 值",
		": 沒有鍵",
	}, "\n")
	f := mustParse(t, writeTestFile(t, "edge.ini", content))
	if got := f.Get("", "key"); got != "值" {
		t.Errorf("全域鍵 key = %q，期待 %q", got, "值")
	}
	if len(f.Sections) != 1 {
		t.Errorf("Sections 應只有全域區段，得到 %v", f.Sections)
	}
	if len(f.Order) != 0 {
		t.Errorf("沒有合法區段時 Order 應為空，得到 %v", f.Order)
	}
}

func TestGetOnNilFile(t *testing.T) {
	var f *File
	if got := f.Get("project", "name"); got != "" {
		t.Errorf("nil File 的 Get 應回傳空字串，得到 %q", got)
	}
	if got := f.OnOff("project", "flag", true); !got {
		t.Error("nil File 的 OnOff 應回傳預設值 true")
	}
	if got := f.Int("project", "num", 42); got != 42 {
		t.Errorf("nil File 的 Int 應回傳預設值 42，得到 %d", got)
	}
	if got := f.Subsections(); got != nil {
		t.Errorf("nil File 的 Subsections 應回傳 nil，得到 %v", got)
	}
}

func TestOnOff(t *testing.T) {
	path := writeTestFile(t, "onoff.ini", strings.Join([]string{
		"[flags]",
		"a = on",
		"b = OFF",
		"c = 1",
		"d = 0",
		"e = true",
		"f = no",
		"g = yes",
		"h = enable",
		"i = disabled",
		"j =",
		"k = maybe",
	}, "\n"))
	f := mustParse(t, path)

	cases := []struct {
		key  string
		def  bool
		want bool
	}{
		{"a", false, true},
		{"b", true, false},
		{"c", false, true},
		{"d", true, false},
		{"e", false, true},
		{"f", true, false},
		{"g", false, true},
		{"h", false, true},
		{"i", true, false},
		{"j", true, true},    // 空值 → 預設
		{"j", false, false},  // 空值 → 預設
		{"k", true, true},    // 無法辨識 → 預設
		{"k", false, false},  // 無法辨識 → 預設
		{"none", true, true}, // 鍵不存在 → 預設
	}
	for _, c := range cases {
		if got := f.OnOff("flags", c.key, c.def); got != c.want {
			t.Errorf("OnOff(flags, %q, %v) = %v，期待 %v", c.key, c.def, got, c.want)
		}
	}
}

func TestInt(t *testing.T) {
	path := writeTestFile(t, "int.ini", strings.Join([]string{
		"[build]",
		"jobs = 4",
		"serial = -1",
		"zero = 0",
		"bad = abc",
		"empty =",
	}, "\n"))
	f := mustParse(t, path)

	if got := f.Int("build", "jobs", 0); got != 4 {
		t.Errorf("jobs = %d，期待 4", got)
	}
	if got := f.Int("build", "serial", 0); got != -1 {
		t.Errorf("serial = %d，期待 -1", got)
	}
	if got := f.Int("build", "zero", 9); got != 0 {
		t.Errorf("zero = %d，期待 0", got)
	}
	if got := f.Int("build", "bad", 7); got != 7 {
		t.Errorf("非數字應回傳預設 7，得到 %d", got)
	}
	if got := f.Int("build", "empty", 7); got != 7 {
		t.Errorf("空值應回傳預設 7，得到 %d", got)
	}
	if got := f.Int("build", "missing", 7); got != 7 {
		t.Errorf("缺少鍵應回傳預設 7，得到 %d", got)
	}
}

func TestSubsectionsReturnsCopy(t *testing.T) {
	f := mustParse(t, writeTestFile(t, "sections.ini", "[one]\na = 1\n[two]\nb = 2\n"))
	got := f.Subsections()
	got[0] = "changed"
	if f.Subsections()[0] != "one" {
		t.Error("Subsections 應回傳副本，修改不應影響 File")
	}
}

func TestParseTags(t *testing.T) {
	cases := []struct {
		in   string
		want []string
	}{
		{"", []string{}},
		{"mqtt,mqttedit,alert_advanced", []string{"mqtt", "mqttedit", "alert_advanced"}},
		{" a , b ,, a , c ", []string{"a", "b", "c"}},
		{",,,", []string{}},
		{"單一標籤", []string{"單一標籤"}},
		{"x, X, x", []string{"x", "X"}},
	}
	for _, c := range cases {
		got := ParseTags(c.in)
		if len(got) != len(c.want) {
			t.Errorf("ParseTags(%q) = %v，期待 %v", c.in, got, c.want)
			continue
		}
		for i := range c.want {
			if got[i] != c.want[i] {
				t.Errorf("ParseTags(%q)[%d] = %q，期待 %q", c.in, i, got[i], c.want[i])
			}
		}
	}
}

func TestOverrideFileReplaceExistingKey(t *testing.T) {
	src := strings.Join([]string{
		"[project]",
		"; 自訂輸出名稱",
		"name = old-name",
		"; 未知鍵應保留",
		"unknown = keep-me",
		"",
		"[build]",
		"jobs = 0",
		"tags = mqtt",
		"",
	}, "\n")
	srcPath := writeTestFile(t, "src.ini", src)
	dstPath := filepath.Join(t.TempDir(), "dst.ini")

	if err := OverrideFile(srcPath, dstPath, map[string]string{
		"project.name": "tongdy-backend-single",
		"build.tags":   "mqtt,mqttedit",
	}); err != nil {
		t.Fatalf("OverrideFile 失敗：%v", err)
	}

	after, err := os.ReadFile(srcPath)
	if err != nil {
		t.Fatalf("讀取來源檔失敗：%v", err)
	}
	if string(after) != src {
		t.Errorf("來源檔不應被修改，實際內容：\n%s", after)
	}

	data, err := os.ReadFile(dstPath)
	if err != nil {
		t.Fatalf("讀取目的檔失敗：%v", err)
	}
	got := string(data)
	for _, want := range []string{
		"; 自訂輸出名稱",
		"name = tongdy-backend-single",
		"unknown = keep-me",
		"jobs = 0",
		"tags = mqtt,mqttedit",
		"[build]",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("目的檔應包含 %q，實際內容：\n%s", want, got)
		}
	}
	if strings.Contains(got, "old-name") {
		t.Errorf("舊值應被替換，實際內容：\n%s", got)
	}

	f, err := Parse(dstPath)
	if err != nil {
		t.Fatalf("解析目的檔失敗：%v", err)
	}
	if f.Get("project", "name") != "tongdy-backend-single" {
		t.Errorf("解析後 project.name = %q", f.Get("project", "name"))
	}
}

func TestOverrideFileAppendMissingKeyToSection(t *testing.T) {
	src := strings.Join([]string{
		"[project]",
		"name = demo",
		"",
		"; 下一個區段",
		"[platform]",
		"target = windows/amd64",
	}, "\n")
	srcPath := writeTestFile(t, "src.ini", src)
	dstPath := filepath.Join(t.TempDir(), "dst.ini")

	if err := OverrideFile(srcPath, dstPath, map[string]string{
		"project.appver": "3.9.0",
	}); err != nil {
		t.Fatalf("OverrideFile 失敗：%v", err)
	}

	data, _ := os.ReadFile(dstPath)
	got := string(data)
	if !strings.Contains(got, "name = demo\nappver = 3.9.0\n") {
		t.Errorf("新鍵應追加在 project 區段最後一個鍵之後，實際內容：\n%s", got)
	}
	f := mustParse(t, dstPath)
	if f.Get("project", "appver") != "3.9.0" {
		t.Errorf("project.appver = %q，期待 3.9.0", f.Get("project", "appver"))
	}
	if f.Get("platform", "target") != "windows/amd64" {
		t.Errorf("platform.target 應保留，得到 %q", f.Get("platform", "target"))
	}
}

func TestOverrideFileAppendNewSection(t *testing.T) {
	src := "[project]\nname = demo\n"
	srcPath := writeTestFile(t, "src.ini", src)
	dstPath := filepath.Join(t.TempDir(), "dst.ini")

	if err := OverrideFile(srcPath, dstPath, map[string]string{
		"desktop.appcategory": "Development",
	}); err != nil {
		t.Fatalf("OverrideFile 失敗：%v", err)
	}

	f := mustParse(t, dstPath)
	if got := f.Get("desktop", "appcategory"); got != "Development" {
		t.Errorf("新增區段 desktop.appcategory = %q，期待 Development", got)
	}
	data, _ := os.ReadFile(dstPath)
	if !strings.HasSuffix(string(data), "\n") {
		t.Errorf("目的檔應以換行結尾，實際內容：%q", string(data))
	}
}

func TestOverrideFileGlobalKey(t *testing.T) {
	src := "; 開頭註解\n[project]\nname = demo\n"
	srcPath := writeTestFile(t, "src.ini", src)
	dstPath := filepath.Join(t.TempDir(), "dst.ini")

	if err := OverrideFile(srcPath, dstPath, map[string]string{
		"language": "zh-Hans",
	}); err != nil {
		t.Fatalf("OverrideFile 失敗：%v", err)
	}
	f := mustParse(t, dstPath)
	if got := f.Get("", "language"); got != "zh-Hans" {
		t.Errorf("全域鍵 language = %q，期待 zh-Hans", got)
	}

	// 檔案沒有區段時，全域鍵應追加到檔尾。
	src2Path := writeTestFile(t, "src2.ini", "a = 1")
	dst2Path := filepath.Join(t.TempDir(), "dst2.ini")
	if err := OverrideFile(src2Path, dst2Path, map[string]string{"b": "2"}); err != nil {
		t.Fatalf("OverrideFile 失敗：%v", err)
	}
	f2 := mustParse(t, dst2Path)
	if f2.Get("", "a") != "1" || f2.Get("", "b") != "2" {
		t.Errorf("無區段檔案的全域鍵解析結果錯誤：a=%q b=%q", f2.Get("", "a"), f2.Get("", "b"))
	}
}

func TestOverrideFileDuplicateSections(t *testing.T) {
	src := "[project]\nname = first\n[project]\nname = second\n"
	srcPath := writeTestFile(t, "src.ini", src)
	dstPath := filepath.Join(t.TempDir(), "dst.ini")

	if err := OverrideFile(srcPath, dstPath, map[string]string{
		"project.name": "override",
	}); err != nil {
		t.Fatalf("OverrideFile 失敗：%v", err)
	}
	data, _ := os.ReadFile(dstPath)
	if strings.Contains(string(data), "first") || strings.Contains(string(data), "second") {
		t.Errorf("重複區段中的所有同名鍵都應被覆寫，實際內容：\n%s", data)
	}
	if got := strings.Count(string(data), "name = override"); got != 2 {
		t.Errorf("應有 2 行被覆寫，得到 %d 行，內容：\n%s", got, data)
	}
	f := mustParse(t, dstPath)
	if f.Get("project", "name") != "override" {
		t.Errorf("解析後 project.name = %q", f.Get("project", "name"))
	}
}

func TestOverrideFilePreservesBOMAndCRLF(t *testing.T) {
	src := "\ufeff[project]\r\nname = old\r\n"
	srcPath := writeTestFile(t, "src.ini", src)
	dstPath := filepath.Join(t.TempDir(), "dst.ini")

	if err := OverrideFile(srcPath, dstPath, map[string]string{
		"project.name": "新名稱",
	}); err != nil {
		t.Fatalf("OverrideFile 失敗：%v", err)
	}
	data, _ := os.ReadFile(dstPath)
	text := string(data)
	if !strings.HasPrefix(text, "\ufeff") {
		t.Errorf("應保留 UTF-8 BOM，實際開頭：%q", text[:3])
	}
	if !strings.Contains(text, "name = 新名稱\r\n") {
		t.Errorf("應保留 CRLF 換行與 UTF-8 值，實際內容：%q", text)
	}
	if strings.Contains(strings.ReplaceAll(text, "\r\n", ""), "\n") {
		t.Errorf("不應混入 LF 換行，實際內容：%q", text)
	}
}

func TestOverrideFileLFOnly(t *testing.T) {
	srcPath := writeTestFile(t, "src.ini", "[project]\nname = old\n")
	dstPath := filepath.Join(t.TempDir(), "dst.ini")
	if err := OverrideFile(srcPath, dstPath, map[string]string{"project.appver": "1.0.0"}); err != nil {
		t.Fatalf("OverrideFile 失敗：%v", err)
	}
	data, _ := os.ReadFile(dstPath)
	if strings.Contains(string(data), "\r") {
		t.Errorf("來源為 LF 時不應產生 CR，實際內容：%q", string(data))
	}
}

func TestOverrideFileEmptyOverridesCopies(t *testing.T) {
	src := "\ufeff; 註解\r\n[project]\r\nname = demo\r\n"
	srcPath := writeTestFile(t, "src.ini", src)
	dstPath := filepath.Join(t.TempDir(), "dst.ini")
	if err := OverrideFile(srcPath, dstPath, nil); err != nil {
		t.Fatalf("OverrideFile 失敗：%v", err)
	}
	data, _ := os.ReadFile(dstPath)
	if string(data) != src {
		t.Errorf("無覆寫時應完整複製原文，得到 %q", string(data))
	}
}

func TestOverrideFileSamePathRejected(t *testing.T) {
	srcPath := writeTestFile(t, "same.ini", "[project]\nname = demo\n")
	err := OverrideFile(srcPath, srcPath, map[string]string{"project.name": "x"})
	if err == nil {
		t.Fatal("來源與目的相同時應回傳錯誤")
	}
}

func TestOverrideFileInvalidInput(t *testing.T) {
	srcPath := writeTestFile(t, "src.ini", "[project]\nname = demo\n")
	dstPath := filepath.Join(t.TempDir(), "dst.ini")

	if err := OverrideFile("", dstPath, nil); err == nil {
		t.Error("空來源路徑應回傳錯誤")
	}
	if err := OverrideFile(srcPath, "", nil); err == nil {
		t.Error("空目的路徑應回傳錯誤")
	}
	if err := OverrideFile(srcPath, dstPath, map[string]string{"": "x"}); err == nil {
		t.Error("空覆寫鍵應回傳錯誤")
	}
	if err := OverrideFile(srcPath, dstPath, map[string]string{"project.name": "a\nb"}); err == nil {
		t.Error("覆寫值含換行時應回傳錯誤")
	}
	if err := OverrideFile(srcPath, dstPath, map[string]string{"project.": "x"}); err == nil {
		t.Error("缺少鍵名的覆寫鍵應回傳錯誤")
	}
}

func TestOverrideFileCreatesParentDir(t *testing.T) {
	srcPath := writeTestFile(t, "src.ini", "[project]\nname = demo\n")
	dstPath := filepath.Join(t.TempDir(), "nested", "deep", "dst.ini")
	if err := OverrideFile(srcPath, dstPath, map[string]string{"project.name": "x"}); err != nil {
		t.Fatalf("OverrideFile 應自動建立目的目錄：%v", err)
	}
	if _, err := os.Stat(dstPath); err != nil {
		t.Errorf("目的檔不存在：%v", err)
	}
}

func TestOverrideFileWindowsPathValue(t *testing.T) {
	srcPath := writeTestFile(t, "src.ini", "[desktop]\nappicon =\n")
	dstPath := filepath.Join(t.TempDir(), "dst.ini")
	override := `C:\專案\ico\icon.png`
	if err := OverrideFile(srcPath, dstPath, map[string]string{"desktop.appicon": override}); err != nil {
		t.Fatalf("OverrideFile 失敗：%v", err)
	}
	f := mustParse(t, dstPath)
	if got := f.Get("desktop", "appicon"); got != override {
		t.Errorf("Windows 路徑值 = %q，期待 %q", got, override)
	}
}

func TestOverrideFileUppercaseVariantSection(t *testing.T) {
	src := "[Project]\nNAME = old\n"
	srcPath := writeTestFile(t, "src.ini", src)
	dstPath := filepath.Join(t.TempDir(), "dst.ini")
	if err := OverrideFile(srcPath, dstPath, map[string]string{"project.name": "new"}); err != nil {
		t.Fatalf("OverrideFile 失敗：%v", err)
	}
	data, _ := os.ReadFile(dstPath)
	if !strings.Contains(string(data), "NAME = new") {
		t.Errorf("應保留原鍵名大小寫，實際內容：\n%s", data)
	}
}

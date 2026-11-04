package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

// supported 檢查語言代碼是否為四種支援語言之一。
func supportedLanguage(lang string) bool {
	switch lang {
	case LanguageZhHans, LanguageZhHant, LanguageEn, LanguageJa:
		return true
	default:
		return false
	}
}

func TestDefault(t *testing.T) {
	c := Default()
	if c.Version != CurrentVersion {
		t.Errorf("Version = %d，期待 %d", c.Version, CurrentVersion)
	}
	if !supportedLanguage(c.Language) {
		t.Errorf("Language = %q，應為支援的語言代碼之一", c.Language)
	}
	if c.Theme != ThemeSystem {
		t.Errorf("Theme = %q，期待 %q", c.Theme, ThemeSystem)
	}
	if c.Window.Width != DefaultWindowWidth || c.Window.Height != DefaultWindowHeight {
		t.Errorf("Window 尺寸 = %dx%d，期待 %dx%d",
			c.Window.Width, c.Window.Height, DefaultWindowWidth, DefaultWindowHeight)
	}
	if c.Limits.LogLines != DefaultLogLines {
		t.Errorf("LogLines = %d，期待 %d", c.Limits.LogLines, DefaultLogLines)
	}
	if !c.Limits.KeepLogFiles {
		t.Error("KeepLogFiles 預設應為 true")
	}
	if c.Projects == nil {
		t.Error("Projects 應為空切片而非 nil")
	}
	if c.InstallTarget != "" || c.Active != "" {
		t.Errorf("InstallTarget 與 Active 預設應為空字串，得到 %q / %q", c.InstallTarget, c.Active)
	}
}

func TestDefaultPath(t *testing.T) {
	path, err := DefaultPath()
	if err != nil {
		t.Fatalf("DefaultPath 失敗：%v", err)
	}
	if !filepath.IsAbs(path) {
		t.Errorf("DefaultPath 應為絕對路徑，得到 %q", path)
	}
	if filepath.Base(path) != "config.json" {
		t.Errorf("DefaultPath 檔名應為 config.json，得到 %q", path)
	}
}

func TestLoadMissingFileReturnsDefault(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	c, err := Load(path)
	if err != nil {
		t.Fatalf("檔案不存在時不應回傳錯誤，得到 %v", err)
	}
	if c == nil {
		t.Fatal("檔案不存在時應回傳預設設定而非 nil")
	}
	if !reflect.DeepEqual(*c, Default()) {
		t.Errorf("檔案不存在時應回傳 Default()，得到 %+v", *c)
	}
}

func TestLoadCorruptJSONBacksUp(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	corrupt := `{"version": 1, "language": `
	if err := os.WriteFile(path, []byte(corrupt), 0o600); err != nil {
		t.Fatalf("寫入損毀設定檔失敗：%v", err)
	}

	c, err := Load(path)
	if err == nil {
		t.Fatal("JSON 損毀時應回傳說明性錯誤")
	}
	if !strings.Contains(err.Error(), "損毀") {
		t.Errorf("錯誤訊息應說明 JSON 損毀，得到 %v", err)
	}
	if c == nil {
		t.Fatal("JSON 損毀時仍應回傳可用的預設設定")
	}
	if !reflect.DeepEqual(*c, Default()) {
		t.Errorf("JSON 損毀時應回傳 Default()，得到 %+v", *c)
	}

	// 備份檔名格式為 <path>.bak-yyyyMMdd-HHmmss。
	matches, globErr := filepath.Glob(path + ".bak-*")
	if globErr != nil {
		t.Fatalf("Glob 失敗：%v", globErr)
	}
	if len(matches) != 1 {
		t.Fatalf("應恰好有一個時間戳備份檔，得到 %v", matches)
	}
	if base := filepath.Base(matches[0]); len(base) != len("config.json.bak-20060102-150405") {
		t.Errorf("備份檔名格式不符預期：%q", base)
	}
	data, bakErr := os.ReadFile(matches[0])
	if bakErr != nil {
		t.Fatalf("讀取備份失敗：%v", bakErr)
	}
	if string(data) != corrupt {
		t.Errorf("備份內容 = %q，期待 %q", data, corrupt)
	}
	if _, statErr := os.Stat(path); !os.IsNotExist(statErr) {
		t.Errorf("損毀的原檔應被移走，實際 stat 結果：%v", statErr)
	}
}

func TestLoadValidNormalizes(t *testing.T) {
	jsonText := `{
		"version": 0,
		"language": "zh_CN",
		"theme": "DARK",
		"window": {"width": 0, "height": -5, "x": -100, "y": 40, "maximized": true},
		"projects": [
			{"path": "", "name": "bad"},
			{"path": "./projA", "name": " A "},
			{"path": "projA", "name": "dup"},
			{"path": "projB", "name": "B"}
		],
		"active": "./projA",
		"limits": {"log_lines": 0, "keep_log_files": false},
		"install_target": "  D:\\tools\\gf  ",
		"future_field": {"ignored": true}
	}`
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(jsonText), 0o600); err != nil {
		t.Fatalf("寫入設定檔失敗：%v", err)
	}

	c, err := Load(path)
	if err != nil {
		t.Fatalf("載入合法設定失敗：%v", err)
	}
	if c.Version != CurrentVersion {
		t.Errorf("Version = %d，期待 %d", c.Version, CurrentVersion)
	}
	if c.Language != LanguageZhHans {
		t.Errorf("zh_CN 應正規化為 zh-Hans，得到 %q", c.Language)
	}
	if c.Theme != ThemeDark {
		t.Errorf("DARK 應正規化為 dark，得到 %q", c.Theme)
	}
	if c.Window.Width != DefaultWindowWidth || c.Window.Height != DefaultWindowHeight {
		t.Errorf("視窗尺寸應補預設 1280x800，得到 %dx%d", c.Window.Width, c.Window.Height)
	}
	if c.Window.X != -100 || c.Window.Y != 40 || !c.Window.Maximized {
		t.Errorf("視窗位置與最大化旗標應保留，得到 %+v", c.Window)
	}
	if c.Limits.LogLines != DefaultLogLines {
		t.Errorf("LogLines 應補預設，得到 %d", c.Limits.LogLines)
	}
	if c.Limits.KeepLogFiles {
		t.Error("KeepLogFiles=false 應保留")
	}
	if len(c.Projects) != 2 {
		t.Fatalf("重複與空白專案應清理後剩 2 筆，得到 %d 筆：%+v", len(c.Projects), c.Projects)
	}
	if !strings.HasSuffix(c.Projects[0].Path, "projA") {
		t.Errorf("第一筆專案路徑應以 projA 結尾，得到 %q", c.Projects[0].Path)
	}
	if c.Projects[0].Name != "A" {
		t.Errorf("專案名稱應去除前後空白，得到 %q", c.Projects[0].Name)
	}
	if c.Active != c.Projects[0].Path {
		t.Errorf("Active 應對應正規化後的專案路徑，得到 %q，期待 %q", c.Active, c.Projects[0].Path)
	}
	if c.InstallTarget != `D:\tools\gf` {
		t.Errorf("InstallTarget 應去除前後空白，得到 %q", c.InstallTarget)
	}
}

func TestLoadClearsActiveWhenProjectMissing(t *testing.T) {
	jsonText := `{"version": 1, "language": "en", "theme": "light",
		"window": {"width": 1024, "height": 700},
		"projects": [{"path": "proj", "name": "p"}],
		"active": "another-proj",
		"limits": {"log_lines": 100, "keep_log_files": true}}`
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(jsonText), 0o600); err != nil {
		t.Fatalf("寫入設定檔失敗：%v", err)
	}
	c, err := Load(path)
	if err != nil {
		t.Fatalf("載入設定失敗：%v", err)
	}
	if c.Active != "" {
		t.Errorf("Active 指向不存在的專案時應清空，得到 %q", c.Active)
	}
}

func TestSaveToRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")

	c := Default()
	c.Language = LanguageEn
	c.Theme = ThemeDark
	c.Window = WindowState{Width: 1024, Height: 700, X: 10, Y: 20, Maximized: true}
	c.Limits = Limits{LogLines: 5000, KeepLogFiles: false}
	c.Projects = []ProjectRef{{Path: filepath.Join(dir, "proj"), Name: "專案"}}
	c.Active = c.Projects[0].Path
	c.InstallTarget = filepath.Join(dir, "target")

	if err := c.SaveTo(path); err != nil {
		t.Fatalf("SaveTo 失敗：%v", err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("設定檔不存在：%v", err)
	}
	if runtime.GOOS != "windows" {
		if perm := info.Mode().Perm(); perm != 0o600 {
			t.Errorf("設定檔權限 = %o，期待 600", perm)
		}
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("讀取目錄失敗：%v", err)
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tmp") {
			t.Errorf("不應殘留暫存檔：%s", e.Name())
		}
	}

	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("重新載入失敗：%v", err)
	}
	if !reflect.DeepEqual(*loaded, c) {
		t.Errorf("往返後設定不一致：\n載入 = %+v\n原始 = %+v", *loaded, c)
	}
}

func TestSaveToCreatesParentDir(t *testing.T) {
	path := filepath.Join(t.TempDir(), "a", "b", "config.json")
	c := Default()
	if err := c.SaveTo(path); err != nil {
		t.Fatalf("SaveTo 應自動建立目錄：%v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Errorf("設定檔不存在：%v", err)
	}
}

func TestAddRecentProject(t *testing.T) {
	base := t.TempDir()
	pathA := filepath.Join(base, "projA")
	pathB := filepath.Join(base, "projB")
	pathC := filepath.Join(base, "projC")

	t.Run("新增與最近優先", func(t *testing.T) {
		c := Default()
		c.AddRecentProject(pathA, "A", 5)
		c.AddRecentProject(pathB, "B", 5)
		if len(c.Projects) != 2 {
			t.Fatalf("應有 2 筆專案，得到 %d", len(c.Projects))
		}
		if c.Projects[0].Name != "B" || c.Projects[1].Name != "A" {
			t.Errorf("最近加入的專案應排最前，得到 %+v", c.Projects)
		}
	})

	t.Run("去重與大小寫不敏感", func(t *testing.T) {
		c := Default()
		c.AddRecentProject(pathA, "A", 5)
		c.AddRecentProject(strings.ToUpper(pathA), "A2", 5)
		if len(c.Projects) != 1 {
			t.Fatalf("同一路徑不應重複，得到 %+v", c.Projects)
		}
		if c.Projects[0].Name != "A2" {
			t.Errorf("重新加入時應更新名稱，得到 %q", c.Projects[0].Name)
		}
	})

	t.Run("名稱留空時保留原名稱", func(t *testing.T) {
		c := Default()
		c.AddRecentProject(pathA, "原名稱", 5)
		c.AddRecentProject(pathA, "", 5)
		if len(c.Projects) != 1 || c.Projects[0].Name != "原名稱" {
			t.Errorf("名稱留空時應保留原名稱，得到 %+v", c.Projects)
		}
	})

	t.Run("上限截斷", func(t *testing.T) {
		c := Default()
		for i := 0; i < 5; i++ {
			c.AddRecentProject(filepath.Join(base, "p"+string(rune('a'+i))), "", 3)
		}
		if len(c.Projects) != 3 {
			t.Fatalf("應截斷為 3 筆，得到 %d", len(c.Projects))
		}
		if !strings.HasSuffix(c.Projects[0].Path, "pe") {
			t.Errorf("最新專案應在最前，得到 %+v", c.Projects)
		}
	})

	t.Run("非正數上限使用預設值", func(t *testing.T) {
		c := Default()
		for i := 0; i < DefaultRecentProjects+2; i++ {
			c.AddRecentProject(filepath.Join(base, "many", string(rune('a'+i))), "", 0)
		}
		if len(c.Projects) != DefaultRecentProjects {
			t.Errorf("上限應為預設 %d，得到 %d", DefaultRecentProjects, len(c.Projects))
		}
	})

	t.Run("空路徑忽略", func(t *testing.T) {
		c := Default()
		c.AddRecentProject("   ", "x", 5)
		c.AddRecentProject(pathC, "C", 5)
		if len(c.Projects) != 1 {
			t.Errorf("空路徑應被忽略，得到 %+v", c.Projects)
		}
	})
}

func TestNormalizeIdempotent(t *testing.T) {
	c := Config{}
	c.Normalize()
	first := c
	c.Normalize()
	if !reflect.DeepEqual(first, c) {
		t.Errorf("Normalize 應為幂等：\n第一次 = %+v\n第二次 = %+v", first, c)
	}
}

func TestNormalizeBounds(t *testing.T) {
	t.Run("全部零值補預設", func(t *testing.T) {
		var c Config
		c.Normalize()
		if c.Version != CurrentVersion {
			t.Errorf("Version = %d，期待 %d", c.Version, CurrentVersion)
		}
		if c.Language != LanguageZhHans {
			t.Errorf("非法語言應歸為 zh-Hans，得到 %q", c.Language)
		}
		if c.Theme != ThemeSystem {
			t.Errorf("非法主題應歸為 system，得到 %q", c.Theme)
		}
		if c.Window.Width != DefaultWindowWidth || c.Window.Height != DefaultWindowHeight {
			t.Errorf("視窗尺寸 = %dx%d，期待 %dx%d",
				c.Window.Width, c.Window.Height, DefaultWindowWidth, DefaultWindowHeight)
		}
		if c.Limits.LogLines != DefaultLogLines {
			t.Errorf("LogLines = %d，期待 %d", c.Limits.LogLines, DefaultLogLines)
		}
	})

	t.Run("版本一律歸到目前版本", func(t *testing.T) {
		c := Default()
		c.Version = 99
		c.Normalize()
		if c.Version != CurrentVersion {
			t.Errorf("Version = %d，期待 %d", c.Version, CurrentVersion)
		}
	})

	t.Run("非法語言歸為 zh-Hans", func(t *testing.T) {
		c := Default()
		c.Language = "fr-FR"
		c.Normalize()
		if c.Language != LanguageZhHans {
			t.Errorf("Language = %q，期待 %q", c.Language, LanguageZhHans)
		}
	})

	t.Run("視窗小於下限補預設", func(t *testing.T) {
		cases := []WindowState{
			{Width: 500, Height: 700},
			{Width: 1024, Height: 400},
			{Width: 0, Height: 0},
			{Width: -100, Height: -100},
		}
		for _, window := range cases {
			c := Default()
			c.Window = window
			c.Normalize()
			if c.Window.Width != DefaultWindowWidth || c.Window.Height != DefaultWindowHeight {
				t.Errorf("視窗 %+v 應補為 %dx%d，得到 %dx%d",
					window, DefaultWindowWidth, DefaultWindowHeight, c.Window.Width, c.Window.Height)
			}
		}
	})

	t.Run("視窗大於下限保留", func(t *testing.T) {
		c := Default()
		c.Window = WindowState{Width: 1024, Height: 700, X: -200, Y: 30}
		c.Normalize()
		if c.Window.Width != 1024 || c.Window.Height != 700 {
			t.Errorf("合法視窗尺寸不應被修改，得到 %dx%d", c.Window.Width, c.Window.Height)
		}
		if c.Window.X != -200 || c.Window.Y != 30 {
			t.Errorf("視窗位置不應被修改，得到 (%d,%d)", c.Window.X, c.Window.Y)
		}
	})

	t.Run("LogLines 邊界", func(t *testing.T) {
		cases := []struct {
			in   int
			want int
		}{
			{0, DefaultLogLines},
			{999, DefaultLogLines},
			{1000, 1000},
			{5000, 5000},
			{200000, 200000},
			{200001, 200000},
			{300000, 200000},
		}
		for _, cse := range cases {
			c := Default()
			c.Limits.LogLines = cse.in
			c.Normalize()
			if c.Limits.LogLines != cse.want {
				t.Errorf("LogLines=%d 正規化後 = %d，期待 %d", cse.in, c.Limits.LogLines, cse.want)
			}
		}
	})

	t.Run("KeepLogFiles 保持原值", func(t *testing.T) {
		for _, value := range []bool{true, false} {
			c := Default()
			c.Limits.KeepLogFiles = value
			c.Normalize()
			if c.Limits.KeepLogFiles != value {
				t.Errorf("KeepLogFiles=%v 不應被 Normalize 修改，得到 %v", value, c.Limits.KeepLogFiles)
			}
		}
	})
}

func TestLoadKeepLogFilesDefault(t *testing.T) {
	cases := []struct {
		name string
		json string
		want bool
	}{
		{"完全缺少 limits", `{"version":1,"language":"zh-Hans","theme":"system"}`, true},
		{"limits 缺少 keep_log_files", `{"version":1,"limits":{"log_lines":5000}}`, true},
		{"顯式 false", `{"version":1,"limits":{"log_lines":5000,"keep_log_files":false}}`, false},
		{"顯式 true", `{"version":1,"limits":{"log_lines":5000,"keep_log_files":true}}`, true},
	}
	for _, cse := range cases {
		t.Run(cse.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "config.json")
			if err := os.WriteFile(path, []byte(cse.json), 0o600); err != nil {
				t.Fatalf("寫入設定檔失敗：%v", err)
			}
			c, err := Load(path)
			if err != nil {
				t.Fatalf("Load 失敗：%v", err)
			}
			if c.Limits.KeepLogFiles != cse.want {
				t.Errorf("KeepLogFiles = %v，期待 %v", c.Limits.KeepLogFiles, cse.want)
			}
		})
	}
}

func TestNilConfigSafe(t *testing.T) {
	var c *Config
	c.Normalize()
	c.AddRecentProject("/tmp/x", "x", 3)
	if err := c.SaveTo(filepath.Join(t.TempDir(), "config.json")); err == nil {
		t.Error("nil Config 的 SaveTo 應回傳錯誤")
	}
}

func TestJSONSchema(t *testing.T) {
	data, err := json.Marshal(Default())
	if err != nil {
		t.Fatalf("序列化失敗：%v", err)
	}
	text := string(data)
	for _, key := range []string{
		`"version"`, `"language"`, `"theme"`, `"window"`, `"width"`, `"height"`,
		`"maximized"`, `"projects"`, `"active"`, `"limits"`, `"log_lines"`,
		`"keep_log_files"`, `"install_target"`,
	} {
		if !strings.Contains(text, key) {
			t.Errorf("JSON 應包含欄位 %s，實際內容：%s", key, text)
		}
	}

	var c Config
	doc := `{"version":1,"language":"zh-Hans","theme":"system",
		"window":{"width":1280,"height":800,"x":0,"y":0,"maximized":false},
		"projects":[{"path":"C:\\work\\專案 app","name":"專案"}],
		"active":"C:\\work\\專案 app",
		"limits":{"log_lines":20000,"keep_log_files":true},
		"install_target":"D:\\tools"}`
	if err := json.Unmarshal([]byte(doc), &c); err != nil {
		t.Fatalf("反序列化失敗：%v", err)
	}
	if len(c.Projects) != 1 || c.Projects[0].Path != `C:\work\專案 app` {
		t.Errorf("Windows 路徑與中文應原樣還原，得到 %+v", c.Projects)
	}
	if c.Projects[0].Name != "專案" {
		t.Errorf("UTF-8 名稱 = %q", c.Projects[0].Name)
	}
}

func TestCanonicalLanguage(t *testing.T) {
	cases := map[string]string{
		"zh-Hans": LanguageZhHans,
		"zh_cn":   LanguageZhHans,
		"ZH_CN":   LanguageZhHans,
		"zh-sg":   LanguageZhHans,
		"zh":      LanguageZhHans,
		"zh-Hant": LanguageZhHant,
		"zh_tw":   LanguageZhHant,
		"zh-HK":   LanguageZhHant,
		"en":      LanguageEn,
		"en-US":   LanguageEn,
		"ja":      LanguageJa,
		"ja-JP":   LanguageJa,
		"fr":      "",
		"":        "",
	}
	for in, want := range cases {
		if got := canonicalLanguage(in); got != want {
			t.Errorf("canonicalLanguage(%q) = %q，期待 %q", in, got, want)
		}
	}
}

func TestCanonicalTheme(t *testing.T) {
	cases := map[string]string{
		"system":  ThemeSystem,
		"SYSTEM":  ThemeSystem,
		"auto":    ThemeSystem,
		"light":   ThemeLight,
		"dark":    ThemeDark,
		"neon":    "",
		"":        "",
		"unknown": "",
	}
	for in, want := range cases {
		if got := canonicalTheme(in); got != want {
			t.Errorf("canonicalTheme(%q) = %q，期待 %q", in, got, want)
		}
	}
}

// Package config 提供 gf-build-all 的便携式設定資料模型與存取功能。
//
// 設定檔預設放在程式執行檔同目錄的 config.json（便携模式）；若該目錄不可
// 寫入，則回退到作業系統的使用者設定目錄（os.UserConfigDir）下的
// gf-build-all/config.json。寫檔一律採「暫存檔 + 重新命名」的原子替換，
// 權限為 0600，避免設定檔損毀或洩漏。
//
// 設定檔的 JSON 欄位使用 snake_case 命名，例如：
//
//	{
//	  "version": 1,
//	  "language": "zh-Hans",
//	  "theme": "system",
//	  "window": {"width": 1280, "height": 800, "x": 0, "y": 0, "maximized": false},
//	  "projects": [{"path": "D:\\work\\app", "name": "app"}],
//	  "active": "D:\\work\\app",
//	  "limits": {"log_lines": 20000, "keep_log_files": true},
//	  "install_target": ""
//	}
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// 設定檔格式版本。
const CurrentVersion = 1

// 介面語言的標準代碼。
const (
	LanguageZhHans = "zh-Hans"
	LanguageZhHant = "zh-Hant"
	LanguageEn     = "en"
	LanguageJa     = "ja"
)

// 介面主題的標準代碼。
const (
	ThemeSystem = "system"
	ThemeLight  = "light"
	ThemeDark   = "dark"
)

// 預設值。
const (
	// DefaultWindowWidth 與 DefaultWindowHeight 為預設視窗尺寸。
	DefaultWindowWidth  = 1280
	DefaultWindowHeight = 800
	// DefaultLogLines 為控制台保留的預設最大行數。
	DefaultLogLines = 20000
	// DefaultRecentProjects 為最近專案清單的預設上限。
	DefaultRecentProjects = 10
)

// WindowState 記錄主視窗的位置與尺寸。
//
// Width、Height 小於 640x480 時會在 Normalize 時補回預設值；X、Y 允許為負值
// （多螢幕環境下視窗可能位於主螢幕左側或上方），是否在可見區域內由 UI 判斷。
type WindowState struct {
	Width     int  `json:"width"`
	Height    int  `json:"height"`
	X         int  `json:"x"`
	Y         int  `json:"y"`
	Maximized bool `json:"maximized"`
}

// ProjectRef 記錄一個最近開啟的專案。
type ProjectRef struct {
	// Path 為專案根目錄的絕對路徑（存入前以 filepath.Abs + Clean 正規化）。
	Path string `json:"path"`
	// Name 為顯示名稱（慣例上取目錄 basename，由呼叫端決定）。
	Name string `json:"name"`
}

// Limits 記錄控制台與日誌的資源上限。
type Limits struct {
	// LogLines 為每個任務保留的控制台行數（預設 20000，最小 1000，上限 200000）。
	LogLines int `json:"log_lines"`
	// KeepLogFiles 為 true 時保留所有日誌檔（數量上限由 runner 的設定控制）；
	// 為 false 時只保留失敗任務的日誌。設定檔缺此欄位時，Load 會補為 true。
	KeepLogFiles bool `json:"keep_log_files"`
}

// Config 為應用程式的完整設定。
type Config struct {
	Version       int          `json:"version"`
	Language      string       `json:"language"`
	Theme         string       `json:"theme"`
	Window        WindowState  `json:"window"`
	Projects      []ProjectRef `json:"projects"`
	Active        string       `json:"active"`
	Limits        Limits       `json:"limits"`
	InstallTarget string       `json:"install_target"`
}

// Default 回傳一份填入預設值的設定。
//
// 介面語言依系統 Locale 推斷（見 DetectLanguage）；主題預設跟隨系統；
// 視窗預設 1280x800；控制台預設保留 20000 行並保存日誌檔。
func Default() Config {
	return Config{
		Version:  CurrentVersion,
		Language: DetectLanguage(),
		Theme:    ThemeSystem,
		Window: WindowState{
			Width:  DefaultWindowWidth,
			Height: DefaultWindowHeight,
		},
		Projects: []ProjectRef{},
		Limits: Limits{
			LogLines:     DefaultLogLines,
			KeepLogFiles: true,
		},
	}
}

// DefaultPath 回傳建議的設定檔路徑。
//
// 優先使用程式執行檔同目錄的 config.json（便携模式）；可寫性探測方式是在
// 該目錄建立並刪除 `.gf-build-all-writetest-*` 暫存檔（涵蓋 exe 位於唯讀
// 媒體或受到權限保護的情形）。該目錄不可寫時回退到
// os.UserConfigDir()/gf-build-all/config.json；兩者皆無法取得時回傳錯誤。
func DefaultPath() (string, error) {
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		if isWritableDir(dir) {
			return filepath.Join(dir, "config.json"), nil
		}
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("無法取得程式目錄或使用者設定目錄：%w", err)
	}
	if strings.TrimSpace(dir) == "" {
		return "", errors.New("無法取得使用者設定目錄")
	}
	return filepath.Join(dir, "gf-build-all", "config.json"), nil
}

// Load 讀取指定路徑的設定檔並回傳正規化後的設定。
//
//   - path 為空字串時改用 DefaultPath()；
//   - 檔案不存在時回傳 Default() 且 error 為 nil（不是錯誤）；
//   - JSON 損毀時會先將原檔重新命名為「路徑 + .bak-yyyyMMdd-HHmmss」，再回傳
//     Default() 與說明性錯誤（介面應以警告呈現並繼續以預設值執行）；備份
//     本身失敗時只忽略備份，仍回傳 Default() 與解析錯誤；
//   - 其他讀取錯誤（例如權限不足）同樣回傳 Default()，並附帶錯誤；
//   - 設定檔缺少 keep_log_files 欄位時視為 true（與 Default 一致），顯式寫入
//     false 則保留 false。
func Load(path string) (*Config, error) {
	resolved, err := resolvePath(path)
	if err != nil {
		def := Default()
		return &def, err
	}
	data, err := os.ReadFile(resolved)
	if err != nil {
		def := Default()
		if errors.Is(err, fs.ErrNotExist) {
			return &def, nil
		}
		return &def, fmt.Errorf("讀取設定檔失敗：%w", err)
	}
	var c Config
	if err := json.Unmarshal(data, &c); err != nil {
		def := Default()
		if bak, bakErr := backupCorruptFile(resolved); bakErr == nil {
			return &def, fmt.Errorf("設定檔 JSON 格式損毀，已備份為 %s：%w", bak, err)
		}
		return &def, fmt.Errorf("設定檔 JSON 格式損毀（備份失敗）：%w", err)
	}
	c.applyMissingDefaults(data)
	c.Normalize()
	return &c, nil
}

// applyMissingDefaults 補上「JSON 缺欄位」與「顯式零值」難以區分的設定。
//
// 目前只有 Limits.KeepLogFiles 需要此處理：設定檔缺欄位時應視為 true（與
// Default 一致），但使用者明確寫入 false 時必須保留 false。因此以指標型別
// 做第二次解析來偵測欄位是否存在。
func (c *Config) applyMissingDefaults(data []byte) {
	var probe struct {
		Limits *struct {
			KeepLogFiles *bool `json:"keep_log_files"`
		} `json:"limits"`
	}
	if err := json.Unmarshal(data, &probe); err != nil {
		return
	}
	if probe.Limits == nil || probe.Limits.KeepLogFiles == nil {
		c.Limits.KeepLogFiles = true
	}
}

// SaveTo 將設定寫入指定路徑。
//
// 寫入流程為：建立目的目錄（權限 0700）→ 寫入同目錄的 `路徑 + ".tmp"`
// 暫存檔（權限 0600）→ 盡力 fsync → 重新命名原子替換目的檔；任何步驟失敗
// 都會清除暫存檔、保留原檔並回傳錯誤。path 為空字串時改用 DefaultPath()。
func (c *Config) SaveTo(path string) error {
	if c == nil {
		return errors.New("設定物件為 nil，無法儲存")
	}
	resolved, err := resolvePath(path)
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return fmt.Errorf("序列化設定失敗：%w", err)
	}
	data = append(data, '\n')

	dir := filepath.Dir(resolved)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("建立設定目錄失敗：%w", err)
	}
	tmpPath := resolved + ".tmp"
	tmp, err := os.OpenFile(tmpPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return fmt.Errorf("建立設定暫存檔失敗：%w", err)
	}
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
	}
	if err := tmp.Chmod(0o600); err != nil {
		cleanup()
		return fmt.Errorf("設定設定檔權限失敗：%w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		cleanup()
		return fmt.Errorf("寫入設定暫存檔失敗：%w", err)
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return fmt.Errorf("同步設定暫存檔失敗：%w", err)
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("關閉設定暫存檔失敗：%w", err)
	}
	if err := os.Rename(tmpPath, resolved); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("替換設定檔失敗：%w", err)
	}
	return nil
}

// AddRecentProject 將專案加入最近開啟清單。
//
// 規則：
//   - 路徑會去除前後空白並正規化為絕對路徑；空路徑直接忽略；
//   - 已存在的同一路徑（不分大小寫，以相容 Windows 與跨平台設定檔）會被
//     移到最前面，不會重複；若傳入的 name 為空，則保留原本的名稱；
//   - 清單最多保留 max 筆，max 非正數時使用 DefaultRecentProjects；
//   - 最新加入的專案排在最前面。
func (c *Config) AddRecentProject(path, name string, max int) {
	if c == nil {
		return
	}
	clean := normalizeProjectPath(path)
	if clean == "" {
		return
	}
	if max <= 0 {
		max = DefaultRecentProjects
	}
	ref := ProjectRef{Path: clean, Name: strings.TrimSpace(name)}
	kept := make([]ProjectRef, 0, max)
	for _, p := range c.Projects {
		if p.Path == "" {
			continue
		}
		if strings.EqualFold(normalizeProjectPath(p.Path), clean) {
			if ref.Name == "" {
				ref.Name = p.Name
			}
			continue
		}
		kept = append(kept, p)
	}
	if len(kept) >= max {
		kept = kept[:max-1]
	}
	c.Projects = append([]ProjectRef{ref}, kept...)
}

// Normalize 補齊缺失的預設值並清理非法欄位。
//
// 規則（與 docs/architecture.md §2.1 一致）：
//   - Version 一律歸到目前版本；
//   - Language 無法辨識時設為 zh-Hans；Theme 無法辨識時設為 system；
//   - 視窗寬或高小於 640/480 時整組還原為 1280x800；
//   - LogLines 小於 1000 時設為 20000，大於 200000 時設為 200000；
//   - KeepLogFiles 保持原值（缺欄位的處理在 Load 中完成）；
//   - 最近專案路徑以 filepath.Abs + Clean 正規化、去重（不分大小寫）；
//   - Active 不在最近專案清單中時清空；InstallTarget 去除前後空白。
//
// Normalize 是幂等的，可重複呼叫。
func (c *Config) Normalize() {
	if c == nil {
		return
	}
	c.Version = CurrentVersion
	if lang := canonicalLanguage(c.Language); lang != "" {
		c.Language = lang
	} else {
		c.Language = LanguageZhHans
	}
	if theme := canonicalTheme(c.Theme); theme != "" {
		c.Theme = theme
	} else {
		c.Theme = ThemeSystem
	}
	if c.Window.Width < 640 || c.Window.Height < 480 {
		c.Window.Width = DefaultWindowWidth
		c.Window.Height = DefaultWindowHeight
	}
	if c.Limits.LogLines < 1000 {
		c.Limits.LogLines = DefaultLogLines
	} else if c.Limits.LogLines > 200000 {
		c.Limits.LogLines = 200000
	}

	projects := make([]ProjectRef, 0, len(c.Projects))
	seen := make(map[string]bool, len(c.Projects))
	for _, p := range c.Projects {
		clean := normalizeProjectPath(p.Path)
		if clean == "" {
			continue
		}
		key := strings.ToLower(clean)
		if seen[key] {
			continue
		}
		seen[key] = true
		projects = append(projects, ProjectRef{Path: clean, Name: strings.TrimSpace(p.Name)})
	}
	c.Projects = projects

	if active := normalizeProjectPath(c.Active); active != "" {
		found := ""
		for _, p := range c.Projects {
			if strings.EqualFold(p.Path, active) {
				found = p.Path
				break
			}
		}
		c.Active = found
	} else {
		c.Active = ""
	}
	c.InstallTarget = strings.TrimSpace(c.InstallTarget)
}

// canonicalLanguage 將語言代碼（含常見別名與大小寫差異）轉為標準代碼；
// 無法辨識時回傳空字串。
func canonicalLanguage(value string) string {
	normalized := strings.ToLower(strings.TrimSpace(value))
	normalized = strings.ReplaceAll(normalized, "_", "-")
	switch {
	case normalized == "zh-hans" || normalized == "zh-cn" || normalized == "zh-sg" || normalized == "zh":
		return LanguageZhHans
	case normalized == "zh-hant" || normalized == "zh-tw" || normalized == "zh-hk" || normalized == "zh-mo":
		return LanguageZhHant
	case normalized == "en" || strings.HasPrefix(normalized, "en-"):
		return LanguageEn
	case normalized == "ja" || strings.HasPrefix(normalized, "ja-"):
		return LanguageJa
	default:
		return ""
	}
}

// canonicalTheme 將主題代碼（含常見別名）轉為標準代碼；無法辨識時回傳空字串。
func canonicalTheme(value string) string {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case ThemeSystem, "default", "auto", "follow":
		return ThemeSystem
	case ThemeLight:
		return ThemeLight
	case ThemeDark:
		return ThemeDark
	default:
		return ""
	}
}

// resolvePath 處理空路徑，改以 DefaultPath() 取代。
func resolvePath(path string) (string, error) {
	if strings.TrimSpace(path) != "" {
		return path, nil
	}
	resolved, err := DefaultPath()
	if err != nil {
		return "", fmt.Errorf("無法決定設定檔路徑：%w", err)
	}
	return resolved, nil
}

// normalizeProjectPath 去除前後空白並盡可能轉為絕對路徑（僅做字串正規化，
// 不檢查路徑是否真實存在）。
func normalizeProjectPath(path string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		return ""
	}
	cleaned := filepath.Clean(path)
	if !filepath.IsAbs(cleaned) {
		if abs, err := filepath.Abs(cleaned); err == nil {
			return abs
		}
	}
	return cleaned
}

// backupCorruptFile 將損毀的設定檔重新命名為「原路徑 + .bak-yyyyMMdd-HHmmss」，
// 並回傳備份路徑。時間戳格式為本機時間，方便使用者辨識損毀發生的時刻。
func backupCorruptFile(path string) (string, error) {
	bak := path + ".bak-" + time.Now().Format("20060102-150405")
	if err := os.Rename(path, bak); err != nil {
		return "", err
	}
	return bak, nil
}

// isWritableDir 藉由建立並刪除暫存檔，測試指定目錄是否可寫。
func isWritableDir(dir string) bool {
	probe, err := os.CreateTemp(dir, ".gf-build-all-writetest-*")
	if err != nil {
		return false
	}
	name := probe.Name()
	_ = probe.Close()
	_ = os.Remove(name)
	return true
}

package app

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// optionsVersion 是 options.json 的格式版本。
const optionsVersion = 1

// BackendOptions 是後端構建參數的持久化形式（按專案保存，對應 §4.7）。
type BackendOptions struct {
	// Targets 是發布構建平台（GOOS/GOARCH glob，逗號分隔）。
	Targets string `json:"targets,omitempty"`
	// Jobs 是並行數；0 表示自動。
	Jobs int `json:"jobs,omitempty"`
	// Analyze 對應 go-build-all 的 analyze 開關。
	Analyze bool `json:"analyze,omitempty"`
	// L10n 對應 go-build-all 的 l10n 開關。
	L10n bool `json:"l10n,omitempty"`
	// CGO 對應 go-build-all 的 cgo 開關。
	CGO bool `json:"cgo,omitempty"`
	// Trimpath 對應 go-build-all 的 trimpath 開關（傳 -trimpath）。
	Trimpath bool `json:"trimpath,omitempty"`
	// Version 是版本覆寫（空表示不覆寫）。
	Version string `json:"version,omitempty"`
	// Name 是輸出名覆寫（空表示不覆寫）。
	Name string `json:"name,omitempty"`
	// Tags 是發佈構建的 tags（以 go-build-all 原生的 --tags 參數傳遞）。
	Tags string `json:"tags,omitempty"`
	// QuickTags 是快速構建的 tags（預設取自 run.bat 慣例）。
	QuickTags string `json:"quickTags,omitempty"`
	// Debug 是快速構建的除錯優化開關（-gcflags=all=-N -l）。
	Debug bool `json:"debug,omitempty"`
	// OutputName 是快速構建的 exe 名覆寫（空表示自動）。
	OutputName string `json:"outputName,omitempty"`
}

// FrontendOptions 是前端構建參數的持久化形式。
type FrontendOptions struct {
	// Targets 是前端目標（web/windows/linux/android/macos/ios）。
	Targets []string `json:"targets,omitempty"`
	// Analyze 對應 flutter-build-all 的 analyze 開關。
	Analyze bool `json:"analyze,omitempty"`
	// L10n 對應 flutter-build-all 的 l10n 開關。
	L10n bool `json:"l10n,omitempty"`
	// Icon 對應 flutter-build-all 的 icon 開關（腳本預設 off）。
	Icon bool `json:"icon,omitempty"`
	// EmbedFonts 對應 web-embed-fonts 開關。
	EmbedFonts bool `json:"embedFonts,omitempty"`
	// BaseHref 是 Web base href。
	BaseHref string `json:"baseHref,omitempty"`
	// Jobs 是並行數；0 表示自動。
	Jobs int `json:"jobs,omitempty"`
	// Proxy 是 Web 構建代理（存原值，UI/日誌需脫敏）。
	Proxy string `json:"proxy,omitempty"`
	// Name 是輸出名覆寫（空表示不覆寫）。
	Name string `json:"name,omitempty"`
	// Version 是版本覆寫（空表示不覆寫）。
	Version string `json:"version,omitempty"`
	// SyncBeforeBuild 表示構建前同步共享資源。
	SyncBeforeBuild bool `json:"syncBeforeBuild,omitempty"`
	// DeployWebAfterBuild 表示 Web 構建後自動部署。
	DeployWebAfterBuild bool `json:"deployWebAfterBuild,omitempty"`
}

// RunOptions 是後端啟動參數的持久化形式。
type RunOptions struct {
	// Exe 是可執行檔路徑（空表示自動選擇 Debug 產物）。
	Exe string `json:"exe,omitempty"`
	// Dir 是工作目錄（空表示 <repo>/build）。
	Dir string `json:"dir,omitempty"`
	// Args 是啟動參數（單一字串，執行時拆分）。
	Args string `json:"args,omitempty"`
	// Env 是附加環境變數（"K=V"）。
	Env []string `json:"env,omitempty"`
	// StopGraceSeconds 是停止寬限秒數（0 表示預設 5 秒）。
	StopGraceSeconds int `json:"stopGraceSeconds,omitempty"`
}

// DebugOptions 是除錯（flutter run）參數的持久化形式。
type DebugOptions struct {
	// Device 是預設裝置 ID（空表示 "windows"）。
	Device string `json:"device,omitempty"`
	// ExtraArgs 是額外參數（單一字串，執行時拆分）。
	ExtraArgs string `json:"extraArgs,omitempty"`
}

// ProjectOptions 是單一專案的全部持久化參數（§4.7）。
type ProjectOptions struct {
	// Backend 是後端構建參數。
	Backend BackendOptions `json:"backend,omitempty"`
	// Frontend 是前端構建參數。
	Frontend FrontendOptions `json:"frontend,omitempty"`
	// Run 是後端啟動參數。
	Run RunOptions `json:"run,omitempty"`
	// Debug 是除錯參數。
	Debug DebugOptions `json:"debug,omitempty"`
}

// optionsDocument 是 options.json 的根結構。
type optionsDocument struct {
	// Version 是格式版本。
	Version int `json:"version"`
	// Preferences 是跨專案的應用偏好（存在才生效，缺省使用預設值）。
	Preferences *Preferences `json:"preferences,omitempty"`
	// Projects 是以歸一化專案根路徑為鍵的參數表。
	Projects map[string]ProjectOptions `json:"projects"`
}

// OptionsStore 是 options.json 的讀寫器；損壞時丟棄並使用預設（不阻塞啟動）。
type OptionsStore struct {
	path string

	mu      sync.Mutex
	doc     optionsDocument
	loadErr error
}

// newOptionsStore 載入（或建立）指定路徑的 options.json。
func newOptionsStore(path string) *OptionsStore {
	s := &OptionsStore{path: path, doc: optionsDocument{Version: optionsVersion, Projects: map[string]ProjectOptions{}}}
	data, err := os.ReadFile(path)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			s.loadErr = err
		}
		return s
	}
	var doc optionsDocument
	if err := json.Unmarshal(data, &doc); err != nil {
		s.loadErr = err
		return s
	}
	if doc.Projects == nil {
		doc.Projects = map[string]ProjectOptions{}
	}
	if doc.Version <= 0 {
		doc.Version = optionsVersion
	}
	s.doc = doc
	return s
}

// Path 回傳 options.json 路徑。
func (s *OptionsStore) Path() string { return s.path }

// LoadError 回傳載入期間的錯誤（損壞時非 nil，但已改用預設值）。
func (s *OptionsStore) LoadError() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loadErr
}

// Get 回傳指定專案的參數（不存在時零值）。
func (s *OptionsStore) Get(projectRoot string) ProjectOptions {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.doc.Projects[normalizeOptionsKey(projectRoot)]
}

// preferences 回傳應用偏好；未保存過時回傳預設值。
func (s *OptionsStore) preferences() Preferences {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.doc.Preferences == nil {
		return defaultPreferences()
	}
	prefs := clonePreferences(*s.doc.Preferences)
	defaults := defaultPreferences()
	if prefs.RecentLimit <= 0 {
		prefs.RecentLimit = defaults.RecentLimit
	}
	if prefs.TabLimit <= 0 {
		prefs.TabLimit = defaults.TabLimit
	}
	if prefs.SuccessLogKeep <= 0 {
		prefs.SuccessLogKeep = defaults.SuccessLogKeep
	}
	return prefs
}

// PutPreferences 保存應用偏好並落盤。
func (s *OptionsStore) PutPreferences(prefs Preferences) error {
	cp := clonePreferences(prefs)
	s.mu.Lock()
	s.doc.Preferences = &cp
	s.mu.Unlock()
	return s.save()
}

// Save 將目前記憶體內容落盤。
func (s *OptionsStore) Save() error {
	return s.save()
}

// Put 寫入指定專案的參數並原子落盤。
func (s *OptionsStore) Put(projectRoot string, po ProjectOptions) error {
	key := normalizeOptionsKey(projectRoot)
	if key == "" {
		return errors.New("專案路徑為空，無法保存參數")
	}
	s.mu.Lock()
	if s.doc.Projects == nil {
		s.doc.Projects = map[string]ProjectOptions{}
	}
	s.doc.Projects[key] = po
	s.mu.Unlock()
	return s.save()
}

// Delete 移除指定專案的參數記錄（用於「重置參數」）。
func (s *OptionsStore) Delete(projectRoot string) error {
	key := normalizeOptionsKey(projectRoot)
	s.mu.Lock()
	delete(s.doc.Projects, key)
	s.mu.Unlock()
	return s.save()
}

// save 以臨時檔 + rename 原子寫入 options.json（0600）。
func (s *OptionsStore) save() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.path == "" {
		return errors.New("options.json 路徑為空")
	}
	s.doc.Version = optionsVersion
	data, err := json.MarshalIndent(s.doc, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	cleanup := func() {
		_ = f.Close()
		_ = os.Remove(tmp)
	}
	if _, err := f.Write(data); err != nil {
		cleanup()
		return err
	}
	if err := f.Sync(); err != nil {
		cleanup()
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, s.path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

// normalizeOptionsKey 依 §4.7 歸一化專案鍵：
// filepath.Abs + ToSlash + Windows 小寫。
func normalizeOptionsKey(root string) string {
	root = strings.TrimSpace(root)
	if root == "" {
		return ""
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		abs = filepath.Clean(root)
	}
	key := filepath.ToSlash(filepath.Clean(abs))
	if isWindowsPath(key) {
		key = strings.ToLower(key)
	}
	return key
}

// isWindowsPath 判斷歸一化後的路徑是否帶 Windows 磁碟/UNC 前綴。
func isWindowsPath(p string) bool {
	if len(p) >= 2 && p[1] == ':' {
		return true
	}
	return strings.HasPrefix(p, "//")
}

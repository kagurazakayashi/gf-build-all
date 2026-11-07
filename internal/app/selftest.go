package app

import (
	"context"
	"encoding/json"
	"os"
	"runtime"
	"strings"

	"github.com/kagurazakayashi/gf-build-all/internal/env"
	"github.com/kagurazakayashi/gf-build-all/internal/project"
)

// BuildInfo 是注入的版本資訊（main 以 -ldflags -X 覆寫）。
type BuildInfo struct {
	// AppName 是應用顯示名。
	AppName string
	// Version 是版本號。
	Version string
	// Commit 是 Git commit（可空）。
	Commit string
	// BuildTime 是構建時間（可空）。
	BuildTime string
}

// SelfTestTool 是 --selftest 報告中的工具鏈條目。
type SelfTestTool struct {
	// Name 是工具名稱。
	Name string `json:"name"`
	// Path 是可執行檔路徑。
	Path string `json:"path,omitempty"`
	// Version 是版本字串。
	Version string `json:"version,omitempty"`
	// Found 表示是否找到。
	Found bool `json:"found"`
	// Err 是探測失敗原因。
	Err string `json:"err,omitempty"`
}

// SelfTestProject 是 --selftest 報告中的專案探測摘要。
type SelfTestProject struct {
	// Path 是專案根目錄。
	Path string `json:"path"`
	// Name 是專案名稱。
	Name string `json:"name,omitempty"`
	// Backend 表示是否識別到 Go 後端。
	Backend bool `json:"backend"`
	// GoBuildAll 表示是否有 go-build-all 子模組。
	GoBuildAll bool `json:"goBuildAll"`
	// BackendModule 是後端 go.mod 的 module。
	BackendModule string `json:"backendModule,omitempty"`
	// Frontend 表示是否識別到 Flutter 前端。
	Frontend bool `json:"frontend"`
	// FlutterBuildAll 表示是否有 flutter-build-all 子模組。
	FlutterBuildAll bool `json:"flutterBuildAll"`
	// HasWebDist 表示 web_dist 是否存在。
	HasWebDist bool `json:"hasWebDist"`
	// Scripts 是掃描到的腳本數量。
	Scripts int `json:"scripts"`
	// Git 表示是否為 Git 倉庫。
	Git bool `json:"git"`
	// Errors 是探測期間的錯誤清單。
	Errors []string `json:"errors,omitempty"`
}

// SelfTestReport 是 --selftest 的輸出（JSON）。
type SelfTestReport struct {
	// App 是應用顯示名。
	App string `json:"app"`
	// Version 是版本號。
	Version string `json:"version"`
	// Commit 是 Git commit。
	Commit string `json:"commit,omitempty"`
	// BuildTime 是構建時間。
	BuildTime string `json:"buildTime,omitempty"`
	// OS 是執行平台。
	OS string `json:"os"`
	// Arch 是 CPU 架構。
	Arch string `json:"arch"`
	// GoVersion 是 Go 執行環境版本。
	GoVersion string `json:"goVersion"`
	// Headless 固定為 true（--selftest 不啟動 Fyne）。
	Headless bool `json:"headless"`
	// ConfigPath 是實際使用的 config.json 路徑。
	ConfigPath string `json:"configPath"`
	// ConfigError 是設定載入錯誤（損壞時非空，已回退預設）。
	ConfigError string `json:"configError,omitempty"`
	// OptionsPath 是 options.json 路徑。
	OptionsPath string `json:"optionsPath"`
	// OptionsError 是 options.json 載入錯誤。
	OptionsError string `json:"optionsError,omitempty"`
	// DirInfo 是目錄決策結果。
	DirInfo DirInfo `json:"dirInfo"`
	// Language 是目前語言。
	Language string `json:"language"`
	// Theme 是目前主題。
	Theme string `json:"theme"`
	// ToolsChecked 表示工具鏈是否已探測（--selftest 為同步探測，故為 true）。
	ToolsChecked bool `json:"toolsChecked"`
	// Tools 是工具鏈探測結果。
	Tools []SelfTestTool `json:"tools"`
	// Project 是專案探測摘要（未選專案時為 nil）。
	Project *SelfTestProject `json:"project,omitempty"`
	// ProjectError 是專案探測失敗原因。
	ProjectError string `json:"projectError,omitempty"`
	// Health 是啟動自檢問題清單。
	Health []Problem `json:"health"`
	// Error 是初始化失敗原因（僅在無法建立 App 時填寫）。
	Error string `json:"error,omitempty"`
	// Preferences 是目前應用偏好。
	Preferences Preferences `json:"preferences"`
}

// RunSelfTest 執行無視窗自檢並回傳 JSON 可序列化的報告。
//
// 供 CI 與 Linux 冒煙測試使用（`gf-build-all --selftest`）：
// 不初始化 Fyne、不開啟視窗；讀取設定、同步探測工具鏈、探測專案並彙整健康問題。
// projectOverride 非空時優先探測該目錄（--project）。
func RunSelfTest(opts Options, info BuildInfo, projectOverride string) (SelfTestReport, error) {
	if info.AppName == "" {
		info.AppName = "GF Build All"
	}
	opts.Headless = true
	a, err := New(opts)
	if err != nil {
		return SelfTestReport{
			App:       info.AppName,
			Version:   info.Version,
			Commit:    info.Commit,
			BuildTime: info.BuildTime,
			OS:        runtime.GOOS,
			Arch:      runtime.GOARCH,
			GoVersion: runtime.Version(),
			Headless:  true,
		}, err
	}
	defer func() {
		_ = a.Shutdown(context.Background())
	}()

	cfg := a.Config()
	report := SelfTestReport{
		App:          info.AppName,
		Version:      info.Version,
		Commit:       info.Commit,
		BuildTime:    info.BuildTime,
		OS:           runtime.GOOS,
		Arch:         runtime.GOARCH,
		GoVersion:    runtime.Version(),
		Headless:     true,
		ConfigPath:   a.cfgPath,
		OptionsPath:  a.optsStore.Path(),
		DirInfo:      a.DirInfo(),
		Health:       a.Health(),
		Preferences:  a.Preferences(),
		ToolsChecked: true,
	}
	if cfg != nil {
		report.Language = cfg.Language
		report.Theme = cfg.Theme
	}
	if a.cfgErr != nil {
		report.ConfigError = a.cfgErr.Error()
	}
	if err := a.optsStore.LoadError(); err != nil {
		report.OptionsError = err.Error()
	}
	report.Tools = flattenTools(a.Tools())

	// 專案摘要：--project 覆寫優先，其次目前專案。
	var proj *project.Project
	var projErr error
	if override := strings.TrimSpace(projectOverride); override != "" {
		proj, projErr = project.Detect(override)
	} else {
		proj = a.Project()
	}
	if projErr != nil {
		report.ProjectError = projErr.Error()
	} else if proj != nil {
		report.Project = summarizeProject(proj)
	}
	return report, nil
}

// flattenTools 將 env.Tools 轉為報告條目（固定順序）。
func flattenTools(tools env.Tools) []SelfTestTool {
	list := tools.All()
	out := make([]SelfTestTool, 0, len(list))
	for _, tool := range list {
		out = append(out, SelfTestTool{
			Name:    tool.Name,
			Path:    tool.Path,
			Version: tool.Version,
			Found:   tool.Found,
			Err:     tool.Err,
		})
	}
	return out
}

// summarizeProject 產生專案探測摘要。
func summarizeProject(p *project.Project) *SelfTestProject {
	out := &SelfTestProject{
		Path:    p.Root,
		Name:    p.Name,
		Git:     p.Git,
		Scripts: len(p.Scripts),
	}
	if len(p.Errors) > 0 {
		out.Errors = append([]string(nil), p.Errors...)
	}
	if p.Backend != nil {
		out.Backend = true
		out.BackendModule = p.Backend.Module
		out.GoBuildAll = p.Backend.GoBuildAllDir != ""
		out.HasWebDist = p.Backend.HasWebDist
	}
	if p.Frontend != nil {
		out.Frontend = true
		out.FlutterBuildAll = p.Frontend.FlutterBuildAllDir != ""
	}
	return out
}

// WriteSelfTestReport 是輔助函式：把報告寫到指定 writer（main 用 os.Stdout）。
//
// 保留在 app 套件以便測試直接呼叫，不需經過 main。
func WriteSelfTestReport(w *os.File, report SelfTestReport) error {
	data, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		return err
	}
	if _, err := w.Write(data); err != nil {
		return err
	}
	_, err = w.Write([]byte("\n"))
	return err
}

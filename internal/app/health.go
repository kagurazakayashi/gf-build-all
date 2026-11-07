package app

import (
	"sort"
	"strings"

	"github.com/kagurazakayashi/gf-build-all/internal/env"
)

// Problem 是啟動自檢發現的問題（與 docs/architecture.md §2.9.2 一致）。
type Problem struct {
	// Key 是 i18n key（例如 "settings.startup.previousProjectMissing"）。
	Key string `json:"key"`
	// Detail 是人類可讀細節（路徑、原始錯誤等）。
	Detail string `json:"detail,omitempty"`
	// Sev 是嚴重度："warn" 或 "error"。
	Sev string `json:"sev"`
}

// 嚴重度常數。
const (
	// SevWarn 表示警告（不阻塞啟動）。
	SevWarn = "warn"
	// SevError 表示錯誤（功能受限或無法啟動）。
	SevError = "error"
)

// String 回傳人類可讀描述（除錯與 --selftest 使用）。
func (p Problem) String() string {
	if p.Detail != "" {
		return p.Key + ": " + p.Detail
	}
	return p.Key
}

// healthProblems 依 §5.2 彙整自檢問題：
// 設定損壞、options.json 損壞、目錄回退、上次專案不存在、工具鏈缺失。
type healthInput struct {
	ConfigErr     error
	OptionsErr    error
	Dirs          DirInfo
	ActiveMissing bool
	ActivePath    string
	Tools         *env.Tools
	// ToolsChecked 為 false 時表示工具鏈尚未探測完成（不產生缺失警告）。
	ToolsChecked bool
}

// buildHealthProblems 由自檢輸入彙整 Problem 清單（依嚴重度與 key 排序）。
func buildHealthProblems(in healthInput) []Problem {
	problems := make([]Problem, 0, 8)
	if in.ConfigErr != nil {
		problems = append(problems, Problem{
			Key:    "settings.startup.configCorrupt",
			Detail: in.ConfigErr.Error(),
			Sev:    SevWarn,
		})
	}
	if in.OptionsErr != nil {
		problems = append(problems, Problem{
			Key:    "settings.startup.configCorrupt",
			Detail: "options.json：" + in.OptionsErr.Error(),
			Sev:    SevWarn,
		})
	}
	if in.Dirs.FallbackWhy != "" {
		problems = append(problems, Problem{
			Key:    "settings.startup.logDirectoryFallback",
			Detail: in.Dirs.LogDir,
			Sev:    SevWarn,
		})
	}
	if in.ActiveMissing {
		problems = append(problems, Problem{
			Key:    "settings.startup.previousProjectMissing",
			Detail: in.ActivePath,
			Sev:    SevWarn,
		})
	}
	if in.ToolsChecked && in.Tools != nil {
		for _, missing := range in.Tools.Missing() {
			problems = append(problems, Problem{
				Key:    "settings.tools.notFoundHelp",
				Detail: missing,
				Sev:    SevWarn,
			})
		}
	}
	sort.SliceStable(problems, func(i, j int) bool {
		if problems[i].Sev != problems[j].Sev {
			return problems[i].Sev == SevError
		}
		return problems[i].Key < problems[j].Key
	})
	return problems
}

// toolDisplayName 將工具內部名稱轉為 UI 使用的 i18n key 對應的顯示名。
func toolDisplayName(name string) string {
	switch strings.ToLower(name) {
	case "go", "dart", "flutter", "git":
		return name
	default:
		return name
	}
}

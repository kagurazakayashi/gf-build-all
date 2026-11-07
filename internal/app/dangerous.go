package app

import (
	"os"
	"strings"

	"github.com/kagurazakayashi/gf-build-all/internal/project"
)

// DangerousPatterns 是判定「危險腳本」的關鍵字（大小寫不敏感、逐行匹配）。
//
// 設計依據 docs/architecture.md §2.9.2 Lead 決策 Q-3：腳本頁以普通條目呈現，
// 命中清單者在 UI 標記「危險」並要求執行前二次確認。內建清單涵蓋會丟棄
// 未提交變更、遞迴刪除、格式化磁碟、關機與強制結束行程的命令。
var DangerousPatterns = []string{
	"reset --hard",
	"clean -fd",
	"git clean",
	"rm -rf",
	"del /s",
	"rd /s",
	"remove-item -recurse",
	"format ",
	"shutdown",
	"taskkill /f",
}

// ScriptRisk 回傳風險判定與命中規則（供 UI tooltip 顯示「含 git reset --hard」）。
//
// 判定方式：讀取腳本內容（上限 512 KiB），逐行做大小寫不敏感比對；
// 讀取失敗時回退為「不判定風險」但不回傳錯誤（UI 仍可執行，僅無標記）。
// taskkill 只在同時出現 /f 與 /im 時判定為危險（避免把單獨的 /f 誤判）。
func ScriptRisk(s project.Script) (risk bool, reason string) {
	path := strings.TrimSpace(s.Path)
	if path == "" {
		return false, ""
	}
	const maxRead = 512 << 10
	f, err := os.Open(path)
	if err != nil {
		return false, ""
	}
	defer f.Close()
	buf := make([]byte, maxRead)
	n, readErr := f.Read(buf)
	if readErr != nil && n == 0 {
		return false, ""
	}
	content := strings.ToLower(string(buf[:n]))
	for _, line := range strings.Split(content, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		for _, pattern := range DangerousPatterns {
			if !strings.Contains(trimmed, pattern) {
				continue
			}
			if pattern == "taskkill /f" && !strings.Contains(trimmed, "/im") {
				continue
			}
			return true, pattern
		}
	}
	return false, ""
}

// DangerousPattern 回傳命中規則的人類可讀名稱（與 ScriptRisk 的 reason 相同）。
func DangerousPattern(reason string) string { return strings.TrimSpace(reason) }

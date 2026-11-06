package build

import (
	"path/filepath"
	"runtime"
	"strings"

	"github.com/kagurazakayashi/gf-build-all/internal/ini"
	"github.com/kagurazakayashi/gf-build-all/internal/project"
)

// BackendReleaseName 回傳 go-build-all 發佈產物的名稱（不含版本與平台）。
//
// 優先序：build.ini 的 [project] name ＞ go.mod module 末段 ＞ 空字串。
// 注意這與快速建置的除錯 exe 名稱不同（見 BackendDebugExeName）：目標倉庫的
// build.ini name 是 tongdy-backend-single，而 run.bat 的除錯 exe 是
// tongdy_backend_single_build。
func BackendReleaseName(b *project.Backend, cfg *ini.File) string {
	if cfg != nil {
		if name := strings.TrimSpace(cfg.Get("project", "name")); name != "" {
			return name
		}
	}
	if b == nil {
		return ""
	}
	return moduleLastSegment(b.Module)
}

// BackendDebugExeName 回傳快速建置的 exe 名稱（不含副檔名）。
//
// 規則為 module 末段 + "_build"（與 run.bat 的
// build\tongdy_backend_single_build.exe 一致）。
func BackendDebugExeName(b *project.Backend) string {
	if b == nil {
		return ""
	}
	module := moduleLastSegment(b.Module)
	if module == "" {
		return ""
	}
	return module + "_build"
}

// BackendVersion 回傳 build.ini 中的應用版本號；沒有設定時回傳空字串。
//
// 呼叫端可先套用 GUI 覆寫值，再退回此函式；空字串代表不傳 --appver，
// 由 go-build-all 自行回退 winres 或預設值。
func BackendVersion(cfg *ini.File) string {
	if cfg == nil {
		return ""
	}
	return strings.TrimSpace(cfg.Get("project", "appver"))
}

// FrontendBinDir 回傳 frontend/bin 下指定平台的產物目錄名。
//
// 目錄名規則為 <name>[_v<ver>]_<platform>，例如：
//
//	FrontendBinDir("bin", "MyTongdy", "1.0.0", "web") → bin/MyTongdy_v1.0.0_web
//	FrontendBinDir("bin", "MyTongdy", "", "web")      → bin/MyTongdy_web
//
// name 或 ver 為空時對應的片段會省略（name 為空時會得到 "_web"，與
// flutter-build-all 收到空字串 name 時的行為一致）。
func FrontendBinDir(binDir, name, ver, platform string) string {
	dirName := strings.TrimSpace(name)
	if v := strings.TrimSpace(ver); v != "" {
		dirName += "_v" + v
	}
	dirName += "_" + strings.TrimSpace(platform)
	return filepath.Join(binDir, dirName)
}

// ExeExt 回傳目前平台的執行檔副檔名（Windows 為 ".exe"，其它平台為空字串）。
func ExeExt() string {
	if runtime.GOOS == "windows" {
		return ".exe"
	}
	return ""
}

// moduleLastSegment 取模組路徑的最後一段（例如
// "github.com/example/app" → "app"）。
func moduleLastSegment(module string) string {
	module = strings.TrimRight(strings.TrimSpace(module), "/")
	if module == "" {
		return ""
	}
	parts := strings.Split(module, "/")
	return parts[len(parts)-1]
}

package app

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// DirInfo 是應用資料目錄的決策結果（與 docs/architecture.md §5.1 一致）。
type DirInfo struct {
	// ExeDir 是自身 exe 所在目錄。
	ExeDir string `json:"exeDir"`
	// ConfigDir 是 config.json / options.json 所在目錄。
	ConfigDir string `json:"configDir"`
	// LogDir 是 logs/ 所在目錄。
	LogDir string `json:"logDir"`
	// Portable 為 true 表示使用 exe 同目錄（便携模式）。
	Portable bool `json:"portable"`
	// FallbackWhy 是回退原因（人類可讀，供 UI 顯示）。
	FallbackWhy string `json:"fallbackWhy,omitempty"`
}

// appDirName 是回退模式下的使用者目錄名。
const appDirName = "gf-build-all"

// resolveDirs 依 §5.1 探測順序決定 ConfigDir / LogDir：
//  1. exe 同目錄（可寫入 → 便携模式）；
//  2. os.UserConfigDir()/gf-build-all；
//  3. os.UserCacheDir()/gf-build-all（極端情況）；
//  4. 全部不可寫 → 回傳錯誤（呼叫端彈致命錯誤並退出，不靜默丟設定）。
//
// configPathOverride 非空時以它為準（ConfigDir=其父目錄），
// logDirOverride 非空時直接使用它；兩者皆可用於測試/CLI。
func resolveDirs(configPathOverride, logDirOverride string) (DirInfo, error) {
	info := DirInfo{}
	if exe, err := os.Executable(); err == nil {
		info.ExeDir = filepath.Dir(exe)
	} else {
		info.ExeDir = "."
	}

	var configDir string
	switch {
	case configPathOverride != "":
		abs, err := filepath.Abs(configPathOverride)
		if err != nil {
			return info, fmt.Errorf("解析設定檔路徑失敗：%w", err)
		}
		configDir = filepath.Dir(abs)
		info.ConfigDir = configDir
		info.Portable = sameDir(configDir, info.ExeDir)
		if !isWritableDir(configDir) {
			info.FallbackWhy = "指定的設定目錄不可寫入：" + configDir
		}
	case isWritableDir(info.ExeDir):
		info.Portable = true
		configDir = info.ExeDir
		info.ConfigDir = configDir
	default:
		// 回退到使用者設定目錄。
		if base, err := os.UserConfigDir(); err == nil && base != "" {
			configDir = filepath.Join(base, appDirName)
			if err := os.MkdirAll(configDir, 0o700); err == nil && isWritableDir(configDir) {
				info.ConfigDir = configDir
				info.FallbackWhy = "程式所在目錄不可寫入，已回退使用者設定目錄"
				break
			}
		}
		// 最後手段：使用者快取目錄。
		if base, err := os.UserCacheDir(); err == nil && base != "" {
			configDir = filepath.Join(base, appDirName)
			if err := os.MkdirAll(configDir, 0o700); err == nil && isWritableDir(configDir) {
				info.ConfigDir = configDir
				info.FallbackWhy = "程式目錄與使用者設定目錄皆不可寫入，已回退使用者快取目錄"
				break
			}
		}
		return info, errors.New("找不到可寫入的設定目錄（exe 目錄、使用者設定目錄、使用者快取目錄皆不可寫入）")
	}

	// 決定日誌目錄。
	logDir := logDirOverride
	switch {
	case logDir != "":
		abs, err := filepath.Abs(logDir)
		if err != nil {
			return info, fmt.Errorf("解析日誌目錄失敗：%w", err)
		}
		logDir = abs
	case info.Portable:
		logDir = filepath.Join(info.ConfigDir, "logs")
	default:
		logDir = filepath.Join(info.ConfigDir, "logs")
	}
	if err := os.MkdirAll(logDir, 0o700); err != nil {
		return info, fmt.Errorf("建立日誌目錄失敗：%w", err)
	}
	if !isWritableDir(logDir) {
		return info, fmt.Errorf("日誌目錄不可寫入：%s", logDir)
	}
	info.LogDir = logDir
	return info, nil
}

// sameDir 判斷兩個目錄路徑是否指向同一位置（簡單字串比較，已 Clean/Abs）。
func sameDir(a, b string) bool {
	aa, errA := filepath.Abs(a)
	bb, errB := filepath.Abs(b)
	if errA != nil || errB != nil {
		return false
	}
	return filepath.Clean(aa) == filepath.Clean(bb)
}

// isWritableDir 以建立/刪除臨時檔的方式實際探測目錄可寫性。
func isWritableDir(dir string) bool {
	if dir == "" {
		return false
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return false
	}
	var buf [8]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return false
	}
	probe := filepath.Join(dir, ".writetest-"+hex.EncodeToString(buf[:]))
	f, err := os.OpenFile(probe, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o600)
	if err != nil {
		return false
	}
	_ = f.Close()
	_ = os.Remove(probe)
	return true
}

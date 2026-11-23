//go:build !windows

package app

import (
	"fmt"
	"os"
)

// repairKeyFilePermissions 把主密鑰檔案權限收緊為僅所有者可讀寫（0600）。
//
// 非 Windows 平台以 Unix 權限位作為 EvernightLogin 的檢查依據；檔案必須屬於
// 目前執行使用者，否則 chmod 會失敗並回報明確錯誤。
func repairKeyFilePermissions(path string) (string, error) {
	if err := os.Chmod(path, 0o600); err != nil {
		return "", fmt.Errorf("设置文件权限失败（文件必须属于当前用户）：%w", err)
	}
	return "mode=0600", nil
}

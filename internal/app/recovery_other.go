//go:build !windows

package app

// repairKeyPermissionsWithElevation 在非 Windows 平台直接收緊檔案模式；
// Unix 的所有者可自行 chmod，不需要提權助手。
func repairKeyPermissionsWithElevation(keyPath string) (string, error) {
	return repairKeyFilePermissions(keyPath)
}

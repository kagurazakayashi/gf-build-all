//go:build windows

package app

import (
	"errors"
	"fmt"
	"os"
	"time"

	"golang.org/x/sys/windows"
)

// elevatedRepairResultWait 是管理員助手啟動後等待 master.key 變為可讀的上限。
const elevatedRepairResultWait = 30 * time.Second

// repairKeyPermissionsWithElevation 先以目前權限修復；非管理員且直接被拒時，
// 透過 ShellExecuteW("runas") 啟動同一個執行檔的 --repair-key 助手。
//
// ShellExecuteW 會等待使用者完成 UAC；取消時回傳 ERROR_CANCELLED。提權助手只
// 接受 validateMasterKeyTarget 通過的 master.key，不接收任意輸出路徑或命令。
func repairKeyPermissionsWithElevation(keyPath string) (string, error) {
	detail, directErr := repairKeyFilePermissions(keyPath)
	if directErr == nil {
		return detail, nil
	}
	if windows.GetCurrentProcessToken().IsElevated() {
		return "", directErr
	}
	if err := launchElevatedKeyRepair(keyPath); err != nil {
		return "", fmt.Errorf("直接修复失败（%v）；%w", directErr, err)
	}
	// 提權助手沒有可繼承的標準輸出；唯一成功條件是原始檔案現在可由目前使用者
	// 開啟，且助手已正常結束。只開啟、不讀取內容。
	deadline := time.Now().Add(elevatedRepairResultWait)
	for time.Now().Before(deadline) {
		f, openErr := os.Open(keyPath)
		if openErr == nil {
			_ = f.Close()
			return "owner=当前用户, dacl=当前用户/SYSTEM/Administrators", nil
		}
		time.Sleep(200 * time.Millisecond)
	}
	return "", fmt.Errorf("管理员助手未在 %s 内完成修复，或 master.key 仍不可读", elevatedRepairResultWait)
}

// launchElevatedKeyRepair 以 UAC 提權啟動受限的 --repair-key 助手。
func launchElevatedKeyRepair(keyPath string) error {
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("定位当前程序失败：%w", err)
	}
	verb, err := windows.UTF16PtrFromString("runas")
	if err != nil {
		return err
	}
	exePtr, err := windows.UTF16PtrFromString(exe)
	if err != nil {
		return err
	}
	argsPtr, err := windows.UTF16PtrFromString(windows.ComposeCommandLine([]string{"--repair-key", keyPath}))
	if err != nil {
		return err
	}
	if err := windows.ShellExecute(0, verb, exePtr, argsPtr, nil, windows.SW_HIDE); err != nil {
		if errors.Is(err, windows.ERROR_CANCELLED) {
			return errors.New("已取消管理员授权（UAC）")
		}
		return fmt.Errorf("请求管理员权限失败：%w", err)
	}
	return nil
}

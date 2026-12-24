package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/kagurazakayashi/gf-build-all/internal/project"
)

// 本檔提供啟動前的環境檢查與可由 UI 引導的修復動作。
//
// 後端：Evernight 載入 master.key 前要求目前使用者能讀取且所有者受信任。
// 檔案從其他機器/帳號複製後可能只保留舊 SID 的 ACL，執行身分一般無權修改，
// 由各平台的 repairKeyPermissionsWithElevation 在保留安全邊界下請求管理員授權。
//
// 前端：Flutter 的更新檢查可能執行 git fetch --tags 並長時間阻塞。啟動器改用
// --no-version-check（見 build/devices.go、build/frontend.go、app/services.go），
// 不修改全域 Git/SSH 設定，也不跳過實際編譯或執行。

// maxMasterKeyBytes 是允許修復的主密鑰檔案大小上限；master.key 只有數百位元組。
const maxMasterKeyBytes = 1 << 20

// RepairKeyPermissions 同步檢查並修復目前後端專案的 Evernight 主密鑰權限。
//
// Windows 一般權限無法修改舊所有者的 ACL 時，會以系統管理員權限重新啟動同一個
// 執行檔執行受限的 --repair-key 助手；UAC 由使用者親自確認。修復成功只調整檔案
// 安全性描述元，不讀取、不覆寫、不備份或刪除密鑰內容。
//
// 可與 StartBackendDebug 搭配使用：修復成功後呼叫端再啟動後端。
func (a *App) RepairKeyPermissions() Result {
	return a.action("repair-key-permissions", func() Result {
		proj := a.Project()
		if proj == nil {
			return noProjectResult()
		}
		if proj.Backend == nil {
			return notSupportedResult("backend")
		}
		if a.Services().BackendRunning {
			return fail(ErrBusy, "cleanup.error.backendRunning", "")
		}
		keyPath, err := backendMasterKeyPath(proj)
		if err != nil {
			return failErr(ErrPreflight, "error.invalidConfig", err)
		}
		canonical, err := validateMasterKeyTarget(keyPath)
		if err != nil {
			return fail(ErrNotFound, "cleanup.error.noKeyFile", keyPath+"："+err.Error())
		}
		detail, err := repairKeyPermissionsWithElevation(canonical)
		if err != nil {
			return failErr(ErrRecovery, "recovery.backend.failed", err)
		}
		return okResult("", detail)
	})
}

// RunKeyRepairHelper 是 Windows UAC 提權後的受限助手入口。
//
// 只接受形如 .../build/data/evernight/master.key 的既有一般檔案；路徑先經過
// 絕對化與符號連結解析，避免被當成任意檔案改寫 ACL 的提權工具。回傳程序退出碼：
// 0 成功、1 修復失敗、2 目標不合法。助手沒有 UI，也不輸出密鑰內容。
func RunKeyRepairHelper(keyPath string) int {
	canonical, err := validateMasterKeyTarget(keyPath)
	if err != nil {
		return 2
	}
	if _, err := repairKeyFilePermissions(canonical); err != nil {
		return 1
	}
	return 0
}

// backendKeyAccessError 在啟動後端前檢查主密鑰是否可讀。
//
// 檔案不存在代表全新部署，Evernight 可自行建立，不屬於錯誤；檔案存在但無法
// 開啟（例如 ACL 只允許其他電腦的舊 SID）才回傳錯誤，讓上層以 ErrNeedsRepair
// 提示使用者修復，而不是啟動後等 30 秒才看到致命初始化錯誤。
func backendKeyAccessError(proj *project.Project) (string, error) {
	keyPath, err := backendMasterKeyPath(proj)
	if err != nil {
		return "", err
	}
	info, statErr := os.Stat(keyPath)
	if errors.Is(statErr, os.ErrNotExist) {
		return keyPath, nil
	}
	if statErr != nil {
		return keyPath, statErr
	}
	if !info.Mode().IsRegular() {
		return keyPath, errors.New("主密钥路径不是常规文件")
	}
	f, openErr := os.Open(keyPath)
	if openErr != nil {
		return keyPath, openErr
	}
	_ = f.Close()
	return keyPath, nil
}

// validateMasterKeyTarget 檢查修復目標的形狀與大小並回傳解析連結後的絕對路徑。
func validateMasterKeyTarget(keyPath string) (string, error) {
	raw := strings.TrimSpace(keyPath)
	if raw == "" {
		return "", errors.New("主密钥路径为空")
	}
	abs, err := filepath.Abs(raw)
	if err != nil {
		return "", err
	}
	canonical, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", err
	}
	canonical = filepath.Clean(canonical)
	if !strings.EqualFold(filepath.Base(canonical), "master.key") {
		return "", fmt.Errorf("拒绝修复非 master.key 目标：%s", canonical)
	}
	evernightDir := filepath.Dir(canonical)
	dataDir := filepath.Dir(evernightDir)
	buildDir := filepath.Dir(dataDir)
	if !strings.EqualFold(filepath.Base(evernightDir), "evernight") ||
		!strings.EqualFold(filepath.Base(dataDir), "data") ||
		!strings.EqualFold(filepath.Base(buildDir), "build") {
		return "", fmt.Errorf("主密钥路径不在 build/data/evernight 下：%s", canonical)
	}
	info, err := os.Lstat(canonical)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("主密钥目标不是常规文件：%s", canonical)
	}
	if info.Size() <= 0 || info.Size() > maxMasterKeyBytes {
		return "", fmt.Errorf("主密钥大小异常（%d 字节），拒绝自动修复", info.Size())
	}
	return canonical, nil
}

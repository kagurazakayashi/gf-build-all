package app

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/kagurazakayashi/gf-build-all/internal/project"
)

// makeTestMasterKey 在臨時後端專案建立符合形狀的 master.key。
func makeTestMasterKey(t *testing.T, root string) string {
	t.Helper()
	path := filepath.Join(root, "build", "data", "evernight", "master.key")
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatalf("建立 master.key 目錄失敗：%v", err)
	}
	if err := os.WriteFile(path, []byte("not-a-real-key"), 0o600); err != nil {
		t.Fatalf("建立 master.key 測試檔失敗：%v", err)
	}
	return path
}

// TestValidateMasterKeyTarget 驗證提權助手只接受既有的一般 master.key。
func TestValidateMasterKeyTarget(t *testing.T) {
	root := t.TempDir()
	key := makeTestMasterKey(t, root)
	got, err := validateMasterKeyTarget(key)
	if err != nil {
		t.Fatalf("合法 master.key 被拒絕：%v", err)
	}
	if filepath.Base(got) != "master.key" {
		t.Fatalf("解析結果應以 master.key 結尾：%q", got)
	}
	if code := RunKeyRepairHelper(key); code != 0 {
		t.Fatalf("助手對自有合法 master.key 應修復成功，得到退出碼 %d", code)
	}

	other := filepath.Join(root, "build", "data", "evernight", "login.db")
	if err := os.WriteFile(other, []byte("x"), 0o600); err != nil {
		t.Fatalf("建立非目標檔失敗：%v", err)
	}
	if _, err := validateMasterKeyTarget(other); err == nil {
		t.Fatal("非 master.key 目標應被拒絕")
	}
	if code := RunKeyRepairHelper(other); code != 2 {
		t.Fatalf("助手對非目標應回傳 2，得到 %d", code)
	}
	wrongDir := filepath.Join(root, "build", "data", "other", "master.key")
	if err := os.MkdirAll(filepath.Dir(wrongDir), 0o700); err != nil {
		t.Fatalf("建立錯誤目錄失敗：%v", err)
	}
	if err := os.WriteFile(wrongDir, []byte("x"), 0o600); err != nil {
		t.Fatalf("建立錯誤路徑檔失敗：%v", err)
	}
	if _, err := validateMasterKeyTarget(wrongDir); err == nil {
		t.Fatal("不在 build/data/evernight 下的目標應被拒絕")
	}

	dirAsKey := filepath.Join(root, "build2", "data", "evernight", "master.key")
	if err := os.MkdirAll(dirAsKey, 0o700); err != nil {
		t.Fatalf("建立目錄型目標失敗：%v", err)
	}
	if _, err := validateMasterKeyTarget(dirAsKey); err == nil {
		t.Fatal("目錄不應被當成可修復的 master.key")
	}
}

// TestBackendKeyAccessPreflight 驗證缺少金鑰不阻擋啟動，異常目標則回傳可修復錯誤。
func TestBackendKeyAccessPreflight(t *testing.T) {
	root := fixtureBackendProject(t)
	a := newTestAppWithTerm(t, newFakeTermRunner())
	if res := a.OpenProject(root); !res.OK {
		t.Fatalf("OpenProject 失敗：%v", res.Err)
	}
	createBackendDebugExe(t, a)
	// 全新專案尚未有 master.key：不應誤報修復。
	if _, err := backendKeyAccessError(a.Project()); err != nil {
		t.Fatalf("缺少 master.key 不應被視為權限問題：%v", err)
	}
	// 把 master.key 放在應為檔案的位置改成目錄，模擬「存在但不可作為一般檔案讀取」。
	keyPath := filepath.Join(root, "build", "data", "evernight", "master.key")
	if err := os.MkdirAll(keyPath, 0o700); err != nil {
		t.Fatalf("建立測試目錄失敗：%v", err)
	}
	res := a.StartBackendDebug()
	if res.OK || res.Err == nil || res.Err.Code != ErrNeedsRepair {
		t.Fatalf("master.key 不可讀應在啟動前回傳 ErrNeedsRepair：%+v", res)
	}
	repair := a.RepairKeyPermissions()
	if repair.OK || repair.Err == nil || repair.Err.Code != ErrNotFound {
		t.Fatalf("修復目錄型目標應明確拒絕：%+v", repair)
	}
}

// TestRepairKeyPermissionsWindowsRoundTrip 驗證提權助手核心在自有檔案上可修復且保留內容。
func TestRepairKeyPermissionsWindowsRoundTrip(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows ACL 修復僅在 Windows 執行")
	}
	root := t.TempDir()
	keyPath := makeTestMasterKey(t, root)
	before, err := os.ReadFile(keyPath)
	if err != nil {
		t.Fatalf("讀取測試檔失敗：%v", err)
	}
	detail, err := repairKeyPermissionsWithElevation(keyPath)
	if err != nil {
		// 特殊受管機器可能連自有檔案 OWNER_SECURITY_INFORMATION 都不允許；
		// 不用跳過掩蓋，直接回報讓測試環境問題可見。
		t.Fatalf("修復自有 master.key 失敗：%v", err)
	}
	if detail == "" {
		t.Fatal("修復成功應回傳 ACL 摘要")
	}
	f, err := os.Open(keyPath)
	if err != nil {
		t.Fatalf("修復後 master.key 應可讀：%v", err)
	}
	_ = f.Close()
	after, err := os.ReadFile(keyPath)
	if err != nil {
		t.Fatalf("修復後讀取內容失敗：%v", err)
	}
	if string(after) != string(before) {
		t.Fatal("修復權限不得修改密鑰內容")
	}
	// 確認後端預檢也接受修復後的檔案。
	proj := &project.Project{
		Root:    root,
		Backend: &project.Backend{Root: root, BuildDir: filepath.Join(root, "build")},
	}
	if _, err := backendKeyAccessError(proj); err != nil {
		t.Fatalf("修復後後端預檢仍失敗：%v", err)
	}
}

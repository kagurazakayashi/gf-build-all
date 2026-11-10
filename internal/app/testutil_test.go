package app

import (
	"os"
	"testing"
	"time"
)

// cleanupTempTree 在測試結束時先於 t.TempDir 的自動清理刪除指定路徑。
//
// 原因（Windows 偶發 flaky，與 internal/deploy 的測試相同的處置）：app 的
// 測試會向臨時目錄寫入日誌、options.json、config.json，部分案例（OpenProject、
// 專案參數、Job 日誌落盤）會一次寫入多個檔案；防毒/索引服務可能在刪除後短暫
// 持有句柄，檔案進入 delete-pending 狀態，緊接著 t.TempDir 的自動 RemoveAll
// 就可能回報 "The directory is not empty"（目錄項尚未完全消失），造成與產品
// 無關的紅燈。
//
// t.Cleanup 為 LIFO、且 t.TempDir 的清理是在其被呼叫時註冊，因此本函式（在
// t.TempDir 之後呼叫）會先執行；用遞進短重試（10ms×n，總計 ≤2s）吸收
// delete-pending/sharing 視窗。最終仍失敗時不主動報錯，避免清理問題掩蓋真正
// 的測試結果。
func cleanupTempTree(t *testing.T, paths ...string) {
	t.Helper()
	t.Cleanup(func() {
		for _, path := range paths {
			if path == "" {
				continue
			}
			for attempt := 0; attempt < 20; attempt++ {
				_ = os.RemoveAll(path)
				if _, err := os.Stat(path); os.IsNotExist(err) {
					break
				}
				time.Sleep(time.Duration(10*(attempt+1)) * time.Millisecond)
			}
		}
	})
}

// tempDir 是 t.TempDir 的加固包裝：建立臨時目錄後立刻註冊 cleanupTempTree，
// 使清理先於 t.TempDir 的自動 RemoveAll 執行，避免 Windows delete-pending flake。
func tempDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	cleanupTempTree(t, dir)
	return dir
}

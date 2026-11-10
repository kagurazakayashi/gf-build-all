package runner

import (
	"os"
	"sync"
	"testing"
	"time"
)

// testTempRoots 記錄每個測試的暫存根目錄（*testing.T → root）。
//
// 目的：讓同一個測試的所有暫存目錄共用一個根，並由單一自訂清理統一移除。
var testTempRoots sync.Map

// testTempRoot 回傳目前測試的暫存根目錄（首次呼叫時建立）。
//
// Windows 上 t.TempDir 的內建清理有時會遇到 delete-pending（子進程剛結束、
// 檔案句柄尚未完全釋放），造成偶發的 `RemoveAll cleanup: The directory is not
// empty`。為了不改動產品程式碼、也不放寬斷言，測試端採用與 internal/deploy
// 相同的加固模式：
//  1. 首次使用時以 t.TempDir() 建立「每測試共用」根目錄（仍由 Go 保證唯一隔離）；
//  2. 立刻註冊自訂清理，對根目錄做 os.RemoveAll 的遞進短重試（10ms×n，總計約 2s）；
//  3. 由於自訂清理註冊得比之後的 manager.Close 更早，t.Cleanup 的 LIFO 順序會讓
//     它「在 manager.Close 之後、t.TempDir 內建清理之前」執行：先等子進程與日誌
//     檔句柄釋放並清空目錄，再交回內建清理收尾，避免 delete-pending 偶發失敗；
//  4. 重試後目錄仍存在時明確 t.Errorf 回報，不掩蓋真實的資源未釋放問題。
func testTempRoot(t *testing.T) string {
	t.Helper()
	if value, ok := testTempRoots.Load(t); ok {
		return value.(string)
	}
	root := t.TempDir()
	testTempRoots.Store(t, root)
	t.Cleanup(func() {
		testTempRoots.Delete(t)
		removeTreeWithRetry(t, root)
	})
	return root
}

// testTempDir 在測試共用的暫存根目錄下建立子目錄。
//
// 這些子目錄由 testTempRoot 的清理統一移除（不需各自註冊 cleanup）；
// 使用 os.MkdirTemp 而非 t.TempDir，避免再疊加一層內建清理的時序不確定性。
func testTempDir(t *testing.T, pattern string) string {
	t.Helper()
	root := testTempRoot(t)
	dir, err := os.MkdirTemp(root, pattern)
	if err != nil {
		t.Fatalf("建立暫存子目錄失敗：%v", err)
	}
	return dir
}

// removeTreeWithRetry 以遞進短重試移除目錄樹。
//
// 20 次嘗試、每次間隔 10ms×n（總計約 2 秒），涵蓋 Windows delete-pending
// 常見的數十毫秒延遲；只要目錄或檔案已不存在即視為完成（IsNotExist）。
func removeTreeWithRetry(t *testing.T, path string) {
	t.Helper()
	if path == "" {
		return
	}
	for attempt := 0; attempt < 20; attempt++ {
		if err := os.RemoveAll(path); err == nil {
			if _, statErr := os.Stat(path); os.IsNotExist(statErr) {
				return
			}
		}
		if _, statErr := os.Stat(path); os.IsNotExist(statErr) {
			return
		}
		time.Sleep(time.Duration(10*(attempt+1)) * time.Millisecond)
	}
	// 重試期滿仍存在：明確回報（不掩蓋真正的檔案/句柄未釋放問題）。
	if _, statErr := os.Stat(path); statErr == nil {
		t.Errorf("暫存目錄清理失敗（可能是 Windows delete-pending 或句柄未釋放）：%s", path)
	}
}

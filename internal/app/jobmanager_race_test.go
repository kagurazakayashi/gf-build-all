package app

import (
	"os"
	"sync"
	"testing"
	"time"

	"github.com/kagurazakayashi/gf-build-all/internal/build"
	"github.com/kagurazakayashi/gf-build-all/internal/runner"
)

// TestJobManagerConcurrentFinishAndAppend 是 T38 的回歸壓力測試。
//
// 重現原本的資料競爭場景：runner 的分派 goroutine 仍可能透過 onRunnerEvent
// 呼叫 appendLine 追加日誌，同時 Job 主迴圈已進入 finishJob 收尾。舊設計在
// finishJob 內 close(logCh)（並把欄位設 nil），與 appendLine 的 send、
// logLoop 的 range 讀取形成 race，可能導致 send-on-closed-channel panic。
//
// 驗證重點：多輪快速 Job（每輪 4 個 goroutine 併發追加）與 finishJob 交錯，
// 不得 panic、不得出現 data race（需 `go test -race`）、logLoop 必須退出、
// 終態不得被重複收尾覆寫。
func TestJobManagerConcurrentFinishAndAppend(t *testing.T) {
	dir := tempDir(t)
	jm := &jobManager{dirs: DirInfo{LogDir: dir}}
	jm.setLogKeep(true, hardLogFileCap)

	const rounds = 100
	for round := 0; round < rounds; round++ {
		j := jm.newJob(build.KindScript, "race-stress", nil)

		var wg sync.WaitGroup
		start := make(chan struct{})
		for worker := 0; worker < 4; worker++ {
			wg.Add(1)
			go func(step int) {
				defer wg.Done()
				<-start
				for i := 0; i < 50; i++ {
					j.appendLine(step, runner.StreamStdout, time.Now(), "壓力測試日誌行")
					if i == 25 {
						// 讓出執行權，增加與 finishJob 交錯的機率。
						time.Sleep(time.Microsecond)
					}
				}
			}(worker)
		}
		close(start)
		if round%2 == 0 {
			time.Sleep(time.Millisecond)
		}
		jm.finishJob(j, JobDone, "")
		wg.Wait()

		info := j.infoCopy()
		if info.State != JobDone {
			t.Fatalf("第 %d 輪終態不正確：%v", round, info.State)
		}
		if info.LogPath == "" {
			t.Fatalf("第 %d 輪缺少日誌檔路徑", round)
		}
		select {
		case <-j.logDone:
		default:
			t.Fatalf("第 %d 輪 logLoop 未在收尾後退出", round)
		}
		// 冪等性：重複 finishJob 不得 panic，也不得覆寫終態。
		jm.finishJob(j, JobFailed, "重複收尾")
		if got := j.infoCopy(); got.State != JobDone || got.Err != "" {
			t.Fatalf("第 %d 輪終態被重複收尾覆寫：%+v", round, got)
		}
		// 記憶體行仍然可讀（appendLine 在收尾後仍可安全追加）。
		if page := j.logs(0, 0); len(page.Lines) == 0 {
			t.Fatalf("第 %d 輪記憶體日誌為空", round)
		}
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("讀取日誌目錄失敗：%v", err)
	}
	if len(entries) == 0 {
		t.Fatal("保留策略開啟時，日誌目錄不應為空")
	}
}

// TestAppendLineAfterFinishNoPanic 驗證收尾後追加日誌不 panic（單執行緒）。
func TestAppendLineAfterFinishNoPanic(t *testing.T) {
	dir := tempDir(t)
	jm := &jobManager{dirs: DirInfo{LogDir: dir}}
	jm.setLogKeep(true, 50)
	j := jm.newJob(build.KindScript, "after-finish", nil)
	j.appendLine(0, runner.StreamStdout, time.Now(), "收尾前")
	jm.finishJob(j, JobFailed, "測試失敗")
	// 收尾後追加：只進記憶體，不得 panic / 寫入已停止的佇列。
	j.appendLine(0, runner.StreamStdout, time.Now(), "收尾後")
	page := j.logs(0, 0)
	if len(page.Lines) < 2 {
		t.Fatalf("收尾後追加的行應保留在記憶體日誌：%d", len(page.Lines))
	}
	info := j.infoCopy()
	if info.State != JobFailed {
		t.Fatalf("失敗終態不正確：%v", info.State)
	}
}

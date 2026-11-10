package app

import (
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/kagurazakayashi/gf-build-all/internal/build"
	"github.com/kagurazakayashi/gf-build-all/internal/runner"
)

// TestFormatCommandEcho 驗證命令回顯的格式與敏感參數脫敏。
func TestFormatCommandEcho(t *testing.T) {
	cases := []struct {
		name string
		spec build.CmdSpec
		want string
	}{
		{
			name: "後端快速構建",
			spec: build.CmdSpec{
				Path: "go",
				Args: []string{"build", "-gcflags=all=-N -l", "-tags", "a,b", "-o", "build/x.exe", "."},
			},
			// 含空白的單一 argv 元素以雙引號呈現（與實際傳參一致）。
			want: `go build "-gcflags=all=-N -l" -tags a,b -o build/x.exe .`,
		},
		{
			name: "含空白的程式路徑",
			spec: build.CmdSpec{
				Path: `C:\Program Files\Go\bin\go.exe`,
				Args: []string{"build", "."},
			},
			want: `"C:\Program Files\Go\bin\go.exe" build .`,
		},
		{
			name: "敏感參數脫敏",
			spec: build.CmdSpec{
				Path: "tool",
				Args: []string{"--password=abc", "--token:xyz", "--api-key=123", "api_key=v", "--auth", "Bearer", "--jobs", "0"},
			},
			want: "tool --password=*** --token:*** --api-key=*** api_key=*** --auth *** --jobs 0",
		},
		{
			name: "前端構建",
			spec: build.CmdSpec{
				Path: "dart",
				Args: []string{"run", "flutter_build_all:build_all", "--config", "P:/repo/frontend/build.ini", "--target", "web,linux"},
			},
			want: "dart run flutter_build_all:build_all --config P:/repo/frontend/build.ini --target web,linux",
		},
		{
			name: "空命令",
			spec: build.CmdSpec{},
			want: "",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := formatCommandEcho(tc.spec); got != tc.want {
				t.Fatalf("formatCommandEcho() = %q，預期 %q", got, tc.want)
			}
		})
	}
}

// TestFormatCommandEchoTruncatesLongCommand 驗證超長命令截斷但保留頭尾。
func TestFormatCommandEchoTruncatesLongCommand(t *testing.T) {
	longArg := strings.Repeat("x", 3000)
	spec := build.CmdSpec{Path: "go", Args: []string{"build", longArg, "TAIL_MARKER"}}
	got := formatCommandEcho(spec)
	if !strings.Contains(got, "…") {
		t.Fatalf("超長命令未截斷：len=%d", len(got))
	}
	if len([]rune(got)) > commandEchoMaxRunes {
		t.Fatalf("截斷後仍超過上限：%d", len([]rune(got)))
	}
	if !strings.HasPrefix(got, "go build ") {
		t.Fatalf("截斷後未保留頭部：%q", got)
	}
	if !strings.HasSuffix(got, "TAIL_MARKER") {
		t.Fatalf("截斷後未保留尾部關鍵參數：%q", got)
	}
}

// TestWriteStepHeaderCmd 驗證 OpCmd 步驟的三行系統日誌格式。
func TestWriteStepHeaderCmd(t *testing.T) {
	jm := &jobManager{}
	j := &jobEntry{limit: 100}
	step := build.Step{
		Name: "快速構建（當前平台）",
		Op:   build.OpCmd,
		Cmd: build.CmdSpec{
			Dir:  `P:\repo\build`,
			Path: "go",
			Args: []string{"build", "-gcflags=all=-N -l", "-tags", "lang_zh_cn,alert", "-o", `build\demo_build.exe`, "."},
		},
	}
	jm.writeStepHeader(j, 1, 5, step)
	page := j.logs(0, 0)
	if len(page.Lines) != 3 {
		t.Fatalf("OpCmd 步驟應寫 3 行，實際 %d 行：%+v", len(page.Lines), page.Lines)
	}
	want := []string{
		"[job] step 2/5: 快速構建（當前平台）",
		`[job] exec: go build "-gcflags=all=-N -l" -tags lang_zh_cn,alert -o build\demo_build.exe .`,
		`[job] cwd: P:\repo\build`,
	}
	for i, line := range page.Lines {
		if line.Step != -1 {
			t.Errorf("第 %d 行應為 Job 級系統訊息（Step=-1）：%d", i, line.Step)
		}
		if line.Stream != runner.StreamSystem {
			t.Errorf("第 %d 行應為 StreamSystem：%v", i, line.Stream)
		}
		if line.Text != want[i] {
			t.Errorf("第 %d 行 = %q，預期 %q", i, line.Text, want[i])
		}
	}
}

// TestWriteStepHeaderNoDir 驗證沒有工作目錄時不寫 cwd 行。
func TestWriteStepHeaderNoDir(t *testing.T) {
	jm := &jobManager{}
	j := &jobEntry{limit: 100}
	step := build.Step{Name: "工具", Op: build.OpCmd, Cmd: build.CmdSpec{Path: "go", Args: []string{"version"}}}
	jm.writeStepHeader(j, 0, 1, step)
	page := j.logs(0, 0)
	if len(page.Lines) != 2 {
		t.Fatalf("缺少工作目錄時應寫 2 行，實際 %d 行：%+v", len(page.Lines), page.Lines)
	}
	if !strings.HasPrefix(page.Lines[0].Text, "[job] step 1/1: ") {
		t.Fatalf("步驟行格式不正確：%q", page.Lines[0].Text)
	}
	if page.Lines[1].Text != "[job] exec: go version" {
		t.Fatalf("exec 行格式不正確：%q", page.Lines[1].Text)
	}
}

// TestWriteStepHeaderFunc 驗證 OpFunc 步驟維持原本的進度行（無 exec/cwd）。
func TestWriteStepHeaderFunc(t *testing.T) {
	jm := &jobManager{}
	j := &jobEntry{limit: 100}
	jm.writeStepHeader(j, 1, 3, build.Step{Name: "同步資源", Op: build.OpFunc})
	page := j.logs(0, 0)
	if len(page.Lines) != 1 {
		t.Fatalf("OpFunc 步驟應寫 1 行，實際 %d 行：%+v", len(page.Lines), page.Lines)
	}
	if !strings.HasPrefix(page.Lines[0].Text, "[job] ") {
		t.Fatalf("進度行缺少 [job] 前綴：%q", page.Lines[0].Text)
	}
	if strings.Contains(page.Lines[0].Text, "[job] exec:") {
		t.Fatalf("OpFunc 步驟不應寫 exec 行：%q", page.Lines[0].Text)
	}
}

// TestJobLogEchoesRealCommand 端到端驗證：真實執行的 Job 日誌含命令回顯。
func TestJobLogEchoesRealCommand(t *testing.T) {
	goPath, err := exec.LookPath("go")
	if err != nil {
		t.Skip("找不到 go，跳過端到端命令回顯測試")
	}
	a := newTestApp(t)
	workDir := tempDir(t)
	plan := &build.Plan{
		Kind:        build.KindScript,
		Title:       "echo command",
		ProjectRoot: workDir,
		Steps: []build.Step{{
			Name: "輸出 Go 版本",
			Op:   build.OpCmd,
			Cmd: build.CmdSpec{
				Dir:  workDir,
				Path: goPath,
				Args: []string{"env", "GOVERSION"},
			},
		}},
	}
	jobID, startErr := a.jobs.StartPlan(plan)
	if startErr != nil {
		t.Fatalf("啟動 Job 失敗：%v", startErr)
	}

	deadline := time.Now().Add(60 * time.Second)
	var info JobInfo
	for time.Now().Before(deadline) {
		current, ok := a.jobs.Job(jobID)
		if !ok {
			t.Fatalf("Job %s 不存在", jobID)
		}
		info = current
		if !current.Running() {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if info.Running() {
		t.Fatalf("Job 在 60s 內未結束：%+v", info)
	}
	if info.State != JobDone {
		t.Logf("命令以非零退出（本測試只驗證日誌）：state=%v err=%s", info.State, info.Err)
	}

	page := a.JobLogs(jobID, 0, 0)
	lines := make([]string, 0, len(page.Lines))
	execLine := ""
	for _, line := range page.Lines {
		lines = append(lines, line.Text)
		if strings.HasPrefix(line.Text, "[job] exec: ") {
			execLine = line.Text
		}
	}
	joined := strings.Join(lines, "\n")
	wantLines := []string{
		"[job] step 1/1: 輸出 Go 版本",
		"env GOVERSION",
		"[job] cwd: " + workDir,
	}
	for _, want := range wantLines {
		if !strings.Contains(joined, want) {
			t.Errorf("Job 日誌缺少 %q\n--- 實際日誌 ---\n%s", want, joined)
		}
	}
	if execLine == "" {
		t.Fatalf("缺少 [job] exec 行：%s", joined)
	}
	// 程式路徑含空白時應加引號，參數原樣呈現。
	if !strings.Contains(execLine, "env GOVERSION") {
		t.Fatalf("exec 行未包含實際 argv：%q", execLine)
	}
}

// TestFormatCommandEchoMasksSeparateValue 驗證「--旗標 值」與等號形式都脫敏。
func TestFormatCommandEchoMasksSeparateValue(t *testing.T) {
	spec := build.CmdSpec{
		Path: "tool",
		Args: []string{"--password", "hunter2", "--api_key", "abc", "--token=xyz", "positional"},
	}
	got := formatCommandEcho(spec)
	for _, leaked := range []string{"hunter2", "abc", "xyz"} {
		if strings.Contains(got, leaked) {
			t.Fatalf("敏感值 %q 洩漏：%q", leaked, got)
		}
	}
	want := "tool --password *** --api_key *** --token=*** positional"
	if got != want {
		t.Fatalf("formatCommandEcho() = %q，預期 %q", got, want)
	}
}

package app

import (
	"testing"

	"github.com/kagurazakayashi/gf-build-all/internal/build"
)

// TestJobInfoTransient 驗證「忙碌提示」的口徑：常駐服務型 Job 不是一次性任務，
// 其餘（建置、安裝、腳本、子模組更新、未知自訂 Kind）都視為一次性。
func TestJobInfoTransient(t *testing.T) {
	cases := []struct {
		name string
		kind build.Kind
		want bool
	}{
		{"後端服務（backend-run）", kindBackendRun, false},
		{"後端除錯（backend-debug）", kindBackendDebug, false},
		{"前端除錯（frontend-debug）", kindFrontendDebug, false},
		{"後端快速建置", build.KindBackendQuick, true},
		{"後端發佈建置", build.KindBackendRelease, true},
		{"腳本", kindScript, true},
		{"Web 部署", build.KindWebDeploy, true},
		{"子模組更新", build.KindSubmodule, true},
		{"安裝自身", kindInstall, true},
		{"未知／零值 Kind", build.Kind(""), true},
	}
	for _, cse := range cases {
		t.Run(cse.name, func(t *testing.T) {
			job := JobInfo{Kind: cse.kind}
			if got := job.Transient(); got != cse.want {
				t.Errorf("Kind=%q Transient() = %v，want %v", cse.kind, got, cse.want)
			}
		})
	}
}

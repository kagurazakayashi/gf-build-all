package app

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/kagurazakayashi/gf-build-all/internal/config"
)

// makeRealBackendProject 在 root 下建立「真正的後端專案」結構：
// go.mod + build.ini + go-build-all/go.mod。
func makeRealBackendProject(t *testing.T, root string) {
	t.Helper()
	files := map[string]string{
		"go.mod":              "module example.com/demo\n\ngo 1.25\n",
		"build.ini":           "[project]\nname = demo\n",
		"go-build-all/go.mod": "module example.com/go-build-all\n\ngo 1.25\n",
	}
	for name, content := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatalf("建立目錄失敗：%v", err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatalf("寫入 %s 失敗：%v", name, err)
		}
	}
}

// makeNestedDirs 在 root 下建立 depth 層巢狀目錄（d1/d2/...），回傳最深目錄。
func makeNestedDirs(t *testing.T, root string, depth int) string {
	t.Helper()
	current := root
	for i := 1; i <= depth; i++ {
		current = filepath.Join(current, "d"+itoa(i))
	}
	if err := os.MkdirAll(current, 0o700); err != nil {
		t.Fatalf("建立巢狀目錄失敗：%v", err)
	}
	return current
}

// itoa 是避免引入 strconv 的小工具（僅測試用）。
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [8]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

// TestDetectContainingProjectFromSubdir 驗證從專案子目錄可向上找到專案根。
func TestDetectContainingProjectFromSubdir(t *testing.T) {
	root := tempDir(t)
	makeRealBackendProject(t, root)
	sub := filepath.Join(root, "sub", "a")
	if err := os.MkdirAll(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	// 以子目錄為起點。
	if got, ok := DetectContainingProject(sub); !ok || !samePathLoose(got, root) {
		t.Fatalf("從子目錄探測失敗：root=%q ok=%v，預期 %q", got, ok, root)
	}
	// 以專案根自身為起點。
	if got, ok := DetectContainingProject(root); !ok || !samePathLoose(got, root) {
		t.Fatalf("從專案根探測失敗：root=%q ok=%v", got, ok)
	}
	// 以檔案路徑為起點（如 exe 路徑）應取所在目錄。
	exeLike := filepath.Join(sub, "GFBuildAll.exe")
	if err := os.WriteFile(exeLike, []byte("fake"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, ok := DetectContainingProject(exeLike); !ok || !samePathLoose(got, root) {
		t.Fatalf("從檔案路徑探測失敗：root=%q ok=%v", got, ok)
	}
}

// TestDetectContainingProjectDepthLimit 驗證最多向上 8 層。
func TestDetectContainingProjectDepthLimit(t *testing.T) {
	root := tempDir(t)
	makeRealBackendProject(t, root)

	// 8 層：可偵測到（起始目錄深度 8）。
	deep8 := makeNestedDirs(t, root, 8)
	if got, ok := DetectContainingProject(deep8); !ok || !samePathLoose(got, root) {
		t.Fatalf("8 層深度應可偵測：root=%q ok=%v", got, ok)
	}
	// 9 層：超過上限，不應偵測到專案（root 在深度 9）。
	deep9 := makeNestedDirs(t, root, 9)
	if got, ok := DetectContainingProject(deep9); ok {
		t.Fatalf("9 層深度不應偵測到專案，卻得到 %q", got)
	}
}

// TestDetectContainingProjectRejectsNonProject 驗證只含 go.mod / 只含腳本的目錄不算目標專案。
func TestDetectContainingProjectRejectsNonProject(t *testing.T) {
	// 僅 go.mod。
	gomodOnly := tempDir(t)
	if err := os.WriteFile(filepath.Join(gomodOnly, "go.mod"), []byte("module example.com/x\n\ngo 1.25\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, ok := DetectContainingProject(gomodOnly); ok {
		t.Fatalf("僅 go.mod 的目錄不應視為目標專案，卻得到 %q", got)
	}

	// 僅零散腳本。
	scriptsOnly := tempDir(t)
	if err := os.WriteFile(filepath.Join(scriptsOnly, "build.bat"), []byte("@echo off\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(scriptsOnly, "deploy.sh"), []byte("echo hi\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, ok := DetectContainingProject(scriptsOnly); ok {
		t.Fatalf("僅腳本的目錄不應視為目標專案，卻得到 %q", got)
	}

	// 完全無關的空目錄。
	empty := tempDir(t)
	if got, ok := DetectContainingProject(empty); ok {
		t.Fatalf("空目錄不應視為目標專案，卻得到 %q", got)
	}
}

// TestDetectContainingProjectFrontendOnly 驗證只有前端的專案也可被接受。
func TestDetectContainingProjectFrontendOnly(t *testing.T) {
	root := tempDir(t)
	frontend := filepath.Join(root, "frontend")
	if err := os.MkdirAll(frontend, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(frontend, "pubspec.yaml"), []byte("name: demo\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(frontend, "build.ini"), []byte("[project]\nname = demo\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, ok := DetectContainingProject(root); !ok || !samePathLoose(got, root) {
		t.Fatalf("僅前端的專案應可被偵測：root=%q ok=%v", got, ok)
	}
}

// TestDetectContainingProjectDegradesGracefully 驗證異常輸入不 panic 且回傳 false。
func TestDetectContainingProjectDegradesGracefully(t *testing.T) {
	cases := []string{
		"",                               // 空字串
		"   ",                            // 空白
		filepath.Join(tempDir(t), "不存在"), // 不存在的路徑
	}
	for _, start := range cases {
		root, ok := DetectContainingProject(start)
		if ok || root != "" {
			t.Errorf("DetectContainingProject(%q) 應回傳 (\"\", false)，實際 (%q, %v)", start, root, ok)
		}
	}
	// 卷根：只驗證不 panic（結果取決於機器上是否有目標專案）。
	_, _ = DetectContainingProject(string(filepath.Separator))
}

// TestDetectContainingProjectDoesNotWrite 驗證探測為只讀操作，不新增檔案。
func TestDetectContainingProjectDoesNotWrite(t *testing.T) {
	root := tempDir(t)
	makeRealBackendProject(t, root)
	before := snapshotTree(t, root)
	_, _ = DetectContainingProject(root)
	after := snapshotTree(t, root)
	if before != after {
		t.Fatalf("DetectContainingProject 寫入了檔案：before=%d entries, after=%d entries", before, after)
	}
}

// TestDetectContainingProjectSymlink 驗證符號連結路徑會被規範化（平台不支援則跳過）。
func TestDetectContainingProjectSymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows 建立目錄符號連結通常需要管理員權限，跳過")
	}
	root := tempDir(t)
	makeRealBackendProject(t, root)
	linkParent := tempDir(t)
	link := filepath.Join(linkParent, "link")
	if err := os.Symlink(root, link); err != nil {
		t.Skipf("無法建立符號連結：%v", err)
	}
	// 起點必須是真實存在的目錄（EvalSymlinks 需要可解析），因此先建立 sub。
	sub := filepath.Join(link, "sub")
	if err := os.MkdirAll(sub, 0o700); err != nil {
		t.Fatalf("建立符號連結下的子目錄失敗：%v", err)
	}
	got, ok := DetectContainingProject(sub)
	if !ok {
		t.Fatalf("從符號連結子目錄應偵測到專案：%q", sub)
	}
	resolvedRoot := root
	if real, err := filepath.EvalSymlinks(root); err == nil {
		resolvedRoot = real
	}
	if !samePathLoose(got, root) && !samePathLoose(got, resolvedRoot) {
		t.Fatalf("符號連結規範化失敗：%q 應指向 %q（或 %q）", got, root, resolvedRoot)
	}
}

// TestApplyContainingProjectPriorityOverActive 驗證 containing 專案優先於上次保存的 Active。
func TestApplyContainingProjectPriorityOverActive(t *testing.T) {
	cfgDir := tempDir(t)
	activeRoot := tempDir(t)
	makeRealBackendProject(t, activeRoot)
	containingRoot := tempDir(t)
	makeRealBackendProject(t, containingRoot)
	sub := makeNestedDirs(t, containingRoot, 2)

	// 預先寫入「上次 Active = activeRoot」的 config.json。
	cfg := config.Default()
	cfg.Language = "zh-Hans"
	cfg.Theme = config.ThemeSystem
	cfg.Active = activeRoot
	cfgPath := filepath.Join(cfgDir, "config.json")
	if err := cfg.SaveTo(cfgPath); err != nil {
		t.Fatalf("寫入初始設定失敗：%v", err)
	}

	a, err := New(Options{
		ConfigPath: cfgPath,
		LogDir:     filepath.Join(cfgDir, "logs"),
		Headless:   true,
		Lang:       "zh-Hans",
	})
	if err != nil {
		t.Fatalf("New 失敗：%v", err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = a.Shutdown(ctx)
	}()

	// 測試執行檔目前所在的目錄不應被誤判為目標專案（除非環境特殊）；
	// 若 New 已自動選中，也必須是 activeRoot（來自 Active）。
	if proj := a.Project(); proj != nil && !samePathLoose(proj.Root, activeRoot) {
		t.Fatalf("New 後的初始專案非預期：%q", proj.Root)
	}

	if !a.applyContainingProject(sub) {
		t.Fatalf("applyContainingProject 應成功選中 %q", containingRoot)
	}
	proj := a.Project()
	if proj == nil || !samePathLoose(proj.Root, containingRoot) {
		t.Fatalf("containing 專案未生效：%+v", proj)
	}
	// 與手動 OpenProject 一致：保存 Active 並更新最近專案。
	gotCfg := a.Config()
	if !samePathLoose(gotCfg.Active, containingRoot) {
		t.Fatalf("config.Active 未更新為 containing 專案：%q", gotCfg.Active)
	}
	foundRecent := false
	for _, ref := range gotCfg.Projects {
		if samePathLoose(ref.Path, containingRoot) {
			foundRecent = true
			break
		}
	}
	if !foundRecent {
		t.Fatalf("最近專案未包含 containing 專案：%+v", gotCfg.Projects)
	}

	// 再次套用同一 containing 目錄應為冪等（不重複寫入、不變更狀態）。
	if !a.applyContainingProject(sub) {
		t.Fatal("重複套用同一 containing 專案應成功")
	}
	if again := a.Project(); again == nil || !samePathLoose(again.Root, containingRoot) {
		t.Fatalf("重複套用後專案不正確：%+v", again)
	}
	// 無效起點不得改變現有專案。
	if a.applyContainingProject("") {
		t.Fatal("空起點不應成功")
	}
	if final := a.Project(); final == nil || !samePathLoose(final.Root, containingRoot) {
		t.Fatalf("無效起點改變了目前專案：%+v", final)
	}
}

// TestApplyContainingProjectNoProjectDetected 驗證偵測不到時靜默保持原狀。
func TestApplyContainingProjectNoProjectDetected(t *testing.T) {
	a := newTestApp(t)
	empty := tempDir(t)
	if a.applyContainingProject(empty) {
		t.Fatal("空目錄不應被自動選為專案")
	}
	if proj := a.Project(); proj != nil {
		t.Fatalf("偵測失敗不應改變專案狀態：%+v", proj)
	}
}

// mustAbs 回傳絕對路徑（測試輔助）。
func mustAbs(t *testing.T, path string) string {
	t.Helper()
	abs, err := filepath.Abs(path)
	if err != nil {
		t.Fatalf("filepath.Abs 失敗：%v", err)
	}
	return abs
}

// samePathLoose 以絕對路徑比較兩個路徑是否指同一位置（大小寫不敏感於 Windows）。
func samePathLoose(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	aa, errA := filepath.Abs(a)
	bb, errB := filepath.Abs(b)
	if errA != nil || errB != nil {
		return false
	}
	aa = filepath.Clean(aa)
	bb = filepath.Clean(bb)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(aa, bb)
	}
	return aa == bb
}

// snapshotTree 回傳目錄樹的檔案項目數（用於只讀驗證）。
func snapshotTree(t *testing.T, root string) int {
	t.Helper()
	count := 0
	err := filepath.WalkDir(root, func(_ string, entry os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if !entry.IsDir() {
			count++
		}
		return nil
	})
	if err != nil {
		t.Fatalf("遍歷目錄失敗：%v", err)
	}
	return count
}

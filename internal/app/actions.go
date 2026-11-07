package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/kagurazakayashi/gf-build-all/internal/build"
	"github.com/kagurazakayashi/gf-build-all/internal/config"
	"github.com/kagurazakayashi/gf-build-all/internal/deploy"
	"github.com/kagurazakayashi/gf-build-all/internal/env"
	"github.com/kagurazakayashi/gf-build-all/internal/i18n"
	"github.com/kagurazakayashi/gf-build-all/internal/project"
	"github.com/kagurazakayashi/gf-build-all/internal/runner"
)

// OpenProject 探測指定目錄為專案，更新最近專案並發 EvProject。
//
// 為同步操作（只做檔案系統探測，速度快），可在 UI 主線程呼叫。
func (a *App) OpenProject(root string) Result {
	return a.action("open-project", func() Result {
		root = strings.TrimSpace(root)
		if root == "" {
			return fail(ErrNoProject, "project.required", "")
		}
		abs, err := filepath.Abs(root)
		if err != nil {
			return failErr(ErrNotFound, "error.invalidProject", err)
		}
		abs = filepath.Clean(abs)
		if info, statErr := os.Stat(abs); statErr != nil || !info.IsDir() {
			return fail(ErrNotFound, "error.projectNotFound", abs)
		}
		proj, err := project.Detect(abs)
		if err != nil {
			return failErr(ErrNotFound, "error.projectDetection", err)
		}

		a.mu.Lock()
		a.proj = proj
		a.projAt = time.Now()
		a.cfg.Active = proj.Root
		a.cfg.AddRecentProject(proj.Root, proj.Name, a.prefs.RecentLimit)
		a.cfg.Normalize()
		a.mu.Unlock()
		a.refreshHealth()

		var saveErr error
		if err := a.saveConfig(); err != nil {
			saveErr = err
		}
		a.bus.Publish(Event{Type: EvProject, Project: cloneProject(proj)})
		res := okResult("", cloneProject(proj))
		if saveErr != nil {
			// 不阻塞開啟專案，但把持久化失敗回報給 UI（§2.9.1 約束 4）。
			res.Err = newError(ErrConfig, "error.preferences", saveErr.Error())
		}
		return res
	})
}

// RemoveRecent 從最近專案清單移除指定路徑（不刪除磁碟檔案）。
func (a *App) RemoveRecent(path string) Result {
	return a.action("remove-recent", func() Result {
		normalized := normalizeOptionsKey(path)
		if normalized == "" {
			return fail(ErrNotFound, "project.pathUnavailable", path)
		}
		a.mu.Lock()
		kept := make([]config.ProjectRef, 0, len(a.cfg.Projects))
		removed := false
		for _, ref := range a.cfg.Projects {
			if normalizeOptionsKey(ref.Path) == normalized {
				removed = true
				continue
			}
			kept = append(kept, ref)
		}
		if !removed {
			a.mu.Unlock()
			return fail(ErrNotFound, "project.pathUnavailable", path)
		}
		a.cfg.Projects = kept
		if normalizeOptionsKey(a.cfg.Active) == normalized {
			a.cfg.Active = ""
			a.proj = nil
		}
		proj := cloneProject(a.proj)
		a.mu.Unlock()
		if err := a.saveConfig(); err != nil {
			return failErr(ErrConfig, "error.preferences", err)
		}
		a.bus.Publish(Event{Type: EvProject, Project: proj})
		return okResult("", nil)
	})
}

// SetLanguage 切換介面語言並持久化。
func (a *App) SetLanguage(lang string) Result {
	return a.action("set-language", func() Result {
		next := parseLangOr(lang, a.Lang())
		a.mu.Lock()
		a.lang = next
		a.cfg.Language = string(next)
		a.mu.Unlock()
		err := a.saveConfig()
		a.bus.Publish(Event{Type: EvPrefs})
		if err != nil {
			return failErr(ErrConfig, "error.preferences", err)
		}
		return okResult("", string(next))
	})
}

// parseLangOr 解析語言字串；無法解析時回退 fallback。
func parseLangOr(lang string, fallback i18n.Lang) i18n.Lang {
	lang = strings.TrimSpace(lang)
	if lang == "" {
		return fallback
	}
	return i18n.ParseLang(lang)
}

// SetTheme 切換主題（system/light/dark）並持久化。
func (a *App) SetTheme(mode string) Result {
	return a.action("set-theme", func() Result {
		normalized := strings.ToLower(strings.TrimSpace(mode))
		switch normalized {
		case config.ThemeSystem, config.ThemeLight, config.ThemeDark:
		default:
			return fail(ErrPreflight, "error.invalidConfig", mode)
		}
		a.mu.Lock()
		a.cfg.Theme = normalized
		a.mu.Unlock()
		err := a.saveConfig()
		a.bus.Publish(Event{Type: EvPrefs})
		if err != nil {
			return failErr(ErrConfig, "error.preferences", err)
		}
		return okResult("", normalized)
	})
}

// RefreshTools 非同步重新探測工具鏈，完成後發 EvTools/EvHealth。
func (a *App) RefreshTools() Result {
	return a.action("refresh-tools", func() Result {
		if !a.detecting.CompareAndSwap(false, true) {
			return busyResult("")
		}
		a.mu.RLock()
		closed := a.closed.Load()
		a.mu.RUnlock()
		if closed {
			a.detecting.Store(false)
			return fail(ErrCanceled, "error.operationInProgress", "應用已關閉")
		}
		a.detectWG.Add(1)
		go func() {
			defer a.detectWG.Done()
			defer a.detecting.Store(false)
			tools := env.DetectContext(a.ctx)
			a.mu.Lock()
			a.tools = tools
			a.toolsOK = true
			a.mu.Unlock()
			a.refreshHealth()
			a.publishTools()
		}()
		return okResult("", nil)
	})
}

// RescanTools 是 RefreshTools 的別名（團隊任務用語）。
func (a *App) RescanTools() Result { return a.RefreshTools() }

// SaveConfig 將目前設定原子落盤。
func (a *App) SaveConfig() Result {
	return a.action("save-config", func() Result {
		if err := a.saveConfig(); err != nil {
			return failErr(ErrConfig, "error.preferences", err)
		}
		return okResult("", nil)
	})
}

// SaveOptions 將 options.json 目前內容落盤。
func (a *App) SaveOptions() Result {
	return a.action("save-options", func() Result {
		if a.optsStore == nil {
			return fail(ErrConfig, "error.preferences", "options.json 未初始化")
		}
		if err := a.optsStore.Save(); err != nil {
			return failErr(ErrConfig, "error.preferences", err)
		}
		return okResult("", nil)
	})
}

// SetLimits 更新日誌行數上限與成功任務日誌保留策略，並盡量即時生效
// （新建立的 Job/runner 條目使用新上限；執行中的任務不受影響）。
func (a *App) SetLimits(logLines int, keepLogFiles bool) Result {
	return a.action("set-limits", func() Result {
		if logLines < 1000 {
			logLines = config.DefaultLogLines
		}
		a.mu.Lock()
		a.cfg.Limits.LogLines = logLines
		a.cfg.Limits.KeepLogFiles = keepLogFiles
		a.mu.Unlock()
		if a.jobs != nil {
			a.jobs.setRingSize(logLines)
			_, maxFiles := a.jobs.retentionConfig()
			a.jobs.setLogKeep(keepLogFiles, maxFiles)
		}
		if err := a.saveConfig(); err != nil {
			return failErr(ErrConfig, "error.preferences", err)
		}
		a.bus.Publish(Event{Type: EvPrefs})
		return okResult("", nil)
	})
}

// SetInstallTarget 保存「安裝自身 exe」的目標路徑。
func (a *App) SetInstallTarget(target string) Result {
	return a.action("set-install-target", func() Result {
		a.mu.Lock()
		a.cfg.InstallTarget = strings.TrimSpace(target)
		a.mu.Unlock()
		if err := a.saveConfig(); err != nil {
			return failErr(ErrConfig, "error.preferences", err)
		}
		a.bus.Publish(Event{Type: EvPrefs})
		return okResult("", target)
	})
}

// SaveWindowState 保存視窗尺寸/位置/最大化狀態。
func (a *App) SaveWindowState(ws config.WindowState) Result {
	return a.action("save-window-state", func() Result {
		a.mu.Lock()
		a.cfg.Window = ws
		a.mu.Unlock()
		if err := a.saveConfig(); err != nil {
			return failErr(ErrConfig, "error.preferences", err)
		}
		return okResult("", ws)
	})
}

// saveConfig 以原子寫入保存設定（呼叫端不得持有 a.mu）。
func (a *App) saveConfig() error {
	a.mu.RLock()
	cfg := *a.cfg
	if len(a.cfg.Projects) > 0 {
		cfg.Projects = append([]config.ProjectRef(nil), a.cfg.Projects...)
	}
	path := a.cfgPath
	a.mu.RUnlock()
	cfg.Normalize()
	return cfg.SaveTo(path)
}

// ProjectOptions 回傳目前專案的持久化構建/運行參數（§4.7）。
func (a *App) ProjectOptions() ProjectOptions {
	proj := a.Project()
	if proj == nil || a.optsStore == nil {
		return ProjectOptions{}
	}
	return a.optsStore.Get(proj.Root)
}

// SaveProjectOptions 保存目前專案的持久化參數。
func (a *App) SaveProjectOptions(po ProjectOptions) Result {
	return a.action("save-project-options", func() Result {
		proj := a.Project()
		if proj == nil {
			return noProjectResult()
		}
		if a.optsStore == nil {
			return fail(ErrConfig, "error.preferences", "options.json 未初始化")
		}
		if err := a.optsStore.Put(proj.Root, po); err != nil {
			return failErr(ErrConfig, "error.preferences", err)
		}
		return okResult("", po)
	})
}

// ResetProjectOptions 清除目前專案的持久化參數。
func (a *App) ResetProjectOptions() Result {
	return a.action("reset-project-options", func() Result {
		proj := a.Project()
		if proj == nil {
			return noProjectResult()
		}
		if a.optsStore == nil {
			return okResult("", nil)
		}
		if err := a.optsStore.Delete(proj.Root); err != nil {
			return failErr(ErrConfig, "error.preferences", err)
		}
		return okResult("", nil)
	})
}

// ---- 構建動作 ----

// QuickBuild 執行後端快速構建（單平台 Debug）。
func (a *App) QuickBuild(o build.BackendQuickOptions) Result {
	return a.action("quick-build", func() Result {
		proj := a.Project()
		if proj == nil {
			return noProjectResult()
		}
		if proj.Backend == nil {
			return notSupportedResult("backend")
		}
		plan, err := build.BackendQuick(proj, o)
		if err != nil {
			return failErr(ErrPreflight, "error.invalidConfig", err)
		}
		return a.startBuildPlan(plan, proj.Root)
	})
}

// ReleaseBuild 執行後端發佈構建（go-build-all，會清空 bin/）。
func (a *App) ReleaseBuild(o build.BackendReleaseOptions) Result {
	return a.action("release-build", func() Result {
		proj := a.Project()
		if proj == nil {
			return noProjectResult()
		}
		if proj.Backend == nil {
			return notSupportedResult("backend")
		}
		plan, err := build.BackendRelease(proj, o)
		if err != nil {
			return failErr(ErrPreflight, "error.invalidConfig", err)
		}
		return a.startBuildPlan(plan, proj.Root)
	})
}

// BuildBackend 依模式分派到 QuickBuild / ReleaseBuild（§2.9 單一入口）。
func (a *App) BuildBackend(o BuildBackendOptions) Result {
	if o.Mode == ModeRelease {
		return a.ReleaseBuild(o.Release)
	}
	return a.QuickBuild(o.Quick)
}

// FrontendBuild 執行 Flutter 前端構建（支援多 target）。
func (a *App) FrontendBuild(o build.FrontendOptions) Result {
	return a.action("frontend-build", func() Result {
		proj := a.Project()
		if proj == nil {
			return noProjectResult()
		}
		if proj.Frontend == nil {
			return notSupportedResult("frontend")
		}
		plan, err := build.Frontend(proj, o)
		if err != nil {
			return failErr(ErrPreflight, "error.invalidConfig", err)
		}
		return a.startBuildPlan(plan, proj.Root)
	})
}

// BuildFrontend 是 FrontendBuild 的別名（§2.9 用語）。
func (a *App) BuildFrontend(o build.FrontendOptions) Result { return a.FrontendBuild(o) }

// DeployWeb 將 Web 產物部署到後端 web_dist（整體替換並移動）。
func (a *App) DeployWeb(o build.WebDeployOptions) Result {
	return a.action("deploy-web", func() Result {
		proj := a.Project()
		if proj == nil {
			return noProjectResult()
		}
		if proj.Frontend == nil || proj.Backend == nil {
			return notSupportedResult("web-deploy")
		}
		plan, err := build.WebDeploy(proj, o)
		if err != nil {
			return failErr(ErrPreflight, "error.invalidConfig", err)
		}
		return a.startBuildPlan(plan, proj.Root)
	})
}

// SyncAssets 同步共用資源（file/unit.json → 各前端資源目錄）。
func (a *App) SyncAssets() Result {
	return a.action("sync-assets", func() Result {
		proj := a.Project()
		if proj == nil {
			return noProjectResult()
		}
		if proj.Frontend == nil {
			return notSupportedResult("frontend")
		}
		plan, err := build.SyncAssets(proj)
		if err != nil {
			return failErr(ErrPreflight, "error.invalidConfig", err)
		}
		return a.startBuildPlan(plan, proj.Root)
	})
}

// UpdateSubmodules 更新 Git 子模組（可能移動子模組指標）。
func (a *App) UpdateSubmodules(o build.SubmoduleOptions) Result {
	return a.action("update-submodules", func() Result {
		proj := a.Project()
		if proj == nil {
			return noProjectResult()
		}
		if !proj.Git {
			return fail(ErrNotSupported, "maintenance.noRepository", proj.Root)
		}
		plan, err := build.SubmoduleUpdate(proj, o)
		if err != nil {
			return failErr(ErrPreflight, "error.invalidConfig", err)
		}
		return a.startBuildPlan(plan, proj.Root)
	})
}

// GenerateIcons 生成前端桌面圖示。
func (a *App) GenerateIcons(o build.IconOptions) Result {
	return a.action("generate-icons", func() Result {
		proj := a.Project()
		if proj == nil {
			return noProjectResult()
		}
		if proj.Frontend == nil {
			return notSupportedResult("frontend")
		}
		plan, err := build.GenerateIcons(proj, o)
		if err != nil {
			return failErr(ErrPreflight, "error.invalidConfig", err)
		}
		return a.startBuildPlan(plan, proj.Root)
	})
}

// startBuildPlan 取得全域構建鎖後啟動 Plan。
func (a *App) startBuildPlan(plan *build.Plan, projectRoot string) Result {
	if plan.ProjectRoot == "" {
		plan.ProjectRoot = projectRoot
	}
	if appErr := a.checkPlan(plan); appErr != nil {
		return failResult(appErr)
	}
	if owner, ok := a.acquireBuild(); !ok {
		return busyResult(owner)
	}
	id, err := a.jobs.StartPlan(plan)
	if err != nil {
		a.releaseBuild()
		return failErr(ErrStart, "error.commandStart", err)
	}
	a.bindBuildOwner(id)
	return okResult(id, plan)
}

// checkPlan 以工具鏈狀態執行 Plan.Check，轉為 AppError。
func (a *App) checkPlan(plan *build.Plan) *AppError {
	preflight := plan.Check(a.Tools())
	if preflight.OK {
		return nil
	}
	return newError(ErrPreflight, "error.invalidConfig", strings.Join(preflight.Problems, "；"))
}

// ---- 運行/腳本動作 ----

// DefaultBackendExe 回傳後端快速構建的預設產物路徑。
func (a *App) DefaultBackendExe() (string, error) {
	proj := a.Project()
	if proj == nil {
		return "", errors.New("尚未開啟專案")
	}
	if proj.Backend == nil {
		return "", errors.New("專案沒有 Go 後端")
	}
	dir := proj.Backend.BuildDir
	if dir == "" {
		dir = filepath.Join(proj.Root, "build")
	}
	return filepath.Join(dir, build.BackendDebugExeName(proj.Backend)+build.ExeExt()), nil
}

// BackendBuildDir 回傳後端 build 目錄。
func (a *App) BackendBuildDir() string {
	proj := a.Project()
	if proj == nil || proj.Backend == nil {
		return ""
	}
	if proj.Backend.BuildDir != "" {
		return proj.Backend.BuildDir
	}
	return filepath.Join(proj.Root, "build")
}

// RunBackend 啟動後端服務（同一專案只允許一個實例）。
func (a *App) RunBackend(o RunBackendOptions) Result {
	return a.action("run-backend", func() Result {
		proj := a.Project()
		if proj == nil {
			return noProjectResult()
		}
		if proj.Backend == nil {
			return notSupportedResult("backend")
		}
		// 單實例：已有執行中的後端 Job 則拒絕。
		a.mu.RLock()
		runningID := a.backendJobID
		a.mu.RUnlock()
		if runningID != "" {
			if info, ok := a.jobs.Job(runningID); ok && info.Running() {
				return busyResult(runningID)
			}
		}
		exe := strings.TrimSpace(o.ExePath)
		if exe == "" {
			defaultExe, err := a.DefaultBackendExe()
			if err != nil {
				return failErr(ErrPreflight, "backend.run.executableRequired", err)
			}
			exe = defaultExe
		}
		if info, err := os.Stat(exe); err != nil || info.IsDir() {
			return fail(ErrPreflight, "backend.run.executableRequired", exe)
		}
		dir := strings.TrimSpace(o.Dir)
		if dir == "" {
			dir = a.BackendBuildDir()
		}
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			return fail(ErrPreflight, "backend.run.workingDirectoryRequired", dir)
		}
		grace := time.Duration(o.StopGraceSeconds) * time.Second
		_ = grace // 寬限由 runner 預設處理；保留欄位供未來使用。
		spec := build.CmdSpec{
			Dir:       dir,
			Path:      exe,
			Args:      append([]string(nil), o.Args...),
			Env:       append([]string(nil), o.Env...),
			Kind:      build.CmdService,
			DetectURL: true,
		}
		title := filepath.Base(exe)
		id, err := a.jobs.StartSingle(kindBackendRun, title, spec)
		if err != nil {
			return failErr(ErrStart, "error.commandStart", err)
		}
		a.mu.Lock()
		a.backendJobID = id
		a.mu.Unlock()
		return okResult(id, nil)
	})
}

// StopBackend 停止目前後端服務（按行程樹策略）。
func (a *App) StopBackend() Result {
	return a.action("stop-backend", func() Result {
		a.mu.RLock()
		id := a.backendJobID
		a.mu.RUnlock()
		if id == "" {
			return fail(ErrNotFound, "error.processNotFound", "")
		}
		if err := a.jobs.Stop(id, false); err != nil {
			return failErr(ErrExit, "error.processStop", err)
		}
		return okResult(id, nil)
	})
}

// RunFlutter 啟動 flutter run 互動式除錯。
func (a *App) RunFlutter(o build.FlutterRunOptions) Result {
	return a.action("run-flutter", func() Result {
		proj := a.Project()
		if proj == nil {
			return noProjectResult()
		}
		if proj.Frontend == nil {
			return notSupportedResult("frontend")
		}
		a.mu.RLock()
		runningID := a.flutterJobID
		a.mu.RUnlock()
		if runningID != "" {
			if info, ok := a.jobs.Job(runningID); ok && info.Running() {
				return busyResult(runningID)
			}
		}
		plan, err := build.FlutterRun(proj, o)
		if err != nil {
			return failErr(ErrPreflight, "error.invalidConfig", err)
		}
		if plan.ProjectRoot == "" {
			plan.ProjectRoot = proj.Root
		}
		if appErr := a.checkPlan(plan); appErr != nil {
			return failResult(appErr)
		}
		id, err := a.jobs.StartPlan(plan)
		if err != nil {
			return failErr(ErrStart, "error.commandStart", err)
		}
		a.mu.Lock()
		a.flutterJobID = id
		a.mu.Unlock()
		return okResult(id, nil)
	})
}

// RunScript 執行專案內腳本（路徑必須來自 project.Script 白名單）。
func (a *App) RunScript(s project.Script, extraArgs []string) Result {
	return a.action("run-script", func() Result {
		proj := a.Project()
		if proj == nil {
			return noProjectResult()
		}
		if !scriptInProject(proj, s) {
			return fail(ErrPreflight, "error.invalidPath", s.Path)
		}
		if info, err := os.Stat(s.Path); err != nil || info.IsDir() {
			return fail(ErrNotFound, "error.fileNotFound", s.Path)
		}
		spec, err := scriptCmdSpec(s, extraArgs, a.T)
		if err != nil {
			return failErr(ErrPreflight, "error.featureUnavailable", err)
		}
		spec.Env = a.expandEnvPath(spec.Env)
		title := s.Name
		id, err := a.jobs.StartSingle(build.KindScript, title, spec)
		if err != nil {
			return failErr(ErrStart, "error.commandStart", err)
		}
		return okResult(id, nil)
	})
}

// scriptInProject 確認腳本屬於目前已探測到的專案（白名單掃描結果）。
func scriptInProject(p *project.Project, s project.Script) bool {
	if p == nil || strings.TrimSpace(s.Path) == "" {
		return false
	}
	abs, err := filepath.Abs(s.Path)
	if err != nil {
		return false
	}
	abs = filepath.Clean(abs)
	for _, candidate := range p.Scripts {
		candidateAbs, err := filepath.Abs(candidate.Path)
		if err != nil {
			continue
		}
		if filepath.Clean(candidateAbs) == abs {
			return true
		}
	}
	return false
}

// scriptCmdSpec 依腳本類型與平台建立命令（不使用 shell 字串拼接）。
func scriptCmdSpec(s project.Script, extraArgs []string, tr func(string, ...any) string) (build.CmdSpec, error) {
	args := append([]string(nil), extraArgs...)
	switch strings.ToLower(filepath.Ext(s.Path)) {
	case ".bat", ".cmd":
		if runtime.GOOS != "windows" {
			return build.CmdSpec{}, errors.New(tr("error.featureUnavailable"))
		}
		shell := os.Getenv("COMSPEC")
		if strings.TrimSpace(shell) == "" {
			shell = "cmd.exe"
		}
		return build.CmdSpec{
			Dir:  filepath.Dir(s.Path),
			Path: shell,
			Args: append([]string{"/d", "/c", s.Path}, args...),
			Kind: build.CmdOneShot,
		}, nil
	case ".sh":
		bash, err := exec.LookPath("bash")
		if err != nil {
			// Windows 上若在 PATH 找不到 bash，退回 MSYS2 常見路徑。
			if runtime.GOOS == "windows" {
				for _, candidate := range []string{
					`C:\tools\msys64\usr\bin\bash.exe`,
					`C:\Program Files\Git\bin\bash.exe`,
				} {
					if info, statErr := os.Stat(candidate); statErr == nil && !info.IsDir() {
						bash = candidate
						err = nil
						break
					}
				}
			}
			if err != nil {
				return build.CmdSpec{}, fmt.Errorf("%s：%w", tr("error.toolNotFound", "tool", "bash"), err)
			}
		}
		return build.CmdSpec{
			Dir:  filepath.Dir(s.Path),
			Path: bash,
			Args: append([]string{s.Path}, args...),
			Kind: build.CmdOneShot,
		}, nil
	case ".ps1":
		var shell string
		if path, err := exec.LookPath("pwsh"); err == nil {
			shell = path
		} else if path, err := exec.LookPath("powershell"); err == nil {
			shell = path
		} else {
			return build.CmdSpec{}, errors.New(tr("error.toolNotFound", "tool", "powershell"))
		}
		return build.CmdSpec{
			Dir:  filepath.Dir(s.Path),
			Path: shell,
			Args: append([]string{"-NoProfile", "-ExecutionPolicy", "Bypass", "-File", s.Path}, args...),
			Kind: build.CmdOneShot,
		}, nil
	default:
		return build.CmdSpec{}, fmt.Errorf("%s: %s", tr("error.featureUnavailable"), s.Path)
	}
}

// StopJob 停止指定 Job（非阻塞）。
func (a *App) StopJob(jobID string) Result {
	return a.action("stop-job", func() Result {
		if strings.TrimSpace(jobID) == "" {
			return fail(ErrNotFound, "error.processNotFound", "")
		}
		if err := a.jobs.Stop(jobID, false); err != nil {
			if errors.Is(err, runner.ErrNotFound) {
				return fail(ErrNotFound, "error.processNotFound", jobID)
			}
			return failErr(ErrExit, "error.processStop", err)
		}
		return okResult(jobID, nil)
	})
}

// StopAll 停止所有執行中的 Job（GUI 退出前呼叫）。
func (a *App) StopAll() Result {
	return a.action("stop-all", func() Result {
		if err := a.jobs.StopAll(3 * time.Second); err != nil {
			return failErr(ErrExit, "error.processStop", err)
		}
		return okResult("", nil)
	})
}

// SendStdin 轉發一行輸入到互動式 Job（flutter run 的 r/R/q）。
func (a *App) SendStdin(jobID, text string) Result {
	return a.action("send-stdin", func() Result {
		if err := a.jobs.SendStdin(jobID, text); err != nil {
			switch {
			case errors.Is(err, runner.ErrNotFound):
				return fail(ErrNotFound, "error.processNotFound", jobID)
			case errors.Is(err, runner.ErrNoStdin):
				return fail(ErrNotSupported, "frontend.debug.interactionUnavailable", "")
			default:
				return failErr(ErrExit, "frontend.debug.inputFailed", err)
			}
		}
		return okResult(jobID, nil)
	})
}

// JobLogs 取 Job 增量日誌（UI 以 50ms 定時輪詢）。
func (a *App) JobLogs(jobID string, sinceSeq uint64, max int) JobLogPage {
	return a.jobs.Logs(jobID, sinceSeq, max)
}

// Job 回傳單一 Job 的狀態快照。
func (a *App) Job(jobID string) (JobInfo, bool) { return a.jobs.Job(jobID) }

// Jobs 回傳 Job 清單（新到舊）。
func (a *App) Jobs() []JobInfo { return a.jobs.Jobs() }

// ActiveJobs 回傳執行中的 Job 清單。
func (a *App) ActiveJobs() []JobInfo { return a.jobs.ActiveJobs() }

// InstallSelf 將自身 exe 複製到目前專案（非同步，完成發 EvJobDone）。
func (a *App) InstallSelf(o deploy.Options) Result {
	return a.action("install-self", func() Result {
		proj := a.Project()
		if proj == nil {
			return noProjectResult()
		}
		if strings.TrimSpace(o.ProjectRoot) == "" {
			o.ProjectRoot = proj.Root
		}
		if strings.TrimSpace(o.Target) == "" {
			target, err := deploy.DefaultTarget(proj.Root)
			if err != nil {
				return failErr(ErrPreflight, "settings.install.pathUnknown", err)
			}
			o.Target = target
		}
		emitText := func(emit func(string), format string, args ...any) {
			if emit != nil {
				emit(fmt.Sprintf(format, args...))
			}
		}
		step := build.Step{
			Name: a.T("settings.install.action"),
			Op:   build.OpFunc,
			Fn: func(_ context.Context, emit func(string)) error {
				result, err := deploy.Install(o)
				if err != nil {
					return err
				}
				emitText(emit, "target=%s size=%d sha256=%s gitIgnored=%v", result.Target, result.Size, result.SHA256, result.GitIgnored)
				return nil
			},
		}
		plan := &build.Plan{
			Kind:        kindInstall,
			Title:       a.T("settings.install.action"),
			ProjectRoot: proj.Root,
			Steps:       []build.Step{step},
		}
		id, err := a.jobs.StartPlan(plan)
		if err != nil {
			return failErr(ErrStart, "settings.install.failed", err)
		}
		return okResult(id, nil)
	})
}

// ListFlutterDevices 執行 flutter devices 並解析裝置清單。
//
// 回傳 raw 為原始輸出（解析失敗時 UI 退回手動輸入裝置字串）。
func (a *App) ListFlutterDevices(ctx context.Context) ([]build.Device, string, error) {
	tools := a.Tools()
	if !tools.Flutter.Found || strings.TrimSpace(tools.Flutter.Path) == "" {
		return nil, "", errors.New("未找到 flutter 可執行檔")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	runCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(runCtx, tools.Flutter.Path, build.FlutterDevicesMachineArgs()...)
	cmd.Env = append(os.Environ(), a.extraEnvEntries()...)
	output, err := cmd.CombinedOutput()
	raw := string(output)
	if err != nil {
		if runCtx.Err() != nil {
			return nil, raw, runCtx.Err()
		}
		return nil, raw, err
	}
	devices := build.ParseFlutterDevices(raw)
	return devices, raw, nil
}

// OpenExternal 以系統預設方式開啟路徑或 URL（開啟 bin 目錄、配置向導等）。
func (a *App) OpenExternal(target string) Result {
	return a.action("open-external", func() Result {
		target = strings.TrimSpace(target)
		if target == "" {
			return fail(ErrPreflight, "error.invalidPath", "")
		}
		var cmd *exec.Cmd
		switch runtime.GOOS {
		case "windows":
			if isURL(target) {
				cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", target)
			} else {
				cmd = exec.Command("explorer", target)
			}
		case "darwin":
			cmd = exec.Command("open", target)
		default:
			cmd = exec.Command("xdg-open", target)
		}
		if err := cmd.Start(); err != nil {
			return failErr(ErrIO, "error.fileOpen", err)
		}
		go func() { _ = cmd.Wait() }()
		return okResult("", target)
	})
}

// isURL 判斷字串是否為 http(s) URL。
func isURL(target string) bool {
	lower := strings.ToLower(target)
	return strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://")
}

// ShutdownResult 是 Shutdown 的結構化包裝（供 UI 顯示）。
func (a *App) ShutdownResult(ctx context.Context) Result {
	if err := a.Shutdown(ctx); err != nil {
		return failErr(ErrInternal, "error.unknown", err)
	}
	return okResult("", nil)
}

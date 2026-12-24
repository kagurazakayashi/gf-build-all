package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/kagurazakayashi/gf-build-all/internal/build"
	"github.com/kagurazakayashi/gf-build-all/internal/project"
)

// 本檔提供「建置快取清理」與「主密鑰檔案權限修復」兩個維護動作。
//
// 兩者都包成 build.Plan 交給 jobManager 執行：
//   - 檔案刪除/權限修改用 OpFunc（在 app 行程內執行，不開外部窗口）；
//   - Go build cache 清理用 OpCmd（`go clean -cache`，輸出顯示在外部窗口）。
//
// 安全邊界：清理只允許刪除 <frontend>/build 與後端 build 目錄中已知的
// debug 執行檔，絕不遞迴刪除專案根、資料目錄（build/data）或設定檔。
// 刪除前會檢查絕對路徑與父目錄，避免專案探測結果被替換成危險路徑。

// CleanScope 選擇要清理的建置快取範圍。
type CleanScope string

const (
	// CleanFrontend 只清理 Flutter 前端的建置快取（frontend/build）。
	CleanFrontend CleanScope = "frontend"
	// CleanBackend 只清理後端 debug 執行檔與 Go build cache。
	CleanBackend CleanScope = "backend"
	// CleanAll 依序清理前後端（缺少的一端跳過）。
	CleanAll CleanScope = "all"
)

// CleanFrontendCache 清理前端建置快取（frontend/build）。
func (a *App) CleanFrontendCache() Result { return a.CleanCaches(CleanFrontend) }

// CleanBackendCache 清理後端建置產物與 Go build cache。
func (a *App) CleanBackendCache() Result { return a.CleanCaches(CleanBackend) }

// CleanAllCaches 清理前後端建置快取。
func (a *App) CleanAllCaches() Result { return a.CleanCaches(CleanAll) }

// CleanCaches 清理指定範圍的建置快取，回傳非同步 Job ID。
//
// 前端快取是 <frontend>/build（Flutter/CMake 的建置輸出與 CMakeCache.txt）；
// 後端快取是 <backend-build>/<module>_build[.exe] 與 `go clean -cache`。
// 服務執行中時拒絕清理，避免刪到被佔用的執行檔。
func (a *App) CleanCaches(scope CleanScope) Result {
	return a.action("clean-caches", func() Result {
		proj := a.Project()
		if proj == nil {
			return noProjectResult()
		}
		plan, err := a.buildCleanPlan(proj, scope)
		if err != nil {
			return failErr(ErrNotFound, "cleanup.error.noTarget", err)
		}
		// 前端除錯（flutter run）會執行 build 目錄內的執行檔；後端服務執行中
		// 則佔用 debug exe。兩者都可能讓刪除或 go clean 失敗，先明確拒絕。
		services := a.Services()
		needFrontend := scope == CleanFrontend || scope == CleanAll
		needBackend := scope == CleanBackend || scope == CleanAll
		if needFrontend && proj.Frontend != nil && services.FrontendRunning {
			return fail(ErrBusy, "cleanup.error.frontendRunning", "")
		}
		if needBackend && proj.Backend != nil && services.BackendRunning {
			return fail(ErrBusy, "cleanup.error.backendRunning", "")
		}
		return a.startBuildPlan(plan, proj.Root)
	})
}

// FixPermissions 修復後端 Evernight 主密鑰檔案的擁有者與權限，回傳非同步 Job ID。
//
// 專案從其他機器/帳號複製過來時，master.key 的 ACL 可能只授權舊 SID，
// 導致一般權限啟動後端時無法讀取、或 Evernight 的啟動檢查以「所有者不是
// 受信任主體」拒絕載入。本動作把所有者改為目前使用者，並把 DACL 收緊為
// 目前使用者、SYSTEM 與 Administrators（Windows）；其他平台改為 0600。
//
// 在 Windows 上修改所有者通常需要管理員權限；非管理員執行時會回報明確錯誤。
func (a *App) FixPermissions() Result {
	return a.action("fix-permissions", func() Result {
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
		canonical, validateErr := validateMasterKeyTarget(keyPath)
		if validateErr != nil {
			return fail(ErrNotFound, "cleanup.error.noKeyFile", keyPath+"："+validateErr.Error())
		}
		title := a.T("cleanup.title.permission")
		plan := &build.Plan{
			Kind:        build.KindCleanup,
			Title:       title,
			ProjectRoot: proj.Root,
			Steps: []build.Step{{
				Name: a.T("cleanup.step.permission"),
				Op:   build.OpFunc,
				Fn: func(ctx context.Context, emit func(string)) error {
					if err := ctx.Err(); err != nil {
						return err
					}
					detail, repairErr := repairKeyPermissionsWithElevation(canonical)
					if repairErr != nil {
						return repairErr
					}
					emitText(emit, a.T("cleanup.log.permissionFixed", "path", canonical, "detail", detail))
					return nil
				},
			}},
		}
		return a.startBuildPlan(plan, proj.Root)
	})
}

// buildCleanPlan 依範圍組出清理計畫；沒有任何可清理目標時回傳錯誤。
func (a *App) buildCleanPlan(proj *project.Project, scope CleanScope) (*build.Plan, error) {
	if proj == nil {
		return nil, errors.New("專案為空")
	}
	steps := make([]build.Step, 0, 4)
	warnings := make([]string, 0, 2)
	titleKey := "cleanup.title.all"
	switch scope {
	case CleanFrontend:
		titleKey = "cleanup.title.frontend"
	case CleanBackend:
		titleKey = "cleanup.title.backend"
	case CleanAll:
	default:
		return nil, fmt.Errorf("未知的清理範圍：%q", scope)
	}

	if scope == CleanFrontend || scope == CleanAll {
		if proj.Frontend != nil {
			dir, err := frontendBuildCacheDir(proj)
			if err != nil {
				return nil, err
			}
			steps = append(steps, build.Step{
				Name: a.T("cleanup.step.frontend"),
				Op:   build.OpFunc,
				Fn: func(ctx context.Context, emit func(string)) error {
					return removeBuildDir(ctx, a, dir, emit)
				},
			})
		} else if scope == CleanFrontend {
			return nil, errors.New("專案沒有 Flutter 前端")
		} else {
			warnings = append(warnings, a.T("cleanup.warn.noFrontend"))
		}
	}

	if scope == CleanBackend || scope == CleanAll {
		if proj.Backend != nil {
			exe, err := backendDebugExePath(proj)
			if err != nil {
				return nil, err
			}
			steps = append(steps, build.Step{
				Name: a.T("cleanup.step.backendExe"),
				Op:   build.OpFunc,
				Fn: func(ctx context.Context, emit func(string)) error {
					return removeFileIfExists(ctx, a, exe, emit)
				},
			})
			tools := a.Tools()
			if tools.Go.Found {
				goExe := strings.TrimSpace(tools.Go.Path)
				if goExe == "" {
					goExe = "go"
				}
				steps = append(steps, build.Step{
					Name: a.T("cleanup.step.goCache"),
					Op:   build.OpCmd,
					Cmd: build.CmdSpec{
						Dir:  proj.Root,
						Path: goExe,
						Args: []string{"clean", "-cache"},
						Kind: build.CmdOneShot,
					},
					Timeout: 10 * time.Minute,
				})
			} else {
				warnings = append(warnings, a.T("cleanup.warn.noGo"))
			}
		} else if scope == CleanBackend {
			return nil, errors.New("專案沒有 Go 後端")
		} else {
			warnings = append(warnings, a.T("cleanup.warn.noBackend"))
		}
	}

	if len(steps) == 0 {
		return nil, errors.New("沒有可清理的目標")
	}
	return &build.Plan{
		Kind:        build.KindCleanup,
		Title:       a.T(titleKey),
		ProjectRoot: proj.Root,
		Steps:       steps,
		Warnings:    warnings,
	}, nil
}

// frontendBuildCacheDir 回傳 <frontend>/build 的絕對路徑並做邊界檢查。
func frontendBuildCacheDir(p *project.Project) (string, error) {
	if p == nil || p.Frontend == nil {
		return "", errors.New("專案沒有 Flutter 前端")
	}
	root := filepath.Clean(strings.TrimSpace(p.Frontend.Root))
	if root == "" || !filepath.IsAbs(root) {
		return "", fmt.Errorf("前端根目錄不是絕對路徑：%q", p.Frontend.Root)
	}
	// 前端根目錄不能是檔案系統根（例如 Windows 磁碟根或 Unix "/"），
	// 否則 <root>/build 會是磁碟上的共用目錄。
	if filepath.Dir(root) == root {
		return "", errors.New("前端根目錄不能是檔案系統根")
	}
	dir := filepath.Join(root, "build")
	if filepath.Clean(filepath.Dir(dir)) != root || filepath.Base(dir) != "build" {
		return "", fmt.Errorf("前端快取目錄越界：%s", dir)
	}
	return dir, nil
}

// backendDebugExePath 回傳後端快速建置的 debug 執行檔絕對路徑。
func backendDebugExePath(p *project.Project) (string, error) {
	if p == nil || p.Backend == nil {
		return "", errors.New("專案沒有 Go 後端")
	}
	dir := filepath.Clean(strings.TrimSpace(p.Backend.BuildDir))
	if dir == "" || !filepath.IsAbs(dir) {
		return "", fmt.Errorf("後端建置目錄不是絕對路徑：%q", p.Backend.BuildDir)
	}
	if filepath.Dir(dir) == dir {
		return "", errors.New("後端建置目錄不能是檔案系統根")
	}
	name := build.BackendDebugExeName(p.Backend) + build.ExeExt()
	if strings.TrimSpace(name) == "" {
		return "", errors.New("無法判斷後端執行檔名稱")
	}
	exe := filepath.Join(dir, name)
	if filepath.Clean(filepath.Dir(exe)) != dir {
		return "", fmt.Errorf("後端執行檔路徑越界：%s", exe)
	}
	return exe, nil
}

// backendMasterKeyPath 回傳 Evernight 主密鑰檔案的絕對路徑。
func backendMasterKeyPath(p *project.Project) (string, error) {
	if p == nil || p.Backend == nil {
		return "", errors.New("專案沒有 Go 後端")
	}
	dir := filepath.Clean(strings.TrimSpace(p.Backend.BuildDir))
	if dir == "" || !filepath.IsAbs(dir) {
		return "", fmt.Errorf("後端建置目錄不是絕對路徑：%q", p.Backend.BuildDir)
	}
	return filepath.Join(dir, "data", "evernight", "master.key"), nil
}

// removeBuildDir 遞迴刪除前端建置快取目錄；目錄不存在時視為成功。
func removeBuildDir(ctx context.Context, a *App, dir string, emit func(string)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	info, err := os.Stat(dir)
	if errors.Is(err, os.ErrNotExist) {
		emitText(emit, a.T("cleanup.log.missing", "path", dir))
		return nil
	}
	if err != nil {
		return fmt.Errorf("读取目錄失敗：%w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("快取路徑不是目錄：%s", dir)
	}
	emitText(emit, a.T("cleanup.log.removing", "path", dir))
	if err := os.RemoveAll(dir); err != nil {
		return fmt.Errorf("删除 %s 失敗：%w", dir, err)
	}
	emitText(emit, a.T("cleanup.log.removed", "path", dir))
	return nil
}

// removeFileIfExists 刪除單一建置產物；檔案不存在時視為成功。
func removeFileIfExists(ctx context.Context, a *App, path string, emit func(string)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		emitText(emit, a.T("cleanup.log.missing", "path", path))
		return nil
	} else if err != nil {
		return fmt.Errorf("读取檔案失敗：%w", err)
	}
	emitText(emit, a.T("cleanup.log.removing", "path", path))
	if err := os.Remove(path); err != nil {
		return fmt.Errorf("删除 %s 失敗（若後端仍在執行，請先停止服務）：%w", path, err)
	}
	emitText(emit, a.T("cleanup.log.removed", "path", path))
	return nil
}

// emitText 在 emit 可為 nil 時安全輸出系統日誌。
func emitText(emit func(string), text string) {
	if emit == nil || strings.TrimSpace(text) == "" {
		return
	}
	emit(text)
}

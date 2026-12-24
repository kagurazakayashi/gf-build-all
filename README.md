# GF Build All — Cross-Platform Build Console for Go + Flutter Repositories

**English** | [简体中文](README.zh-Hans.md) | [繁體中文](README.zh-Hant.md) | [日本語](README.ja.md)

GF Build All (`gf-build-all`) is a single-window, portable desktop application that drives the build, run and debug workflow of a Go + Flutter repository. It calls the existing toolchains — `go-build-all`, `flutter-build-all`, `go`, `dart`/`flutter`, `git` — and runs every build, service and debug session in its **own visible command window**, so the output stays on screen after the job ends; the application window no longer embeds a console. It never edits tracked files, never runs `git add`/`commit`/`push`, and never contacts any online service.

Typical use: copy `GFBuildAll.exe` into a repository such as `P:\mt2\backend` (Go backend + Flutter Web frontend), open the project, press one-click start on the dashboard (quick-build the backend → start the backend → start the frontend), interact with `r`/`R`/`q` in the Flutter command window, and press one-click stop when done. The program implements the old `bat`/`sh` helper flows natively, so those scripts are no longer required. The UI is available in Simplified Chinese, Traditional Chinese, English and Japanese, and can be switched at runtime.

## Features

- **Project detection** — one click recognizes a target repository (`go.mod`, `build.ini`, `go-build-all/`, `frontend/`, `frontend/build.ini`, `flutter-build-all/`), keeps a recent-project list, and tells you what is missing instead of failing. If the executable is started from inside a repository (its root or a subdirectory), the containing project is opened automatically.
- **Backend quick build** — `go build` with build tags and the debug flags `-gcflags=all=-N -l`, with presets such as *quick build and restart* and *quick build + frontend Web and restart*; the build runs in its own command window.
- **Backend release build** — calls `go-build-all` for one or many platforms, with build tags / jobs / analyze / l10n / CGO / trimpath / version / output name; asks for confirmation because the tool recreates `bin/`; output is shown in a command window.
- **Frontend build** — calls `flutter-build-all` for Web, Windows, Linux, Android, macOS and iOS (platforms unavailable on the host are grayed out), optional icon generation, Web `base href`, Web font embedding and a masked proxy; the build runs in its own command window.
- **Shared asset sync and Web deployment** — copies `file/unit.json` into the frontend asset directories, and replaces `internal/server/web_dist/` with the Web build output (creates an `embed_placeholder` file when the output is missing, so the Go `//go:embed` build still compiles). These are in-app file steps and need no window.
- **Flutter debug run** — `flutter run` with a device picker (the host's native desktop device is preselected) and extra arguments; it starts in its own command window, where `r` (hot reload), `R` (hot restart) and `q` (quit) are typed directly.
- **Run the backend service** — start / stop the backend from the dashboard or the backend page; the service runs in its own command window. Stop asks the process tree to exit first and forces termination when it does not, and the first-run configuration URL (`http://127.0.0.1:<port>/config`) is detected.
- **Dashboard quick controls** — backend start / stop, frontend start / stop, one-click *start frontend + backend* (quick-build the backend first, then start the backend, then the frontend; aborts at the first failing step) and one-click *stop frontend + backend* (frontend first, then backend).
- **External command windows** — every build, service and debug session opens a separate system terminal: `cmd.exe` on Windows, a detected terminal emulator on Linux; the window closes automatically when the task finishes by default, and a setting can keep it open (`pause` / hold) for inspection.
- **Global busy indicator** — while a one-shot task (e.g. build, install, script run or submodule update) is running, the main window shows a full-width busy bar directly below the top bar with the text *Running: {task} (elapsed {elapsed})* — plus the task count when several run in parallel (and *Preparing…* before the first job exists). The window title gains a *(running)* suffix at the same time. Both disappear automatically when the task finishes. Long-running services (backend service, debug sessions, `flutter run`) do not trigger this indicator; their state stays visible in the top-bar badge and the status bar.
- **Maintenance** — the root `submodule_update` flow (submodule URL sync, submodule update with optional `--remote`, font extraction, Flutter Web initialization, `dart pub get`) with each command segment in its own window and a `git submodule status` summary.
- **Build cache cleanup and permission repair** — clears the Flutter frontend cache (`frontend/build`), the backend debug executable plus the machine-wide Go build cache (`go clean -cache`), or both, from the Maintenance page; also repairs the Evernight master-key ACL (`build/data/evernight/master.key`) when a repository copied from another machine or account makes the backend fail to start. Every action asks for confirmation and never deletes the database, configuration or logs.
- **Native replacement for the old scripts** — the program implements the `build_all`, `build_web`, `sync_assets`, `submodule_update` and `run` flows itself; the repository's `bat`/`sh` helper scripts are no longer required, and there is no in-app script page.
- **UI** — six pages (Overview, Backend, Frontend, Maintenance, Settings, About), four languages switched at runtime, light / dark / system theme, keyboard shortcuts (`F1` opens the shortcut help).
- **Install into the project** — copies the running executable into the target repository, checks whether the target is ignored by Git, warns (never edits `.gitignore`), and verifies size and hash.
- **Portable configuration** — `config.json`, `options.json` and `logs/` live next to the executable; a read-only directory falls back to the user configuration directory with the reason shown in Settings. `logs/jobs.log` keeps a compact per-job summary and `logs/term/` holds the generated command-window scripts.
- **Headless self-test** — `--selftest` prints a JSON report without opening a window, for CI and Linux smoke tests.

## Requirements

### Windows

- Windows 10 / 11 x64.
- Go 1.26 or newer to build from source.
- **CGO is required** by the GUI stack (Fyne uses OpenGL through cgo): `CGO_ENABLED=1` and a working mingw-w64 gcc, for example the one shipped with MSYS2 at `C:\tools\msys64\mingw64\bin`.
- A module proxy is recommended in mainland China, e.g. `GOPROXY=https://goproxy.cn,direct`.

### Linux

- Linux x64 with an X11 desktop session, tested on Xfce.
- Go 1.26 or newer, `gcc`, `pkg-config`, and the GL / X11 development packages listed under *Linux* below; a CJK font such as Noto CJK is recommended for Chinese text.
- Build on the target machine: cgo rules out cross-compiling the GUI from Windows.

### Target repository (optional)

The application is usable without a project; build and run features need a repository laid out like the reference project:

```text
<repo>/
├── go.mod                  # backend module
├── build.ini               # backend build parameters (read only)
├── go-build-all/           # backend all-platform build tool (submodule)
├── frontend/
│   ├── build.ini           # frontend build parameters (read only)
│   ├── flutter-build-all/  # frontend all-platform build tool (submodule)
│   └── script/             # helper scripts
```

The GUI does not bundle these tools and does not modify the repository; it only calls what is already there and writes to ignored output directories (`bin/`, `build/`, `frontend/bin/`, `internal/server/web_dist/`).

## Repository Layout

| Path | Responsibility |
| --- | --- |
| `main.go` | Entry point: CLI flags, logging, wiring and shutdown |
| `internal/app/` | UI-free application facade: lifecycle, actions, job manager, event bus, options, health, self-test |
| `internal/config/` | Portable `config.json` (window, language, theme, limits, recent projects) |
| `internal/project/` | Read-only detection of the target repository (`go.mod`, `build.ini`, frontend, scripts) |
| `internal/env/` | Toolchain detection for Go, Dart, Flutter and Git |
| `internal/ini/` | INI parsing for `build.ini` (the GUI reads it and never writes it) |
| `internal/runner/` | Process execution, output capture and decoding, log files (v1 job engine) |
| `internal/termrun/` | Runs every job in its own visible command window (v2) |
| `internal/build/` | Build and maintenance plans: command construction, output naming, path checks (pure logic) |
| `internal/deploy/` | Copies the running executable into a target repository |
| `internal/i18n/` | Four-language message bundle and embedded locale files |
| `internal/ui/` | Fyne shell: window, theme, pages, widgets and icons |
| `tools/i18n-extract/` | Message-key extractor and consistency checker (not part of the binary) |

Only `internal/ui/` and `main.go` import Fyne; every other `internal/` package stays headless and can be tested without a GUI.

## Build from Source

### Windows (PowerShell)

```powershell
# 1) Add the MSYS2 mingw-w64 toolchain (provides gcc for cgo)
$env:PATH = "C:\tools\msys64\mingw64\bin;" + $env:PATH

# 2) Fyne needs cgo on Windows
$env:CGO_ENABLED = 1

# 3) Optional: module proxy for mainland China
$env:GOPROXY = "https://goproxy.cn,direct"

# 4) Dependencies
go mod tidy

# 5) Development build: keeps a console window for panic/log output
go build -o bin/gf-build-all-dev.exe .

# 6) Release build: no console window, symbols stripped
go build -trimpath -ldflags "-H windowsgui -s -w" -o bin/GFBuildAll.exe .
```

The version/commit/build-time strings are injection points:

```powershell
go build -trimpath -ldflags "-H windowsgui -s -w -X main.Version=1.1.0 -X main.Commit=<hash> -X main.BuildTime=<time>" -o bin/GFBuildAll.exe .
```

`-H windowsgui` removes the console window; child processes are started hidden as well, so no black boxes appear.

### Linux

```bash
# Arch Linux (the package set verified by the environment pre-check)
sudo pacman -S --needed base-devel gcc pkg-config mesa libglvnd libx11 libxcb libxext \
  libxrender libxxf86vm libxkbcommon libxkbcommon-x11 libxcursor libxrandr libxinerama \
  libxi libdrm freetype2 fontconfig harfbuzz cairo pango glib2 gtk3 noto-fonts-cjk

# Debian / Ubuntu: closest equivalent names, NOT tested for this project
sudo apt install build-essential gcc pkg-config libgl1-mesa-dev libglvnd-dev libx11-dev \
  libxcb1-dev libxext-dev libxrender-dev libxxf86vm-dev libxkbcommon-dev \
  libxkbcommon-x11-dev libxcursor-dev libxrandr-dev libxinerama-dev libxi-dev \
  libdrm-dev libfreetype-dev libfontconfig1-dev libharfbuzz-dev libcairo2-dev \
  libpango1.0-dev libglib2.0-dev libgtk-3-dev fonts-noto-cjk

CGO_ENABLED=1 GOPROXY=https://goproxy.cn,direct go build -trimpath -ldflags "-s -w" -o bin/gf-build-all .

# Smoke test inside an X11/Xfce session
DISPLAY=:0 ./bin/gf-build-all
```

### Verify the build

```bash
go vet ./...
go test ./...
go run ./tools/i18n-extract -lint    # four-language message consistency
./bin/gf-build-all --selftest        # headless JSON self-test report
```

## Troubleshooting

Common build problems:

| Symptom | Cause | Fix |
| --- | --- | --- |
| `build constraints exclude all Go files` or cgo errors | `CGO_ENABLED=0`, or no gcc on `PATH` | set `CGO_ENABLED=1` and add `mingw64\bin` to `PATH`, or set `CC` |
| `gcc: not found`, `cc1.exe` errors | MSYS2 missing or wrong path | install MSYS2 mingw-w64 and check `gcc.exe --version` |
| `go mod tidy` times out | network | set `GOPROXY=https://goproxy.cn,direct` |
| Linux start fails on missing `libGL.so` / `libX11.so` | runtime libraries absent | install the packages listed above |
| Linux window opens but Chinese renders as boxes | no CJK font | install `noto-fonts-cjk` / `fonts-noto-cjk`, or point `FYNE_FONT` at a font file |
| Double-clicking the exe shows no window | development build, or the build failed | use the release flags; the development build keeps a console, so start it from a terminal |
| `--selftest` exits 1 | initialization failed | read the JSON `error` field on stderr |

Linux runtime notes: an X11 display must be available (a build machine without a logged-in session fails at startup); under software rendering the first frame is slow, which is normal; on small machines build with `go build -p 2` and run the GUI smoke test serially.

Two issues that come from the target repository, not from this program:

- **`LNK1104: cannot open file ...\jvm.lib` on a Flutter Windows build.** The stale `frontend/build/windows/CMakeCache.txt` remembers a JDK that no longer exists. Delete that build-cache directory, point `JAVA_HOME` at a JDK that really contains `include/jni.h` and `lib/jvm.lib`, then rebuild.
- **Linux one-click start reports `failed` and one-click stop does nothing.** `xfce4-terminal` reuses a single instance over D-Bus; the program passes `--disable-server` so every job gets its own window. If it still happens, check `xfce4-terminal --version` and any custom `terminalrc`.

## Usage

### Open a project

Use the project picker in the top bar, or start with `--project <dir>` (a bare directory argument works too). When the executable is located inside a repository (its root or any subdirectory), the containing project is opened automatically at startup, so no manual selection is needed; if the executable is outside any project, the app stays at *No project selected* and you can pick one or pass `--project`. A containing project takes precedence over the last active project, and `--project` takes precedence over both. The application detects the backend, the frontend and the script list, and shows what is missing instead of failing.

### Quick controls on the dashboard

The Overview page has a quick-control card at the top:

- **Backend service** — a status badge plus *Start* and *Stop*.
- **Frontend debug** — a status badge, a device picker (the host's native desktop device is preselected), *Start* and *Stop*.
- **One-click start frontend + backend** — quick-builds the backend, then starts the backend, then starts the frontend debug session; it aborts at the first failing step and does not start the remaining ones.
- **One-click stop frontend + backend** — stops the frontend first, then the backend, and recycles both process trees.

All output for these actions appears in separate command windows; the quick-control buttons are disabled while a step is in progress.

**Startup protection**: clicking *Start* for the backend or *One-click start frontend + backend* first checks whether `master.key` is readable. If an ACL blocks it, the app shows a *Repair backend key permissions and start?* dialog. After you confirm, Windows requests administrator authorization (UAC); a restricted `--repair-key` helper changes only the owner and access permissions of `master.key`, then startup continues automatically. Declining the prompt does not start the backend. Frontend debugging, Flutter toolchain detection and device listing pass `--no-version-check`, skipping the update check that can hang in `git fetch --tags`; on Windows, a timed-out probe also recycles the whole child tree with `taskkill /T`, so no process is left holding the Flutter startup lock.

### Backend builds

- **Quick build** (backend tab): builds the local binary with the backend tags and the debug optimization flag. Tags, output name and the debug flag are editable; *quick build and restart* and *quick build + frontend Web and restart* run the steps in order and stop at the first failure. The build opens in its own command window.
- **Release build**: choose one or more platform patterns (initial values come from `build.ini [platform] target`), adjust tags / jobs / analyze / l10n / CGO / trimpath / version / name, then start. The tool deletes and recreates `bin/`, so the GUI asks for confirmation first; the build then runs in its own command window. The release tags are passed to `go-build-all` as the native `--tags=<csv>` argument; the GUI always passes it — including an empty `--tags=` — so the form overrides `build.ini [build] tags` and stays the single source of truth. Trimpath is read from `build.ini [build] trimpath` by default and always passed as `--trimpath=true|false`, overriding the INI value the same way.

### Frontend builds and Web deployment

Build the Web target only, a selected set of platforms, or every platform available on the host. The build can generate icons, set `Web base href`, embed Web fonts, use a (masked) proxy, and — for the Web target — deploy the result to `internal/server/web_dist/`. Shared assets (`file/unit.json`) can be synchronized before the build. flutter-build-all runs in its own command window; icon generation does too. For `flutter run`, the device picker defaults to the current host's native desktop device and the debug session opens in its own command window, where `r` / `R` / `q` work directly.

### Run and stop the backend

Start and stop the backend from the dashboard quick controls or the backend page's run tab. The service runs in its own command window, so its output and exit code stay visible; stopping asks the process tree to exit gracefully and forces termination if it does not exit in time. When the process prints the first-run configuration URL, the page offers a button to open the setup wizard.

### Maintenance

The maintenance page reproduces the root `submodule_update` script: submodule URL sync, submodule update (`--remote` optional and off by default in the UI), font extraction, Flutter Web initialization and `dart pub get`, followed by a `git submodule status` summary. Each command segment opens its own command window (the file steps run in the application); the confirmation dialog makes clear that `--remote` moves Git pointers.

The same page also hosts **build cache and permissions** actions. *Clear frontend cache* deletes `frontend/build` (Flutter/CMake output, including a stale `CMakeCache.txt` that may still point at an old JDK path, and debug activity logs); *Clear backend cache* deletes the backend debug executable and runs `go clean -cache`; *Clear all* does both. *Repair permissions* changes the owner of `build/data/evernight/master.key` to the current user and restricts its ACL to the current user, SYSTEM and Administrators (Windows; on other platforms the file is set to mode 0600). This fixes the *cannot open key file* / *owner is not a trusted principal* startup failure seen when a project directory is copied from another machine or account. The database, configuration and logs are never deleted, and all actions require confirmation.

If the app is not elevated, Windows requests UAC automatically and runs the restricted helper. Repair changes only the owner and ACL of `master.key`; it does not read or modify key contents or delete databases, configuration or logs.

### Command windows and logs

Every build, service start and debug session opens a separate command window: `cmd.exe` on Windows, a detected terminal emulator on Linux. The window prints `[gf] step i/N: <title>` before each step and is the place to read or interact with the running tool. By default it closes as soon as the task finishes, so no "press any key" window is left behind; enable **Keep the terminal window open after a task finishes** in Settings to keep the output visible after completion (`pause` on Windows, terminal hold on Linux) and close the window yourself. Closing the window before the job has reported completion is treated as a failure. The application itself has no built-in console; a compact per-job summary is appended to `logs/jobs.log`, and the generated wrapper scripts stay in `logs/term/` for debugging. While a one-shot task is running (including install, deploy and sync tasks that have no external window), the main window does not look idle: a full-width busy bar below the top bar shows *Running: {task} (elapsed {elapsed})* (plus a task count when several run in parallel), and the window title carries a *(running)* suffix; both clear when the task ends. Long-running services (backend service, debug sessions, `flutter run`) are excluded from this indicator.

### Settings

Language and theme, toolchain detection for Go / Dart / Flutter / Git with recheck, additional `PATH` directories and extra environment variables for child processes (never written to the system environment), storage location information, health problems, and the install-to-project action. **Keep the terminal window open after a task finishes** controls the command-window tail behaviour: off by default (the window closes as soon as the task ends), on keeps the output visible until you close the window. The v1 in-app console settings (memory line limit, tab limit, soft wrap, auto-scroll) have been removed.

### Install into the target repository

The install action copies the currently running executable to:

- Windows: `<repo>\GFBuildAll.exe` (`*.exe` is ignored by the reference repository);
- Linux: `<repo>/build/gf-build-all/gf-build-all` (`build/` is ignored).

Before copying, the GUI checks whether the target path is ignored by Git; if it is not ignored, it shows the suggested `.gitignore` line for you to add manually — it never edits `.gitignore`. Files are verified by size and SHA-256 after the copy.

### Files and portable mode

| File | Purpose |
| --- | --- |
| `config.json` | Window state, language, theme, log limits, recent projects, install target |
| `options.json` | Per-project build/run parameters and global preferences (the GUI never writes `build.ini`) |
| `logs/` | Per-job UTF-8 log files |

They are stored next to the executable (portable mode). If that directory is read-only, the application falls back to the user configuration directory (`%AppData%\gf-build-all` on Windows, `~/.config/gf-build-all` on Linux) and shows the actual paths and the reason in Settings. Deleting the files resets the application.

### Command-line flags

| Flag | Description |
| --- | --- |
| `--version` | Print version, commit and build time, then exit |
| `--project <dir>` | Open the given project directory at startup |
| `--selftest` | Run headless, print a JSON self-test report and exit (exit code 0 on success) |
| `--debug-log` | Also write application events to a `debug-*.log` file in the log directory |
| `[project-directory]` | Positional form of `--project` |

## Parameter Reference

### Backend

| GUI parameter | `build.ini` key | Passed to `go-build-all` | Notes |
| --- | --- | --- | --- |
| Output name | `[project] name` | `--name` | Release build |
| Version | `[project] appver` | `--appver` | Release build |
| Application description | `[project] appdesc` | `--appdesc` | Release build |
| Generic name | `[project] appgeneric` | `--appgeneric` | Release build |
| Target platforms | `[platform] target` | `--target` | Release build, multi-select |
| CGO | `[build] cgo` | `--cgo` | Release build |
| Trimpath | `[build] trimpath` | `--trimpath` | Release build; always sent as `true`/`false`, overriding `build.ini` |
| Parallel jobs | `[build] jobs` | `--jobs` | `0` means automatic |
| analyze | `[build] analyze` | `--analyze` | Release build |
| l10n | `[build] l10n` | `--l10n` | Release build |
| Project directory | `[build] project-dir` | `--project-dir` | The GUI passes an absolute path |
| Tags | `[build] tags` | `--tags` | Release and quick builds; always passed — an empty value sends `--tags=`, overriding `build.ini` |
| Quick-build tags | hard-coded in `run.bat` | — | Quick build only |
| Debug optimization | hard-coded in `run.bat` | — | `-gcflags=all=-N -l`, quick build only |

### Frontend

| GUI parameter | `frontend/build.ini` key | Passed to `flutter-build-all` | Notes |
| --- | --- | --- | --- |
| Target platforms | `[platform] target` | `--target` | web, windows, linux, android, macos, ios |
| Output name | `[project] name` | `--name` | Passed when non-empty |
| Version | `[project] appver` | `--appver` | Empty means the `pubspec.yaml` version |
| Project directory | `[project] project-dir` | `--project-dir` | The GUI passes an absolute path |
| analyze | `[build] analyze` | `--analyze` | on/off |
| l10n | `[build] l10n` | `--l10n` | on/off |
| Icon | `[build] icon` | `--icon` | The scripts pass `off`; the GUI default is `off` |
| Parallel jobs | `[build] jobs` | `--jobs` | `0` means automatic |
| Web base href | `[web] web-base-href` | `--web-base-href` | Default `/` |
| Web embed fonts | `[web] web-embed-fonts` | `--web-embed-fonts` | on/off |
| Proxy | `[web] proxy` | `--proxy` | Masked in UI and logs |
| Foreground / background icon | `[desktop] appicon` / `[desktop] appiconbg` | `--appicon` / `--appiconbg` | Icon generation |

## Known Limitations and Safety

- **Command windows are provided by the operating system.** Windows uses `cmd.exe`. Linux needs a terminal emulator from a fixed probe list (`x-terminal-emulator`, `xfce4-terminal`, `gnome-terminal`, `konsole`, `xterm`); when none is available the operation degrades to a background run whose output is written to a log file and the UI shows a warning instead of a window.
- **Command windows close when a job finishes by default.** With **Keep the terminal window open after a task finishes** off (the default), the wrapper script exits as soon as the job reports completion, so the window closes by itself and no press-any-key window is left behind — including after "stop all", which only stops the running backend/frontend processes. Turn the setting on to keep the output visible (Windows `pause`, Linux terminal hold) until you close the window. If you close the window before the job reports completion, the job is recorded as failed (the completion marker never arrives).
- **The main window shows progress while a one-shot task runs.** A full-width busy bar below the top bar shows *Running: {task} (elapsed {elapsed})* and the window title gains a *(running)* suffix; both disappear when the task finishes. It covers one-shot tasks only (build, install, script run, submodule update — including in-process tasks such as install, deploy and sync that have no external window); long-running services (backend service, debug sessions, `flutter run`) keep their state in the top-bar badge and the status bar instead.
- **No in-app terminal.** Interaction happens inside the native command window (for `flutter run`, press `r`/`R`/`q` there). The application does not emulate a terminal, does not capture the window output into a built-in console, and does not provide PTY features such as raw keys or resize.
- **Old helper scripts are no longer needed.** The program implements the `build_all`, `build_web`, `sync_assets`, `submodule_update` and `run` flows natively and offers no script page; the repository's `bat`/`sh` scripts can be deleted after acceptance (see [Old helper scripts](#old-helper-scripts)). No arbitrary script execution is provided.
- **No tracked-file edits.** The GUI never writes to `build.ini`, `build.ini` overrides, `.gitignore`, `.gitmodules` or source files; build parameters are stored in the GUI's own `options.json`.
- **Installing does not reject tracked targets.** The install action only runs `git check-ignore` and warns; it does not refuse a target that Git already tracks, and it never edits `.gitignore` (the suggested line must be added by you).
- **No Git writes.** The GUI never runs `git add`, `git commit`, `git push` or `git tag`; submodule updates are the only Git commands it starts, and they only move pointers after your confirmation.
- **No privilege escalation, no services.** It does not request administrator/root rights, does not install services, and does not write system directories.
- **Sensitive data stays masked.** Proxy URLs, environment-variable keys matching pass/secret/token/key and similar values are masked in the UI and logs; the GUI never reads the target repository's `conf/config.yaml`, `config.key` or `*.pem`.
- **One build at a time.** Build requests are globally serialized; a second build request is rejected with an explicit message. Service start is single-instance per kind.
- **One-click start aborts on failure.** If the quick build fails, neither the backend nor the frontend is started; if the backend fails to start, the frontend is not started. The reverse stop order is frontend first, then backend.
- **Stop grace is fixed at 5 seconds.** Stopping a backend process or job waits up to five seconds for a graceful exit, then force-kills the process tree. The `StopGraceSeconds` setting is reserved and not wired in v2.
- **Developer log lines stay Chinese.** Task and step titles plus the system lines emitted by the job manager are fixed Chinese developer logs; they do not follow the UI language in v2.
- **v2 targets Windows x64 and Linux x64.** macOS is not built or tested; other platforms are not promised.

### Old helper scripts

These scripts can be deleted once the program has been accepted; a backup or a branch is still recommended before deleting:

| Script | Replaced by |
| --- | --- |
| `build_all.bat` / `build_all.sh` | dashboard one-click start, or the backend and frontend builds |
| `build_web.bat` / `build_web.sh` | frontend Web build and Web deployment |
| `build.bat` | backend quick build plus frontend build |
| `run.bat` | backend run and frontend debug |
| `submodule_update.bat` / `submodule_update.sh` (root) | maintenance page |
| `frontend/build_all.bat` / `.sh` | frontend multi-platform build |
| `frontend/run.bat` | frontend debug |
| `frontend/submodule_update.bat` / `.sh` | maintenance page |
| `sync_assets.bat` / `sync_assets.sh` | shared asset sync |
| `frontend/script/build_*.bat` / `.sh` | frontend platform builds and icon generation |

These must stay:

| Item | Reason |
| --- | --- |
| `go-build-all/` (submodule) | release builds call it |
| `frontend/flutter-build-all/` (submodule) | frontend builds call it |
| `build.ini`, `frontend/build.ini` | parameter source; the GUI never writes them |
| `.gitmodules`, Go and Flutter sources | build inputs |
| `frontend/pkg-web.bat` | packaging helper that is not replaced |

## License

GF Build All is licensed under the [Mulan PSL v2](LICENSE).

```text
Copyright (c) 2026 KagurazakaYashi
GF Build All is licensed under Mulan PSL v2.
You can use this software according to the terms and conditions of the Mulan PSL v2.
You may obtain a copy of Mulan PSL v2 at:
         http://license.coscl.org.cn/MulanPSL2
THIS SOFTWARE IS PROVIDED ON AN "AS IS" BASIS, WITHOUT WARRANTIES OF ANY KIND,
EITHER EXPRESS OR IMPLIED, INCLUDING BUT NOT LIMITED TO NON-INFRINGEMENT,
MERCHANTABILITY OR FIT FOR A PARTICULAR PURPOSE.
See the Mulan PSL v2 for more details.
```

## Acknowledgements

- [Fyne](https://fyne.io/) v2 — the GUI toolkit used by this application.
- [Go](https://go.dev/) and the Go standard library — language, tooling and process execution.
- [golang.org/x/text](https://pkg.go.dev/golang.org/x/text) — text encoding support.
- [go-build-all](https://github.com/kagurazakayashi/go-build-all) and [flutter-build-all](https://github.com/kagurazakayashi/flutter-build-all) — the build engines this GUI drives.

## See Also

- [GitHub repository](https://github.com/kagurazakayashi/gf-build-all) — source code, issues and releases.

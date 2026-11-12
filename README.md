# GF Build All — Cross-Platform Build Console for Go + Flutter Repositories

**English** | [简体中文](README.zh-Hans.md) | [繁體中文](README.zh-Hant.md) | [日本語](README.ja.md)

GF Build All (`gf-build-all`) is a single-window, portable desktop application that puts the build, run and maintenance scripts of a Go + Flutter repository into one GUI. It drives the existing toolchains — `go-build-all`, `flutter-build-all`, `go`, `dart`/`flutter`, `git` — as subprocesses, and shows their output live in a built-in console. It never edits tracked files, never runs `git add`/`commit`/`push`, and never contacts any online service.

Typical use: copy `GFBuildAll.exe` into a repository such as `P:\mt2\backend` (Go backend + Flutter Web frontend), open the project, build the backend and the frontend, deploy the Web build next to the backend, start and stop the backend service, run repository scripts, and read every log line in one place. The UI is available in Simplified Chinese, Traditional Chinese, English and Japanese, and can be switched at runtime.

![GF Build All — overview](docs/images/overview.png)
![GF Build All — backend page](docs/images/backend.png)

## Features

- **Project detection** — one click recognizes a target repository (`go.mod`, `build.ini`, `go-build-all/`, `frontend/`, `frontend/build.ini`, `flutter-build-all/`, runnable scripts), keeps a recent-project list, and still works as a plain script runner when parts are missing. If the executable is started from inside a repository (its root or a subdirectory), the containing project is opened automatically.
- **Backend quick build** — `go build` with build tags and the debug flags `-gcflags=all=-N -l`, with presets such as *quick build and restart* and *quick build + frontend Web and restart*.
- **Backend release build** — calls `go-build-all` for one or many platforms, with jobs / analyze / l10n / CGO / version / output name; asks for confirmation because the tool recreates `bin/`.
- **Frontend build** — calls `flutter-build-all` for Web, Windows, Linux, Android, macOS and iOS (platforms unavailable on the host are grayed out), optional icon generation, Web `base href`, Web font embedding, masked proxy, and multi-platform selection.
- **Shared asset sync and Web deployment** — copies `file/unit.json` into the frontend asset directories, and replaces `internal/server/web_dist/` with the Web build output (creates an `embed_placeholder` file when the output is missing, so the Go `//go:embed` build still compiles).
- **Flutter debug run** — `flutter run` with a device picker and extra arguments, plus a line-based stdin channel for `r` (hot reload), `R` (hot restart) and `q` (quit).
- **Run the backend service** — executable, working directory, arguments and environment variables; start / stop / restart; process-tree stop that asks the process to exit first and forces termination when it does not, exit code display, and detection of the first-run configuration URL (`http://127.0.0.1:<port>/config`).
- **Scripts page** — lists `.bat`, `.sh` and `.ps1` scripts from the repository root, `frontend/` and `frontend/script/`, marks dangerous scripts (for example `git reset --hard`) with a mandatory confirmation, and shows platform runnability.
- **Maintenance** — the root `submodule_update` flow: sync submodule URLs, update submodules (optionally `--remote`), extract `frontend/assets/fonts/font1.otf.xz`, `flutter create` the Web platform when missing, run `dart pub get`, and show a `git submodule status` summary.
- **Console** — one tab per job, stdout/stderr/system coloring, ANSI SGR parsing, UTF-8 / GB18030 decoding, search with highlight or filter mode, auto-scroll, copy buttons (entire log / filtered result), save as `.txt`, per-job log files with a retention policy.
- **UI** — four languages switched at runtime, light / dark / system theme, keyboard shortcuts (`F1` opens the shortcut help).
- **Install into the project** — copies the running executable into the target repository, checks whether the target is ignored by Git, warns (never edits `.gitignore`), and verifies size and hash.
- **Portable configuration** — `config.json`, `options.json` and `logs/` live next to the executable; a read-only directory falls back to the user configuration directory with the reason shown in Settings.
- **Headless self-test** — `--selftest` prints a JSON report without opening a window, for CI and Linux smoke tests.

## Requirements

### Windows

- Windows 10 / 11 x64.
- Go 1.26 or newer to build from source.
- **CGO is required** by the GUI stack (Fyne uses OpenGL through cgo): `CGO_ENABLED=1` and a working mingw-w64 gcc, for example the one shipped with MSYS2 at `C:\tools\msys64\mingw64\bin`.
- A module proxy is recommended in mainland China, e.g. `GOPROXY=https://goproxy.cn,direct`.

### Linux

- Linux x64 with an X11 desktop session, tested on Xfce.
- Go 1.26 or newer, `gcc`, `pkg-config`, and the GL / X11 development packages listed in [docs/build.md](docs/build.md); a CJK font such as Noto CJK is recommended for Chinese text.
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
go build -trimpath -ldflags "-H windowsgui -s -w -X main.Version=1.0.0 -X main.Commit=<hash> -X main.BuildTime=<time>" -o bin/GFBuildAll.exe .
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

## Usage

### Open a project

Use the project picker in the top bar, or start with `--project <dir>` (a bare directory argument works too). When the executable is located inside a repository (its root or any subdirectory), the containing project is opened automatically at startup, so no manual selection is needed; if the executable is outside any project, the app stays at *No project selected* and you can pick one or pass `--project`. A containing project takes precedence over the last active project, and `--project` takes precedence over both. The application detects the backend, the frontend and the script list, and shows what is missing instead of failing.

### Backend builds

- **Quick build** (backend tab): builds the local binary with the backend tags and the debug optimization flag. Tags, output name and the debug flag are editable; *quick build and restart* and *quick build + frontend Web and restart* run the steps in order and stop at the first failure.
- **Release build**: choose one or more platform patterns (initial values come from `build.ini [platform] target`), adjust jobs / analyze / l10n / CGO / version / name, then start. The tool deletes and recreates `bin/`, so the GUI asks for confirmation first.

### Frontend builds and Web deployment

Build the Web target only, a selected set of platforms, or every platform available on the host. The build can generate icons, set `Web base href`, embed Web fonts, use a (masked) proxy, and — for the Web target — deploy the result to `internal/server/web_dist/`. Shared assets (`file/unit.json`) can be synchronized before the build.

### Run and stop the backend

Pick the executable (quick-build output, release artifact or a custom file), the working directory, arguments and environment variables, then start. Stop asks the process tree to exit gracefully and forces termination if it does not exit in time; the exit code is shown in the console. When the process prints the first-run configuration URL, the page offers a button to open the setup wizard.

### Scripts

The scripts page lists runnable repository scripts with type filter and search, shows whether each one can run on the current platform, and marks dangerous scripts before execution. Output goes to the console like any other job.

### Maintenance

The maintenance page reproduces the root `submodule_update` script: submodule URL sync, submodule update (`--remote` optional and off by default in the UI), font extraction, Flutter Web initialization and `dart pub get`, followed by a `git submodule status` summary. The confirmation dialog makes clear that `--remote` moves Git pointers.

### Console and logs

Every build, run or script job gets a console tab with stdout/stderr/system sources, ANSI colors, search (highlight or filter), auto-scroll, horizontal scrolling for long lines, copy buttons and saving the log to a file. Clearing the view keeps log files on disk. Log files are written per job under the log directory, failing jobs are kept, and successful jobs are cleaned according to the retention setting.

### Settings

Language, theme, console limits (in-memory lines, log directory, retention count, keep failed logs), toolchain detection for Go / Dart / Flutter / Git with recheck, additional `PATH` directories and extra environment variables for child processes (never written to the system environment), storage location information, and the install-to-project action.

### Install into the target repository

The install action copies the currently running executable to:

- Windows: `<repo>\GFBuildAll.exe` (`*.exe` is ignored by the reference repository);
- Linux: `<repo>/build/gf-build-all/gf-build-all` (`build/` is ignored).

Before copying, the GUI checks whether the target path is ignored by Git; if it is not ignored, it shows the suggested `.gitignore` line for you to add manually — it never edits `.gitignore`. Files are verified by size and SHA-256 after the copy.

### Files and portable mode

| File | Purpose |
| --- | --- |
| `config.json` | Window state, language, theme, log limits, recent projects, install target |
| `options.json` | Per-project build/run parameters (the GUI never writes `build.ini`) |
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
| Parallel jobs | `[build] jobs` | `--jobs` | `0` means automatic |
| analyze | `[build] analyze` | `--analyze` | Release build |
| l10n | `[build] l10n` | `--l10n` | Release build |
| Project directory | `[build] project-dir` | `--project-dir` | The GUI passes an absolute path |
| Tags | `[build] tags` | *no flag* | Only quick build applies tags; see limitations |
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

- **`go-build-all` does not support build tags.** Release builds therefore do not include the tags from `build.ini` (`mqtt`, `alert_advanced`, …). The GUI shows this warning next to the release parameters. An experimental `GOFLAGS`-based tag injection exists but is **off by default** and unverified; quick builds use `go build` with tags and are not affected.
- **No PTY.** `flutter run` is driven through pipes plus a line-based stdin channel (`r`/`R`/`q`); full terminal emulation, raw key handling and terminal resize are not provided. Use an external terminal if an interactive command needs more.
- **Dangerous scripts are only warned about.** The GUI marks scripts containing destructive Git commands and asks for confirmation; it does not sandbox them and does not reimplement them (for example `git reset --hard` / `git clean -fd`).
- **No tracked-file edits.** The GUI never writes to `build.ini`, `build.ini` overrides, `.gitignore`, `.gitmodules` or source files; build parameters are stored in the GUI's own `options.json`.
- **Installing does not reject tracked targets.** The install action only runs `git check-ignore` and warns; it does not refuse a target that Git already tracks, and it never edits `.gitignore` (the suggested line must be added by you).
- **No Git writes.** The GUI never runs `git add`, `git commit`, `git push` or `git tag`; submodule updates are the only Git commands it starts, and they only move pointers after your confirmation.
- **No privilege escalation, no services.** It does not request administrator/root rights, does not install services, and does not write system directories.
- **Sensitive data stays masked.** Proxy URLs, environment-variable keys matching pass/secret/token/key and similar values are masked in the UI and logs; the GUI never reads the target repository's `conf/config.yaml`, `config.key` or `*.pem`.
- **One build at a time.** Build requests are globally serialized; a second build request is rejected with an explicit message.
- **Stop grace is fixed at 5 seconds.** Stopping a backend process or job waits up to five seconds for a graceful exit, then force-kills the process tree. The `StopGraceSeconds` setting is reserved and not wired in v1.0.0.
- **Console memory limit.** Each job keeps the newest N lines in memory (default 20000) and drops the oldest; full logs stay on disk.
- **Console copy, wrapping and auto-scroll limits.** There is no box-selection copy and no soft wrap — long lines scroll horizontally. Use the copy buttons (whole log / filtered result) or save the log instead; auto-scroll is a checkbox and the view does not pause by itself when you scroll up.
- **Flutter debug device default.** `flutter run` defaults to the `windows` device (matching `frontend/run.bat`); on Linux a device must be selected explicitly in the UI, because that default does not exist there.
- **Developer log lines stay Chinese.** Task and step titles plus the system lines emitted by the runner are fixed Chinese developer logs; they do not follow the UI language in v1.0.0.
- **v1.0.0 targets Windows x64 and Linux x64.** macOS is not built or tested; other platforms are not promised.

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
- [docs/requirements.md](docs/requirements.md) — feature requirements and acceptance criteria.
- [docs/architecture.md](docs/architecture.md) — module contracts and build/deploy mapping.
- [docs/build.md](docs/build.md) — detailed cross-platform build and dependency notes.
- [AGENTS.md](AGENTS.md) — guidance for AI developers and maintainers (local file, not committed).

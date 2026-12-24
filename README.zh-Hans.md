# GF Build All — 面向 Go + Flutter 仓库的跨平台构建控制台

[English](README.md) | **简体中文** | [繁體中文](README.zh-Hant.md) | [日本語](README.ja.md)

GF Build All（`gf-build-all`）是一个单窗口、便携的桌面程序，用来驱动 Go + Flutter 仓库的构建、运行与调试流程。它以子进程方式调用仓库现有的工具链 —— `go-build-all`、`flutter-build-all`、`go`、`dart`/`flutter`、`git`，并把每次构建、服务启动与调试都放到**各自独立的可见命令窗口**中执行，任务结束后输出仍留在窗口里；程序窗口本身不再内置控制台。它不修改任何被 Git 跟踪的文件，不执行 `git add`/`commit`/`push`，也不访问任何在线服务。

典型用法：把 `GFBuildAll.exe` 复制到例如 `P:\mt2\backend`（Go 后端 + Flutter Web 前端）这样的仓库中，打开项目，在主页点「一键启动前后端」（先快速构建后端 → 启动后端 → 启动前端），在 Flutter 命令窗口里直接按 `r`/`R`/`q` 交互，结束时点「一键停止前后端」。旧 `bat`/`sh` 辅助脚本已由程序原生实现替代，无需再保留。界面支持简体中文、繁体中文、英语、日语，可在运行时切换。

## 功能特性

- **项目自动识别** —— 一键识别目标仓库（`go.mod`、`build.ini`、`go-build-all/`、`frontend/`、`frontend/build.ini`、`flutter-build-all/`），维护最近项目列表，缺失部分会明确提示而不是直接失败。若可执行文件位于目标仓库内（根目录或其子目录），启动时会自动打开所在项目。
- **后端快速构建** —— 带构建标签的 `go build` 与调试参数 `-gcflags=all=-N -l`，提供「快速构建并重启」「快速构建 + 前端 Web 并重启」等预设；构建在独立命令窗口中执行。
- **后端发布构建** —— 调用 `go-build-all` 构建一个或多个平台，可设置构建标签 / jobs / analyze / l10n / CGO / trimpath / 版本 / 输出名；由于该工具会清空并重建 `bin/`，构建前会请求确认；输出显示在命令窗口。
- **前端构建** —— 调用 `flutter-build-all` 构建 Web、Windows、Linux、Android、macOS、iOS（当前主机不可用的平台会灰显），支持可选图标生成、Web `base href`、Web 字体嵌入与脱敏代理；构建在独立命令窗口中执行。
- **共享资源同步与 Web 部署** —— 把 `file/unit.json` 复制到前端资源目录，并用 Web 构建产物替换 `internal/server/web_dist/`（产物缺失时创建 `embed_placeholder` 占位文件，保证 Go `//go:embed` 仍可编译）。这些是程序内的文件步骤，不需要窗口。
- **Flutter 调试运行** —— 通过设备选择器（默认预选当前系统的原生桌面设备）与额外参数启动 `flutter run`；调试在独立命令窗口中运行，可直接在该窗口输入 `r`（热重载）、`R`（热重启）、`q`（退出）。
- **运行后端服务** —— 在主页快捷控制或后端页启动 / 停止后端；服务在独立命令窗口中运行。停止会先请求进程优雅退出、超时再强制结束整个进程树，并识别首次配置地址（`http://127.0.0.1:<port>/config`）。
- **主页快捷控制** —— 后端开始 / 停止、前端开始 / 停止、「一键启动前后端」（先快速构建后端 → 启动后端 → 启动前端，任一步失败即中止）与「一键停止前后端」（先停前端、再停后端）。
- **外部命令窗口** —— 所有构建、服务启动与调试都会打开独立系统终端：Windows 为 `cmd.exe`，Linux 为探测到的终端模拟器；默认任务结束即自动关闭窗口，可在设置里选择保留窗口查看输出（`pause` / hold）。
- **全局忙碌提示** —— 构建、安装、脚本、子模块更新等一次性任务执行期间，主窗口顶部栏下方会显示全宽忙碌条：文案为「正在执行：{任务名}（已用时间 {已用时间}）」（多个任务并行时显示任务数量；仅在已提交构建、尚未产生任务时显示「正在准备…」），窗口标题同时追加「（执行中）」；任务结束自动消失。后端服务、调试会话与 `flutter run` 等常驻服务型任务不计入该提示，其状态仍显示在顶部徽章与状态列。
- **维护页** —— 复刻根目录 `submodule_update` 流程（同步子模块 URL、可选 `--remote` 的子模块更新、解压字体、初始化 Flutter Web、`dart pub get`），命令段各自在独立窗口执行，并显示 `git submodule status` 摘要。
- **构建缓存清理与权限修复** —— 在维护页清除 Flutter 前端缓存（`frontend/build`）、后端调试执行文件与本机 Go 构建缓存（`go clean -cache`），可单独清理或全部清理；当仓库从其他机器/账户复制导致后端无法启动时，可修复 Evernight 主密钥 ACL（`build/data/evernight/master.key`）。所有操作都会先弹确认框，且不会删除数据库、配置与日志。
- **原生替代旧脚本** —— 程序自行实现 `build_all`、`build_web`、`sync_assets`、`submodule_update` 与 `run` 流程；仓库里的 `bat`/`sh` 辅助脚本不再需要，界面也不再提供脚本页。
- **界面** —— 六个页面（操作面板、后端、前端、维护、设置、关于）、四语运行时切换、浅色 / 深色 / 跟随系统主题、键盘快捷键（`F1` 打开快捷键帮助）。
- **安装到项目** —— 把正在运行的可执行文件复制到目标仓库，检查目标是否被 Git 忽略，只警告而绝不修改 `.gitignore`，复制后校验大小与哈希。
- **便携配置** —— `config.json`、`options.json` 与 `logs/` 位于 exe 同目录；目录不可写时回退到用户配置目录，并在设置页显示回退原因。`logs/jobs.log` 保存每个任务的摘要，`logs/term/` 保存生成的命令窗口脚本。
- **无窗口自检** —— `--selftest` 不打开窗口，输出 JSON 自检报告，供 CI 与 Linux 冒烟测试使用。

## 环境要求

### Windows

- Windows 10 / 11 x64。
- 从源码构建需要 Go 1.26 或更高版本。
- GUI 技术栈依赖 cgo（Fyne 通过 cgo 使用 OpenGL）：需要 `CGO_ENABLED=1` 与可用的 mingw-w64 gcc，例如 MSYS2 提供的 `C:\tools\msys64\mingw64\bin`。
- 中国大陆网络建议设置模块代理，例如 `GOPROXY=https://goproxy.cn,direct`。

### Linux

- Linux x64，需要 X11 桌面会话（已在 Xfce 上验证）。
- Go 1.26 或更高版本、`gcc`、`pkg-config`，以及下文 Linux 构建章节列出的 GL / X11 开发包；中文显示建议安装 Noto CJK 等 CJK 字体。
- 需在目标平台本机构建：cgo 使 GUI 无法从 Windows 交叉编译。

### 目标仓库（可选）

没有项目时程序仍可启动；构建与运行功能需要符合参考项目结构的仓库：

```text
<repo>/
├── go.mod                  # 后端 module
├── build.ini               # 后端构建参数（只读）
├── go-build-all/           # 后端全平台构建工具（子模块）
├── frontend/
│   ├── build.ini           # 前端构建参数（只读）
│   ├── flutter-build-all/  # 前端全平台构建工具（子模块）
│   └── script/             # 辅助脚本
```

本 GUI 不内置这些工具、也不修改仓库；它只调用仓库已有的东西，并写入被忽略的输出目录（`bin/`、`build/`、`frontend/bin/`、`internal/server/web_dist/`）。

## 仓库结构

| 路径 | 职责 |
| --- | --- |
| `main.go` | 入口：命令行参数、日志初始化、装配与退出 |
| `internal/app/` | 不依赖 Fyne 的应用门面：生命周期、动作、任务管理、事件总线、参数、健康检查与自检 |
| `internal/config/` | 便携配置 `config.json`（窗口、语言、主题、限制、最近项目） |
| `internal/project/` | 只读探测目标仓库（`go.mod`、`build.ini`、前端、脚本） |
| `internal/env/` | 探测 Go、Dart、Flutter、Git 工具链 |
| `internal/ini/` | 解析 `build.ini`（程序只读，从不写回） |
| `internal/runner/` | 进程执行、输出采集与解码、日志落盘（v1 任务引擎） |
| `internal/termrun/` | 让每个任务在独立的命令窗口里运行（v2） |
| `internal/build/` | 构建与维护计划：命令构造、产物命名、路径校验（纯逻辑） |
| `internal/deploy/` | 把运行中的可执行文件复制到目标仓库 |
| `internal/i18n/` | 四语消息包与内嵌语言文件 |
| `internal/ui/` | Fyne 外壳：窗口、主题、页面、控件与图标 |
| `tools/i18n-extract/` | 消息键提取与一致性检查工具（不进入程序） |

只有 `internal/ui/` 与 `main.go` 导入 Fyne，其余 `internal/` 包都保持无界面、可单独测试。

## 从源码构建

### Windows（PowerShell）

```powershell
# 1) 加入 MSYS2 mingw-w64 工具链（为 cgo 提供 gcc）
$env:PATH = "C:\tools\msys64\mingw64\bin;" + $env:PATH

# 2) Windows 上 Fyne 需要 cgo
$env:CGO_ENABLED = 1

# 3) 可选：中国大陆模块代理
$env:GOPROXY = "https://goproxy.cn,direct"

# 4) 拉取依赖
go mod tidy

# 5) 开发版：保留控制台窗口，便于查看 panic/日志
go build -o bin/gf-build-all-dev.exe .

# 6) 发布版：无控制台窗口、去除符号
go build -trimpath -ldflags "-H windowsgui -s -w" -o bin/GFBuildAll.exe .
```

版本/commit/构建时间可通过链接参数注入：

```powershell
go build -trimpath -ldflags "-H windowsgui -s -w -X main.Version=1.1.0 -X main.Commit=<hash> -X main.BuildTime=<time>" -o bin/GFBuildAll.exe .
```

`-H windowsgui` 会去掉控制台窗口；它启动的子进程同样隐藏窗口，因此不会出现黑色命令行框。

### Linux

```bash
# Arch Linux（环境预检已验证的包集合）
sudo pacman -S --needed base-devel gcc pkg-config mesa libglvnd libx11 libxcb libxext \
  libxrender libxxf86vm libxkbcommon libxkbcommon-x11 libxcursor libxrandr libxinerama \
  libxi libdrm freetype2 fontconfig harfbuzz cairo pango glib2 gtk3 noto-fonts-cjk

# Debian / Ubuntu：最接近的等价包名，本项目尚未实测
sudo apt install build-essential gcc pkg-config libgl1-mesa-dev libglvnd-dev libx11-dev \
  libxcb1-dev libxext-dev libxrender-dev libxxf86vm-dev libxkbcommon-dev \
  libxkbcommon-x11-dev libxcursor-dev libxrandr-dev libxinerama-dev libxi-dev \
  libdrm-dev libfreetype-dev libfontconfig1-dev libharfbuzz-dev libcairo2-dev \
  libpango1.0-dev libglib2.0-dev libgtk-3-dev fonts-noto-cjk

CGO_ENABLED=1 GOPROXY=https://goproxy.cn,direct go build -trimpath -ldflags "-s -w" -o bin/gf-build-all .

# 在 X11/Xfce 会话中冒烟
DISPLAY=:0 ./bin/gf-build-all
```

### 验证构建

```bash
go vet ./...
go test ./...
go run ./tools/i18n-extract -lint    # 四语文案一致性
./bin/gf-build-all --selftest        # 无窗口 JSON 自检报告
```

## 排障

构建时的常见问题：

| 现象 | 原因 | 处理 |
| --- | --- | --- |
| 报 `build constraints exclude all Go files` 或 cgo 相关错误 | `CGO_ENABLED=0`，或 `PATH` 里没有 gcc | 设 `CGO_ENABLED=1`，并把 `mingw64\bin` 加进 `PATH` 或设置 `CC` |
| 报 `gcc: not found`、`cc1.exe` 错误 | 未安装 MSYS2 或路径不对 | 安装 MSYS2 mingw-w64，并确认 `gcc.exe --version` 可用 |
| `go mod tidy` 超时 | 网络 | 设置 `GOPROXY=https://goproxy.cn,direct` |
| Linux 启动报缺少 `libGL.so` / `libX11.so` | 运行库缺失 | 安装上文列出的软件包 |
| Linux 窗口能开但中文显示方框 | 缺 CJK 字体 | 安装 `noto-fonts-cjk` / `fonts-noto-cjk`，或用 `FYNE_FONT` 指向字体文件 |
| 双击 exe 没有窗口 | 用了开发版，或构建失败 | 用发布版参数构建；开发版保留控制台，请从终端启动查看报错 |
| `--selftest` 退出码为 1 | 初始化失败 | 查看 stderr 里 JSON 的 `error` 字段 |

Linux 运行环境注意：需要有可用的 X11 显示（桌面会话未登录的构建机会在启动时失败）；软件渲染下首帧较慢，属正常现象；内存较小的机器建议用 `go build -p 2`，并与界面冒烟串行执行。

有两个问题来自目标仓库，与本程序无关：

- **Flutter Windows 构建报 `LNK1104: cannot open file ...\jvm.lib`。** `frontend/build/windows/CMakeCache.txt` 里残留了已不存在的 JDK 路径：删掉这个构建缓存目录，把 `JAVA_HOME` 指向确实带有 `include/jni.h` 与 `lib/jvm.lib` 的 JDK，再重新构建。
- **Linux 一键启动显示 `failed`、一键停止无效。** `xfce4-terminal` 默认通过 D-Bus 复用单实例，程序会给它加 `--disable-server`，让每个任务各自开窗；若仍复现，检查 `xfce4-terminal --version` 与自定义的 `terminalrc`。

## 使用说明

### 打开项目

使用顶部栏的项目选择器，或用 `--project <dir>` 启动（直接传目录参数也可以）。当可执行文件位于仓库内（根目录或其任意子目录）时，启动会自动打开所在项目，无需手动选择；若可执行文件不在任何项目内，程序保持「未选择项目」，可用选择器或 `--project` 指定。所在项目优先于上次保存的项目，`--project` 优先于两者。程序会自动识别后端、前端与脚本清单；缺失的部分会明确提示，而不是直接失败。

### 主页快捷控制

操作面板顶部有快捷控制卡片：

- **后端服务** —— 状态徽章 + 「开始」「停止」。
- **前端调试** —— 状态徽章 + 调试设备下拉（默认预选当前系统的原生桌面设备）+ 「开始」「停止」。
- **一键启动前后端** —— 先快速构建后端，再启动后端，最后启动前端调试；任一步失败即中止，不启动后续步骤。
- **一键停止前后端** —— 先停前端、再停后端，并回收两棵进程树。

这些动作的输出都显示在各自独立的命令窗口中；执行期间快捷控制按钮会禁用。

**启动保护**：点击后端「开始」或「一键启动前后端」时，程序会先检查 `master.key` 是否可读；若被 ACL 阻止，会弹出「修复后端密钥权限并启动？」对话框。确认后程序请求 Windows 管理员授权（UAC），仅由受限的 `--repair-key` 助手调整 `master.key` 的拥有者与访问权限，修复成功后自动继续启动；取消授权则不会启动后端。前端调试、Flutter 工具链与设备探测统一传入 `--no-version-check`，跳过可能卡在 `git fetch --tags` 的更新检查；Windows 上的探测超时会用 `taskkill /T` 回收子进程树，避免遗留持有 Flutter 启动锁的进程。

### 后端构建

- **快速构建**（后端页）：使用后端构建标签与调试优化参数构建本机二进制。标签、输出名与调试开关均可编辑；「快速构建并重启」「快速构建 + 前端 Web 并重启」会按顺序执行并在第一个失败处停止。构建在独立命令窗口中运行。
- **发布构建**：选择一个或多个平台模式（初值来自 `build.ini [platform] target`），可调整标签 / jobs / analyze / l10n / CGO / trimpath / 版本 / 名称后开始。该工具会删除并重建 `bin/`，因此 GUI 会先请求确认，随后在独立命令窗口中执行。发布标签以 go-build-all 原生的 `--tags=<csv>` 参数传入；GUI 恒定传入（包括空值 `--tags=`），以显式覆盖 `build.ini [build] tags`，使表单成为唯一权威来源。Trimpath 默认为 `build.ini [build] trimpath`，GUI 恒定以 `--trimpath=true|false` 传参，同样显式覆盖 INI 值。

### 前端构建与 Web 部署

可以只构建 Web、构建所选平台，或构建当前主机可用的全部平台。构建时可生成图标、设置 `Web base href`、嵌入 Web 字体、使用（脱敏的）代理；对 Web 目标还可把产物部署到 `internal/server/web_dist/`。共享资源（`file/unit.json`）可在构建前同步。flutter-build-all 与图标生成都在独立命令窗口中运行。`flutter run` 的设备选择器默认当前系统的原生桌面设备，调试在独立命令窗口中运行，可直接按 `r` / `R` / `q`。

### 启动与停止后端

在主页快捷控制或后端页的「运行」页签启动 / 停止后端。服务在独立命令窗口中运行，输出与退出码留在窗口中；停止会先请求进程优雅退出，若未及时退出则强制结束整个进程树。当进程输出首次配置地址时，页面会提供打开配置向导的按钮。

### 维护

维护页复刻根目录 `submodule_update` 脚本：同步子模块 URL、更新子模块（`--remote` 可选，界面默认关闭）、解压字体、初始化 Flutter Web、执行 `dart pub get`，最后给出 `git submodule status` 摘要。每个命令段各自打开独立命令窗口（文件步骤在程序内执行）；确认对话框会明确说明 `--remote` 会移动 Git 指针。

同一页面还提供**构建缓存与权限**操作。*清除前端缓存* 删除 `frontend/build`（Flutter/CMake 构建输出，包含可能仍指向旧 JDK 路径的 `CMakeCache.txt` 与调试活动日志）；*清除后端缓存* 删除后端调试执行文件并执行 `go clean -cache`；*全部清除* 同时执行两项。*修复文件权限* 把 `build/data/evernight/master.key` 的拥有者改为当前用户，并把 ACL 收紧为当前用户、SYSTEM 与 Administrators（Windows；其他平台设为 0600）。这可以修复项目目录从其他机器或账户复制后出现的“无法打开密钥文件”/“所有者不是受信任主体”启动失败。以上操作都不会删除数据库、配置与日志，且执行前均需确认。

非管理员执行权限修复时，Windows 会自动请求 UAC 并启动受限助手；修复只调整 `master.key` 的所有者与 ACL，不读取或修改密钥内容，也不会删除数据库、配置与日志。

### 命令窗口与日志

每次构建、服务启动与调试都会打开独立命令窗口：Windows 为 `cmd.exe`，Linux 为探测到的终端模拟器。窗口会在每个步骤前打印 `[gf] step i/N: <标题>`，并作为查看输出或与工具交互的场所。默认任务结束即自动关闭窗口（不留下「按任意键」窗口）；在设置里开启「任务完成后保留终端窗口（按任意键关闭）」可保留输出（Windows `pause`、Linux 终端 hold）并自行关闭窗口。若在任务报告完成前关闭窗口，任务会被记为失败。程序本身不再内置控制台；每个任务的摘要追加到 `logs/jobs.log`，生成的包装脚本保留在 `logs/term/` 供排查。构建、安装、部署、同步等一次性任务执行期间（包括没有外部命令窗口的进程内任务），主窗口不会看起来空闲：顶部栏下方显示全宽忙碌条（「正在执行：{任务名}（已用时间 {已用时间}）」，多任务显示任务数量），窗口标题带「（执行中）」后缀，任务结束后清除；后端服务、调试会话与 `flutter run` 等常驻服务型任务不计入。

### 设置

语言与主题、Go / Dart / Flutter / Git 工具链检测与重新检测、仅对子进程生效的附加 `PATH` 目录与附加环境变量、存储位置信息、健康问题，以及安装到项目动作。**任务完成后保留终端窗口（按任意键关闭）** 控制命令窗口的收尾行为：默认关闭（任务结束即关窗），开启后保留输出直到你手动关闭。v1 的界面内控制台设置（内存行数、页签上限、软换行、自动滚动）已移除。

### 安装到目标仓库

安装动作会把当前运行的可执行文件复制到：

- Windows：`<repo>\GFBuildAll.exe`（参考仓库的 `*.exe` 已被忽略）；
- Linux：`<repo>/build/gf-build-all/gf-build-all`（`build/` 已被忽略）。

复制前 GUI 会检查目标路径是否被 Git 忽略；若未被忽略，会给出建议的 `.gitignore` 行供你手动添加 —— 它绝不修改 `.gitignore`。复制后按大小与 SHA-256 校验。

### 文件与便携模式

| 文件 | 用途 |
| --- | --- |
| `config.json` | 窗口状态、语言、主题、日志限制、最近项目、安装目标 |
| `options.json` | 按项目保存的构建/运行参数与全局偏好（GUI 从不写 `build.ini`） |
| `logs/` | 每个任务的 UTF-8 日志文件 |

它们存放在 exe 同目录（便携模式）。若该目录不可写，程序回退到用户配置目录（Windows 为 `%AppData%\gf-build-all`，Linux 为 `~/.config/gf-build-all`），并在设置页显示实际路径与回退原因。删除这些文件即可重置程序。

### 命令行参数

| 参数 | 说明 |
| --- | --- |
| `--version` | 输出版本、commit 与构建时间后退出 |
| `--project <dir>` | 启动时打开指定项目目录 |
| `--selftest` | 无窗口运行，输出 JSON 自检报告后退出（成功退出码 0） |
| `--debug-log` | 额外把应用事件写入日志目录的 `debug-*.log` |
| `[project-directory]` | `--project` 的位置参数形式 |

## 参数说明

### 后端

| GUI 参数 | `build.ini` 键 | 传给 `go-build-all` | 说明 |
| --- | --- | --- | --- |
| 输出名 | `[project] name` | `--name` | 发布构建 |
| 版本号 | `[project] appver` | `--appver` | 发布构建 |
| 应用描述 | `[project] appdesc` | `--appdesc` | 发布构建 |
| 通用名 | `[project] appgeneric` | `--appgeneric` | 发布构建 |
| 目标平台 | `[platform] target` | `--target` | 发布构建，可多选 |
| CGO | `[build] cgo` | `--cgo` | 发布构建 |
| Trimpath | `[build] trimpath` | `--trimpath` | 发布构建；恒定传 `true`/`false`，覆盖 `build.ini` |
| 并行任务数 | `[build] jobs` | `--jobs` | `0` 表示自动 |
| analyze | `[build] analyze` | `--analyze` | 发布构建 |
| l10n | `[build] l10n` | `--l10n` | 发布构建 |
| 项目目录 | `[build] project-dir` | `--project-dir` | GUI 传绝对路径 |
| 构建标签 | `[build] tags` | `--tags` | 发布构建与快速构建均适用；恒定传入，空值也传 `--tags=` 以覆盖 `build.ini` |
| 快速构建标签 | `run.bat` 硬编码 | — | 仅快速构建 |
| 调试优化 | `run.bat` 硬编码 | — | `-gcflags=all=-N -l`，仅快速构建 |

### 前端

| GUI 参数 | `frontend/build.ini` 键 | 传给 `flutter-build-all` | 说明 |
| --- | --- | --- | --- |
| 目标平台 | `[platform] target` | `--target` | web、windows、linux、android、macos、ios |
| 输出名 | `[project] name` | `--name` | 非空时传入 |
| 版本号 | `[project] appver` | `--appver` | 为空时取 `pubspec.yaml` 版本 |
| 项目目录 | `[project] project-dir` | `--project-dir` | GUI 传绝对路径 |
| analyze | `[build] analyze` | `--analyze` | on/off |
| l10n | `[build] l10n` | `--l10n` | on/off |
| 图标 | `[build] icon` | `--icon` | 脚本传 `off`；GUI 默认 `off` |
| 并行任务数 | `[build] jobs` | `--jobs` | `0` 表示自动 |
| Web base href | `[web] web-base-href` | `--web-base-href` | 默认 `/` |
| 嵌入 Web 字体 | `[web] web-embed-fonts` | `--web-embed-fonts` | on/off |
| 代理 | `[web] proxy` | `--proxy` | 界面与日志中脱敏显示 |
| 前景 / 背景图标 | `[desktop] appicon` / `[desktop] appiconbg` | `--appicon` / `--appiconbg` | 图标生成 |

## 已知限制与安全说明

- **命令窗口由操作系统提供。** Windows 使用 `cmd.exe`；Linux 需要从固定探测清单（`x-terminal-emulator`、`xfce4-terminal`、`gnome-terminal`、`konsole`、`xterm`）中找到终端模拟器；若都不可用，操作会降级为后台执行并把输出写入日志文件，界面显示降级警告而不是窗口。
- **命令窗口默认在任务结束时关闭。** 「任务完成后保留终端窗口（按任意键关闭）」默认关闭：任务一报告完成，包装脚本立即结束、窗口自动关闭，因此不会留下「按任意键」窗口——「一键停止前后端」只停止运行中的前后端进程，停止后同样没有残留窗口。开启该设置才会保留输出（Windows `pause`、Linux 终端 hold），直到你手动关闭。若在任务报告完成前关闭窗口，任务会被记为失败（完成标记永远不会到达）。
- **一次性任务执行期间主窗口会显示进度。** 顶部栏下方全宽忙碌条显示「正在执行：{任务名}（已用时间 {已用时间}）」，窗口标题追加「（执行中）」，任务结束自动隐藏；该提示只覆盖一次性任务（构建、安装、脚本、子模块更新，含安装/部署/同步等没有外部命令窗口的进程内任务），常驻服务型任务（后端服务、调试会话、`flutter run`）仍由顶部徽章与状态列显示运行状态。
- **没有程序内终端。** 交互在原生命令窗口中进行（`flutter run` 时直接在该窗口按 `r`/`R`/`q`）。程序不模拟终端、不把窗口输出采集到内置控制台，也不提供 PTY 特性（原始按键、终端尺寸变化等）。
- **旧辅助脚本不再需要。** 程序原生实现了 `build_all`、`build_web`、`sync_assets`、`submodule_update` 与 `run` 流程，且不再提供脚本页；验收通过后目标仓库的 `bat`/`sh` 脚本可以删除（清单见[旧辅助脚本](#旧辅助脚本)）。程序不提供任意脚本执行入口。
- **不修改被跟踪文件。** GUI 从不写 `build.ini`、`build.ini` 覆盖文件、`.gitignore`、`.gitmodules` 或源码；构建参数保存在 GUI 自己的 `options.json` 中。
- **安装不拒绝被跟踪的目标。** 安装动作只执行 `git check-ignore` 检查并给出警告，不会拒绝已被 Git 跟踪的文件，也绝不修改 `.gitignore`（建议行需你手动添加）。
- **不执行 Git 写操作。** GUI 从不运行 `git add`、`git commit`、`git push`、`git tag`；子模块更新是它唯一会启动的 Git 命令，且只在确认后移动指针。
- **不提权、不装服务。** 不请求管理员/root 权限，不安装服务，不写系统目录。
- **敏感数据保持脱敏。** 代理 URL、匹配 pass/secret/token/key 等的环境变量在界面与日志中显示为掩码；GUI 从不读取目标仓库的 `conf/config.yaml`、`config.key`、`*.pem`。
- **同一时刻只跑一个构建。** 构建请求全局串行，第二个构建请求会被明确拒绝并提示；服务按类型单实例。
- **一键启动失败即中止。** 快速构建失败时不会启动后端或前端；后端启动失败时不会启动前端。一键停止的顺序相反：先停前端、再停后端。
- **停止宽限固定为 5 秒。** 停止后端进程或任务时最多等待 5 秒优雅退出，随后强制结束进程树；`StopGraceSeconds` 设置项为保留字段，v2 未接线。
- **开发者日志固定为中文。** 任务/步骤标题与任务管理器生成的系统行属于固定的中文开发者日志，v2 不随界面语言切换。
- **v2 目标平台为 Windows x64 与 Linux x64。** 不构建、不测试、不承诺 macOS 与其他平台。

### 旧辅助脚本

验收通过后，下面这些脚本可以删除；删除前仍建议留一份备份或分支：

| 脚本 | 由什么替代 |
| --- | --- |
| `build_all.bat` / `build_all.sh` | 主页一键启动，或后端与前端构建 |
| `build_web.bat` / `build_web.sh` | 前端 Web 构建与 Web 部署 |
| `build.bat` | 后端快速构建加前端构建 |
| `run.bat` | 后端运行与前端调试 |
| `submodule_update.bat` / `submodule_update.sh`（根目录） | 维护页 |
| `frontend/build_all.bat` / `.sh` | 前端多平台构建 |
| `frontend/run.bat` | 前端调试 |
| `frontend/submodule_update.bat` / `.sh` | 维护页 |
| `sync_assets.bat` / `sync_assets.sh` | 共享资源同步 |
| `frontend/script/build_*.bat` / `.sh` | 前端各平台构建与图标生成 |

这些必须保留：

| 文件或目录 | 原因 |
| --- | --- |
| `go-build-all/`（子模块） | 发布构建要调用它 |
| `frontend/flutter-build-all/`（子模块） | 前端构建要调用它 |
| `build.ini`、`frontend/build.ini` | 参数来源；程序从不写回 |
| `.gitmodules`、Go 与 Flutter 源码 | 构建输入 |
| `frontend/pkg-web.bat` | 打包工具，程序不替代 |

## 许可证

GF Build All 以 [Mulan PSL v2](LICENSE)（木兰宽松许可证第 2 版）授权。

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

## 致谢

- [Fyne](https://fyne.io/) v2 —— 本程序使用的 GUI 工具包。
- [Go](https://go.dev/) 与 Go 标准库 —— 语言、工具链与进程执行。
- [golang.org/x/text](https://pkg.go.dev/golang.org/x/text) —— 文本编码支持。
- [go-build-all](https://github.com/kagurazakayashi/go-build-all) 与 [flutter-build-all](https://github.com/kagurazakayashi/flutter-build-all) —— 本 GUI 驱动的构建引擎。

## 另见

- [GitHub 仓库](https://github.com/kagurazakayashi/gf-build-all) —— 源代码、问题反馈与发布。

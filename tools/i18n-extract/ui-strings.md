# GF Build All 界面文案清单（zh-Hans 源稿）

> 状态：v2 冻结（2026-12-02，键数 663；2026-12-09 调整 tags 提示键后 663、新增 build.trimpath 后 664；2026-12-11 新增忙碌提示 4 键，共 668）

## 1. 使用规则

本文件是四语翻译的唯一简体中文源稿。目标语言为 `zh-Hans`（默认）、`zh-Hant`、`en`、`ja`。键名一旦进入实现不得因页面移动而改名；需要新含义时新增键，不复用旧键改变语义。

- 表格结构：`key | zh-Hans 原文 | 使用位置/备注`。
- 动态值使用命名占位符，例如 `{projectName}`、`{count}`。翻译可以调整占位符在句子中的顺序，但必须保留名称与花括号，不得改用 `%s`、`{}` 或位置参数。
- 同一含义复用同一键。通用按钮使用 `action.*`，构建公共字段使用 `build.*`，状态使用 `status.*`，校验使用 `validation.*`。
- 页面标题与导航标签复用同一键；例如后端页标题与左侧“后端”都使用 `nav.backend`。
- 不把多个句子拼接为一个界面句子。需要“任务名 + 状态”时优先两个并列控件；确实需要完整句子才使用本文提供的动态整句键。
- `stdout`、`stderr`、Go、Dart、Flutter、Git、CGO、analyze、l10n、go-build-all、flutter-build-all、Fyne、bat、sh、ps1 等技术名称按产品术语保留；翻译人员可为 CJK 语言保留英文，不必音译。
- 语言下拉项固定显示语言本名，四种语言资源中都使用相同文本，不随当前界面语言翻译。
- 键帽组合（如 `Ctrl+O`）是技术常量，不翻译；快捷键描述使用 `shortcuts.description.*`。
- 第三方工具与脚本的原始输出不进入翻译表，也不翻译。`{error}`、`{reason}` 等底层错误原文可以保留原语言，但外层用户提示必须翻译。
- 路径、命令、URL、版本号、PID、退出码、设备 ID 不翻译，不擅自加引号或改变大小写。
- 中文正文使用全角标点；按钮、标签和徽章末尾一般不加句号。完整提示句与错误说明使用句号。
- 省略号统一使用 `…`，加载中的省略号不表示需要动画。
- 若某语言需要复数规则，应保留 `{count}` 并由本地化框架选择适当形式；英文等语言不得把固定“s”写进所有数量句。
- 翻译后按 `docs/ui-design.md` 的文本扩展规则验收，不为了缩短译文而改成含义不同的词。

### 1.1 占位符约定

| 占位符 | 类型/示例 | 规则 |
| --- | --- | --- |
| `{projectName}` | 字符串，`backend` | 项目显示名，不是必须完整路径。 |
| `{path}`、`{source}`、`{target}` | 路径字符串 | 保留平台原始路径分隔符；显示可省略，详情/复制需完整。 |
| `{name}` | 通用名称 | 具体含义见各键备注。 |
| `{task}`、`{taskName}`、`{processName}` | 任务或进程显示名 | 任务可包含多个子进程，进程是单个 OS 子进程。 |
| `{count}`、`{shown}`、`{total}`、`{limit}` | 非负整数 | 使用当前语言的数字格式；不得加固定复数后缀。 |
| `{current}` | 正整数 | 当前匹配序号。 |
| `{status}`、`{shortStatus}` | 已本地化状态文本 | 必须先查 `status.*`，不要塞入英文内部枚举。 |
| `{platform}`、`{target}` | 平台或构建目标 | 如 `Web`、`windows/amd64`；目标矩阵原文可由构建器提供。 |
| `{tool}` | 工具显示名 | 来自 `tool.*`。 |
| `{version}`、`{buildTime}`、`{time}`、`{date}` | 版本或日期时间 | 关于页按当前语言格式化；日志时间戳仍为 24 小时制。 |
| `{duration}` | 已格式化时长 | 不在翻译模板里自行计算秒数。 |
| `{pid}`、`{code}` | 整数 | PID 与进程退出码。 |
| `{command}` | 字符串 | 命令详情；敏感参数必须脱敏后再填入。 |
| `{reason}`、`{error}` | 字符串 | 可读原因或底层错误；不能把堆栈直接放进短通知。 |
| `{os}`、`{arch}` | 字符串 | 操作系统与架构标识。 |
| `{theme}` | 已本地化主题名称 | 来自 `theme.*`。 |
| `{min}`、`{max}` | 整数 | 合法范围边界。 |
| `{id}` | 稳定标识字符串 | 设备或进程内部标识，不翻译。 |
| `{timestamp}` | 文件安全时间戳 | 用于默认日志文件名，不能含路径非法字符。 |
| `{items}` | 已本地化列表 | 用当前语言的列表分隔方式连接缺失项。 |
| `{foreground}`、`{background}` | 文件路径 | 图标前景/背景源文件路径。 |
| `{url}` | 本地 URL | 配置向导地址；不得改写成其他主机。 |
| `{commit}` | 字符串 | 构建注入的 Git commit；未注入时显示未知。 |

## 2. 应用、导航与通用动作

### 2.1 应用与一级导航

| key | zh-Hans 原文 | 使用位置/备注 |
| --- | --- | --- |
| `app.name` | GF Build All | 应用显示名，不翻译；仓库/可执行文件标识仍可为 gf-build-all。 |
| `app.description` | 跨平台项目构建与运行控制工具。 | 关于页、空项目辅助说明可复用。 |
| `app.windowTitle.withProject` | {projectName} - GF Build All | 窗口标题；连字符两侧保留空格。 |
| `app.windowTitle.noProject` | GF Build All | 未选择项目时的窗口标题。 |
| `app.windowTitle.busy` | {title}（执行中） | 有任务进行时的窗口标题后缀；{title} 为原窗口标题。 |
| `nav.overview` | 操作面板 | 一级导航与操作面板页标题。 |
| `nav.backend` | 后端 | 一级导航与后端页标题。 |
| `nav.frontend` | 前端 | 一级导航与前端页标题。 |
| `nav.scripts` | 脚本 | 一级导航与脚本页标题。 |
| `nav.maintenance` | 维护 | 一级导航与维护页标题。 |
| `nav.console` | 控制台 | 一级导航与控制台页标题。 |
| `nav.settings` | 设置 | 一级导航与设置页标题。 |
| `nav.about` | 关于 | 一级导航与关于页标题。 |

### 2.2 通用动作

| key | zh-Hans 原文 | 使用位置/备注 |
| --- | --- | --- |
| `action.ok` | 确定 | 普通单按钮确认；危险操作必须使用具体动作键。 |
| `action.cancel` | 取消 | 对话框取消、放弃当前操作。 |
| `action.close` | 关闭 | 关闭对话框、详情或信息条。 |
| `action.back` | 返回 | 返回当前页面/应用，不暗含停止任务。 |
| `action.retry` | 重试 | 通用失败重试。 |
| `action.refresh` | 刷新 | 通用刷新；专门设备刷新用更具体键。 |
| `action.resetParameters` | 重置参数 | 后端/前端构建和运行表单。 |
| `action.copy` | 复制 | 通用复制按钮。 |
| `action.save` | 保存 | 通用保存；日志按钮使用 `console.saveLog`。 |
| `action.add` | 添加 | 通用添加；环境变量使用完整动作键。 |
| `action.remove` | 移除 | 从列表移除，不等于删除磁盘文件。 |
| `action.viewDetails` | 查看详情 | 错误/状态详情。 |
| `action.viewConsole` | 查看控制台 | 跳转到对应进程日志。 |
| `action.viewAll` | 查看全部 | 任务等摘要列表。 |
| `action.selectAll` | 全选 | 只选择当前可用目标。 |
| `action.selectNone` | 全不选 | 清除当前目标选择。 |
| `action.selectCurrentPlatform` | 选择当前平台 | 构建目标快捷选择。 |
| `action.clear` | 清空 | 通用清空；危险确认按钮用更具体键。 |
| `action.expand` | 展开 | 控制台/详情展开。 |
| `action.collapse` | 折叠 | 控制台/详情折叠。 |
| `action.browse` | 浏览 | 文件/目录选择。 |
| `action.open` | 打开 | 普通打开动作。 |
| `action.previous` | 上一条 | 通用前一项。 |
| `action.next` | 下一条 | 通用后一项。 |
| `action.dismiss` | 关闭通知 | 信息条可访问名称；视觉可只显示关闭图标。 |

### 2.3 通用状态

| key | zh-Hans 原文 | 使用位置/备注 |
| --- | --- | --- |
| `status.ready` | 就绪 | 无活动任务且状态正常。 |
| `status.notStarted` | 未开始 | 任务尚未执行。 |
| `status.detecting` | 检测中 | 项目/能力检测。 |
| `status.checking` | 检查中 | 通用检查。 |
| `status.preparing` | 准备中 | 任务已提交但进程尚未开始输出。 |
| `status.starting` | 启动中 | 后端/调试进程已创建但尚未进入运行态。 |
| `status.running` | 运行中 | 构建、脚本或进程活动状态。 |
| `status.stopping` | 停止中 | 已请求停止但尚未退出。 |
| `status.succeeded` | 成功 | 通用成功短状态。 |
| `status.failed` | 失败 | 通用失败短状态。 |
| `status.partialFailed` | 部分失败 | 多目标中至少一个失败且至少一个成功。 |
| `status.stopped` | 已停止 | 用户主动停止后的终态。 |
| `status.cancelled` | 已取消 | 尚未执行或执行中取消的终态。 |
| `status.skipped` | 已跳过 | 选项关闭、平台不可用或资源缺失导致的明确跳过。 |
| `status.dangerous` | 危险 | 危险脚本徽章。 |
| `status.available` | 可用 | 能力/目标可用。 |
| `status.unavailable` | 不可用 | 能力/目标不可用。 |
| `status.detected` | 已检测到 | 项目能力检测阳性。 |
| `status.notDetected` | 未检测到 | 项目能力检测阴性。 |
| `status.found` | 已找到 | 工具链/文件检测阳性。 |
| `status.notFound` | 未找到 | 工具链/文件检测阴性。 |
| `status.warning` | 警告 | 通用警告短状态。 |
| `status.unknown` | 未知 | 无法确定的状态/版本。 |
| `status.disabled` | 已禁用 | 被配置或环境禁用。 |
| `status.waitingOutput` | 等待输出 | 进程活动但尚无日志。 |
| `status.lastResult` | 上次：{status} | 操作卡片最近状态。 |
| `status.lastResultWithTime` | 上次：{status} {time} | 操作卡片最近状态与时间。 |
| `status.runningCount` | {count} 项运行中 | 顶部聚合徽章。 |
| `status.failedCount` | {count} 项失败 | 顶部聚合错误摘要。 |
| `status.elapsed` | 已运行 {duration} | 进程耗时。 |
| `status.finishedWithDuration` | 已完成，用时 {duration} | 任务成功终态。 |
| `status.pid` | PID {pid} | 运行进程信息。 |
| `status.exitCode` | 退出码 {code} | 退出信息；PID 等标识不翻译。 |

### 2.4 全局忙碌提示

| key | zh-Hans 原文 | 使用位置/备注 |
| --- | --- | --- |
| `busy.waiting` | 正在执行：{task}（已用时间 {elapsed}） | 单任务进行时的全局忙碌条。 |
| `busy.waitingMultiple` | 正在执行：{task} 等 {count} 个任务（已用时间 {elapsed}） | 多任务并行时的全局忙碌条。 |
| `busy.preparing` | 正在准备… | 已提交构建但尚无执行中任务。 |

## 3. 项目选择、检测与操作面板

### 3.1 项目

| key | zh-Hans 原文 | 使用位置/备注 |
| --- | --- | --- |
| `project.open` | 选择项目 | 顶部栏、空状态、快捷键共用。 |
| `project.openDirectory` | 打开目录 | 项目目录选择按钮。 |
| `project.recent` | 最近项目 | 最近项目下拉/标题。 |
| `project.current` | 当前项目 | 当前项目标签。 |
| `project.none` | 未选择项目 | 顶部栏与详情占位。 |
| `project.name` | 项目名称 | 最近项目列。 |
| `project.path` | 项目路径 | 项目详情标签。 |
| `project.lastOpened` | 最后打开时间 | 最近项目列。 |
| `project.removeRecent` | 从最近项目中移除 | 不删除磁盘目录。 |
| `project.empty.title` | 开始使用 | 首次启动/无项目标题。 |
| `project.empty.description` | 选择一个包含后端、前端或构建脚本的仓库。 | 空项目正文。 |
| `project.empty.supported` | 可自动检测后端、前端、go-build-all、flutter-build-all 与仓库脚本。 | 空项目能力说明。 |
| `project.detecting` | 正在检测项目… | 检测进度文字。 |
| `project.detectSucceeded` | 项目检测完成。 | 非阻塞成功通知。 |
| `project.detectFailed` | 项目检测失败。 | 摘要；底层原因在详情显示。 |
| `project.missingItems` | 未找到：{items} | `{items}` 为已本地化的缺失项列表，如 go.mod、pubspec.yaml、build.ini 或构建脚本。 |
| `project.redetect` | 重新检测 | 操作面板与能力卡片。 |
| `project.detectedAt` | 检测时间：{time} | 操作面板检测信息。 |
| `project.pathUnavailable` | 项目路径不可用 | 最近项目/当前项目状态。 |
| `project.required` | 请先选择项目。 | 依赖项目操作被触发时。 |
| `project.noRecent` | 暂无最近项目 | 最近项目空状态。 |
| `project.removeRecentConfirm.title` | 移除最近项目？ | 确认对话框标题。 |
| `project.removeRecentConfirm.message` | 只会从最近项目列表移除“{projectName}”，不会删除磁盘文件。 | 明确非破坏性。 |
| `project.removeRecentConfirm.confirm` | 移除记录 | 确认按钮，区别于删除文件。 |
| `project.switch.title` | 切换项目？ | 有活动任务时的切换确认。 |
| `project.switch.message` | 当前项目 {projectName} 仍有 {count} 项任务运行。切换前需要处理这些任务。 | 项目任务归属说明。 |
| `project.switch.stay` | 返回当前项目 | 安全默认操作。 |
| `project.switch.stopAndSwitch` | 停止任务并切换 | 仅业务选择停止策略时显示。 |
| `project.switch.keepAndSwitch` | 保持任务并切换 | 仅业务支持跨项目任务继续时显示。 |
| `project.switch.stopFailed` | 无法停止当前项目任务，项目未切换。 | 切换失败通知。 |
| `project.capability.goBuildAll` | go-build-all | 技术名称，不翻译；后端能力名称复用 `nav.backend`。 |
| `project.capability.flutterBuildAll` | flutter-build-all | 技术名称，不翻译；前端能力名称复用 `nav.frontend`，脚本能力复用 `nav.scripts`。 |

### 3.2 操作面板

| key | zh-Hans 原文 | 使用位置/备注 |
| --- | --- | --- |
| `overview.subtitle` | 集中查看项目能力、最近结果与当前任务。 | 页标题下说明。 |
| `overview.backend.summary` | Go / go-build-all | 后端能力卡片摘要。 |
| `overview.frontend.summary` | Flutter / flutter-build-all | 前端能力卡片摘要。 |
| `overview.scriptCount` | {count} 个脚本 | 脚本卡片计数。 |
| `overview.recentScript` | 最近：{name} | `{name}` 为脚本名。 |
| `overview.openBackend` | 进入后端 | 后端卡片次操作。 |
| `overview.openFrontend` | 进入前端 | 前端卡片次操作。 |
| `overview.viewScripts` | 查看脚本 | 脚本卡片主操作。 |
| `overview.currentTasks` | 当前任务 | 任务摘要分组标题。 |
| `overview.noTasks` | 暂无任务 | 当前任务空状态。 |
| `overview.taskDuration` | {taskName} · {duration} | 当前任务行摘要。 |
| `overview.capabilityMissing` | 未检测到所需组件：{name}。 | 能力卡片不可用原因。 |
| `overview.capabilityCheckFailed` | 无法检测此能力：{reason} | 卡片内联错误摘要。 |
| `overview.quick.title` | 快捷控制 | 操作面板「快捷控制」分组标题。 |
| `overview.quick.backend` | 后端服务 | 快捷控制中的后端服务行标题。 |
| `overview.quick.frontend` | 前端调试 | 快捷控制中的前端调试行标题。 |
| `overview.quick.start` | 开始 | 快捷控制行内启动按钮。 |
| `overview.quick.stop` | 停止 | 快捷控制行内停止按钮。 |
| `overview.quick.startAll` | 一键启动前后端 | 同时启动后端服务与前端调试。 |
| `overview.quick.stopAll` | 一键停止前后端 | 同时停止后端服务与前端调试。 |
| `overview.quick.device` | 调试设备 | 快捷控制中的调试设备字段。 |
| `overview.quick.deviceNative` | 当前系统桌面 | 设备选项：原生桌面（外部窗口模式）。 |
| `overview.quick.externalHint` | 运行输出将显示在各自弹出的命令窗口。 | 运行输出改到外部命令窗口的提示。 |
| `overview.quick.buildHint` | 构建输出将显示在新弹出的命令窗口。 | 快速构建输出改到外部命令窗口的提示。 |
| `overview.quick.stepBuild` | 正在快速构建后端… | 一键启动第一步状态。 |
| `overview.quick.stepStartBackend` | 正在启动后端… | 一键启动后端步骤状态。 |
| `overview.quick.stepStartFrontend` | 正在启动前端… | 一键启动前端步骤状态。 |
| `overview.quick.notBuilt` | 后端尚未构建，请先快速构建或使用一键启动。 | 启动后端前缺少产物的校验提示。 |

## 4. 公共构建字段与结果

| key | zh-Hans 原文 | 使用位置/备注 |
| --- | --- | --- |
| `build.config` | 构建配置 | 构建配置分组。 |
| `build.advanced` | 高级 | 高级参数 Accordion。 |
| `build.parameterSource` | 参数来源 | 参数来源说明标签。 |
| `build.sourceIni` | 来自 build.ini | 参数来源值。 |
| `build.sourceCustom` | GUI 自定义 | 参数来源值；只写 GUI 自有配置。 |
| `build.noWriteBack` | 参数不会写回目标仓库的 build.ini。 | 参数区固定帮助。 |
| `build.outputName` | 输出名称 | 后端快速/发布构建的名称字段。 |
| `build.debugOptimization` | 调试优化 | 快速构建 Check，默认开。 |
| `build.debugOptimization.help` | 使用 -gcflags=all=-N -l，保留调试信息并关闭优化。 | 快速构建帮助。 |
| `build.currentHostOnly` | 快速构建仅使用当前主机平台。 | 快速构建目标说明。 |
| `build.parameters` | 构建参数 | 构建参数分组。 |
| `build.options` | 构建选项 | 前端等构建选项分组。 |
| `build.start` | 开始构建 | 后端快速、前端构建主按钮。 |
| `build.targetPlatform` | 目标平台 | 目标平台字段/分组。 |
| `build.currentPlatform` | 当前平台 | 当前主机平台显示与选择。 |
| `build.version` | 版本 | 构建版本字段。 |
| `build.version.placeholder` | 例如 1.0.0 | 版本输入占位示例。 |
| `build.tags` | 构建 tags | Go 构建 tags 字段。 |
| `build.tags.placeholder` | 例如 tag1,tag2 | 仅为示例，不替代标签。 |
| `build.tags.help` | 多个 tag 使用英文逗号分隔，并传递给构建器。 | tags 帮助文本。 |
| `build.jobs` | 并行任务数（jobs） | jobs 字段标签。 |
| `build.jobs.placeholder` | 0 | 数值占位；实际默认值由构建器提供。 |
| `build.jobs.help` | 0 表示自动；实际合法范围由构建器决定。 | jobs 帮助文本。 |
| `build.analyze` | 启用 analyze | analyze 参数。 |
| `build.l10n` | 启用 l10n | l10n 参数。 |
| `build.cgo` | 启用 CGO | cgo 参数。 |
| `build.trimpath` | Trimpath（-trimpath） | trimpath 参数（去除构建路径）。 |
| `build.extraArgs` | 额外参数 | 前端等额外构建/调试参数。 |
| `build.extraArgs.placeholder` | 可选参数 | 额外参数占位。 |
| `build.selectedTargets` | 已选 {count} 个平台 | 多选平台计数。 |
| `build.targetRequired` | 请至少选择一个目标平台。 | 后端发布/前端构建共用校验。 |
| `build.noTargets` | 没有可用的构建目标。 | 目标空状态。 |
| `build.targetUnavailable` | {target} 不可用：{reason} | 禁用目标原因。 |
| `build.currentTarget` | 当前目标：{target} | 多目标构建进度。 |
| `build.targetSkipped` | {target} 已跳过：{reason} | 不可用平台跳过记录，不计失败。 |
| `build.stepProgress` | 步骤 {current}/{total}：{name} | 组合预设与维护步骤。 |
| `build.stepFailed` | 步骤“{name}”失败，后续步骤已停止。 | 组合任务失败摘要。 |
| `build.globalBusy` | 构建任务“{task}”正在运行，请等待完成后再启动另一个构建。 | 全局单构建锁提示。 |
| `build.results` | 构建结果 | 每目标结果分组。 |
| `build.targetResult` | {target}：{status} | 每目标状态行。 |
| `build.started` | 已开始构建 {target}。 | 单目标开始通知。 |
| `build.running` | 正在构建 {target}。 | 单目标进行状态。 |
| `build.succeeded` | {target} 构建成功。 | 单目标成功通知。 |
| `build.failed` | {target} 构建失败。 | 单目标失败摘要。 |
| `build.partialFailed` | 部分目标构建失败。 | 多目标整体部分失败。 |
| `build.cancelled` | 构建已取消。 | 构建取消通知。 |
| `build.snapshotLocked` | 任务运行期间使用启动时的配置快照。 | 锁定字段帮助文本。 |
| `build.noArtifacts` | 未找到可用的构建产物。 | 后端运行产物列表空状态。 |
| `build.artifacts` | 构建产物 | 产物列表/详情标题。 |
| `build.resetConfirm.title` | 重置参数？ | 表单已有修改时可选确认。 |
| `build.resetConfirm.message` | 将恢复此页面的默认参数，不会停止正在运行的任务。 | 重置确认说明。 |

## 5. 后端

| key | zh-Hans 原文 | 使用位置/备注 |
| --- | --- | --- |
| `backend.quick.tab` | 快速构建 | 后端子标签；操作面板快捷入口复用。 |
| `backend.release.tab` | 发布构建 | 后端子标签。 |
| `backend.run.tab` | 运行 | 后端子标签。 |
| `backend.quick.description` | 为当前主机平台执行 Debug 构建。 | 快速构建说明。 |
| `backend.quick.buildAndRestart` | 快速构建并重启 | 组合预设：构建成功后重启后端。 |
| `backend.quick.buildWebAndRestart` | 快速构建 + 前端 Web 并重启 | 组合预设：构建后端与前端 Web，成功后部署并重启。 |
| `backend.quick.outputPath` | 产物路径：{path} | 快速构建输出说明。 |
| `backend.release.description` | 使用 go-build-all 构建一个或多个发布目标。 | 发布构建说明。 |
| `backend.release.clearWarning` | go-build-all 将删除并重建 {path}。 | 发布参数旁持续可见的警告。 |
| `backend.release.clearConfirm.title` | 清空 bin 并构建？ | 每次发布构建前的确认标题。 |
| `backend.release.clearConfirm.message` | 此操作会删除 {path} 中的现有构建产物，然后重新创建。 | 危险确认正文。 |
| `backend.release.clearConfirm.confirm` | 清空 bin 并构建 | 危险确认按钮。 |
| `backend.release.tagsNative` | tags 会通过 --tags 参数传给 go-build-all，发布产物将包含这些构建标签。 | 发布 tags 输入框下的说明。 |
| `backend.release.platforms` | 发布平台 | 发布平台分组。 |
| `backend.release.parameters` | 发布参数 | 发布参数分组。 |
| `backend.release.start` | 开始发布构建 | 发布构建主按钮。 |
| `backend.release.started` | 发布构建已开始。 | 非阻塞通知。 |
| `backend.release.succeeded` | 发布构建成功。 | 非阻塞通知。 |
| `backend.release.failed` | 发布构建失败。 | 非阻塞错误摘要。 |
| `backend.run.config` | 启动配置 | 后端运行分组。 |
| `backend.run.executable` | 可执行文件 | 运行产物字段。 |
| `backend.run.executable.placeholder` | 选择构建产物 | 可执行文件 Select 占位。 |
| `backend.run.args` | 启动参数 | 后端参数字段。 |
| `backend.run.args.placeholder` | 例如 --config config.yaml | 参数示例，不替代标签。 |
| `backend.run.args.help` | 参数将按应用的命令行规则拆分并传给后端程序。 | 参数帮助；实际规则需实现一致。 |
| `backend.run.workingDirectory` | 工作目录 | 工作目录字段。 |
| `backend.run.defaultWorkingDirectory` | 项目 build 目录 | 默认工作目录显示，实际为 <repo>/build。 |
| `backend.run.stopGracePeriod` | 停止宽限时长 | 数值字段，默认 5 秒。 |
| `backend.run.stopGracePeriod.unit` | 秒 | 停止宽限时长单位。 |
| `backend.run.startedAt` | 启动时间 {time} | 运行进程信息。 |
| `backend.run.sensitiveValueHidden` | 敏感值已脱敏 | 环境变量与日志的掩码说明。 |
| `backend.run.env.title` | 环境变量 | 环境变量分组。 |
| `backend.run.env.name` | 名称 | 环境变量名称列。 |
| `backend.run.env.value` | 值 | 环境变量值列。 |
| `backend.run.env.actions` | 操作 | 环境变量操作列。 |
| `backend.run.env.add` | 添加环境变量 | 添加行按钮。 |
| `backend.run.env.name.placeholder` | 例如 PORT | 环境变量名示例。 |
| `backend.run.env.value.placeholder` | 例如 8080 | 环境变量值示例。 |
| `backend.run.env.empty` | 尚未添加环境变量。 | 环境变量空状态。 |
| `backend.run.start` | 启动后端 | 启动按钮。 |
| `backend.run.stop` | 停止后端 | 停止按钮与停止确认按钮。 |
| `backend.run.forceStop` | 强制停止 | 独立危险操作，强制结束进程树。 |
| `backend.run.forceStopConfirm.title` | 强制停止后端？ | 强制停止确认标题。 |
| `backend.run.forceStopConfirm.message` | 将立即结束后端及其子进程，未保存的数据可能丢失。 | 强制停止确认正文。 |
| `backend.run.restart` | 重启后端 | 重启按钮。 |
| `backend.run.running` | 后端正在运行 | 页内状态说明。 |
| `backend.run.notRunning` | 后端未运行 | 页内状态说明。 |
| `backend.run.externalHint` | 后端运行输出显示在新打开的命令窗口。 | 运行输出改到外部命令窗口的提示。 |
| `backend.run.startSucceeded` | 后端已启动。 | 成功通知。 |
| `backend.run.stopSucceeded` | 后端已停止。 | 成功通知。 |
| `backend.run.restartSucceeded` | 后端已重启。 | 成功通知。 |
| `backend.run.startFailed` | 后端启动失败。 | 错误摘要。 |
| `backend.run.stopFailed` | 后端停止失败。 | 错误摘要。 |
| `backend.run.restartFailed` | 后端重启失败。 | 错误摘要。 |
| `backend.run.processExited` | 后端进程已退出，退出码 {code}。 | 日志/页内终态。 |
| `backend.run.stopConfirm.title` | 停止后端？ | 停止确认标题；按产品风险策略显示。 |
| `backend.run.stopConfirm.message` | 将停止当前后端进程，未保存的服务状态可能丢失。 | 停止确认正文。 |
| `backend.run.stopTimeout` | 停止后端超时，请检查进程状态。 | 停止超时错误。 |
| `backend.run.alreadyRunning` | 后端已在运行，不能启动第二个实例。 | 防重入提示。 |
| `backend.run.singleInstanceLock` | 后端可能因单实例写锁而退出，请检查是否已有实例运行。 | 单实例锁错误提示。 |
| `backend.run.buildRunningWarning` | 构建任务正在运行，启动后端可能使用未完成或旧版产物。 | 构建期间启动的风险提示。 |
| `backend.run.configWizard.title` | 等待首次配置 | 仅识别配置 URL 后显示。 |
| `backend.run.configWizard.message` | 后端正在等待首次配置，进程仍在运行。 | 配置向导说明。 |
| `backend.run.configWizard.open` | 打开配置向导 | 打开识别到的本地 URL。 |
| `backend.run.configWizard.url` | 配置地址：{url} | 完整本地 URL，可选中复制。 |
| `backend.run.executableRequired` | 请选择可执行文件。 | 启动校验。 |
| `backend.run.workingDirectoryRequired` | 请输入工作目录。 | 启动校验。 |

## 6. 前端

| key | zh-Hans 原文 | 使用位置/备注 |
| --- | --- | --- |
| `frontend.build.tab` | 构建 | 前端子标签。 |
| `frontend.debug.tab` | 调试 | 前端子标签。 |
| `frontend.build.description` | 使用 flutter-build-all 构建所选前端目标。 | 构建子页说明。 |
| `frontend.build.buildWeb` | 构建 Web | 固定 Web 单目标预设。 |
| `frontend.build.buildSelected` | 构建所选平台 | 使用当前勾选目标。 |
| `frontend.build.buildAll` | 全平台构建 | 选择当前主机全部可用目标。 |
| `frontend.build.iconOption` | 构建时生成图标 | icon 开关，默认与脚本一致。 |
| `frontend.build.webBaseHref` | Web base href | Web 基础路径字段。 |
| `frontend.build.webBaseHref.placeholder` | / | 默认值示例。 |
| `frontend.build.webEmbedFonts` | 嵌入 Web 字体 | web-embed-fonts 开关。 |
| `frontend.build.proxy` | Web 代理（proxy） | 敏感代理字段。 |
| `frontend.build.proxyMasked` | 已设置（值已脱敏） | 不显示原代理值。 |
| `frontend.build.proxyHelp` | 代理值会脱敏，不会写入日志。 | 代理字段帮助。 |
| `frontend.assets.sync` | 同步共享资源 | 独立同步按钮。 |
| `frontend.assets.syncBeforeBuild` | 构建前同步共享资源 | 自动步骤 Check。 |
| `frontend.assets.source` | 共享资源源文件 | 源文件字段。 |
| `frontend.assets.sourceValue` | file/unit.json | 固定技术路径，不翻译。 |
| `frontend.assets.syncStarted` | 正在同步共享资源。 | 同步状态。 |
| `frontend.assets.syncSucceeded` | 共享资源同步完成。 | 成功通知。 |
| `frontend.assets.syncFailed` | 共享资源同步失败。 | 错误摘要。 |
| `frontend.assets.sourceMissing` | 源文件不存在，已跳过共享资源同步：{path} | 跳过不计失败。 |
| `frontend.assets.targetMissing` | 目标目录不存在，已跳过：{path} | 每个目标的跳过记录。 |
| `frontend.assets.targetSynced` | 已同步：{path} | 每个目标的成功记录。 |
| `frontend.icon.generate` | 生成图标 | 独立图标生成按钮。 |
| `frontend.icon.foreground` | 前景图标 | 自动探测结果字段。 |
| `frontend.icon.background` | 背景图标 | 自动探测结果字段。 |
| `frontend.icon.files` | 将使用前景 {foreground}、背景 {background}。 | 执行前列出实际命中文件。 |
| `frontend.icon.started` | 正在生成图标。 | 图标任务状态。 |
| `frontend.icon.succeeded` | 图标生成完成。 | 成功通知。 |
| `frontend.icon.failed` | 图标生成失败。 | 错误摘要。 |
| `frontend.icon.sourceMissing` | 未找到图标源文件。 | 执行前校验。 |
| `frontend.build.deployWeb` | 构建后部署 Web | Web 部署 Check。 |
| `frontend.build.deployTarget` | 部署目标 | 部署路径字段。 |
| `frontend.build.deployTargetValue` | internal/server/web_dist | 技术路径默认值，不翻译。 |
| `frontend.build.deployHelp` | 将 Web 构建产物部署到后端静态资源目录。 | 部署帮助。 |
| `frontend.build.deployWebOnly` | 仅选择 Web 目标时可部署。 | 部署禁用原因。 |
| `frontend.deploy.confirm.title` | 覆盖 Web 部署文件？ | 部署覆盖确认标题。 |
| `frontend.deploy.confirm.message` | 将用 {source} 的内容整体替换 {target}，旧文件将被删除，部署后源产物目录将被移除。 | 危险确认正文，明确替换与移动语义。 |
| `frontend.deploy.confirm.cleanMessage` | 部署前将清理目标目录中的旧文件，此操作不可撤销。 | 仅实际会先清理时追加显示。 |
| `frontend.deploy.confirm.confirm` | 覆盖并部署 | 危险确认按钮。 |
| `frontend.deploy.started` | 正在部署 Web 构建产物。 | 部署进行状态。 |
| `frontend.deploy.succeeded` | Web 构建产物已部署到 {target}。 | 部署成功通知。 |
| `frontend.deploy.failed` | Web 部署失败。 | 部署失败摘要。 |
| `frontend.deploy.sourceMissing` | Web 构建产物不存在：{path} | 占位兜底前的警告，不作为失败。 |
| `frontend.deploy.placeholderCreated` | 未找到 Web 产物，已创建 embed_placeholder 占位文件。 | 占位兜底警告；Linux 同样采用。 |
| `frontend.debug.config` | 调试配置 | 调试配置分组。 |
| `frontend.debug.device` | 调试设备 | 设备字段。 |
| `frontend.debug.nativeDevice` | 当前系统桌面 | 设备选项：原生桌面（外部窗口模式）。 |
| `frontend.debug.device.placeholder` | 选择设备 | 设备 Select 占位。 |
| `frontend.debug.refreshDevices` | 刷新设备 | 设备检测按钮。 |
| `frontend.debug.refreshingDevices` | 正在刷新设备… | 设备检测状态。 |
| `frontend.debug.noDevices` | 未检测到设备 | 设备空状态标题。 |
| `frontend.debug.noDevicesHelp` | 连接或启动设备后刷新。 | 设备空状态帮助。 |
| `frontend.debug.deviceLabel` | {name} · {platform} · {id} | 设备 Select 项格式。 |
| `frontend.debug.start` | 开始调试 | 调试主按钮。 |
| `frontend.debug.stop` | 停止调试 | 停止调试按钮。 |
| `frontend.debug.started` | 调试已启动。 | 成功通知。 |
| `frontend.debug.stopped` | 调试已停止。 | 成功通知。 |
| `frontend.debug.startFailed` | 调试启动失败。 | 错误摘要。 |
| `frontend.debug.stopFailed` | 调试停止失败。 | 错误摘要。 |
| `frontend.debug.deviceRequired` | 请选择调试设备。 | 启动校验。 |
| `frontend.debug.deviceUnavailable` | 当前系统没有可用的原生桌面设备，请选择其它设备。 | 原生桌面设备不可用时的启动校验。 |
| `frontend.debug.processExited` | 调试进程已退出，退出码 {code}。 | 调试终态。 |
| `frontend.debug.externalHint` | 前端调试输出显示在新打开的命令窗口，可在该窗口按 r / R / q。 | 调试输出改到外部命令窗口的提示。 |
| `frontend.debug.devicesOutput` | flutter devices 输出 | 无设备时的详情入口。 |
| `frontend.debug.interaction` | 运行交互 | 调试输入区分组。 |
| `frontend.debug.interactionHelp` | 使用行式 stdin，不提供完整终端仿真。 | 输入区固定帮助。 |
| `frontend.debug.hotReload` | r 热重载 | 发送 r。 |
| `frontend.debug.hotRestart` | R 热重启 | 发送 R。 |
| `frontend.debug.quit` | q 退出 | 发送 q。 |
| `frontend.debug.stdinPlaceholder` | 输入一行发送到调试进程 | stdin Entry 占位。 |
| `frontend.debug.sendInput` | 发送 | 发送一行 stdin。 |
| `frontend.debug.inputSucceeded` | 已发送调试输入。 | 非阻塞反馈。 |
| `frontend.debug.inputFailed` | 调试输入发送失败。 | 错误摘要。 |
| `frontend.debug.interactionUnavailable` | 当前调试进程无法接收输入，请改用外部终端。 | stdin 实测不可用时的降级。 |
| `frontend.debug.outputReadOnly` | 控制台输出仍可查看，但交互已禁用。 | 外部终端降级补充说明。 |
| `platform.web` | Web | 前端目标名。 |
| `platform.windows` | Windows | 前端目标名。 |
| `platform.linux` | Linux | 前端目标名。 |
| `platform.android` | Android | 前端目标名。 |
| `platform.macos` | macOS | 前端目标名；当前目标主机禁用。 |
| `platform.ios` | iOS | 前端目标名；当前目标主机禁用。 |

## 7. 脚本

| key | zh-Hans 原文 | 使用位置/备注 |
| --- | --- | --- |
| `scripts.search.label` | 搜索脚本 | 搜索框可访问标签。 |
| `scripts.search.placeholder` | 搜索脚本名称或路径 | 搜索框占位。 |
| `scripts.type.label` | 类型 | 类型筛选与列表列名。 |
| `scripts.type.all` | 全部类型 | 类型筛选默认项。 |
| `scripts.type.bat` | BAT | bat 类型显示。 |
| `scripts.type.sh` | Shell | sh 类型显示；技术名可保留 Shell。 |
| `scripts.type.ps1` | PowerShell | ps1 类型显示。 |
| `scripts.count` | 已找到 {count} 个脚本 | 扫描/筛选计数。 |
| `scripts.rescan` | 重新扫描 | 扫描按钮。 |
| `scripts.scanning` | 正在扫描脚本… | 扫描状态。 |
| `scripts.empty.title` | 未找到脚本 | 项目内无脚本。 |
| `scripts.empty.description` | 项目中没有可运行的 bat、sh 或 ps1 脚本。 | 项目内无脚本说明。 |
| `scripts.noMatch.title` | 没有匹配的脚本 | 筛选无结果，区别于无脚本。 |
| `scripts.noMatch.description` | 请调整搜索词或类型筛选。 | 筛选无结果帮助。 |
| `scripts.scanFailed` | 脚本扫描失败。 | 扫描错误摘要。 |
| `scripts.column.name` | 名称 | 脚本列表列。 |
| `scripts.column.path` | 相对路径 | 脚本列表列。 |
| `scripts.column.status` | 状态 | 脚本列表列。 |
| `scripts.column.actions` | 操作 | 脚本列表列。 |
| `scripts.selected` | 已选择：{path} | 选中详情。 |
| `scripts.args` | 附加参数 | 脚本参数字段。 |
| `scripts.args.placeholder` | 可选参数 | 参数示例，不支持 shell 字符串拼接。 |
| `scripts.runnability` | 可运行性 | 当前平台可运行性字段。 |
| `scripts.runnable` | 当前平台可运行 | 可运行状态说明。 |
| `scripts.notRunnable` | 当前平台不可运行：{reason} | 灰显原因。 |
| `scripts.interpreterMissing` | 未找到脚本解释器：{name} | bash/powershell 等缺失原因。 |
| `scripts.commandPreview` | 将执行命令：{command} | 危险确认中显示完整命令并脱敏。 |
| `scripts.workingDirectory` | 工作目录：{path} | 危险确认中的实际目录。 |
| `scripts.noDescription` | 此脚本没有可用说明。 | 不虚构脚本用途。 |
| `scripts.run` | 运行脚本 | 行按钮、底部按钮、确认按钮。 |
| `scripts.stop` | 停止脚本 | 停止活动脚本。 |
| `scripts.running` | 脚本正在运行 | 页内状态。 |
| `scripts.runSucceeded` | 脚本执行成功。 | 成功通知。 |
| `scripts.runFailed` | 脚本执行失败。 | 错误摘要。 |
| `scripts.stopSucceeded` | 脚本已停止。 | 成功通知。 |
| `scripts.stopFailed` | 脚本停止失败。 | 错误摘要。 |
| `scripts.processExited` | 脚本已退出，退出码 {code}。 | 脚本终态。 |
| `scripts.confirm.title` | 运行脚本 {name}？ | 需要确认时的标题。 |
| `scripts.confirm.message` | 脚本可能对项目或系统做出更改，请确认来源可信后再运行。 | 普通脚本确认正文。 |
| `scripts.confirm.dangerTitle` | 运行危险脚本 {name}？ | 被规则标记为危险时。 |
| `scripts.confirm.dangerMessage` | 该脚本可能丢弃本地改动、删除文件或更改系统配置。路径：{path} | 危险脚本确认正文；下方同时显示完整命令和工作目录。 |
| `scripts.confirm.dangerConfirm` | 仍要运行 | 危险脚本最终确认按钮。 |
| `scripts.alreadyRunning` | 该脚本已在运行。 | 重复运行提示。 |
| `scripts.fileMissing` | 脚本文件不存在：{path} | 运行前校验。 |
| `scripts.unsupportedType` | 不支持的脚本类型：{name} | `{name}` 为扩展名或类型。 |

## 8. 控制台与日志

| key | zh-Hans 原文 | 使用位置/备注 |
| --- | --- | --- |
| `console.all` | 全部 | 聚合所有进程的标签。 |
| `console.processTab` | {processName} · {shortStatus} | 动态进程标签。 |
| `console.closeTab` | 关闭标签 | 已结束进程标签。 |
| `console.closeRunningDisabled` | 运行中的标签不能关闭 | 关闭禁用原因。 |
| `console.search.label` | 搜索日志 | 搜索框可访问标签。 |
| `console.search.placeholder` | 搜索输出 | 搜索框占位。 |
| `console.searchMode.label` | 搜索模式 | 高亮/过滤模式选择。 |
| `console.searchMode.highlight` | 高亮匹配 | 保留全部行并高亮、导航。 |
| `console.searchMode.filter` | 仅显示匹配行 | 过滤视图。 |
| `console.source.label` | 来源 | stdout/stderr/系统筛选。 |
| `console.source.all` | 全部来源 | 来源筛选默认项。 |
| `console.source.stdout` | stdout | 技术名称，不翻译。 |
| `console.source.stderr` | stderr | 技术名称，不翻译。 |
| `console.source.system` | 系统 | 应用生成的系统消息。 |
| `console.autoScroll` | 自动滚动 | 自动滚动 Check。 |
| `console.softWrap` | 软换行 | 日志软换行 Check。 |
| `console.copyLine` | 复制行 | List 备选日志行操作。 |
| `console.copySelection` | 复制选区 | 有文本选区时。 |
| `console.copyFiltered` | 复制过滤结果 | 无选区时复制可见过滤结果。 |
| `console.saveLog` | 保存日志 | 保存按钮与对话框标题。 |
| `console.saveLog.defaultFilename` | {processName}-{timestamp}.txt | 手动导出默认文件名；翻译不改变扩展名。 |
| `console.saveScope.single` | 保存当前进程的完整日志，不应用当前过滤。 | 保存说明。 |
| `console.saveScope.all` | 保存所有进程的完整日志，不应用当前过滤。 | 聚合视图保存说明。 |
| `console.saveScope.plainText` | 保存为不含 ANSI 控制码的 UTF-8 文本。 | 保存说明。 |
| `console.saveSucceeded` | 日志已保存到 {path}。 | 成功通知。 |
| `console.saveFailed` | 日志保存失败。 | 错误摘要。 |
| `console.clearView` | 清空视图 | 控制台工具按钮，不删除日志文件。 |
| `console.clearConfirm.title` | 清空当前视图？ | 清空确认标题。 |
| `console.clearConfirm.message` | 将清除“{name}”的当前内存显示，不会删除已落盘的日志文件。 | `{name}` 为进程或“全部”。 |
| `console.clearConfirm.confirm` | 清空视图 | 危险确认按钮。 |
| `console.clearSucceeded` | 控制台视图已清空。 | 成功通知。 |
| `console.clearFailed` | 日志清空失败。 | 错误摘要。 |
| `console.copySelectionSucceeded` | 已复制选区。 | 复制成功通知。 |
| `console.copyFilteredSucceeded` | 已复制当前过滤结果，共 {count} 行。 | 无选区复制通知。 |
| `console.copyAllSucceeded` | 已复制全部日志，共 {count} 行。 | 复制全部成功通知。 |
| `console.copyEmpty` | 没有可复制的日志。 | 复制前空状态提示。 |
| `console.copyFailed` | 日志复制失败。 | 复制错误摘要。 |
| `console.empty` | 暂无输出 | 无日志默认空状态。 |
| `console.filterNoMatch` | 没有匹配的日志 | 过滤无结果，区别于无日志。 |
| `console.filterNoMatchHelp` | 请调整搜索词或来源筛选。 | 过滤无结果帮助。 |
| `console.lineStats` | 已显示 {shown} / {total} 行 | 过滤统计。 |
| `console.limitNotice` | 每个任务最多保留 {limit} 行，达到上限后丢弃最旧行。 | 内存日志上限说明。 |
| `console.limitReached` | 日志已达到 {limit} 行上限，最旧行已丢弃。 | 达到上限提示。 |
| `console.discardedRows` | 已丢弃 {count} 行 | 需求要求的累计丢弃计数。 |
| `console.lineTruncated` | 此行过长，已截断。 | 单行截断标记。 |
| `console.autoScrollPaused` | 已暂停自动滚动，正在查看历史日志。 | 向上滚动后的状态。 |
| `console.autoScrollResumed` | 已恢复自动滚动。 | 回到底部后的状态。 |
| `console.backToLatest` | 回到最新 | 暂停跟随后的按钮。 |
| `console.findPrevious` | 上一个匹配 | 搜索导航。 |
| `console.findNext` | 下一个匹配 | 搜索导航。 |
| `console.matchStats` | 第 {current} / {total} 个匹配 | 搜索结果计数。 |
| `console.noActiveProcess` | 暂无进程输出 | 没有任何进程标签时。 |
| `console.selectProcess` | 请选择进程标签 | 有标签但未选择时。 |
| `console.filteredNotice` | 当前仅显示过滤结果，原始日志未删除。 | 过滤状态说明。 |
| `console.processStarted` | 进程已启动：{command} | 系统日志；命令需脱敏。 |
| `console.processExited` | 进程已退出，退出码 {code}。 | 通用系统日志。 |
| `console.processFailed` | 进程异常终止：{reason} | 通用系统日志。 |
| `console.outputReadFailed` | 读取进程输出失败：{error} | 日志采集错误。 |
| `console.ansiFallback` | 部分 ANSI 样式无法显示，文本内容已保留。 | ANSI 降级提示。 |
| `console.encodingFallback` | 输出包含无法解码的字符，已用替代字符显示。 | 编码降级提示。 |
| `console.encodingGB18030` | 部分输出已按 GB18030 解码。 | UTF-8 回退提示。 |
| `console.logFile` | 日志文件：{path} | 任务详情与失败摘要。 |
| `console.copyLogPath` | 复制日志路径 | 复制自动落盘文件路径。 |
| `console.copyLogPathSucceeded` | 日志路径已复制。 | 成功通知。 |
| `console.logWriteFailed` | 日志文件写入失败：{reason} | 自动落盘错误。 |
| `console.failureSummary` | 任务失败：{reason} | 控制台末尾红色错误摘要。 |
| `console.locate` | 定位到控制台 | 全局失败横幅操作。 |

## 9. 设置、主题与语言

| key | zh-Hans 原文 | 使用位置/备注 |
| --- | --- | --- |
| `settings.general` | 常规 | 设置分组。 |
| `settings.confirmOnExit` | 退出前确认 | 有活动任务时的退出确认偏好。 |
| `settings.keepTerminalWindow` | 任务完成后保留终端窗口（按任意键关闭） | 设置页常规卡复选框。 |
| `settings.keepTerminalWindow.help` | 关闭时任务结束即自动关闭窗口，不会留下等待按键的窗口。 | 设置页常规卡帮助提示。 |
| `settings.recentProjectLimit` | 最近项目数量上限（个） | 最近项目列表容量，默认 10。 |
| `settings.language` | 语言 | 顶部栏与设置字段。 |
| `settings.theme` | 主题 | 顶部栏与设置字段。 |
| `settings.console` | 控制台与日志 | 控制台与日志设置分组。 |
| `settings.logLimit` | 每任务内存日志上限 | 数值字段，默认 20000。 |
| `settings.logLimit.unit` | 行 | 数值单位。 |
| `settings.logLimit.help` | 达到上限后丢弃最旧行；过滤不影响原始日志计数。 | 字段帮助。 |
| `settings.logLimit.nextRun` | 新的日志上限将在下次启动任务后生效。 | 仅实现采用下次生效策略时显示。 |
| `settings.tabLimit` | 进程标签上限 | 控制台标签数量设置。 |
| `settings.tabLimit.help` | 自动移除时优先移除最早结束的标签，运行中的标签始终保留。 | 标签保留策略。 |
| `settings.logDirectory` | 日志目录 | 自动落盘与手动导出相关路径。 |
| `settings.logRetention` | 成功任务保留数量 | 成功任务日志保留数量。 |
| `settings.logRetention.unit` | 个 | 日志文件数量单位。 |
| `settings.keepFailedLogs` | 保留失败任务日志 | 默认开启。 |
| `settings.logRetention.help` | 失败任务默认保留，成功任务按保留数量清理。 | 保留策略帮助。 |
| `settings.defaultSoftWrap` | 默认软换行 | 控制台默认行为 Check。 |
| `settings.defaultAutoScroll` | 默认自动滚动 | 控制台默认行为 Check。 |
| `settings.saved` | 设置已保存。 | 成功通知。 |
| `settings.saveFailed` | 设置保存失败。 | 错误摘要。 |
| `settings.saveFailedMemory` | 设置保存失败；更改仅在本次运行中生效。 | 持久化失败但内存已改。 |
| `settings.saveFailedReverted` | 设置保存失败；已恢复之前的值。 | 持久化失败且回退。 |
| `settings.tools` | 工具链 | 工具链分组。 |
| `settings.tools.recheck` | 重新检测 | 工具链检测按钮。 |
| `settings.tools.checking` | 正在检测工具链… | 检测状态。 |
| `settings.tools.version` | 版本 | 工具详情标签。 |
| `settings.tools.path` | 路径 | 工具详情标签。 |
| `settings.tools.notFoundHelp` | 未在 PATH 中找到 {tool}，请安装后重新检测。 | 工具未找到帮助。 |
| `settings.tools.versionFailed` | 已找到 {tool}，但获取版本失败。 | 区分不存在与版本命令失败。 |
| `settings.tools.pathValue` | 路径：{path} | 工具详情值。 |
| `settings.tools.versionValue` | 版本：{version} | 工具详情值。 |
| `settings.tools.checkSucceeded` | 工具链检测完成。 | 检测完成通知。 |
| `settings.tools.checkFailed` | 工具链检测失败：{error} | 检测失败摘要。 |
| `settings.tools.timeout` | {tool} 检测超时。 | 单项检测超时，不阻塞其他工具。 |
| `settings.advanced` | 高级 | 设置高级 Accordion。 |
| `settings.childEnvironment` | 子进程环境 | 高级环境分组。 |
| `settings.extraPath` | 附加 PATH 目录 | 子进程 PATH 目录列表。 |
| `settings.extraPath.add` | 添加目录 | 附加 PATH 操作。 |
| `settings.extraEnv` | 附加环境变量 | 子进程键值列表。 |
| `settings.extraEnv.add` | 添加键值对 | 附加环境变量操作。 |
| `settings.childEnvironment.help` | 仅影响 GUI 启动的子进程，不修改系统环境变量。 | 高级环境固定说明。 |
| `settings.storage` | 存储位置 | 只读存储分组。 |
| `settings.storage.config` | 主配置文件 | config.json 实际路径标签。 |
| `settings.storage.options` | 项目参数文件 | options.json 实际路径标签。 |
| `settings.storage.portableMode` | 便携模式 | exe 同目录可写。 |
| `settings.storage.fallbackMode` | 已回退用户目录 | exe 同目录不可写后的模式。 |
| `settings.storage.fallbackReason` | 回退原因：{reason} | 只读回退说明。 |
| `settings.startup.configCorrupt` | 配置文件损坏，已备份为 {path}，并使用默认配置继续。 | 启动自检提示。 |
| `settings.startup.logDirectoryFallback` | 原日志目录不可写，已回退到 {path}。 | 启动自检提示。 |
| `settings.startup.previousProjectMissing` | 上次项目不存在，请重新选择项目。 | 启动自检提示。 |
| `settings.install` | 安装到项目 | 自身 exe 复制分组。 |
| `settings.install.description` | 将当前 GF Build All 可执行文件复制到所选项目。 | 安装说明。 |
| `settings.install.currentExecutable` | 当前程序 | 源文件字段。 |
| `settings.install.target` | 目标路径 | 目标文件字段；无项目时提示复用 `project.required`。 |
| `settings.install.action` | 复制到当前项目 | 安装按钮。 |
| `settings.install.alreadyInProject` | 当前程序已位于所选项目中。 | 无需复制状态。 |
| `settings.install.confirm.title` | 覆盖项目中的程序？ | 覆盖确认标题。 |
| `settings.install.confirm.message` | 将用 {source} 覆盖 {target}，现有文件将被替换。 | 覆盖确认正文。 |
| `settings.install.confirm.confirm` | 覆盖并复制 | 危险确认按钮。 |
| `settings.install.copying` | 正在复制程序… | 复制状态。 |
| `settings.install.succeeded` | 程序已复制到 {target}。 | 成功通知。 |
| `settings.install.failed` | 程序复制失败。 | 错误摘要。 |
| `settings.install.sameFile` | 源文件与目标文件相同，请选择其他目标路径。 | 源=目标错误，必须拒绝复制。 |
| `settings.install.pathUnknown` | 无法确定当前程序路径。 | 源路径检测失败。 |
| `settings.install.gitTracked` | 目标文件已被 Git 跟踪，不能安装到该路径。 | 安装前拒绝。 |
| `settings.install.gitNotIgnored` | 目标路径未被 Git 忽略，可能进入版本控制。 | 黄色警告，不自动修改 .gitignore。 |
| `settings.install.gitIgnoreSuggestion` | 请手动将以下建议行添加到 .gitignore： | 建议行下方提供可复制文本。 |
| `settings.install.copyIgnoreSuggestion` | 复制建议行 | 只复制建议，不写文件。 |
| `settings.install.targetRunning` | 目标程序正在运行，无法覆盖。 | 安装前拒绝。 |
| `settings.install.verifyFailed` | 复制完成，但文件大小或哈希校验失败。 | 复制后校验错误。 |
| `theme.light` | 浅色 | 主题选项。 |
| `theme.dark` | 深色 | 主题选项。 |
| `theme.system` | 跟随系统 | 主题选项。 |
| `theme.changed` | 主题已切换为“{theme}”。 | 主题切换通知。 |
| `language.changed` | 界面语言已切换。 | 语言切换通知。 |
| `language.zhHans` | 简体中文 | 固定语言本名。 |
| `language.zhHant` | 繁體中文 | 固定语言本名，源稿中也保留繁体。 |
| `language.en` | English | 固定语言本名。 |
| `language.ja` | 日本語 | 固定语言本名。 |
| `tool.go` | Go | 工具名，不翻译。 |
| `tool.dart` | Dart | 工具名，不翻译。 |
| `tool.flutter` | Flutter | 工具名，不翻译。 |
| `tool.git` | Git | 工具名，不翻译。 |

## 10. 维护

| key | zh-Hans 原文 | 使用位置/备注 |
| --- | --- | --- |
| `maintenance.submodules` | 子模块更新 | 维护页分组标题。 |
| `maintenance.description` | 按仓库脚本顺序同步配置、更新子模块并初始化依赖。 | 页面说明。 |
| `maintenance.remote` | 使用 --remote | 默认开启，会移动子模块指针。 |
| `maintenance.remote.help` | 从远端更新子模块并移动 Git 指针，可能改变目标仓库状态。 | 选项旁持续可见的警告。 |
| `maintenance.fontExtraction` | 解压字体 | 默认开启。 |
| `maintenance.webInit` | 初始化 Flutter Web | 默认开启。 |
| `maintenance.pubGet` | 执行 dart pub get | 默认开启。 |
| `maintenance.update` | 更新子模块 | 主按钮与确认按钮。 |
| `maintenance.running` | 正在更新子模块… | 任务状态。 |
| `maintenance.succeeded` | 子模块更新完成。 | 成功通知。 |
| `maintenance.failed` | 子模块更新失败。 | 错误摘要。 |
| `maintenance.confirm.title` | 更新子模块并移动指针？ | 启用 --remote 时的危险确认标题。 |
| `maintenance.confirm.message` | 此操作会从远端更新子模块并移动 Git 指针，可能改变目标仓库的 Git 状态。GUI 不会执行 add 或 commit。 | 危险确认正文。 |
| `maintenance.steps` | 执行步骤 | 步骤列表标题。 |
| `maintenance.step.sync` | 同步子模块配置 | 第一步。 |
| `maintenance.step.update` | 更新子模块 | 第二步。 |
| `maintenance.step.font` | 解压字体 | 第三步。 |
| `maintenance.step.web` | 初始化 Flutter Web | 第四步。 |
| `maintenance.step.pubGet` | 获取 Dart 依赖 | 第五步。 |
| `maintenance.fontWarning` | 字体解压失败，已继续执行后续步骤。 | 仅警告，不把整个任务判失败。 |
| `maintenance.webWarning` | Flutter Web 初始化失败，已继续执行后续步骤。 | 仅警告，不把整个任务判失败。 |
| `maintenance.results` | 结果摘要 | 结果分组。 |
| `maintenance.submoduleStatus` | 子模块状态 | git submodule status 输出标题。 |
| `maintenance.submoduleStatus.help` | 以下内容来自 git submodule status。 | 原始输出说明。 |
| `maintenance.copyStatus` | 复制状态摘要 | 复制按钮。 |
| `maintenance.copyStatusSucceeded` | 状态摘要已复制。 | 成功通知。 |
| `maintenance.noRepository` | 当前项目不是 Git 仓库，或没有可更新的子模块。 | 页面空/不可用状态。 |
| `maintenance.networkNote` | 子模块更新与依赖获取可能由目标工具访问网络。 | 不暗示 GUI 自身依赖在线服务。 |
| `maintenance.noDestructiveReset` | 不会执行 git reset --hard 或 git clean -fd。 | 维护页安全边界说明。 |
| `maintenance.externalHint` | 维护步骤输出显示在新打开的命令窗口。 | 维护输出改到外部命令窗口的提示。 |


## 11. 关于、对话框与全局通知

### 11.1 关于

| key | zh-Hans 原文 | 使用位置/备注 |
| --- | --- | --- |
| `about.version` | 版本 {version} | 关于页版本；v1 显示 1.0.0。 |
| `about.buildTime` | 构建时间 {buildTime} | 关于页构建时间。 |
| `about.commit` | Commit {commit} | 仅注入 commit 时显示实际值。 |
| `about.license` | 许可证 | 许可证字段标签。 |
| `about.licenseName` | Mulan PSL v2 | 固定许可证名，不翻译。 |
| `about.openRepository` | 打开项目仓库 | Hyperlink。 |
| `about.viewLicense` | 查看许可 | 许可按钮。 |
| `about.keyboardShortcuts` | 键盘快捷键 | 快捷键帮助入口。 |
| `about.runtime` | 运行环境 | 环境字段。 |
| `about.runtimeValue` | {os} / {arch} | 环境值。 |
| `about.fyneVersion` | Fyne 版本 {version} | 仅在可取得版本时显示。 |
| `about.goVersion` | Go 版本 {version} | 仅可取得版本时显示。 |
| `about.thirdPartyLicenses` | 第三方许可与致谢 | 第三方许可清单入口。 |
| `about.copyVersion` | 复制版本信息 | 复制按钮。 |
| `about.copyVersionSucceeded` | 版本信息已复制。 | 成功通知。 |
| `about.licenseTitle` | 许可 | 许可详情标题。 |

### 11.2 通用对话框与任务通知

| key | zh-Hans 原文 | 使用位置/备注 |
| --- | --- | --- |
| `dialog.title.info` | 提示 | 普通信息对话框。 |
| `dialog.title.warning` | 警告 | 警告对话框。 |
| `dialog.title.error` | 错误 | 普通错误对话框。 |
| `dialog.errorDetails.title` | 错误详情 | 可展开/独立详情弹窗。 |
| `dialog.errorDetails.summary` | 错误摘要 | 详情字段。 |
| `dialog.errorDetails.details` | 详细信息 | 详情字段。 |
| `dialog.errorDetails.command` | 命令 | 详情字段；敏感参数脱敏。 |
| `dialog.errorDetails.exitCode` | 退出码 | 详情字段。 |
| `dialog.errorDetails.logTail` | 相关日志 | 详情字段。 |
| `dialog.errorDetails.copy` | 复制错误详情 | 复制按钮。 |
| `dialog.errorDetails.copySucceeded` | 错误详情已复制。 | 成功通知。 |
| `dialog.closeRunning.title` | 有任务正在运行 | 关闭窗口确认。 |
| `dialog.closeRunning.message` | 仍有 {count} 项任务运行，关闭程序将停止这些任务。 | 仅退出确实停止任务时使用。 |
| `dialog.closeRunning.confirm` | 停止任务并退出 | 危险确认按钮。 |
| `dialog.closeRunning.cancel` | 返回应用 | 安全默认按钮。 |
| `notice.taskStarted` | {task} 已开始。 | 非阻塞通知。 |
| `notice.taskSucceeded` | {task} 已成功完成。 | 非阻塞通知。 |
| `notice.taskFailed` | {task} 失败：{reason} | 非阻塞错误摘要。 |
| `notice.taskStopped` | {task} 已停止。 | 非阻塞通知。 |
| `notice.taskCancelled` | {task} 已取消。 | 非阻塞通知。 |
| `notice.moreSucceeded` | 另有 {count} 条成功通知 | 合并同类成功信息条。 |
| `notice.queueFull` | 有未显示的通知，请在控制台查看详情。 | 信息条队列溢出。 |

## 12. 表单校验与通用错误

### 12.1 校验

| key | zh-Hans 原文 | 使用位置/备注 |
| --- | --- | --- |
| `validation.required` | 此字段为必填项。 | 通用必填校验。 |
| `validation.invalidValue` | 当前值无效。 | 通用值校验；优先使用更具体键。 |
| `validation.integer` | 请输入整数。 | 数值字段。 |
| `validation.integerRange` | 请输入 {min} 到 {max} 之间的整数。 | 数值范围。 |
| `validation.nonNegativeInteger` | 请输入大于或等于 0 的整数。 | jobs 等字段。 |
| `validation.positiveInteger` | 请输入大于 0 的整数。 | 日志上限等字段。 |
| `validation.selectionRequired` | 请至少选择一项。 | 通用多选；平台使用 `build.targetRequired`。 |
| `validation.noAvailableOption` | 没有可选项。 | 下拉/列表无可用项。 |
| `validation.pathRequired` | 请输入路径。 | 路径字段。 |
| `validation.pathNotFound` | 路径不存在：{path} | 路径校验。 |
| `validation.notDirectory` | 不是有效目录：{path} | 目录校验。 |
| `validation.fileNotExecutable` | 文件不可执行：{path} | 后端启动校验。 |
| `validation.envNameRequired` | 请输入环境变量名称。 | 环境变量行。 |
| `validation.envNameInvalid` | 环境变量名称包含无效字符。 | 环境变量行。 |
| `validation.envNameDuplicate` | 环境变量名称“{name}”已存在。 | 环境变量行。 |

### 12.2 通用错误

| key | zh-Hans 原文 | 使用位置/备注 |
| --- | --- | --- |
| `error.unknown` | 发生未知错误。 | 未分类错误；详情保留 `{error}`。 |
| `error.invalidConfig` | 配置无效，请检查表单。 | 操作前多字段错误摘要。 |
| `error.invalidProject` | 项目无效：{path} | 项目检测/选择。 |
| `error.projectNotFound` | 项目目录不存在：{path} | 项目选择。 |
| `error.projectPermission` | 没有权限访问项目目录：{path} | 项目选择。 |
| `error.projectDetection` | 项目检测失败：{reason} | 需要原因内联时；否则用 `project.detectFailed`。 |
| `error.toolNotFound` | 未找到工具：{tool} | 工具依赖错误。 |
| `error.toolStart` | 无法启动 {tool}：{reason} | 工具进程启动错误。 |
| `error.commandStart` | 无法启动命令：{reason} | 通用进程启动错误。 |
| `error.commandTimeout` | 命令执行超时：{command} | 命令需脱敏。 |
| `error.processNotFound` | 未找到对应进程。 | 进程已消失或句柄无效。 |
| `error.processBusy` | 当前已有同类任务运行。 | 防止重复任务。 |
| `error.processStop` | 停止进程失败：{reason} | 通用停止错误。 |
| `error.processSignal` | 无法向进程发送停止信号：{reason} | 通用停止信号错误。 |
| `error.fileRead` | 读取文件失败：{path} | 文件错误；原因放详情。 |
| `error.fileWrite` | 写入文件失败：{path} | 文件错误；原因放详情。 |
| `error.fileOpen` | 打开文件失败：{path} | 文件对话框/打开错误。 |
| `error.fileExists` | 文件已存在：{path} | 不允许覆盖时。 |
| `error.fileNotFound` | 文件不存在：{path} | 通用文件校验。 |
| `error.directoryCreate` | 创建目录失败：{path} | 部署/日志保存等。 |
| `error.permissionDenied` | 权限不足：{path} | 通用权限错误。 |
| `error.diskFull` | 磁盘空间不足，无法完成操作。 | 写入失败摘要。 |
| `error.pathOutsideProject` | 路径不在当前项目中：{path} | 项目边界校验。 |
| `error.invalidPath` | 路径无效：{path} | 通用路径错误。 |
| `error.clipboard` | 无法访问剪贴板。 | 复制失败详情。 |
| `error.preferences` | 无法保存应用偏好：{reason} | 设置持久化错误。 |
| `error.logBuffer` | 日志缓冲写入失败：{reason} | 日志系统内部错误。 |
| `error.timeout` | 操作超时。 | 通用超时；有专门键时优先专门键。 |
| `error.operationInProgress` | 另一项操作正在进行，请稍后重试。 | 互斥操作。 |
| `error.featureUnavailable` | 当前平台不支持此功能。 | 平台能力错误。 |
| `error.versionUnknown` | 无法获取版本信息。 | 关于/工具链版本错误。 |
| `error.localReplace` | 本地 replace 路径无效，请检查 go.mod：{path} | Go 本地 replace 依赖错误提示。 |
| `error.cgoCompilerMissing` | 未找到可用的 C 编译器，请在设置的附加 PATH 中配置。 | 启用 CGO 但编译器不可用时。 |

## 13. 快捷键帮助

键帽文本（`Ctrl+O`、`Ctrl+1`…`Ctrl+8`、`Ctrl+B`、`Ctrl+Shift+B`、`F5`、`Shift+F5`、`Ctrl+反引号`、`Ctrl+F`、`Ctrl+Shift+C`、`Ctrl+S`、`Ctrl+Tab`、`Ctrl+Shift+Tab`、`Esc`、`F1`）不翻译；反引号键帽可显示实际符号 `` ` ``，描述仍使用以下键。

| key | zh-Hans 原文 | 使用位置/备注 |
| --- | --- | --- |
| `shortcuts.title` | 键盘快捷键 | 帮助对话框标题；入口复用 `about.keyboardShortcuts`。 |
| `shortcuts.section.navigation` | 导航 | 快捷键分组。 |
| `shortcuts.section.tasks` | 任务 | 快捷键分组。 |
| `shortcuts.section.console` | 控制台 | 快捷键分组。 |
| `shortcuts.description.openProject` | 打开项目选择对话框 | `Ctrl+O`。 |
| `shortcuts.description.pages` | 按顺序切换到操作面板、后端、前端、脚本、维护、控制台、设置或关于 | `Ctrl+1`…`Ctrl+8`。 |
| `shortcuts.description.build` | 开始当前构建子页的构建 | `Ctrl+B`，配置非法时聚焦错误。 |
| `shortcuts.description.release` | 打开后端发布构建，不直接启动 | `Ctrl+Shift+B`。 |
| `shortcuts.description.run` | 启动当前运行或调试任务 | `F5`。 |
| `shortcuts.description.stop` | 停止当前运行或调试任务 | `Shift+F5`。 |
| `shortcuts.description.consoleToggle` | 展开或折叠控制台；窄窗打开控制台页 | `Ctrl+反引号`。 |
| `shortcuts.description.search` | 聚焦控制台搜索 | `Ctrl+F`。 |
| `shortcuts.description.copy` | 复制控制台选区；无选区时复制过滤结果 | `Ctrl+Shift+C`。 |
| `shortcuts.description.save` | 保存当前日志 | `Ctrl+S`。 |
| `shortcuts.description.nextTab` | 切换到下一个进程标签 | `Ctrl+Tab`。 |
| `shortcuts.description.previousTab` | 切换到上一个进程标签 | `Ctrl+Shift+Tab`。 |
| `shortcuts.description.escape` | 关闭对话框或信息条；搜索非空时先清空搜索 | `Esc`，不停止任务。 |
| `shortcuts.description.help` | 打开键盘快捷键帮助 | `F1`。 |
| `shortcuts.scopeNote` | 快捷键仅在应用窗口聚焦时有效，不会注册系统级全局热键。 | 帮助对话框底部说明。 |
| `shortcuts.platformNote` | Windows 和 Linux 使用 Ctrl。 | 帮助对话框底部说明。 |

## 14. 覆盖检查清单

翻译与实现完成后，至少核对以下字符串类别均已接入，而不是把中文硬编码在控件中：

- [ ] 窗口标题、一级导航、子标签、卡片、分组、字段标签、占位符、帮助文字。
- [ ] 所有按钮、图标按钮可访问名称、菜单项、最近项目与进程标签。
- [ ] 空状态、检测/加载、成功、失败、部分失败、停止、取消、不可用与未知状态。
- [ ] 项目切换、停止、清空日志、部署覆盖、安装覆盖、关闭窗口等确认对话框。
- [ ] 表单校验、文件/权限/进程/工具链/剪贴板/偏好设置错误。
- [ ] 控制台搜索、过滤、复制、保存、清空、行数限制、ANSI/编码降级与自动滚动状态。
- [ ] 设置保存结果、工具链版本/路径/检测失败、安装复制结果。
- [ ] 快捷键分组、描述、作用域与平台说明。
- [ ] 所有动态句使用命名占位符，且翻译后没有缺失或新增占位符。

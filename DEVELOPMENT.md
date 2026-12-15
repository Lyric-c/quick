# WinQuick 开发与维护指南

本文档面向 `win-quick` 的后续开发与维护人员，说明工程架构、工具链、平台约束、关键 Win32 / `mygo` 约定以及新增命令与测试的规范。

---

## 1. 技术栈与开发环境

- **语言与工具链**：Go（`go.mod` 为 `go 1.27.3`，仓库根目录 `mise.toml` 指定 `go = "1.27.5"`）。
- **核心依赖**：
  - `github.com/egoist/mygo v0.11.1`：原生桌面窗口、系统托盘、全局热键、`ui` 声明式 GPU 界面（Windows 上基于 Direct3D 11 + Win32，**无 CGO**）。
  - `golang.org/x/sys v0.51.0`：Windows SCM 服务枚举与控制、注册表读取、`ShellExecuteW`、IPC/GDI 系统调用。
  - **构建与图标资源（WSL2 -> Windows 交叉编译）**：
    - `CGO_ENABLED=0`（纯 Go + 系统调用，严禁引入 CGO），默认输出二进制名为 `quick.exe`。
    - 可执行文件图标通过 `rsrc_windows_amd64.syso`（`RT_GROUP_ICON` / `RT_ICON`）在 `go build` 时自动链接进 `quick.exe`，与托盘图标共用 `ui.RenderAppIcon` 绘制逻辑。可通过 `Makefile` 执行：
      ```bash
      make icon       # 重新生成 winres/app.ico 与 rsrc_windows_amd64.syso
      make build      # 编译 quick.exe (-trimpath -ldflags="-s -w -H=windowsgui"，无控制台窗口)
      make debug      # 编译调试版 quick.exe（保留控制台输出）
      make vet        # GOOS=windows go vet ./...
      make test       # go test -count=1 -timeout=30s -v ./...
      ```
    - **CI/CD**：[release.yml](file:///root/code/test/win-quick/.github/workflows/release.yml) 监听 `v*` 标签推送，自动运行测试、`go vet`，编译发布版 `quick.exe` 并打包上传 `quick-<tag>-windows-amd64.zip` 至 GitHub Releases。
  - 说明：开发期暂不默认启用 `-H=windowsgui`，以保留标准输出与崩溃堆栈用于排查；`win-quick.log` 也会写入可执行文件同目录。

---

## 2. 目录结构与模块职责

```text
win-quick/
├── main.go                          # 入口：分级日志初始化、便携路径、单实例锁、UAC 提权、退出持久化
├── Makefile                         # 构建、测试、图标生成与 zip 打包目标 (quick.exe)
├── mise.toml                        # mise Go 版本声明
├── rsrc_windows_amd64.syso          # Windows PE 图标资源（go build 自动链接进 quick.exe）
├── winres/                          # .rc 与多尺寸 app.ico 资源源文件
├── tools/genicon/                   # 基于 ui.RenderAppIcon 生成 winres/app.ico 的小工具
├── .github/workflows/release.yml    # GitHub Actions tag 发布工作流
├── .gitignore                       # 忽略 *.exe、dist/、运行时 json 与日志
├── README.md                        # 用户使用说明
├── DEVELOPMENT.md                   # 本文档：开发与维护规范
└── internal/
    ├── applog/                      # 分级日志 (debug/info/warn/error)，默认 warn，支持 2 MiB 轮转与热调整
    ├── config/                      # win-quick.json 读写、热键/日志等级/前缀归一化、冲突检测与自动升级
    ├── i18n/                        # 中英双语字符串表（默认 zh），支持动态前缀格式化
    ├── launcher/                    # 核心领域模型 (Result, Mode, ActionID) 与查询路由 (ParseQueryWithPrefixes)
    ├── search/                      # 类 fzf 动态规划模糊评分 (ScoreText)，支持连续匹配、词界与路径段加分
    ├── winapi/                      # Windows Shell 执行、UAC RunAs、资源管理器定位/新开窗口、Shell 图标提取
    │   ├── exec_windows.go / exec_other.go
    │   └── icon_windows.go / icon_other.go
    ├── provider/
    │   ├── pathprog/                # PATH + PATHEXT 可执行程序扫描
    │   ├── program/                 # 统一程序索引（InstalledApps + 快捷方式 + App Paths + PATH）与 MRU 频次加权
    │   ├── service/                 # Windows SCM 服务枚举与启停控制（含 UAC 提权重试与刷新节流）
    │   ├── everything/              # Everything WM_COPYDATA IPC 通信与协议解析
    │   └── folder/                  # /d 目录补全（含 2s TTL 缓存）、/c/xxx 归一化、盘符入口、/ 钻取、100 条 LRU 历史
    │       └── drives_windows.go / drives_other.go
    └── ui/                          # mygo/ui 启动器面板拆分模块
        ├── palette.go               # 窗口生命周期、状态、防抖搜索调度与视图渲染
        ├── actions.go               # 快捷键/按钮动作分发与 MRU/历史记录
        ├── icons.go                 # 256 项 LRU 异步图标缓存与解码调度
        ├── help.go                  # /help 帮助列表与 / 命令候选生成
        └── tray.go                  # 系统托盘菜单、配置打开与热重载
```

### 依赖边界原则
1. `internal/launcher` 与 `internal/search` 保持纯 Go 无平台依赖，可直接在 Linux/WSL 运行全量单测。
2. `internal/config`、`internal/i18n` 不依赖 `ui` 或具体 `provider`。
3. 涉及 Windows DLL / SCM / Registry / GDI / `WM_COPYDATA` 的代码必须拆分到 `*_windows.go` 与 `*_other.go`（stub），保证在 Linux 主机上 `go test ./...` 与 `GOOS=windows go vet ./...` 均能直接运行。
4. 协议解析与纯逻辑尽量下沉到无构建标签的文件中（例如 `internal/provider/everything/types.go` 的 `ParseIPCListBytes`），确保无需真机即可通过单元测试覆盖二进制解析边界。

---

## 3. 核心开发约定与踩坑记录

### 3.1 便携目录、日志等级与数据落盘规范
- 所有程序产生的文件（`win-quick.json`、`folder-history.json`、`program-mru.json`、`win-quick.log`）必须通过 `config.Path(...)` 写入可执行文件所在目录（`config.ExeDir()`）。
- 日志统一经 `internal/applog` 输出（`Debugf` / `Infof` / `Warnf` / `Errorf`），默认级别为 `warn`，通过 `win-quick.json` 的 `log_level` 配置并在 `ReloadConfig()` 时热生效；`applog.Init` 启动时对超过 2 MiB 的 `win-quick.log` 自动轮转为 `win-quick.log.1`。
- `folder-history.json` 与 `program-mru.json` 严格遵循：**启动读取 -> 运行期仅在内存中维护 -> 仅在正常退出回调（`OnBeforeQuit` / `OnWillQuit` / `App.Run` 退出）时写入磁盘**；异常崩溃时不触发保存。
- `config.Load()` 与 `config.EnsureFile()` 会通过 `CheckPrefixConflicts` 检测重复前缀并在日志打印警告；`EnsureFile()` 使用 `CurrentVersion`（当前为 `3`）与键完整性检查，若配置文件缺失或为旧版/缺字段，在保留用户已有自定义值的前提下自动升级并写回最新版 `win-quick.json`。
- 未来若在 `Config` 新增配置字段，需同步递增 `config.CurrentVersion`、更新 `loadFile` 键检查与单测，确保老版本配置启动即自动迁移。

### 3.2 命令路由与前缀规范
- 路由统一由 `launcher.ParseQueryWithPrefixes(raw, prefixes)` 处理（[router.go](file:///root/code/test/win-quick/internal/launcher/router.go)）。
- 规则按前缀长度**降序**匹配，避免自定义重叠前缀（如 `/ff` 与 `/f`）出现短前缀抢占。
- `launcher.RequiresSpace(prefix)`：以 `/` 开头或以 ASCII 字母/数字结尾的命令前缀（如 `/f`、`/d`、`/s`、`/help`）必须后接空白字符才激活；仅输入 `/` 或其不完整前缀（如 `/f`、`/he`）时进入 `ModeCommand` 显示可补全命令候选项（按 `Enter` 或 `Tab` 自动补全空格并激活）。
- 纯符号前缀（如用户自定义 `!`、`@`、`_`、`.`）允许无空格直连。
- `/d` 模式下按下 `/` 触发 `folder.FormatSlashQuery(prevQuery, folderPrefix, winPath)` 自动补全；当 `RequiresSpace(folderPrefix)` 为真时**必须**保留 `folderPrefix + " "` 的空格，否则补全后的字符串会立即失去命令激活状态。

### 3.3 `mygo/ui` 使用与性能规范
1. **后台线程更新 UI 与异步取消**：一切异步任务（扫描程序、查询 SCM、Everything IPC 防抖查询、图标异步解码、服务控制完成后）必须通过 `a.panel.Update(func() { ... })` 回到 UI 主线程；Everything 搜索使用 `65ms` 防抖定时器 + `context.Context`（`cancelFileSearch()`），避免快速击键发出无效 IPC 查询。
2. **非阻塞 LRU 图标缓存**：`buildRowIcon` 每帧调用，[icons.go](file:///root/code/test/win-quick/internal/ui/icons.go) 维护上限 256 项的 LRU `iconCache` 与 `inFlight` 去重表；命中缓存直接返回，未命中时先渲染 SVG 占位并在后台提取解码完成后触发 `panel.Update` 刷新。
3. **缓存刷新节流**：服务列表 `refreshServices(false)` 在 `8s` TTL 内直接复用缓存（托盘菜单和启停完成后强制 `force=true`）；程序索引在 `Show()` 时按 `10m` TTL 节流后台刷新；目录补全在 `folder.History` 内保留 `2s` TTL 短缓存。
4. **禁止动态设置 `ListState.Key` 导致选中项重置**：在构建 `ui.List` 时不要频繁变更 `ListState.Key`，否则每次敲字都会重置列表焦点并出现首次选不中的问题；使用 `a.list.Selected = &a.chosen` 与 `a.list.KeepAccent = true`。
5. **按钮对比度**：选中高亮行的背景使用 `t.Accent.Alpha(0.88)`、文字为 `t.AccentText`。内置 `mui.Button` 在此背景上对比度不足，行内操作按钮须使用 `mui.ButtonBase` 显式设置高对比背景（如 `t.AccentText.Alpha(0.20)`）、边框和文字颜色 `t.AccentText`。
6. **键盘拦截区分**：`TextInputBase.OnTextKey` 仅处理非字符功能键（`Escape`、`Up`、`Down`、`ModeCommand` 下的 `Tab`、`Ctrl+Shift+Enter`、`Ctrl+Shift+E`、`Ctrl+C` 等）；输入字符（如触发目录钻取的 `/`）通过 `input.Changed()` 对比 `prevQuery` 与当前 `query` 处理，并用 `a.pendingCaretEnd` + `input.SetTextSelection` 将光标移到末尾。

### 3.4 Windows 64 位无 CGO 系统调用注意事项
1. **结构体对齐与生命周期**：
   - 调用 `windows.QueryServiceConfig` 等 Win32 API 时，缓冲区应按 8 字节对齐（例如用 `[]uint64` 分配再转换为 `*byte`），并在 syscall 返回后使用 `runtime.KeepAlive`，防止 GC 或未对齐访问引发 `Exception 0xc0000005`（已发生并修复过）。
2. **Everything `WM_COPYDATA` IPC 协议布局**：
   - 发送查询使用 `EVERYTHING_IPC_COPYDATAQUERYW` (`dwData = 2`)，请求头为 5 个 `uint32`（`replyHwnd`, `replyCopydataMessage`, `searchFlags`, `offset`, `maxResults` = 20 字节），后接 UTF-16LE 查询串。
   - 接收回复 `EVERYTHING_IPC_LISTW` 头部为 **7 个 `DWORD`（28 字节）**：`totFolders`、`totFiles`、`totItems`、`numFolders`、`numFiles`、`numItems`、`offset`，之后才是每项 12 字节（`flags`, `filenameOffset`, `pathOffset`）的 `EVERYTHING_IPC_ITEMW` 数组，偏移量相对于 `lpData` 基址。切勿误用 3 个 `DWORD`（12 字节）导致文件名与目录错位。
   - 使用隐藏消息窗口并调用 `ChangeWindowMessageFilterEx(hwnd, WM_COPYDATA, MSGFLT_ALLOW, 0)`，允许跨权限接收 Everything 的回调消息。
3. **Shell 图标提取（`hiconToPNG`）**：
   - 提取颜色位图 `ii.hbmColor` 时，若全部像素 alpha 为 0，需用全新 `bitmapInfoHeader` 读取 `ii.hbmMask` 还原透明通道；若仍无 `hbmMask` 或遮罩全 0，须将 alpha 设为 255，防止写出全透明空白 PNG。

---

## 4. 新增命令路由 / Provider 的开发步骤

若需扩展新功能（例如新增 `/c ` 计算器或 `/t ` 转换器），请按以下顺序实施：

1. **配置与路由**：
   - 在 `internal/config/config.go` 的 `Prefixes` 与 `DefaultPrefixes()` 中新增前缀字段，并在 `NormalizePrefixes` 中设定默认值。
   - 在 `internal/launcher/types.go` 添加 `ResultKind` 与 `Mode`，在 `router.go` 的 `Prefixes` 和 `buildPrefixRules` 中注册规则。
2. **多语言文案**：
   - 在 `internal/i18n/i18n.go` 中同步补充 `zhStrings` 与 `enStrings` 的模式徽章、空状态提示、底部快捷键提示及必要按钮文案（所有面向用户的文本不可硬编码在 `ui/` 中）。
3. **Provider 实现与测试**：
   - 在 `internal/provider/<name>/` 实现独立业务逻辑；如有 Win32 API 调用，隔离至 `*_windows.go` 与 `*_other.go`，并用单元测试覆盖查询解析与排序逻辑。
4. **UI 接入与帮助项同步**：
   - 在 `internal/ui/` 对应职责文件中接入：配置重载（`tray.go`）、查询调度（`palette.go`）、动作执行（`actions.go`）、帮助与命令候选（`help.go`）。
   - 在 `internal/ui/palette_test.go` 中使用 `mui.NewTester` 验证新模式的视图渲染、文本与交互。
5. **文档与验证**：
   - 同步更新 `README.md` 与相关测试，执行完整验证命令后再发布可执行文件。

---

## 5. 发布前检查清单

- [ ] `make build && make vet && make test` 编译、静态检查与全量测试全部 `PASS`（无跳过或放宽断言）。
- [ ] 验证无输入时面板显示空白，输入 `/help ` 可列出完整命令与快捷操作。
- [ ] 如改动配置项，确认旧版 `win-quick.json` 可平滑兼容、且托盘切换语言不会丢失自定义字段。
- [ ] 在 Windows 真机环境验证涉及 Win32 / Everything / SCM / Explorer 的行为（Linux 测试环境无法直接运行 `*_windows.go` 系统调用）。

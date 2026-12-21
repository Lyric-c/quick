# Quick

参考 PowerToys Run 设计、使用 Go 与原生 GUI 框架 [`mygo`](https://github.com/egoist/mygo) 构建的 Windows 快速启动器（无 WebView，纯 Go + Win32 / Direct3D 11 渲染）。

---

## 主要特性

- **启动即用、无输入时保持空白**：避免无关推荐干扰视线；需要查看指令说明时可输入 `/help `。
- **程序搜索（无前缀或 `.` 前缀）**：整合已安装应用（含系统/商店应用）、开始菜单与桌面快捷方式（`.lnk`/`.url`/`.exe`）、注册表 `App Paths` 与 `PATH` 可执行程序，支持启动频次加权（MRU）。
- **Everything 全盘文件搜索（`/f `）**：直接通过 Windows IPC（`WM_COPYDATA`）与本机运行中的 Everything 通信（无需外置 DLL），内置防抖与异步系统类型图标展示，显示完整路径。
- **目录快速跳转与历史（`/d `）**：支持类 Linux 路径（如 `/f/co` 自动补全为 `F:\code`）、选中目录后按 `/` 自动钻取下级目录、fzf 风格跨段模糊匹配（如 `coquic` 匹配 `F:\code\quick`），无历史时展示本机可用盘符入口，并以新建资源管理器窗口打开。
- **Windows 服务管理（`/s `）**：列出并过滤系统服务，支持运行状态/启动类型过滤，以及直接启停、重启、UAC 提权与跳转 `services.msc`；启停/重启完成后会通过系统通知反馈操作结果（成功、失败原因或已提权发起）。
- **键盘重映射（PowerToys Keyboard Manager 风格）**：后台低级键盘钩子引擎默认将 `CapsLock` 映射为 `Esc`、`Alt+H/J/K/L` 映射为方向键（输出纯方向键，不携带 Alt）；托盘可独立启停与热重载，勾选「覆盖管理员窗口」后安装最高权限登录计划任务，管理员窗口同样生效（UAC 安全桌面 / 锁屏界面不覆盖）。
- **绿色便携 & 多语言**：支持简体中文（默认）与 English，可在托盘菜单实时切换；所有配置、日志与目录历史均保存在 `quick.exe` 同目录下。

---

## 快捷键与命令模式

### 全局热键与通用按键

| 按键 | 作用 |
| --- | --- |
| `Alt+Space` | 显示/隐藏启动器面板（默认优先注册列表第一项，可在 `quick.json` 自定义 `hotkeys` 回退链） |
| `Esc` | 两段式：输入非空时先清空输入回到空白页（不隐藏）；输入为空时隐藏面板 |
| `↑` / `↓` | 切换选中结果 |
| `Tab` | 在当前高亮行的右侧操作按钮间切换焦点 |
| `Enter` | 执行当前行主操作 |

### 命令路由与操作说明

> 以 `/` 开头的命令（`/f`、`/d`、`/s`、`/help`）**均需在其后输入一个空格激活**（例如输入 `/f `）。仅输入 `/` 或 `/f` 尚未按空格时，下方会列出可补全的命令候选项，按 `Enter` 或 `Tab` 即可补全并激活对应模式。

| 模式 | 默认命令 | 说明 | 行操作快捷键 |
| --- | --- | --- | --- |
| **程序搜索** | 无前缀 或 `.` | 搜索已安装应用、快捷方式、App Paths 与 PATH 程序 | `Enter` 启动 · `Ctrl+Shift+Enter` 管理员运行 · `Ctrl+Shift+E` 打开所在目录 · `Ctrl+C` 复制路径 |
| **文件搜索** | `/f ` | 通过运行中的 Everything 搜索文件/文件夹（支持 `/c/xxx` 风格路径输入）；未检测到 Everything 时提示并提供一键启动 | `Enter` 打开 · `Ctrl+Shift+Enter` 管理员运行 · `Ctrl+Shift+E` 打开所在目录 · `Ctrl+C` 复制路径 |
| **目录跳转** | `/d ` | 输入路径实时补全（如 `/d /f/co`）；选中目录按 `/` 自动补全为 `/d /f/code/` 并列出子目录；支持输入关键词 fzf 模糊匹配最近访问目录 | `Enter` 新建资源管理器窗口打开并记录历史 · `Ctrl+C` 复制路径 |
| **服务管理** | `/s ` | 支持 `status:running\|stopped\|paused`、`startup:auto\|manual\|disabled` 与关键词过滤（如 `/s status:running spool`）；成功启停/重启后会记住该服务，下次进入服务列表自动选中 | `Enter` 启动/停止/恢复 · `Ctrl+R` 重启 · `Ctrl+Shift+S` 打开 `services.msc` · `Ctrl+Shift+Enter` UAC 提权执行 · `Ctrl+C` 复制服务名 |
| **帮助视图** | `/help ` | 列出所有模式说明、快捷键与配置文件入口（可输入 `/help 关键词` 过滤） | `Enter` 快速填入对应命令或打开配置文件 |

---

## 配置文件与便携数据文件

程序不会向系统 `AppData` 或其它目录写入文件，所有运行时文件均存放在程序（`quick.exe`）所在目录：

| 文件名 | 用途 | 写入策略 |
| --- | --- | --- |
| `quick.json` | 语言、日志等级（`log_level`）、全局快捷键（`hotkeys`）、命令前缀与键盘重映射（`keyboard`）配置 | 首次启动自动创建；**旧版或不完整配置启动时自动升级补全至最新版**（保留已有自定义值）；文件损坏时按默认启动，并在下次覆盖前备份为 `quick.json.bak` |
| `folder-history.json` | `/d ` 打开过的目录 LRU 历史（最多保留 100 条，淘汰最久未使用） | 启动时读入内存，**仅在正常退出时写入**（原子替换）；异常崩溃时丢弃本次会话变更 |
| `program-mru.json` | 程序搜索的启动频次权重记录 | 启动时读入内存，**仅在正常退出时写入**（原子替换） |
| `quick.log` | 运行日志与诊断信息（超过 2MB 启动时自动轮转为 `quick.log.1`） | 按配置的日志等级追加写入（默认 `warn`） |

### 自定义日志等级、快捷键与命令前缀（`quick.json`）

首次启动后可直接编辑同目录下的 `quick.json`，修改后点击托盘菜单 **“重新加载配置”** 或重启 `quick.exe` 生效：

```json
{
  "version": 4,
  "language": "zh",
  "log_level": "warn",
  "hotkeys": [
    "Alt+Space",
    "Alt+Shift+Space"
  ],
  "prefixes": {
    "file": "/f",
    "folder": "/d",
    "service": "/s",
    "program": ".",
    "help": "/help"
  },
  "keyboard": {
    "enabled": true,
    "cover_elevated": false,
    "remaps": [
      { "from": "CapsLock", "to": "Esc" },
      { "from": "Alt+H", "to": "Left" },
      { "from": "Alt+J", "to": "Down" },
      { "from": "Alt+K", "to": "Up" },
      { "from": "Alt+L", "to": "Right" }
    ]
  }
}
```

- `log_level` 支持 `debug`、`info`、`warn`（默认）、`error`，可在托盘热重载后即时生效。
- `hotkeys` 按顺序尝试注册全局快捷键，前一项被其它软件占用时自动尝试下一项。
- 前缀以 `/` 开头或以字母/数字结尾时（如 `/f`、`/file`、`/dir`），需要后接空格激活（未按空格前展示命令候选，按 `Enter` / `Tab` 快速补全）。
- 若自定义为纯符号前缀（如 PowerToys Run 风格的 `!`、`@`、`_`、`.`），可紧接关键词使用或后接空格使用。
- `prefixes.program` 设为 `""` 可禁用点号前缀，仅保留无前缀直接搜索程序。

### 键盘重映射配置（`keyboard`）

- `enabled`：是否启用后台键盘映射引擎（默认 `true`），托盘「键盘重映射 → 启用键盘重映射」可即时切换。
- `remaps`：规则列表，支持「单键 → 单键」与「修饰键 + 主键 → 单键」（修饰键支持 `Alt`/`Ctrl`/`Shift`/`Win`，主键支持字母、数字、`Esc`、`CapsLock`、`Tab`、`Space`、`Enter`、`Backspace`、`Delete`、`Insert`、`Home`/`End`/`PageUp`/`PageDown`、方向键；`F1`–`F24` 等其他键暂不支持）；非法、重复或冲突规则会被跳过并在 `quick.log` 记录警告。
- 快捷键规则触发时会自动释放原修饰键并发送 dummy 键事件，因此 `Alt+H/J/K/L` 在应用中表现为纯方向键，而非 `Alt+方向键`，不会触发浏览器后退等行为。
- `quick.json` 的修改会被后台引擎在约 0.5 秒内自动重载（无需重启）；`enabled=false` 时立即解除键盘钩子并退出提权后台引擎进程（重新启用时会自动再次拉起）。引擎内置双看门狗：Raw Input 对比键盘事件心跳，发现钩子被系统静默移除或其它程序后注册的钩子抢占时会自动自动重新注册（休眠唤醒/解锁也会重挂）；启动器每 5 秒检查引擎进程是否存活并在异常退出后自动重启。
- 后台引擎由 `quick.exe --keymap-engine` 独立进程运行：默认随 Quick 启动普通权限子进程；在托盘勾选「覆盖管理员窗口」会请求一次 UAC 并创建名为 `QuickKeymapEngine` 的登录启动（最高权限）计划任务，以覆盖管理员窗口。取消勾选会结束并删除该任务（移动 `quick.exe` 路径后需重新勾选一次以更新任务路径）。
- 限制与排查：UAC 安全桌面与锁屏界面无法被用户态钩子截获；请先关闭 PowerToys Keyboard Manager 等同类钩子程序避免重复映射。若之后启动了其它注册较晚的键盘钩子，可在托盘中关闭再开启「启用键盘重映射」重新注册钩子。关于权限：若以管理员身份运行 Quick，未勾选「覆盖管理员窗口」时本地引擎会跳过管理员前台窗口（普通窗口仍正常映射）；勾选后则覆盖管理员窗口。若系统关闭了 UAC（`EnableLUA=0`）或使用内置 Administrator 登录，桌面 Shell 与所有窗口均为高权限，无法区分普通/管理员窗口，此时托盘中的选项会置灰并显示为「覆盖管理员窗口（当前会话不适用）」，全部窗口由「启用键盘重映射」统一控制。旧版本遗留的登录任务即使调度了无参数引擎，也不会在 `cover_elevated=false` 时影响管理员窗口，可用托盘开关一次或管理员执行 `schtasks /Delete /TN QuickKeymapEngine /F` 清理残留任务。通过托盘退出 Quick 会通知并结束当前键盘引擎进程（勾选管理员覆盖时计划任务仍保留，下次登录/启动 Quick 会重新拉起）。

---

## 构建与运行

在仓库根目录（支持在 WSL2 / Linux 下交叉编译 Windows 可执行文件）：

```bash
make build      # 编译 quick.exe（已加 -s -w -H=windowsgui，无控制台窗口）
make debug      # 编译调试版 quick.exe（保留控制台输出）
make package    # 编译并打包 dist/quick-windows-amd64.zip
```

也可以直接使用 Go 命令：

```bash
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -o quick.exe .
```

### 托盘菜单

右键点击系统托盘图标可进行以下操作：
- **打开 Quick**（显示当前生效的全局快捷键）
- **刷新程序与服务**（立即重扫程序索引与 SCM 服务缓存）
- **打开配置文件 (`quick.json`)** / **重新加载配置**（无需重启即可更新语言、日志等级、命令前缀与全局快捷键）
- **打开日志文件 (`quick.log`)** / **打开程序所在目录**
- **语言 (Language)**：在 `简体中文` 与 `English` 间即时切换并持久化
- **键盘重映射**：启用/停用重映射引擎；「覆盖管理员窗口」一键安装/移除最高权限登录计划任务（全高权限会话下置灰并标注“当前会话不适用”）
- **开机自启动**
- **退出**（触发优雅退出并持久化 `folder-history.json` 与 `program-mru.json`）

# Quick

参考 PowerToys Run 设计、使用 Go 与原生 GUI 框架 [`mygo`](https://github.com/egoist/mygo) 构建的 Windows 快速启动器（无 WebView，纯 Go + Win32 / Direct3D 11 渲染）。

---

## 主要特性

- **启动即用、无输入时保持空白**：避免无关推荐干扰视线；需要查看指令说明时可输入 `/help `。
- **程序搜索（无前缀或 `.` 前缀）**：整合已安装应用（含系统/商店应用）、开始菜单与桌面快捷方式（`.lnk`/`.url`/`.exe`）、注册表 `App Paths` 与 `PATH` 可执行程序，支持启动频次加权（MRU）。
- **Everything 全盘文件搜索（`/f `）**：直接通过 Windows IPC（`WM_COPYDATA`）与本机运行中的 Everything 通信（无需外置 DLL），内置防抖与异步系统类型图标展示，显示完整路径。
- **目录快速跳转与历史（`/d `）**：支持类 Linux 路径（如 `/f/co` 自动补全为 `F:\code`）、选中目录后按 `/` 自动钻取下级目录、fzf 风格跨段模糊匹配（如 `coquic` 匹配 `F:\code\quick`），无历史时展示本机可用盘符入口，并以新建资源管理器窗口打开。
- **Windows 服务管理（`/s `）**：列出并过滤系统服务，支持运行状态/启动类型过滤，以及直接启停、重启、UAC 提权与跳转 `services.msc`；启停/重启完成后会通过系统通知反馈操作结果（成功、失败原因或已提权发起）。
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
| `quick.json` | 语言、日志等级（`log_level`）、全局快捷键（`hotkeys`）与命令前缀配置 | 首次启动自动创建；**旧版或不完整配置启动时自动升级补全至最新版**（保留已有自定义值）；文件损坏时按默认启动，并在下次覆盖前备份为 `quick.json.bak` |
| `folder-history.json` | `/d ` 打开过的目录 LRU 历史（最多保留 100 条，淘汰最久未使用） | 启动时读入内存，**仅在正常退出时写入**（原子替换）；异常崩溃时丢弃本次会话变更 |
| `program-mru.json` | 程序搜索的启动频次权重记录 | 启动时读入内存，**仅在正常退出时写入**（原子替换） |
| `quick.log` | 运行日志与诊断信息（超过 2MB 启动时自动轮转为 `quick.log.1`） | 按配置的日志等级追加写入（默认 `warn`） |

### 自定义日志等级、快捷键与命令前缀（`quick.json`）

首次启动后可直接编辑同目录下的 `quick.json`，修改后点击托盘菜单 **“重新加载配置”** 或重启 `quick.exe` 生效：

```json
{
  "version": 3,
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
  }
}
```

- `log_level` 支持 `debug`、`info`、`warn`（默认）、`error`，可在托盘热重载后即时生效。
- `hotkeys` 按顺序尝试注册全局快捷键，前一项被其它软件占用时自动尝试下一项。
- 前缀以 `/` 开头或以字母/数字结尾时（如 `/f`、`/file`、`/dir`），需要后接空格激活（未按空格前展示命令候选，按 `Enter` / `Tab` 快速补全）。
- 若自定义为纯符号前缀（如 PowerToys Run 风格的 `!`、`@`、`_`、`.`），可紧接关键词使用或后接空格使用。
- `prefixes.program` 设为 `""` 可禁用点号前缀，仅保留无前缀直接搜索程序。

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
- **开机自启动**
- **退出**（触发优雅退出并持久化 `folder-history.json` 与 `program-mru.json`）

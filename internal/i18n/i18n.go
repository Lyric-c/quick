package i18n

import "fmt"

// Lang identifies a supported UI language.
type Lang string

const (
	LangZH Lang = "zh"
	LangEN Lang = "en"
)

// Normalize ensures an unknown language code defaults to Chinese.
func Normalize(code string) Lang {
	if code == string(LangEN) {
		return LangEN
	}
	return LangZH
}

// Strings holds all localized UI text.
type Strings struct {
	SearchLabel string

	BadgeWindowFmt    string
	BadgeMinimized    string
	EmptyWindows      string
	LoadingWindows    string
	WindowErrorFmt    string
	CmdWindowName     string
	CmdWindowDesc     string
	HelpWindowSub     string
	FooterHintWindow  string
	ActSwitch         string
	ActSwitchTip      string
	ActNewInstance    string
	ActNewInstanceTip string
	ActCloseWindow    string
	ActCloseWindowTip string

	BadgeServicesFmt     string
	BadgeServicesLoading string
	BadgeProgramDotFmt   string
	BadgeProgram         string
	BadgeProgramScanning string
	BadgeFileFmt         string
	BadgeFileLoading     string
	BadgeFolderFmt       string
	BadgeHelpFmt         string
	BadgeCmdSuggest      string

	BadgeApp        string
	BadgeUWP        string
	BadgeFolderItem string
	BadgeFolderHist string
	BadgeFolderMiss string

	EmptyResults         string
	EmptyServices        string
	LoadingServices      string
	EmptyPrograms        string
	ScanningPrograms     string
	EmptyFiles           string
	LoadingFiles         string
	HintFiles            string
	LoadingFolders       string
	EmptyFolders         string
	EmptyHelp            string
	EmptyCmdSuggest      string
	ServiceQueryErrorFmt string
	FileQueryErrorFmt    string

	EverythingMissingTitle       string
	EverythingMissingSubFoundFmt string
	EverythingMissingSubNoneFmt  string
	EverythingMissingBadge       string
	ActLaunchEverythingLabel     string
	ActLaunchEverythingTip       string

	StateRunning string
	StateStopped string
	StatePaused  string
	StatePending string
	StateUnknown string

	StartupAuto     string
	StartupManual   string
	StartupDisabled string
	StartupUnknown  string

	ServiceSubtitleFmt string
	UWPSubtitle        string

	ActAdminLabel    string
	ActAdminTip      string
	ActFolderLabel   string
	ActFolderTip     string
	ActCopyLabel     string
	ActCopyTip       string
	ActStartLabel    string
	ActStartTip      string
	ActStopLabel     string
	ActStopTip       string
	ActResumeLabel   string
	ActResumeTip     string
	ActRestartLabel  string
	ActRestartTip    string
	ActServicesLab   string
	ActServicesTip   string
	ActOpenDirLabel  string
	ActOpenDirTip    string
	ActOpenConfigTip string
	ActOpenLabel     string
	ActOpenTip       string
	ActUseCmdLabel   string
	ActUseCmdTip     string

	FooterToggleFmt   string
	FooterTrayMenu    string
	FooterHintProgram string
	FooterHintService string
	FooterHintFile    string
	FooterHintFolder  string
	FooterHintHelp    string
	FooterHintCmd     string

	NotifySvcSuccessFmt  string
	NotifySvcFailFmt     string
	NotifySvcElevatedFmt string
	NotifyActionFailFmt  string

	CmdFileName    string
	CmdFileDesc    string
	CmdFolderName  string
	CmdFolderDesc  string
	CmdServiceName string
	CmdServiceDesc string
	CmdHelpName    string
	CmdHelpDesc    string

	HelpProgTitle         string
	HelpProgTitleNoPrefix string
	HelpProgSub           string
	HelpFileTitleFmt      string
	HelpFileSub           string
	HelpFolderTitleFmt    string
	HelpFolderSub         string
	HelpServiceTitleFmt   string
	HelpServiceSub        string
	HelpConfigTitle       string
	HelpConfigSubFmt      string
	HelpBadgeCmd          string
	HelpBadgeCfg          string

	TrayOpen                        string
	TrayRefresh                     string
	TrayOpenConfig                  string
	TrayReloadConfig                string
	TrayOpenLog                     string
	TrayOpenAppDir                  string
	TrayKeyboardMenu                string
	TrayKeyboardEnabled             string
	TrayKeyboardElevated            string
	TrayKeyboardElevatedUnavailable string
	TrayLogin                       string
	TrayLanguage                    string
	TrayLangZH                      string
	TrayLangEN                      string
	TrayQuit                        string
	StatusConfigReloaded            string
	StatusConfigInvalidFmt          string
	StatusKeyboardOn                string
	StatusKeyboardOff               string
	DialogErrTitle                  string
}

var zhStrings = Strings{
	BadgeWindowFmt:    "窗口切换 (%s)",
	BadgeMinimized:    "已最小化",
	EmptyWindows:      "没有匹配的窗口",
	LoadingWindows:    "正在读取窗口…",
	WindowErrorFmt:    "读取窗口失败：%s",
	CmdWindowName:     "窗口切换",
	CmdWindowDesc:     "按窗口标题或进程名搜索，回车切换窗口",
	HelpWindowSub:     "按标题或进程名搜索，Enter 切换，Ctrl+W 关闭窗口，Ctrl+Shift+Enter 新开实例",
	FooterHintWindow:  "↵ 切换   Ctrl+W 关闭窗口   Ctrl+Shift+↵ 新开",
	ActSwitch:         "切换",
	ActSwitchTip:      "切换到窗口 (Enter)",
	ActNewInstance:    "新开",
	ActNewInstanceTip: "再次启动该程序 (Ctrl+Shift+Enter)",
	ActCloseWindow:    "关闭",
	ActCloseWindowTip: "请求关闭该窗口 (Ctrl+W)",

	SearchLabel: "搜索",

	BadgeServicesFmt:     "服务 (%s)",
	BadgeServicesLoading: "服务 · 加载中",
	BadgeProgramDotFmt:   "程序 (%s)",
	BadgeProgram:         "程序",
	BadgeProgramScanning: "程序 · 扫描中",
	BadgeFileFmt:         "文件 (%s)",
	BadgeFileLoading:     "文件 · 搜索中",
	BadgeFolderFmt:       "目录 (%s)",
	BadgeHelpFmt:         "帮助 (%s)",
	BadgeCmdSuggest:      "命令",

	BadgeApp:        "应用",
	BadgeUWP:        "系统/商店应用",
	BadgeFolderItem: "目录",
	BadgeFolderHist: "历史",
	BadgeFolderMiss: "路径不存在",

	EmptyResults:         "没有匹配结果",
	EmptyServices:        "没有匹配的 Windows 服务",
	LoadingServices:      "正在加载 Windows 服务…",
	EmptyPrograms:        "没有匹配的程序",
	ScanningPrograms:     "正在扫描已安装程序与 PATH…",
	EmptyFiles:           "Everything 中没有匹配的文件",
	LoadingFiles:         "正在通过 Everything 搜索…",
	HintFiles:            "继续输入关键词以通过 Everything 搜索文件",
	LoadingFolders:       "正在读取目录…",
	EmptyFolders:         "暂无目录历史，请输入路径（支持 /c/xxx 或 C:\\xxx）",
	EmptyHelp:            "没有匹配的帮助项",
	EmptyCmdSuggest:      "没有匹配的命令",
	ServiceQueryErrorFmt: "查询服务失败: %s",
	FileQueryErrorFmt:    "Everything 查询失败: %s",

	EverythingMissingTitle:       "未检测到 Everything 正在运行",
	EverythingMissingSubFoundFmt: "点击右侧“启动”或按 Enter 运行 Everything 后即可使用 %s 搜索文件",
	EverythingMissingSubNoneFmt:  "请先安装并启动 Everything，然后再次使用 %s 搜索文件",
	EverythingMissingBadge:       "未运行",
	ActLaunchEverythingLabel:     "启动 Everything",
	ActLaunchEverythingTip:       "启动 Everything (Enter)",

	StateRunning: "运行中",
	StateStopped: "已停止",
	StatePaused:  "已暂停",
	StatePending: "处理中",
	StateUnknown: "未知",

	StartupAuto:     "自动",
	StartupManual:   "手动",
	StartupDisabled: "禁用",
	StartupUnknown:  "未知",

	ServiceSubtitleFmt: "%s  •  启动类型: %s",
	UWPSubtitle:        "Microsoft Store / Windows 应用",

	ActAdminLabel:    "管理员",
	ActAdminTip:      "以管理员身份运行 (Ctrl+Shift+Enter)",
	ActFolderLabel:   "目录",
	ActFolderTip:     "打开所在文件夹 (Ctrl+Shift+E)",
	ActCopyLabel:     "复制",
	ActCopyTip:       "复制完整路径 (Ctrl+C)",
	ActStartLabel:    "启动",
	ActStartTip:      "启动服务 (Enter)",
	ActStopLabel:     "停止",
	ActStopTip:       "停止服务 (Enter)",
	ActResumeLabel:   "恢复",
	ActResumeTip:     "恢复服务 (Enter)",
	ActRestartLabel:  "重启",
	ActRestartTip:    "重启服务 (Ctrl+R)",
	ActServicesLab:   "服务管理",
	ActServicesTip:   "打开 Windows 服务 (services.msc) (Ctrl+Shift+S)",
	ActOpenDirLabel:  "打开",
	ActOpenDirTip:    "新建资源管理器窗口打开 (Enter)",
	ActOpenConfigTip: "打开配置文件 quick.json (Enter)",
	ActOpenLabel:     "打开",
	ActOpenTip:       "打开 (Enter)",
	ActUseCmdLabel:   "使用",
	ActUseCmdTip:     "填入该命令前缀 (Enter)",

	FooterToggleFmt:   "%s 显示/隐藏",
	FooterTrayMenu:    "托盘菜单",
	FooterHintProgram: "↵ 运行   Ctrl+Shift+↵ 管理员   Ctrl+Shift+E 目录   Ctrl+C 复制   Tab 按钮",
	FooterHintService: "↵ 启停   Ctrl+R 重启   Ctrl+Shift+S 服务管理   Ctrl+Shift+↵ 管理员   Tab 按钮",
	FooterHintFile:    "↵ 打开   Ctrl+Shift+↵ 管理员   Ctrl+Shift+E 所在目录   Ctrl+C 复制",
	FooterHintFolder:  "↵ 新建窗口打开（支持 /c/xxx）   Ctrl+C 复制路径",
	FooterHintHelp:    "↵ 切换命令 / 打开配置   Esc 关闭",
	FooterHintCmd:     "↵ / Tab 选择并激活命令   Esc 关闭",

	NotifySvcSuccessFmt:  "%s成功，当前状态：%s",
	NotifySvcFailFmt:     "%s失败：%s",
	NotifySvcElevatedFmt: "%s已以管理员身份发起，正在执行…",
	NotifyActionFailFmt:  "操作失败：%s",

	CmdFileName:    "文件搜索 (Everything)",
	CmdFileDesc:    "按空格激活后输入关键词搜索全盘文件",
	CmdFolderName:  "目录跳转",
	CmdFolderDesc:  "按空格激活后输入 /c/xxx、Windows 路径或历史关键词",
	CmdServiceName: "Windows 服务",
	CmdServiceDesc: "按空格激活后输入 status: / startup: 或服务名过滤",
	CmdHelpName:    "使用帮助",
	CmdHelpDesc:    "查看所有命令说明、快捷键与配置文件路径",

	HelpProgTitle:         "搜索程序（直接输入关键词或使用 %s）",
	HelpProgTitleNoPrefix: "搜索程序（直接输入关键词）",
	HelpProgSub:           "扫描已安装应用、开始菜单/桌面快捷方式、App Paths 与 PATH",
	HelpFileTitleFmt:      "文件搜索：%s + 空格 + 关键词",
	HelpFileSub:           "通过 Everything IPC 搜索全盘文件并显示系统类型图标；支持 Enter 打开 / Ctrl+Shift+Enter 管理员 / Ctrl+Shift+E 目录",
	HelpFolderTitleFmt:    "目录跳转：%s + 空格 + 路径或关键词",
	HelpFolderSub:         "支持 /c/xxx 与 C:\\xxx 路径补全、按 / 自动钻取子目录、fzf 历史匹配（最多100条，正常退出保存）",
	HelpServiceTitleFmt:   "Windows 服务：%s + 空格 + 过滤条件",
	HelpServiceSub:        "支持 status:running|stopped|paused 与 startup:auto|manual|disabled；Enter 启停、Ctrl+R 重启、Ctrl+Shift+S 服务管理、Ctrl+Shift+Enter UAC 提权",
	HelpConfigTitle:       "快捷键、配置文件与日志（同目录便携模式）",
	HelpConfigSubFmt:      "全局热键 %s；quick.json 可自定义命令前缀与语言，回车打开配置文件",
	HelpBadgeCmd:          "命令",
	HelpBadgeCfg:          "配置",

	TrayOpen:                        "打开 Quick",
	TrayRefresh:                     "刷新程序与服务",
	TrayOpenConfig:                  "打开配置文件 (quick.json)",
	TrayReloadConfig:                "重新加载配置",
	TrayOpenLog:                     "打开日志文件 (quick.log)",
	TrayOpenAppDir:                  "打开程序所在目录",
	TrayKeyboardMenu:                "键盘重映射",
	TrayKeyboardEnabled:             "启用键盘重映射",
	TrayKeyboardElevated:            "覆盖管理员窗口",
	TrayKeyboardElevatedUnavailable: "覆盖管理员窗口（当前会话不适用）",
	TrayLogin:                       "开机自启动",
	TrayLanguage:                    "语言 (Language)",
	TrayLangZH:                      "简体中文",
	TrayLangEN:                      "English",
	TrayQuit:                        "退出",
	StatusConfigReloaded:            "配置已重新加载",
	StatusConfigInvalidFmt:          "配置解析失败，已使用默认配置：%s",
	StatusKeyboardOn:                "键盘重映射已开启",
	StatusKeyboardOff:               "键盘重映射已关闭",
	DialogErrTitle:                  "Quick 启动错误",
}

var enStrings = Strings{
	BadgeWindowFmt:    "Windows (%s)",
	BadgeMinimized:    "Minimized",
	EmptyWindows:      "No matching windows",
	LoadingWindows:    "Loading windows…",
	WindowErrorFmt:    "Could not list windows: %s",
	CmdWindowName:     "Window Switcher",
	CmdWindowDesc:     "Search by title or process name and press Enter to switch",
	HelpWindowSub:     "Search by title or process name. Enter switches, Ctrl+W closes, Ctrl+Shift+Enter launches again.",
	FooterHintWindow:  "↵ Switch   Ctrl+W Close window   Ctrl+Shift+↵ New",
	ActSwitch:         "Switch",
	ActSwitchTip:      "Switch to window (Enter)",
	ActNewInstance:    "New",
	ActNewInstanceTip: "Launch the program again (Ctrl+Shift+Enter)",
	ActCloseWindow:    "Close",
	ActCloseWindowTip: "Request window close (Ctrl+W)",

	SearchLabel: "Search",

	BadgeServicesFmt:     "Services (%s)",
	BadgeServicesLoading: "Services · Loading",
	BadgeProgramDotFmt:   "Programs (%s)",
	BadgeProgram:         "Programs",
	BadgeProgramScanning: "Programs · Scanning",
	BadgeFileFmt:         "Files (%s)",
	BadgeFileLoading:     "Files · Searching",
	BadgeFolderFmt:       "Folder (%s)",
	BadgeHelpFmt:         "Help (%s)",
	BadgeCmdSuggest:      "Commands",

	BadgeApp:        "App",
	BadgeUWP:        "Windows App",
	BadgeFolderItem: "Folder",
	BadgeFolderHist: "Recent",
	BadgeFolderMiss: "Not found",

	EmptyResults:         "No matching results",
	EmptyServices:        "No matching Windows services",
	LoadingServices:      "Loading Windows services…",
	EmptyPrograms:        "No matching programs found",
	ScanningPrograms:     "Scanning installed apps and PATH…",
	EmptyFiles:           "No matching files in Everything",
	LoadingFiles:         "Searching via Everything…",
	HintFiles:            "Type keywords to search files via Everything",
	LoadingFolders:       "Reading folders…",
	EmptyFolders:         "No recent folders yet; enter a path (e.g. /c/xxx or C:\\xxx)",
	EmptyHelp:            "No matching help entries",
	EmptyCmdSuggest:      "No matching commands",
	ServiceQueryErrorFmt: "Service query error: %s",
	FileQueryErrorFmt:    "Everything query error: %s",

	EverythingMissingTitle:       "Everything is not running",
	EverythingMissingSubFoundFmt: "Press Enter or click Launch to start Everything, then search with %s",
	EverythingMissingSubNoneFmt:  "Please install and start Everything before searching files with %s",
	EverythingMissingBadge:       "Offline",
	ActLaunchEverythingLabel:     "Launch",
	ActLaunchEverythingTip:       "Launch Everything (Enter)",

	StateRunning: "Running",
	StateStopped: "Stopped",
	StatePaused:  "Paused",
	StatePending: "Pending",
	StateUnknown: "Unknown",

	StartupAuto:     "Automatic",
	StartupManual:   "Manual",
	StartupDisabled: "Disabled",
	StartupUnknown:  "Unknown",

	ServiceSubtitleFmt: "%s  •  Startup: %s",
	UWPSubtitle:        "Microsoft Store / Windows App",

	ActAdminLabel:    "Admin",
	ActAdminTip:      "Run as administrator (Ctrl+Shift+Enter)",
	ActFolderLabel:   "Folder",
	ActFolderTip:     "Open containing folder (Ctrl+Shift+E)",
	ActCopyLabel:     "Copy",
	ActCopyTip:       "Copy path (Ctrl+C)",
	ActStartLabel:    "Start",
	ActStartTip:      "Start service (Enter)",
	ActStopLabel:     "Stop",
	ActStopTip:       "Stop service (Enter)",
	ActResumeLabel:   "Resume",
	ActResumeTip:     "Resume service (Enter)",
	ActRestartLabel:  "Restart",
	ActRestartTip:    "Restart service (Ctrl+R)",
	ActServicesLab:   "Services",
	ActServicesTip:   "Open Windows Services (services.msc) (Ctrl+Shift+S)",
	ActOpenDirLabel:  "Open",
	ActOpenDirTip:    "Open in new Explorer window (Enter)",
	ActOpenConfigTip: "Open config file quick.json (Enter)",
	ActOpenLabel:     "Open",
	ActOpenTip:       "Open (Enter)",
	ActUseCmdLabel:   "Use",
	ActUseCmdTip:     "Fill this command prefix (Enter)",

	FooterToggleFmt:   "%s Toggle",
	FooterTrayMenu:    "Tray Menu",
	FooterHintProgram: "↵ Open   Ctrl+Shift+↵ Admin   Ctrl+Shift+E Folder   Ctrl+C Copy   Tab Actions",
	FooterHintService: "↵ Start/Stop   Ctrl+R Restart   Ctrl+Shift+S Services   Ctrl+Shift+↵ Admin   Tab Actions",
	FooterHintFile:    "↵ Open   Ctrl+Shift+↵ Admin   Ctrl+Shift+E Folder   Ctrl+C Copy",
	FooterHintFolder:  "↵ Open in new window (supports /c/xxx)   Ctrl+C Copy path",
	FooterHintHelp:    "↵ Use command / Open config   Esc Close",
	FooterHintCmd:     "↵ / Tab Complete & activate command   Esc Close",

	NotifySvcSuccessFmt:  "%s succeeded, current state: %s",
	NotifySvcFailFmt:     "%s failed: %s",
	NotifySvcElevatedFmt: "%s started elevated, in progress…",
	NotifyActionFailFmt:  "Action failed: %s",

	CmdFileName:    "File Search (Everything)",
	CmdFileDesc:    "Press Space then type keywords to search files via Everything",
	CmdFolderName:  "Folder Opener",
	CmdFolderDesc:  "Press Space then enter /c/xxx, Windows path, or recent folder query",
	CmdServiceName: "Windows Services",
	CmdServiceDesc: "Press Space then filter by status:, startup:, or service name",
	CmdHelpName:    "Help",
	CmdHelpDesc:    "View all commands, keyboard shortcuts, and config path",

	HelpProgTitle:         "Program Search (type query or %s)",
	HelpProgTitleNoPrefix: "Program Search (type a query)",
	HelpProgSub:           "Searches installed apps, Start Menu/Desktop shortcuts, App Paths, and PATH",
	HelpFileTitleFmt:      "File Search: %s + Space + keywords",
	HelpFileSub:           "Searches files via Everything IPC with Windows type icons; Enter open, Ctrl+Shift+Enter admin, Ctrl+Shift+E folder",
	HelpFolderTitleFmt:    "Folder Opener: %s + Space + path or keywords",
	HelpFolderSub:         "Supports /c/xxx & C:\\xxx completion, press / to drill down, fzf history (max 100, saved on clean exit)",
	HelpServiceTitleFmt:   "Windows Services: %s + Space + filter",
	HelpServiceSub:        "Supports status:running|stopped|paused and startup:auto|manual|disabled; Enter toggle, Ctrl+R restart, Ctrl+Shift+S services, Ctrl+Shift+Enter UAC",
	HelpConfigTitle:       "Hotkeys, Config & Logs (portable executable directory)",
	HelpConfigSubFmt:      "Global hotkey %s; customize prefixes & language in quick.json",
	HelpBadgeCmd:          "Cmd",
	HelpBadgeCfg:          "Config",

	TrayOpen:                        "Open Quick",
	TrayRefresh:                     "Refresh Programs & Services",
	TrayOpenConfig:                  "Open Config (quick.json)",
	TrayReloadConfig:                "Reload Config",
	TrayOpenLog:                     "Open Log (quick.log)",
	TrayOpenAppDir:                  "Open App Directory",
	TrayKeyboardMenu:                "Keyboard Remapping",
	TrayKeyboardEnabled:             "Enable Keyboard Remapping",
	TrayKeyboardElevated:            "Cover Elevated Windows",
	TrayKeyboardElevatedUnavailable: "Cover Elevated Windows (Not applicable)",
	TrayLogin:                       "Open at Login",
	TrayLanguage:                    "Language (语言)",
	TrayLangZH:                      "简体中文",
	TrayLangEN:                      "English",
	TrayQuit:                        "Quit",
	StatusConfigReloaded:            "Configuration reloaded",
	StatusConfigInvalidFmt:          "Config parse failed, using defaults: %s",
	StatusKeyboardOn:                "Keyboard remapping enabled",
	StatusKeyboardOff:               "Keyboard remapping disabled",
	DialogErrTitle:                  "Quick Startup Error",
}

// Text returns the localized string table for lang.
func Text(lang Lang) Strings {
	if lang == LangEN {
		return enStrings
	}
	return zhStrings
}

// ServiceState returns the localized label for a canonical service state.
func (s Strings) ServiceState(state string) string {
	switch state {
	case "running":
		return s.StateRunning
	case "stopped":
		return s.StateStopped
	case "paused":
		return s.StatePaused
	case "pending":
		return s.StatePending
	default:
		return s.StateUnknown
	}
}

// ServiceStartup returns the localized label for a canonical startup type.
func (s Strings) ServiceStartup(startup string) string {
	switch startup {
	case "automatic":
		return s.StartupAuto
	case "manual":
		return s.StartupManual
	case "disabled":
		return s.StartupDisabled
	default:
		return s.StartupUnknown
	}
}

// ServiceSubtitle formats a localized service subtitle line.
func (s Strings) ServiceSubtitle(name, startup string) string {
	return fmt.Sprintf(s.ServiceSubtitleFmt, name, s.ServiceStartup(startup))
}

package launcher

// ResultKind identifies which provider produced a search result.
type ResultKind string

const (
	KindProgram ResultKind = "program"
	KindService ResultKind = "service"
	KindFile    ResultKind = "file"
	KindFolder  ResultKind = "folder"
	KindHelp    ResultKind = "help"
	KindCommand ResultKind = "command"
	KindNotice  ResultKind = "notice"
)

// ActionID identifies an executable action on a result item.
type ActionID string

const (
	ActionPrimary          ActionID = "primary"
	ActionRunAsAdmin       ActionID = "run_as_admin"
	ActionOpenFolder       ActionID = "open_folder"
	ActionCopyPath         ActionID = "copy_path"
	ActionRestart          ActionID = "restart"
	ActionOpenServices     ActionID = "open_services"
	ActionLaunchEverything ActionID = "launch_everything"
)

// ActionButton describes an inline action button shown on a selected row.
type ActionButton struct {
	ID       ActionID
	Label    string
	Shortcut string
	Tooltip  string
}

// Result represents a single searchable item rendered in the launcher list.
type Result struct {
	ID           string
	Kind         ResultKind
	Title        string
	Subtitle     string
	Badge        string
	Path         string
	ServiceName  string
	ServiceState string
	StartType    string
	IsDir        bool
	IsUWP        bool
	Score        int
	Actions      []ActionButton
}

// Mode represents the active search domain parsed from the input query.
type Mode int

const (
	ModeBlank Mode = iota
	ModeProgram
	ModeService
	ModeFile
	ModeFolder
	ModeHelp
	ModeCommand
)

// ParsedQuery holds the resolved mode and normalized query text.
type ParsedQuery struct {
	Mode Mode
	Term string
	Raw  string
}

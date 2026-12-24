package launcher

import (
	"cmp"
	"slices"
	"strings"
)

// Prefixes defines the command prefixes used to route queries to each search mode.
type Prefixes struct {
	File    string
	Folder  string
	Window  string
	Service string
	Program string
	Help    string
}

// DefaultPrefixes returns the built-in prefixes (/f files, /d folder, /s services, /w windows, . programs, /help help).
func DefaultPrefixes() Prefixes {
	return Prefixes{
		File:    "/f",
		Folder:  "/d",
		Service: "/s",
		Window:  "/w",
		Program: ".",
		Help:    "/help",
	}
}

type prefixRule struct {
	prefix string
	mode   Mode
}

// ParseQuery resolves queries using the default command prefixes (/f, /d, /s, /w, .).
func ParseQuery(raw string) ParsedQuery {
	return ParseQueryWithPrefixes(raw, DefaultPrefixes())
}

// ParseQueryWithPrefixes resolves configurable command prefixes:
//   - Window (default "/w") routes to open windows
//   - Service (default "/s") routes to Windows services
//   - File (default "/f") routes to Everything file search
//   - Folder (default "/d") routes to directory opener & history
//   - Program (default ".") or no prefix routes to installed programs + PATH
//
// Empty input (or the Program prefix with no search term) resolves to ModeBlank.
func ParseQueryWithPrefixes(raw string, p Prefixes) ParsedQuery {
	trimmed := strings.TrimLeft(raw, " \t")
	if trimmed == "" {
		return ParsedQuery{Mode: ModeBlank, Raw: raw}
	}

	rules := buildPrefixRules(p)
	for _, r := range rules {
		term, ok := matchPrefix(trimmed, r.prefix)
		if !ok {
			continue
		}
		if r.mode == ModeProgram && term == "" {
			return ParsedQuery{Mode: ModeBlank, Raw: raw}
		}
		return ParsedQuery{
			Mode: r.mode,
			Term: term,
			Raw:  raw,
		}
	}

	if isCommandCandidate(trimmed, rules) {
		return ParsedQuery{
			Mode: ModeCommand,
			Term: trimmed,
			Raw:  raw,
		}
	}

	term := strings.TrimSpace(trimmed)
	if term == "" {
		return ParsedQuery{Mode: ModeBlank, Raw: raw}
	}
	return ParsedQuery{
		Mode: ModeProgram,
		Term: term,
		Raw:  raw,
	}
}

func isCommandCandidate(trimmed string, rules []prefixRule) bool {
	if !strings.HasPrefix(trimmed, "/") {
		return false
	}
	for _, r := range rules {
		if RequiresSpace(r.prefix) && strings.HasPrefix(r.prefix, trimmed) {
			return true
		}
	}
	return false
}

func buildPrefixRules(p Prefixes) []prefixRule {
	def := DefaultPrefixes()
	if strings.TrimSpace(p.Service) == "" {
		p.Service = def.Service
	}
	if strings.TrimSpace(p.File) == "" {
		p.File = def.File
	}
	if strings.TrimSpace(p.Folder) == "" {
		p.Folder = def.Folder
	}
	if strings.TrimSpace(p.Window) == "" {
		p.Window = def.Window
	}
	if strings.TrimSpace(p.Help) == "" {
		p.Help = def.Help
	}

	var rules []prefixRule
	add := func(pfx string, mode Mode) {
		pfx = strings.TrimSpace(pfx)
		if pfx != "" {
			rules = append(rules, prefixRule{prefix: pfx, mode: mode})
		}
	}
	add(p.Service, ModeService)
	add(p.File, ModeFile)
	add(p.Folder, ModeFolder)
	add(p.Program, ModeProgram)
	add(p.Help, ModeHelp)
	add(p.Window, ModeWindow)

	// Match longer prefixes first so custom prefixes like "/ff" win over "/f".
	slices.SortStableFunc(rules, func(a, b prefixRule) int {
		return cmp.Compare(len(b.prefix), len(a.prefix))
	})
	return rules
}

func matchPrefix(trimmed, prefix string) (string, bool) {
	if !strings.HasPrefix(trimmed, prefix) {
		return "", false
	}
	rest := trimmed[len(prefix):]
	if RequiresSpace(prefix) {
		// Slash or alphanumeric-ending prefixes (e.g. /f, /d, /s) require a trailing
		// space/tab to activate, preventing accidental triggers while still typing.
		if rest == "" || (rest[0] != ' ' && rest[0] != '\t') {
			return "", false
		}
	}
	return strings.TrimSpace(rest), true
}

// RequiresSpace reports whether a command prefix needs a following whitespace character to activate.
func RequiresSpace(prefix string) bool {
	if prefix == "" {
		return false
	}
	return strings.HasPrefix(prefix, "/") || isASCIIAlphaNum(prefix[len(prefix)-1])
}

func isASCIIAlphaNum(b byte) bool {
	return ('a' <= b && b <= 'z') || ('A' <= b && b <= 'Z') || ('0' <= b && b <= '9')
}

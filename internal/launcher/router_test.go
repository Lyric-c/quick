package launcher

import "testing"

func TestParseQuery(t *testing.T) {
	tests := []struct {
		raw      string
		wantMode Mode
		wantTerm string
	}{
		{"", ModeBlank, ""},
		{"   ", ModeBlank, ""},
		{".", ModeBlank, ""},
		{".   ", ModeBlank, ""},
		{".code", ModeProgram, "code"},
		{". code", ModeProgram, "code"},
		{"notepad", ModeProgram, "notepad"},
		{"  cmd  ", ModeProgram, "cmd"},
		// Incomplete "/" space-activated commands route to ModeCommand for command suggestions.
		{"/", ModeCommand, "/"},
		{"/s", ModeCommand, "/s"},
		{"/w", ModeCommand, "/w"},
		{"/w ", ModeWindow, ""},
		{"/w chrome", ModeWindow, "chrome"},
		{"/s ", ModeService, ""},
		{"/s   ", ModeService, ""},
		{"/s spooler", ModeService, "spooler"},
		{"/s status:running", ModeService, "status:running"},
		{"/s status:running spool", ModeService, "status:running spool"},
		{"/f", ModeCommand, "/f"},
		{"/f ", ModeFile, ""},
		{"/f   ", ModeFile, ""},
		{"/f readme.md", ModeFile, "readme.md"},
		{"/f/c/code", ModeProgram, "/f/c/code"},
		{"/f /c/code", ModeFile, "/c/code"},
		{"/d", ModeCommand, "/d"},
		{"/d ", ModeFolder, ""},
		{"/d /c/code/quick", ModeFolder, "/c/code/quick"},
		{"/d/c/code/quick", ModeProgram, "/d/c/code/quick"},
		{"/d quick", ModeFolder, "quick"},
		{"/desktop", ModeProgram, "/desktop"},
		// "/c" is not a built-in command; like other unknown slash input it falls back to program search.
		{"/c", ModeProgram, "/c"},
		{"/c foo", ModeProgram, "/c foo"},
		{"/h", ModeCommand, "/h"},
		{"/help", ModeCommand, "/help"},
		{"/help ", ModeHelp, ""},
		{"/help everything", ModeHelp, "everything"},
	}

	for _, tc := range tests {
		got := ParseQuery(tc.raw)
		if got.Mode != tc.wantMode || got.Term != tc.wantTerm {
			t.Errorf("ParseQuery(%q) = (%v, %q), want (%v, %q)", tc.raw, got.Mode, got.Term, tc.wantMode, tc.wantTerm)
		}
	}
}

func TestParseQueryWithCustomPrefixes(t *testing.T) {
	custom := Prefixes{
		File:    "@",
		Folder:  "_",
		Service: "!",
		Program: ".",
		Help:    "?",
	}
	tests := []struct {
		raw      string
		wantMode Mode
		wantTerm string
	}{
		{"!status:running", ModeService, "status:running"},
		{"@main.go", ModeFile, "main.go"},
		{"_/f/co", ModeFolder, "/f/co"},
		{".code", ModeProgram, "code"},
		{"?dir", ModeHelp, "dir"},
	}
	for _, tc := range tests {
		got := ParseQueryWithPrefixes(tc.raw, custom)
		if got.Mode != tc.wantMode || got.Term != tc.wantTerm {
			t.Errorf("ParseQueryWithPrefixes(%q) = (%v, %q), want (%v, %q)", tc.raw, got.Mode, got.Term, tc.wantMode, tc.wantTerm)
		}
	}

	overlap := Prefixes{File: "/ff", Folder: "/f", Service: "/svc", Program: "", Help: "/help"}
	if got := ParseQueryWithPrefixes("/ff readme", overlap); got.Mode != ModeFile || got.Term != "readme" {
		t.Errorf("longest prefix match failed: got (%v, %q)", got.Mode, got.Term)
	}
	if got := ParseQueryWithPrefixes("/f /c", overlap); got.Mode != ModeFolder || got.Term != "/c" {
		t.Errorf("folder prefix match failed: got (%v, %q)", got.Mode, got.Term)
	}
	if got := ParseQueryWithPrefixes("/ff", overlap); got.Mode != ModeCommand || got.Term != "/ff" {
		t.Errorf("incomplete slash command without space should yield ModeCommand: got (%v, %q)", got.Mode, got.Term)
	}
}

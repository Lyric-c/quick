//go:build windows

package winapi

import (
	"fmt"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

// ShellExecute invokes Windows ShellExecuteW with optional verb, args, and working directory.
func ShellExecute(verb, file, args, dir string) error {
	var verbPtr, filePtr, argsPtr, dirPtr *uint16
	var err error
	if verb != "" {
		if verbPtr, err = windows.UTF16PtrFromString(verb); err != nil {
			return err
		}
	}
	if filePtr, err = windows.UTF16PtrFromString(file); err != nil {
		return err
	}
	if args != "" {
		if argsPtr, err = windows.UTF16PtrFromString(args); err != nil {
			return err
		}
	}
	if dir != "" {
		if dirPtr, err = windows.UTF16PtrFromString(dir); err != nil {
			return err
		}
	}
	return windows.ShellExecute(0, verbPtr, filePtr, argsPtr, dirPtr, windows.SW_SHOWNORMAL)
}

// OpenProgram launches an executable, shortcut, document, or shell item.
func OpenProgram(path string) error {
	dir := ""
	if !strings.HasPrefix(strings.ToLower(path), "shell:") {
		dir = filepath.Dir(path)
	}
	return ShellExecute("open", path, "", dir)
}

// RunAsAdmin launches an executable or shortcut with UAC elevation ("runas" verb).
func RunAsAdmin(path, args string) error {
	dir := ""
	if !strings.HasPrefix(strings.ToLower(path), "shell:") {
		dir = filepath.Dir(path)
	}
	return ShellExecute("runas", path, args, dir)
}

// OpenContainingFolder opens Windows Explorer and selects the target file.
func OpenContainingFolder(path string) error {
	return ShellExecute("open", "explorer.exe", fmt.Sprintf(`/select,"%s"`, path), "")
}

// OpenNewExplorerWindow opens a directory in a new Windows Explorer window.
func OpenNewExplorerWindow(path string) error {
	return ShellExecute("open", "explorer.exe", fmt.Sprintf(`/n,"%s"`, path), "")
}

// OpenServicesMSC opens the Windows Services management console.
func OpenServicesMSC() error {
	return ShellExecute("open", "services.msc", "", "")
}

// IsElevated reports whether the current process is running with elevated UAC privileges.
func IsElevated() bool {
	return windows.GetCurrentProcessToken().IsElevated()
}

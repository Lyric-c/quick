//go:build !windows

package everything

// IsRunning reports whether an Everything IPC window is active (Windows only).
func IsRunning() bool {
	return false
}

// Search queries running Everything via IPC (Windows only).
func Search(query string, maxResults int) ([]Item, error) {
	return nil, ErrNotRunning
}

// FindExecutable locates an installed Everything binary (Windows only).
func FindExecutable() string {
	return ""
}

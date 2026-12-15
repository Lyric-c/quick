//go:build !windows

package winapi

// ExtractShellIconPNG returns Explorer/Everything file-type icons on Windows.
func ExtractShellIconPNG(path string, isDir bool) ([]byte, error) {
	return nil, errUnsupported
}

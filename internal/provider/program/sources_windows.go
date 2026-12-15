//go:build windows

package program

import (
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
	"win-quick/internal/provider/pathprog"
)

func collectAllPrograms(fetchUWP InstalledAppProvider) []Entry {
	shortcuts := ScanShortcutDirs(shortcutRoots())
	appPaths := scanAppPaths()
	var uwp []Entry
	if fetchUWP != nil {
		if apps, err := fetchUWP(); err == nil {
			for _, app := range apps {
				if app.Name == "" || app.Path == "" {
					continue
				}
				uwp = append(uwp, Entry{
					Name:   app.Name,
					Path:   app.Path,
					Source: SourceUWP,
					IsUWP:  true,
				})
			}
		}
	}

	var pathEntries []Entry
	for _, p := range pathprog.ScanEnv() {
		pathEntries = append(pathEntries, Entry{
			Name:   p.FileName,
			Path:   p.Path,
			Ext:    p.Ext,
			Source: SourcePATH,
		})
	}

	return MergeEntries(shortcuts, appPaths, uwp, pathEntries)
}

func shortcutRoots() []string {
	var roots []string
	if pd := os.Getenv("ProgramData"); pd != "" {
		roots = append(roots, filepath.Join(pd, "Microsoft", "Windows", "Start Menu", "Programs"))
	}
	if ad := os.Getenv("AppData"); ad != "" {
		roots = append(roots, filepath.Join(ad, "Microsoft", "Windows", "Start Menu", "Programs"))
	}
	if pub := os.Getenv("PUBLIC"); pub != "" {
		roots = append(roots, filepath.Join(pub, "Desktop"))
	}
	if up := os.Getenv("USERPROFILE"); up != "" {
		roots = append(roots, filepath.Join(up, "Desktop"))
	}
	return roots
}

func scanAppPaths() []Entry {
	const subPath = `SOFTWARE\Microsoft\Windows\CurrentVersion\App Paths`
	var out []Entry
	seen := make(map[string]struct{})

	for _, hive := range []registry.Key{registry.LOCAL_MACHINE, registry.CURRENT_USER} {
		k, err := registry.OpenKey(hive, subPath, registry.READ)
		if err != nil {
			continue
		}
		names, err := k.ReadSubKeyNames(-1)
		if err == nil {
			for _, sub := range names {
				sk, err := registry.OpenKey(k, sub, registry.READ)
				if err != nil {
					continue
				}
				rawVal, _, err := sk.GetStringValue("")
				_ = sk.Close()
				if err != nil || strings.TrimSpace(rawVal) == "" {
					continue
				}
				expanded, err := registry.ExpandString(rawVal)
				if err == nil && expanded != "" {
					rawVal = expanded
				}
				exePath := strings.TrimSpace(strings.Trim(rawVal, `"`))
				if exePath == "" {
					continue
				}
				info, err := os.Stat(exePath)
				if err != nil || info.IsDir() {
					continue
				}
				key := strings.ToLower(exePath)
				if _, ok := seen[key]; ok {
					continue
				}
				seen[key] = struct{}{}

				ext := filepath.Ext(sub)
				name := strings.TrimSuffix(sub, ext)
				if name == "" {
					name = strings.TrimSuffix(filepath.Base(exePath), filepath.Ext(exePath))
				}
				out = append(out, Entry{
					Name:   name,
					Path:   exePath,
					Ext:    strings.ToLower(filepath.Ext(exePath)),
					Source: SourceAppPath,
				})
			}
		}
		_ = k.Close()
	}
	return out
}

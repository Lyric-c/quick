//go:build !windows

package program

import "win-quick/internal/provider/pathprog"

func collectAllPrograms(fetchUWP InstalledAppProvider) []Entry {
	var out []Entry
	if fetchUWP != nil {
		if apps, err := fetchUWP(); err == nil {
			for _, app := range apps {
				out = append(out, Entry{
					Name:   app.Name,
					Path:   app.Path,
					Source: SourceUWP,
					IsUWP:  true,
				})
			}
		}
	}
	for _, p := range pathprog.ScanEnv() {
		out = append(out, Entry{
			Name:   p.FileName,
			Path:   p.Path,
			Ext:    p.Ext,
			Source: SourcePATH,
		})
	}
	return MergeEntries(out)
}

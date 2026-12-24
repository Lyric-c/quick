package ui

import (
	"bytes"
	"container/list"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/egoist/mygo"
	mui "github.com/egoist/mygo/ui"
	"quick/internal/applog"
	"quick/internal/launcher"
	"quick/internal/winapi"
)

const (
	maxIconCache       = 256
	maxConcurrentIcons = 4
)

type iconEntry struct {
	key string
	bmp *mui.Bitmap
}

type iconCache struct {
	mu       sync.Mutex
	max      int
	items    map[string]*list.Element
	order    *list.List
	inFlight map[string]bool
	active   int
	pending  []iconJob
}

func newIconCache(maxEntries int) *iconCache {
	return &iconCache{
		max:      maxEntries,
		items:    make(map[string]*list.Element),
		order:    list.New(),
		inFlight: make(map[string]bool),
	}
}

func (c *iconCache) get(key string) (*mui.Bitmap, bool) {
	if c == nil {
		return nil, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	el, ok := c.items[key]
	if !ok {
		return nil, false
	}
	c.order.MoveToFront(el)
	return el.Value.(*iconEntry).bmp, true
}

func (c *iconCache) put(key string, bmp *mui.Bitmap) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if el, ok := c.items[key]; ok {
		el.Value.(*iconEntry).bmp = bmp
		c.order.MoveToFront(el)
		return
	}
	el := c.order.PushFront(&iconEntry{key: key, bmp: bmp})
	c.items[key] = el
	for c.order.Len() > c.max {
		oldest := c.order.Back()
		if oldest == nil {
			break
		}
		c.order.Remove(oldest)
		delete(c.items, oldest.Value.(*iconEntry).key)
	}
}

func computeDisplayIconPx() int {
	scale := 1.0
	for _, d := range mygo.Screen.Displays() {
		scale = max(scale, d.ScaleFactor)
	}
	return int(iconSize * scale)
}

func (a *App) displayIconPx() int {
	if a.panel == nil {
		return iconSize
	}
	if a.iconPx <= 0 {
		a.iconPx = computeDisplayIconPx()
	}
	return a.iconPx
}

// Scheduling is confined to the UI thread. Only the running jobs own goroutines.
type iconJob struct {
	key string
	run func()
}

func (c *iconCache) discardPending() {
	for _, job := range c.pending {
		delete(c.inFlight, job.key)
	}
	c.pending = nil
}

func (c *iconCache) enqueue(job iconJob) {
	if c.inFlight[job.key] || len(c.pending) >= maxResults {
		return
	}
	c.inFlight[job.key] = true
	if c.active < maxConcurrentIcons {
		c.active++
		go job.run()
	} else {
		c.pending = append(c.pending, job)
	}
}

func (c *iconCache) finish(key string, bmp *mui.Bitmap) {
	delete(c.inFlight, key)
	c.put(key, bmp)
	if len(c.pending) == 0 {
		c.active--
		return
	}
	job := c.pending[0]
	c.pending[0] = iconJob{}
	c.pending = c.pending[1:]
	go job.run()
}

func (a *App) loadIconAsync(cacheKey string, fetch func() ([]byte, error), fallback func() ([]byte, error)) *mui.Bitmap {
	if a.panel == nil || a.icons == nil {
		return nil
	}
	if bmp, ok := a.icons.get(cacheKey); ok {
		return bmp
	}
	panel, cache := a.panel, a.icons
	cache.enqueue(iconJob{key: cacheKey, run: func() {
		var (
			data []byte
			err  error
		)
		if fetch != nil {
			data, err = fetch()
		}
		if err != nil || len(data) == 0 {
			if fallback != nil {
				fbData, fbErr := fallback()
				if fbErr == nil && len(fbData) > 0 {
					data, err = fbData, nil
				} else if fbErr != nil && err == nil {
					err = fbErr
				}
			}
		}
		var bmp *mui.Bitmap
		if err == nil && len(data) > 0 {
			bmp, err = mui.DecodeBitmap(data)
		}
		if err != nil {
			applog.Debugf("icon %q load failed: %v", cacheKey, err)
		}
		panel.Update(func() { cache.finish(cacheKey, bmp) })
	}})
	return nil
}

var (
	userHomeOnce sync.Once
	userHomeDir  string
)

func getUserHomeDir() string {
	userHomeOnce.Do(func() {
		if h, err := os.UserHomeDir(); err == nil {
			userHomeDir = strings.ToLower(filepath.Clean(h))
		}
	})
	return userHomeDir
}

func dirIconCacheKey(path string) string {
	cleaned := strings.TrimRight(filepath.Clean(path), `\/`)
	if len(cleaned) <= 2 || strings.HasSuffix(cleaned, ":") {
		return "dir:" + strings.ToLower(path)
	}
	lower := strings.ToLower(cleaned)
	home := getUserHomeDir()
	if home != "" && (lower == home || strings.ToLower(filepath.Dir(cleaned)) == home) {
		return "dir:" + lower
	}
	switch strings.ToLower(filepath.Base(cleaned)) {
	case "desktop", "downloads", "documents", "music", "pictures", "videos", "onedrive":
		return "dir:" + lower
	}
	return "dir:generic"
}

func (a *App) programIcon(path string) *mui.Bitmap {
	if path == "" || a.panel == nil {
		return nil
	}
	px := a.displayIconPx()
	return a.loadIconAsync("prog:"+strings.ToLower(path), func() ([]byte, error) {
		return mygo.Shell.FileIcon(path, px)
	}, nil)
}

func (a *App) fileResultIcon(res launcher.Result) *mui.Bitmap {
	if res.Path == "" || a.panel == nil {
		return nil
	}
	px := a.displayIconPx()
	if res.IsDir {
		cacheKey := dirIconCacheKey(res.Path)
		return a.loadIconAsync(
			cacheKey,
			func() ([]byte, error) { return winapi.ExtractShellIconPNG(res.Path, true) },
			func() ([]byte, error) { return mygo.Shell.FileIcon(res.Path, px) },
		)
	}

	ext := strings.ToLower(filepath.Ext(res.Path))
	switch ext {
	case ".exe", ".lnk", ".ico", ".url", "":
		return a.loadIconAsync(
			"file:"+strings.ToLower(res.Path),
			func() ([]byte, error) { return winapi.ExtractShellIconPNG(res.Path, false) },
			func() ([]byte, error) { return mygo.Shell.FileIcon(res.Path, px) },
		)
	default:
		return a.loadIconAsync(
			"ext:"+ext,
			func() ([]byte, error) { return winapi.ExtractShellIconPNG(res.Path, false) },
			func() ([]byte, error) { return mygo.Shell.TypeIcon(strings.TrimPrefix(ext, "."), px) },
		)
	}
}

func trayIcon() []byte {
	img := RenderAppIcon(32)
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

// RenderAppIcon renders Quick's anti-aliased magnifying-glass icon at size x size.
func RenderAppIcon(size int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	if size <= 0 {
		return img
	}
	const samples = 4
	scale := 32.0 / float64(size)
	ink := color.NRGBA{R: 79, G: 124, B: 255, A: 255}

	// Lens centered at (13, 13) with radius [7.0, 10.2], handle along y=x from (19.5, 19.5) to (25.5, 25.5).
	const (
		cx, cy    = 13.0, 13.0
		rInner    = 7.0
		rOuter    = 10.2
		handleMin = 19.2
		handleMax = 25.6
		handleW   = 1.6
	)

	for y := 0; y < size; y++ {
		for x := 0; x < size; x++ {
			hits := 0
			for sy := 0; sy < samples; sy++ {
				for sx := 0; sx < samples; sx++ {
					px := (float64(x) + (float64(sx)+0.5)/samples) * scale
					py := (float64(y) + (float64(sy)+0.5)/samples) * scale

					dx, dy := px-cx, py-cy
					dist := math.Hypot(dx, dy)
					inRing := dist >= rInner && dist <= rOuter

					// Project (px, py) onto diagonal handle segment (19.2, 19.2) -> (25.6, 25.6).
					proj := (px + py) * 0.5
					if proj < handleMin {
						proj = handleMin
					} else if proj > handleMax {
						proj = handleMax
					}
					inHandle := math.Hypot(px-proj, py-proj) <= handleW

					if inRing || inHandle {
						hits++
					}
				}
			}
			if hits > 0 {
				a := uint8(math.Round(float64(ink.A) * float64(hits) / float64(samples*samples)))
				img.SetNRGBA(x, y, color.NRGBA{R: ink.R, G: ink.G, B: ink.B, A: a})
			}
		}
	}
	return img
}

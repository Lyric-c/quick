package search

import (
	"strings"
	"sync"
	"unicode"

	"github.com/mozillazg/go-pinyin"
)

const pinyinCacheMax = 2048

type pinyinCacheStore struct {
	mu sync.Mutex
	m  map[string][]string
}

var pinyinCache = &pinyinCacheStore{m: make(map[string][]string)}

// containsNonASCII reports whether s has any rune outside the ASCII range.
func containsNonASCII(s string) bool {
	for _, r := range s {
		if r > unicode.MaxASCII {
			return true
		}
	}
	return false
}

// PinyinKeys returns the strings that should be used to match s.
// ASCII/numeric strings yield only themselves; strings containing non-ASCII
// (typically Chinese) additionally yield full pinyin and initials.
// Results are cached lazily in memory (the returned slice is shared, do not mutate).
func PinyinKeys(s string) []string {
	if !containsNonASCII(s) {
		return []string{s}
	}
	return pinyinKeysNonASCII(s)
}

func pinyinKeysNonASCII(s string) []string {
	pinyinCache.mu.Lock()
	if v, ok := pinyinCache.m[s]; ok {
		pinyinCache.mu.Unlock()
		return v
	}
	pinyinCache.mu.Unlock()

	args := pinyin.NewArgs()
	args.Style = pinyin.Normal
	full := strings.Join(pinyin.LazyPinyin(s, args), "")

	args2 := pinyin.NewArgs()
	args2.Style = pinyin.FirstLetter
	init := strings.Join(pinyin.LazyPinyin(s, args2), "")

	if full == "" {
		full = s
	}
	if init == "" {
		init = s
	}

	out := []string{s}
	seen := map[string]struct{}{s: {}}
	for _, k := range []string{full, init} {
		if k == "" {
			continue
		}
		if _, ok := seen[k]; ok {
			continue
		}
		seen[k] = struct{}{}
		out = append(out, k)
	}
	pinyinCache.mu.Lock()
	if len(pinyinCache.m) >= pinyinCacheMax {
		// Evict roughly half the cache instead of wiping all entries at once.
		target := pinyinCacheMax / 2
		for k := range pinyinCache.m {
			if len(pinyinCache.m) <= target {
				break
			}
			delete(pinyinCache.m, k)
		}
	}
	pinyinCache.m[s] = out
	pinyinCache.mu.Unlock()
	return out
}

// ScorePinyin returns the best fzf score of query against s or its pinyin keys.
func ScorePinyin(s, query string) (int, bool) {
	return Prepare(query).ScorePinyin(s)
}

// ScorePinyin returns the best fzf score of the prepared query against s or its pinyin keys.
func (q PreparedQuery) ScorePinyin(s string) (int, bool) {
	if q.Empty() {
		return 0, true
	}
	if !containsNonASCII(s) {
		return q.Score(s)
	}
	best := 0
	ok := false
	for _, key := range pinyinKeysNonASCII(s) {
		if sc, matched := q.Score(key); matched {
			if !ok || sc > best {
				best = sc
				ok = true
			}
		}
	}
	if !ok {
		return 0, false
	}
	return best, true
}

package search

import (
	"strings"
	"sync"
	"unicode"

	"github.com/mozillazg/go-pinyin"
)

var pinyinCache sync.Map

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
	if v, ok := pinyinCache.Load(s); ok {
		return v.([]string)
	}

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
	pinyinCache.Store(s, out)
	return out
}

// ScorePinyin returns the best fzf score of query against any of s's match keys.
func ScorePinyin(s, query string) (int, bool) {
	best := 0
	ok := false
	for _, key := range PinyinKeys(s) {
		if sc, matched := ScoreText(key, query); matched {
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
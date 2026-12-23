package search

import (
	"strings"
	"sync"
	"unicode"
)

const (
	scoreMatch       = 16
	bonusBoundary    = 16
	bonusFirstChar   = 14
	bonusCamel       = 14
	bonusConsecutive = 24
	penaltyGapStart  = 5
	penaltyGapExt    = 2
)

// PreparedQuery holds a query pre-parsed for scoring many candidates.
// Scores are identical to ScoreText, but the query is normalized once.
type PreparedQuery struct {
	terms [][]rune
	multi bool
}

// Prepare parses and lowercases query text for repeated Score/ScorePinyin calls.
func Prepare(query string) PreparedQuery {
	q := strings.TrimSpace(query)
	if q == "" {
		return PreparedQuery{}
	}
	fields := strings.Fields(q)
	if len(fields) <= 1 {
		return PreparedQuery{terms: [][]rune{[]rune(strings.ToLower(q))}}
	}
	terms := make([][]rune, len(fields))
	for i, term := range fields {
		terms[i] = []rune(strings.ToLower(term))
	}
	return PreparedQuery{terms: terms, multi: true}
}

// Empty reports whether the query has no search text.
func (q PreparedQuery) Empty() bool { return len(q.terms) == 0 }

// Score computes an fzf-style relevance score for query against candidate.
// Space-separated terms must all match. Higher score indicates a better match.
func (q PreparedQuery) Score(candidate string) (int, bool) {
	if q.Empty() {
		return 0, true
	}
	orig := strings.TrimSpace(candidate)
	if orig == "" {
		return 0, false
	}
	if !q.multi {
		return scoreFzfTerm(orig, q.terms[0])
	}
	total := 0
	for _, term := range q.terms {
		s, ok := scoreFzfTerm(orig, term)
		if !ok {
			return 0, false
		}
		total += s
	}
	return total / len(q.terms), true
}

// ScoreText computes an fzf-style relevance score for query against candidate.
// Space-separated terms must all match. Higher score indicates a better match.
func ScoreText(candidate, query string) (int, bool) {
	return Prepare(query).Score(candidate)
}

type scoreScratch struct {
	origRunes []rune
	candRunes []rune
	bonus     []int
	prev      []int
	curr      []int
}

var scoreScratchPool = sync.Pool{
	New: func() any { return &scoreScratch{} },
}

func scoreFzfTerm(orig string, qRunes []rune) (int, bool) {
	m := len(qRunes)
	if m == 0 {
		return 0, true
	}
	// Every rune occupies at least 1 byte, so reject impossible candidates before decoding.
	if len(orig) < m {
		return 0, false
	}

	sc := scoreScratchPool.Get().(*scoreScratch)
	defer scoreScratchPool.Put(sc)

	origRunes := sc.origRunes[:0]
	for _, r := range orig {
		origRunes = append(origRunes, r)
	}
	sc.origRunes = origRunes
	n := len(origRunes)
	if m > n {
		return 0, false
	}

	// Cap DP length on extremely long strings to keep O(m*n) bounded.
	nDP := n
	if nDP > 512 {
		nDP = 512
	}
	if m > nDP {
		return 0, false
	}

	candRunes := sc.candRunes[:0]
	for _, r := range origRunes[:nDP] {
		candRunes = append(candRunes, unicode.ToLower(r))
	}
	sc.candRunes = candRunes

	// Fast subsequence pre-check over the same window DP scans.
	if !isSubsequence(candRunes, qRunes) {
		return 0, false
	}

	// Exact & prefix fast bonuses on top of DP so exact/prefix always win ties.
	extra := 0
	if n == m && runesEqual(candRunes, qRunes) {
		extra = 500
	} else if n > m && runesEqual(candRunes[:m], qRunes) {
		extra = 250 - min(n-m, 80)
	}

	// Compute position bonuses for candidate runes.
	bonus := ensureInts(&sc.bonus, nDP)
	for i := 0; i < nDP; i++ {
		switch {
		case i == 0:
			bonus[i] = bonusFirstChar
		case isBoundaryRune(origRunes[i-1], origRunes[i]):
			if isSepRune(origRunes[i-1]) {
				bonus[i] = bonusBoundary
			} else {
				bonus[i] = bonusCamel
			}
		default:
			bonus[i] = 0
		}
	}

	const negInf = -1 << 29
	// dp[j] = best score matching qRunes[0..i] ending at candRunes[j]
	// bestPrev[j] = max_{k <= j} dp_prev[k]
	prev := ensureInts(&sc.prev, nDP)
	curr := ensureInts(&sc.curr, nDP)

	for j := 0; j < nDP; j++ {
		if candRunes[j] == qRunes[0] {
			prev[j] = scoreMatch + bonus[j]
		} else {
			prev[j] = negInf
		}
	}

	for i := 1; i < m; i++ {
		qr := qRunes[i]
		bestGap := negInf
		for j := 0; j < nDP; j++ {
			curr[j] = negInf
			if j > 0 {
				// Transition from best previous match with a gap ending before j.
				if prev[j-1] > negInf/2 {
					candGap := prev[j-1] - penaltyGapStart
					if candGap > bestGap {
						bestGap = candGap
					}
				}
			}
			if candRunes[j] == qr {
				// Option 1: consecutive match from j-1.
				best := negInf
				if j > 0 && prev[j-1] > negInf/2 {
					consecBonus := max(bonus[j], bonusConsecutive)
					best = prev[j-1] + scoreMatch + consecBonus
				}
				// Option 2: non-consecutive match from best earlier position.
				if bestGap > negInf/2 {
					gapped := bestGap + scoreMatch + bonus[j]
					if gapped > best {
						best = gapped
					}
				}
				curr[j] = best
			}
			if bestGap > negInf/2 {
				bestGap -= penaltyGapExt
			}
		}
		prev, curr = curr, prev
	}

	best := negInf
	for j := 0; j < nDP; j++ {
		if prev[j] > best {
			best = prev[j]
		}
	}
	if best <= negInf/2 {
		return 0, false
	}
	// Keep score positive while preserving relative ranking.
	return max(1, best+extra), true
}

func ensureInts(buf *[]int, n int) []int {
	if cap(*buf) < n {
		*buf = make([]int, n)
	} else {
		*buf = (*buf)[:n]
	}
	return *buf
}

func runesEqual(a, b []rune) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func isSubsequence(cand, q []rune) bool {
	qi := 0
	for _, r := range cand {
		if r == q[qi] {
			qi++
			if qi == len(q) {
				return true
			}
		}
	}
	return false
}

func isBoundaryRune(prev, curr rune) bool {
	if isSepRune(prev) {
		return true
	}
	return unicode.IsLower(prev) && unicode.IsUpper(curr)
}

func isSepRune(r rune) bool {
	switch r {
	case ' ', '-', '_', '.', '/', '\\', ':':
		return true
	}
	return false
}

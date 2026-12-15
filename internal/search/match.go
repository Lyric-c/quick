package search

import (
	"strings"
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

// ScoreText computes an fzf-style relevance score for query against candidate.
// Space-separated terms must all match. Higher score indicates a better match.
func ScoreText(candidate, query string) (int, bool) {
	orig := strings.TrimSpace(candidate)
	q := strings.TrimSpace(query)
	if q == "" {
		return 0, true
	}
	if orig == "" {
		return 0, false
	}

	terms := strings.Fields(q)
	if len(terms) <= 1 {
		return scoreFzfTerm(orig, q)
	}

	total := 0
	for _, term := range terms {
		s, ok := scoreFzfTerm(orig, term)
		if !ok {
			return 0, false
		}
		total += s
	}
	return total / len(terms), true
}

func scoreFzfTerm(orig, term string) (int, bool) {
	origRunes := []rune(orig)
	candRunes := make([]rune, len(origRunes))
	for i, r := range origRunes {
		candRunes[i] = unicode.ToLower(r)
	}
	qRunes := []rune(strings.ToLower(term))

	m := len(qRunes)
	n := len(candRunes)
	if m == 0 {
		return 0, true
	}
	if m > n {
		return 0, false
	}

	// Fast subsequence pre-check before DP.
	if !isSubsequence(candRunes, qRunes) {
		return 0, false
	}

	// Exact & prefix fast bonuses on top of DP so exact/prefix always win ties.
	candLower := string(candRunes)
	termLower := string(qRunes)
	extra := 0
	if candLower == termLower {
		extra = 500
	} else if strings.HasPrefix(candLower, termLower) {
		extra = 250 - min(n-m, 80)
	}

	// Compute position bonuses for candidate runes.
	bonus := make([]int, n)
	for i := 0; i < n; i++ {
		if i == 0 {
			bonus[i] = bonusFirstChar
		} else if isBoundaryRune(origRunes[i-1], origRunes[i]) {
			if isSepRune(origRunes[i-1]) {
				bonus[i] = bonusBoundary
			} else {
				bonus[i] = bonusCamel
			}
		}
	}

	// Cap DP length on extremely long strings to keep O(m*n) bounded.
	if n > 512 {
		n = 512
		candRunes = candRunes[:n]
	}

	const negInf = -1 << 29
	// dp[j] = best score matching qRunes[0..i] ending at candRunes[j]
	// bestPrev[j] = max_{k <= j} dp_prev[k]
	prev := make([]int, n)
	curr := make([]int, n)

	for j := 0; j < n; j++ {
		if candRunes[j] == qRunes[0] {
			prev[j] = scoreMatch + bonus[j]
		} else {
			prev[j] = negInf
		}
	}

	for i := 1; i < m; i++ {
		qr := qRunes[i]
		bestGap := negInf
		for j := 0; j < n; j++ {
			curr[j] = negInf
			if j > 0 {
				// Transition from best previous match with a gap ending before j.
				if prev[j-1] > negInf/2 {
					candGap := prev[j-1] - penaltyGapStart
					if candGap > bestGap {
						bestGap = candGap
					}
				}
				if bestGap > negInf/2 && j > 1 {
					// If we extended bestGap from earlier, pay extension penalty.
					_ = bestGap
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
	for j := 0; j < n; j++ {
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

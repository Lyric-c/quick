package search

import "testing"

func TestScoreTextFzfStyle(t *testing.T) {
	// F:\code\win-quick should match "coquic" via fzf-style cross-segment subsequence.
	s, ok := ScoreText(`F:\code\win-quick`, "coquic")
	if !ok || s <= 0 {
		t.Fatalf("expected coquic to match F:\\code\\win-quick, got (%d, %v)", s, ok)
	}

	// Direct prefix/segment match should outscore loose scattered match.
	sGood, ok1 := ScoreText(`F:\code\win-quick`, "coquic")
	sLoose, ok2 := ScoreText(`F:\c\other\q\u\i\c`, "coquic")
	if !ok1 || !ok2 {
		t.Fatalf("expected both to match, got ok1=%v ok2=%v", ok1, ok2)
	}
	if sGood <= sLoose {
		t.Errorf("expected segment-consecutive match (%d) > loose match (%d)", sGood, sLoose)
	}

	// Multi-term matching.
	if _, ok := ScoreText(`F:\code\win-quick`, "code quick"); !ok {
		t.Errorf("expected multi-term 'code quick' to match F:\\code\\win-quick")
	}
	if _, ok := ScoreText(`F:\code\win-quick`, "code missing"); ok {
		t.Errorf("expected 'code missing' not to match")
	}
}

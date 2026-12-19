package search

import (
	"strings"
	"testing"
)

func TestPreparedQueryMatchesScoreText(t *testing.T) {
	candidates := []string{
		`F:\code\quick`,
		`F:\code\quick\main.go`,
		`Visual Studio Code`,
		`notepad.exe`,
		`C:\Windows\System32\cmd.exe`,
		`微信`,
		`Microsoft Store / Windows App`,
		"",
		"   ",
		`F:\` + strings.Repeat("x", 600), // long candidate beyond DP cap
	}
	queries := []string{
		"",
		"   ",
		"coquic",
		"code quick",
		"code missing",
		"main",
		"CODE",
		"visual studio",
		"vs code",
		"weixin",
		"wx",
		"quick   main",
		"a",
		"Windows",
	}
	for _, cand := range candidates {
		for _, query := range queries {
			wantScore, wantOK := ScoreText(cand, query)
			gotScore, gotOK := Prepare(query).Score(cand)
			if gotOK != wantOK || (gotOK && gotScore != wantScore) {
				t.Errorf("Prepare(%q).Score(%q) = (%d, %v), want (%d, %v)", query, cand, gotScore, gotOK, wantScore, wantOK)
			}
			wantPScore, wantPOK := ScorePinyin(cand, query)
			gotPScore, gotPOK := Prepare(query).ScorePinyin(cand)
			if gotPOK != wantPOK || (gotPOK && gotPScore != wantPScore) {
				t.Errorf("Prepare(%q).ScorePinyin(%q) = (%d, %v), want (%d, %v)", query, cand, gotPScore, gotPOK, wantPScore, wantPOK)
			}
		}
	}
}

var benchCandidates = []string{
	`F:\code\quick\main.go`,
	`F:\code\quick\README.md`,
	`C:\Windows\System32\cmd.exe`,
	`C:\Windows\System32\notepad.exe`,
	`C:\Program Files\Visual Studio Code\Code.exe`,
	`C:\Program Files\Windows Terminal\wt.exe`,
	`D:\work\docs\report-2026.xlsx`,
	`D:\projects\golang\service\scm_windows.go`,
}

func BenchmarkScoreText(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		for _, cand := range benchCandidates {
			_, _ = ScoreText(cand, "coquic")
		}
	}
}

func BenchmarkPreparedQueryScore(b *testing.B) {
	query := Prepare("coquic")
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, cand := range benchCandidates {
			_, _ = query.Score(cand)
		}
	}
}

func TestScoreTextFzfStyle(t *testing.T) {
	// F:\code\quick should match "coquic" via fzf-style cross-segment subsequence.
	s, ok := ScoreText(`F:\code\quick`, "coquic")
	if !ok || s <= 0 {
		t.Fatalf("expected coquic to match F:\\code\\quick, got (%d, %v)", s, ok)
	}

	// Direct prefix/segment match should outscore loose scattered match.
	sGood, ok1 := ScoreText(`F:\code\quick`, "coquic")
	sLoose, ok2 := ScoreText(`F:\c\other\q\u\i\c`, "coquic")
	if !ok1 || !ok2 {
		t.Fatalf("expected both to match, got ok1=%v ok2=%v", ok1, ok2)
	}
	if sGood <= sLoose {
		t.Errorf("expected segment-consecutive match (%d) > loose match (%d)", sGood, sLoose)
	}

	// Multi-term matching.
	if _, ok := ScoreText(`F:\code\quick`, "code quick"); !ok {
		t.Errorf("expected multi-term 'code quick' to match F:\\code\\quick")
	}
	if _, ok := ScoreText(`F:\code\quick`, "code missing"); ok {
		t.Errorf("expected 'code missing' not to match")
	}
}

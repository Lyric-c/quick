package applog

import (
	"bytes"
	"strings"
	"testing"
)

func TestLevelsAndDefaultWarn(t *testing.T) {
	var buf bytes.Buffer
	SetOutputForTest(&buf)
	t.Cleanup(func() {
		SetLevel(LevelWarn)
	})

	if got := NormalizeLevel(""); got != "warn" {
		t.Fatalf("NormalizeLevel(\"\") = %q, want warn", got)
	}
	if got := NormalizeLevel("WARNING"); got != "warn" {
		t.Fatalf("NormalizeLevel(WARNING) = %q, want warn", got)
	}
	if got := NormalizeLevel("Debug"); got != "debug" {
		t.Fatalf("NormalizeLevel(Debug) = %q, want debug", got)
	}

	SetLevel(LevelWarn)
	Debugf("d-msg")
	Infof("i-msg")
	Warnf("w-msg")
	Errorf("e-msg")

	out := buf.String()
	if strings.Contains(out, "d-msg") || strings.Contains(out, "i-msg") {
		t.Errorf("warn level should filter debug/info, got %q", out)
	}
	if !strings.Contains(out, "[WARN] w-msg") || !strings.Contains(out, "[ERROR] e-msg") {
		t.Errorf("warn level missing warn/error output: %q", out)
	}

	buf.Reset()
	SetLevelString("debug")
	Debugf("visible-debug")
	if !strings.Contains(buf.String(), "[DEBUG] visible-debug") {
		t.Errorf("debug level should emit debug logs, got %q", buf.String())
	}
}

package applog

import (
	"fmt"
	"io"
	"log"
	"os"
	"strings"
	"sync"
	"sync/atomic"
)

// Level represents the minimum severity emitted to the log output.
type Level int32

const (
	LevelDebug Level = iota
	LevelInfo
	LevelWarn
	LevelError
)

const DefaultLevel = "warn"

const maxLogBytes = 2 << 20 // 2 MiB

var (
	currentLevel atomic.Int32
	mu           sync.RWMutex
	logger       = log.New(os.Stderr, "", log.LstdFlags|log.Lmicroseconds)
)

func init() {
	currentLevel.Store(int32(LevelWarn))
}

// String returns the canonical lowercase level name.
func (l Level) String() string {
	switch l {
	case LevelDebug:
		return "debug"
	case LevelInfo:
		return "info"
	case LevelWarn:
		return "warn"
	case LevelError:
		return "error"
	default:
		return DefaultLevel
	}
}

func (l Level) tag() string {
	switch l {
	case LevelDebug:
		return "[DEBUG] "
	case LevelInfo:
		return "[INFO] "
	case LevelWarn:
		return "[WARN] "
	case LevelError:
		return "[ERROR] "
	default:
		return "[WARN] "
	}
}

// ParseLevel parses a log level string case-insensitively.
func ParseLevel(s string) (Level, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "debug":
		return LevelDebug, true
	case "info":
		return LevelInfo, true
	case "warn", "warning":
		return LevelWarn, true
	case "error", "err":
		return LevelError, true
	default:
		return LevelWarn, false
	}
}

// NormalizeLevel returns a canonical level name, defaulting to "warn".
func NormalizeLevel(s string) string {
	lvl, _ := ParseLevel(s)
	return lvl.String()
}

// SetLevel updates the global minimum log level safely at runtime.
func SetLevel(lvl Level) {
	if lvl < LevelDebug || lvl > LevelError {
		lvl = LevelWarn
	}
	currentLevel.Store(int32(lvl))
}

// SetLevelString parses s (defaulting to Warn) and sets the global log level.
func SetLevelString(s string) Level {
	lvl, _ := ParseLevel(s)
	SetLevel(lvl)
	return lvl
}

// GetLevel returns the currently active minimum log level.
func GetLevel() Level {
	return Level(currentLevel.Load())
}

// Init configures log output to stderr and logPath (rotating >2 MiB files to .1),
// sets the active level, and returns a cleanup function closing the log file.
func Init(logPath string, level Level) (func(), error) {
	SetLevel(level)
	if info, err := os.Stat(logPath); err == nil && info.Size() > maxLogBytes {
		backup := logPath + ".1"
		_ = os.Remove(backup)
		_ = os.Rename(logPath, backup)
	}
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return func() {}, err
	}
	mw := io.MultiWriter(os.Stderr, f)
	mu.Lock()
	logger = log.New(mw, "", log.LstdFlags|log.Lmicroseconds)
	mu.Unlock()
	log.SetOutput(mw)
	log.SetFlags(log.LstdFlags | log.Lmicroseconds)
	return func() { _ = f.Close() }, nil
}

// SetOutputForTest overrides the logger destination (primarily for unit tests).
func SetOutputForTest(w io.Writer) {
	mu.Lock()
	logger = log.New(w, "", log.LstdFlags|log.Lmicroseconds)
	mu.Unlock()
}

func output(lvl Level, format string, args ...any) {
	if Level(currentLevel.Load()) > lvl {
		return
	}
	msg := fmt.Sprintf(format, args...)
	mu.RLock()
	l := logger
	mu.RUnlock()
	_ = l.Output(3, lvl.tag()+msg)
}

// Debugf logs a message at Debug level.
func Debugf(format string, args ...any) { output(LevelDebug, format, args...) }

// Infof logs a message at Info level.
func Infof(format string, args ...any) { output(LevelInfo, format, args...) }

// Warnf logs a message at Warn level.
func Warnf(format string, args ...any) { output(LevelWarn, format, args...) }

// Errorf logs a message at Error level.
func Errorf(format string, args ...any) { output(LevelError, format, args...) }

package runtime

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/robert-rocker/umbra/pkg/umbra"
)

// runLog writes non-secret timestamped setup events to <stateDir>/setup-<UTC>.log so the TUI's
// Running/Failed/Done screens and `l` log viewer always reference a real file on disk.
type runLog struct {
	mu   sync.Mutex
	path string
	f    *os.File
}

func openRunLog(stateDir string) *runLog {
	if strings.TrimSpace(stateDir) == "" {
		return nil
	}
	if err := os.MkdirAll(stateDir, 0o755); err != nil {
		return nil
	}
	name := fmt.Sprintf("setup-%s.log", time.Now().UTC().Format("20060102T1504Z"))
	p := filepath.Join(stateDir, name)
	f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil
	}
	return &runLog{path: p, f: f}
}

func (l *runLog) Path() string {
	if l == nil {
		return ""
	}
	return l.path
}

func (l *runLog) WriteEvent(ev umbra.Event) {
	if l == nil || l.f == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	ts := time.Now().UTC().Format("15:04:05")
	msg := strings.Join(strings.Fields(ev.Message), " ")
	if ev.Seconds > 0 {
		fmt.Fprintf(l.f, "%s [%s] %s %s (%.1fs) %s\n", ts, ev.Phase, ev.ActionID, ev.Status, ev.Seconds, msg)
	} else {
		fmt.Fprintf(l.f, "%s [%s] %s %s %s\n", ts, ev.Phase, ev.ActionID, ev.Status, msg)
	}
}

func (l *runLog) Close() {
	if l == nil || l.f == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	_ = l.f.Close()
	l.f = nil
}

// AppendRunLog appends a single non-secret event line to an existing run log file.
// It is a no-op when logPath is empty or cannot be opened.
func AppendRunLog(logPath string, ev umbra.Event) {
	if strings.TrimSpace(logPath) == "" {
		return
	}
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	ts := time.Now().UTC().Format("15:04:05")
	msg := strings.Join(strings.Fields(ev.Message), " ")
	if ev.Seconds > 0 {
		fmt.Fprintf(f, "%s [%s] %s %s (%.1fs) %s\n", ts, ev.Phase, ev.ActionID, ev.Status, ev.Seconds, msg)
	} else {
		fmt.Fprintf(f, "%s [%s] %s %s %s\n", ts, ev.Phase, ev.ActionID, ev.Status, msg)
	}
}

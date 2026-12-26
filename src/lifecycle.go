package main

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// The store window reports in every few seconds. When the window closes, the store exits too,
// so the next launch starts a fresh copy with a fresh window.
var life = struct {
	sync.Mutex
	started  time.Time
	lastPing time.Time
	closing  time.Time
}{started: time.Now()}

func windowURLFile() string { return filepath.Join(dataRoot(), "window-url.txt") }

func reopenRequestFile() string { return filepath.Join(dataRoot(), "reopen-request") }

func noteAlive() {
	life.Lock()
	life.lastPing = time.Now()
	life.closing = time.Time{}
	life.Unlock()
}

func noteClosing() {
	life.Lock()
	life.closing = time.Now()
	life.Unlock()
}

func watchWindow(enabled bool, port string) {
	if !enabled {
		return
	}
	seen := false
	missing := 0
	for {
		time.Sleep(time.Second)
		if _, err := os.Stat(reopenRequestFile()); err == nil {
			_ = os.Remove(reopenRequestFile())
			if b, err := os.ReadFile(windowURLFile()); err == nil {
				_, _ = openAppWindow(strings.TrimSpace(string(b)))
			}
			missing = 0
			continue
		}
		if storeWindowVisible(port) {
			seen = true
			missing = 0
			continue
		}
		missing++
		life.Lock()
		now := time.Now()
		closed := !life.closing.IsZero() && now.Sub(life.closing) > 4*time.Second && life.lastPing.Before(life.closing)
		gone := !life.lastPing.IsZero() && now.Sub(life.lastPing) > 3*time.Minute
		life.Unlock()
		// The window was open and is now closed for a few seconds: leave.
		windowClosed := seen && missing >= 4
		// The window never appeared.
		never := !seen && now.Sub(life.started) > 3*time.Minute
		if windowClosed || closed || gone || never {
			_ = os.Remove(windowURLFile())
			os.Exit(0)
		}
	}
}

// claimOrAskReopen returns true when this copy may start. When another copy is running,
// it asks that copy to show its window again. If the other copy is on its way out, this
// copy waits for it to leave and then starts fresh.
func claimOrAskReopen() bool {
	for i := 0; i < 50; i++ {
		if singleInstance() {
			_ = os.Remove(reopenRequestFile())
			return true
		}
		if i == 0 {
			_ = os.WriteFile(reopenRequestFile(), []byte("1\n"), 0o600)
		}
		time.Sleep(200 * time.Millisecond)
	}
	return false
}

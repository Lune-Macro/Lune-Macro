//go:build windows

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"sync"
	"time"

	"lune/internal/config"
)

// Lune keeps its log in %APPDATA%\Lune\logs\lune.log (the last ~2 MB, then lune.old.log), and if
// it ever crashes, Go writes the reason to crash-<date>.txt there. Both help when the window
// closes without warning.

var (
	logMu  sync.Mutex
	logOut *os.File
)

func logDir() string {
	d := filepath.Join(config.Dir(), "logs")
	_ = os.MkdirAll(d, 0o755)
	return d
}

func logFile(kind, text string) {
	logMu.Lock()
	defer logMu.Unlock()
	if logOut == nil {
		p := filepath.Join(logDir(), "lune.log")
		if st, err := os.Stat(p); err == nil && st.Size() > 2<<20 {
			_ = os.Rename(p, filepath.Join(logDir(), "lune.old.log"))
		}
		f, err := os.OpenFile(p, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		if err != nil {
			return
		}
		logOut = f
	}
	fmt.Fprintf(logOut, "%s [%s] %s\n", time.Now().Format("2006-01-02 15:04:05"), kind, text)
}

// startCrashLog makes Go write any crash (an unhandled panic or a fatal error) to a file, since a
// windowed app has nowhere else to show it.
func startCrashLog() {
	p := filepath.Join(logDir(), "crash-"+time.Now().Format("2006-01-02-150405")+".txt")
	f, err := os.Create(p)
	if err != nil {
		return
	}
	if err := debug.SetCrashOutput(f, debug.CrashOptions{}); err != nil {
		f.Close()
		os.Remove(p)
		return
	}
	logFile("info", fmt.Sprintf("Lune %s started", Version))
	go func() { // empty crash files from clean runs are removed next start
		time.Sleep(5 * time.Second)
		matches, _ := filepath.Glob(filepath.Join(logDir(), "crash-*.txt"))
		for _, m := range matches {
			if m == p {
				continue
			}
			if st, err := os.Stat(m); err == nil && st.Size() == 0 {
				os.Remove(m)
			}
		}
	}()
}

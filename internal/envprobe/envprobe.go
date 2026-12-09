// Package envprobe points the app's stall probe at a file adb can read.
// Measurement only.
package envprobe

import (
	"bufio"
	"io"
	"log"
	"os"
	"strings"
)

// ext is the app's own directory on the phone, which adb reads and writes
// without root: the probe's log, and the flags that choose what a run
// measures.
const ext = "/storage/emulated/0/Android/data/app.mytide.music/files"

func init() {
	os.MkdirAll(ext, 0o755)
	os.Setenv("MYTIDE_PROBE", "1")
	os.Setenv("MYGO_FRAME_STATS", "all")
	readFlags(ext + "/flags.txt")
	// The engine's frame statistics go through log, which on Android goes
	// nowhere adb can read: they go to a file instead, one run each.
	if f, err := os.Create(ext + "/frame.log"); err == nil {
		log.SetOutput(io.MultiWriter(os.Stderr, f))
		log.SetFlags(log.Ltime | log.Lmicroseconds)
	}
}

// readFlags sets the environment from the key=value lines of path, so that
// a run measures something else without building the app again.
func readFlags(path string) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	s := bufio.NewScanner(f)
	for s.Scan() {
		line := strings.TrimSpace(s.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		os.Setenv(strings.TrimSpace(k), strings.TrimSpace(v))
	}
}

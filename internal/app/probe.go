package app

import (
	"fmt"
	"os"
	"time"
)

// The stall probe: with MYTIDE_PROBE set, the app appends how long the
// steps that block it took, so the seconds a page switch loses can be
// attributed instead of guessed. Temporary, for measurement only.
func probeStep(name string, start time.Time) {
	path := os.Getenv("MYTIDE_PROBE")
	if path == "" {
		return
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s %s %.1fms\n", time.Now().Format("15:04:05.000"), name, float64(time.Since(start))/float64(time.Millisecond))
}

package app

import (
	"log"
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
	// The Go runtime on Android bridges stderr to logcat (tag GoLog), so
	// adb can read the probe without the app being debuggable.
	log.Printf("probe %s %.1fms", name, float64(time.Since(start))/float64(time.Millisecond))
}

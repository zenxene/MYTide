// Package envprobe turns the engine's own frame statistics on before the
// ui package initialises, which reads them once at load. An experiment
// only: it is imported blank and first, from main.
package envprobe

import "os"

func init() {
	os.Setenv("MYGO_FRAME_STATS", "all")
	os.Setenv("MYGO_UNCAPPED", "1")
}

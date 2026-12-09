// Package envprobe points the app's stall probe at a file adb can read.
// Measurement only.
package envprobe

import "os"

func init() {
	os.Setenv("MYTIDE_PROBE", "1")
	os.Setenv("MYGO_FRAME_STATS", "all")
}

// Package envprobe points the app's stall probe at a file adb can read.
// Temporary, for measurement only.
package envprobe

import "os"

func init() {
	os.Setenv("MYTIDE_PROBE", "/data/data/app.mytide.music/files/stall.log")
}

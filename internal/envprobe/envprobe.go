// Package envprobe lets the framework pick the render scale from its own
// frame times before it loads. Android only: the desktop builds never see
// it, and with the scale left at 1 the renderer draws as it always has.
package envprobe

import "os"

func init() {
	os.Setenv("MYGO_ADAPTIVE_SCALE", "1")
}

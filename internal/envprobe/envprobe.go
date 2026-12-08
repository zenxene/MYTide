// Package envprobe asks the framework to draw at a fraction of the window
// before it loads, for a device whose GPU cannot fill the window at 60
// frames a second. An experiment: the app itself has no say yet.
package envprobe

import "os"

const renderScale = "0.7"

func init() {
	os.Setenv("MYGO_RENDER_SCALE", renderScale)
}

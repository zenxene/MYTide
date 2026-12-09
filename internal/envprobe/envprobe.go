// Package envprobe asks the framework to draw at a fraction of the window
// before it loads, and sends its log where adb can read it. An experiment.
package envprobe

import (
	"log"
	"os"
)

func init() {
	os.Setenv("MYGO_RENDER_SCALE", "0.7")
	os.Setenv("MYGO_SCALE_LOG", "/data/data/app.mytide.music/files/scale.log")
	dir := "/data/data/app.mytide.music/files"
	if err := os.MkdirAll(dir, 0o700); err == nil {
		if f, err := os.OpenFile(dir+"/frames.log", os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600); err == nil {
			log.SetOutput(f)
			os.Stdout = f
		}
	}
}

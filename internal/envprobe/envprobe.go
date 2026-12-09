// Package envprobe turns the engine's frame statistics on before it loads,
// and sends the log where adb can read it. Measurement only.
package envprobe

import (
	"log"
	"os"
)

func init() {
	os.Setenv("MYGO_FRAME_STATS", "all")
	dir := "/data/data/app.mytide.music/files"
	if err := os.MkdirAll(dir, 0o700); err == nil {
		if f, err := os.OpenFile(dir+"/frames.log", os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600); err == nil {
			log.SetOutput(f)
		}
	}
}

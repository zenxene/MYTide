// Package envprobe points the app's stall probe at a file adb can read.
// Measurement only.
package envprobe

import "os"

func init() {
	os.Setenv("MYTIDE_PROBE", "1")
	ext := "/storage/emulated/0/Android/data/app.mytide.music/files"
	os.MkdirAll(ext, 0o755)
	os.Setenv("MYGO_EGL_LOG", ext+"/egl.log")
	os.Setenv("MYGO_FRAME_STATS", "all")
}

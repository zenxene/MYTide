//go:build android

package gl

// specializeClasses has the batches separate by class, each drawn with a
// shader compiled for it, on Android. A phone's GPU spends a frame's time
// on the registers of the paths a fill never takes: the general shader
// carries the code of every kind — shadows, glyphs, images, gradients —
// and every pixel of a window pays for all of it. The desktop and the
// browser keep the one shader, as before.
const specializeClasses = true

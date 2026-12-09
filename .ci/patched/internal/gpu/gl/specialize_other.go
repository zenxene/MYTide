//go:build !android

package gl

// specializeClasses keeps the one shader elsewhere: the desktop's and the
// browser's GPUs run it at the frame's pace already, and one program is one
// path to keep correct.
const specializeClasses = false

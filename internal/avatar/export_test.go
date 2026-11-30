package avatar

import "image"

// Shrink exposes shrink to tests.
func Shrink(img image.Image, side int) image.Image { return shrink(img, side) }

// SetTestHookLocked runs fn while Set holds the row lock, until the test
// ends.
func SetTestHookLocked(fn func()) func() {
	testHookLocked = fn
	return func() { testHookLocked = nil }
}

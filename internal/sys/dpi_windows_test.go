package sys

import "testing"

// A test program has no manifest either: it starts unaware of the screens'
// scale, like the core did, and must be aware after the call.
func TestSeeRealPixels(t *testing.T) {
	if SeesRealPixels() {
		t.Skip("this test process is already aware of the screens' scale")
	}
	SeeRealPixels()
	if !SeesRealPixels() {
		t.Fatal("still unaware of the screens' scale: coordinates would be divided by it")
	}
}

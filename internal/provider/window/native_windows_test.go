//go:build windows

package window

import "testing"

func TestWindowEnumeration(t *testing.T) {
	items, err := List()
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range items {
		if w.Handle == 0 || w.PID == 0 || w.Title == "" {
			t.Fatal("invalid window metadata")
		}
	}
	if Activate(0, 0) == nil || Close(0, 0) == nil {
		t.Fatal("invalid handle accepted")
	}
}

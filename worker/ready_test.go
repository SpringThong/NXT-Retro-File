package main

import (
	"os"
	"path/filepath"
	"testing"
)

// A slow machine could read the ready file between its creation and its content.
func TestReadyFileIsNeverSeenEmpty(t *testing.T) {
	name, content := filepath.Join(t.TempDir(), "ready"), "40001\ntoken\n8080\n"
	stop, seen := make(chan struct{}), make(chan string, 1)
	go func() {
		defer close(seen)
		for {
			if b, e := os.ReadFile(name); e == nil && string(b) != content {
				seen <- string(b)
				return
			}
			select {
			case <-stop:
				return
			default:
			}
		}
	}()
	for i := 0; i < 3000; i++ {
		if e := writeReady(name, content); e != nil {
			t.Fatal(e)
		}
		os.Remove(name)
	}
	close(stop)
	if b, bad := <-seen; bad {
		t.Fatalf("incomplete ready file: %q", b)
	}
	if left, _ := os.ReadDir(filepath.Dir(name)); len(left) != 0 {
		t.Fatal("temporary file left behind", left)
	}
}

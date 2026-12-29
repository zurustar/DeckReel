package main

import (
	"os"
	"testing"
)

func TestUnsupportedTarget(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, target := range [][2]string{{"darwin", "amd64"}, {"windows", "arm64"}} {
		if build(target[0], target[1], true) == nil {
			t.Fatal(target)
		}
	}
	if _, err := os.Stat("work"); !os.IsNotExist(err) {
		t.Fatal("unexpected output")
	}
}

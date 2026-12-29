package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"strings"
	"testing"
)

// Invalid caches must stop the build before extraction or execution.
func TestOfflineRejectsInvalidInputs(t *testing.T) {
	for _, tc := range []struct{ name, arg, sum, want string }{
		{"unknown option", "-off", "", "expected -offline"},
		{"missing checksum", "-offline", "", "ffmpeg.zip.sha256"},
		{"checksum mismatch", "-offline", strings.Repeat("0", 64), "invalid cache"},
		{"damaged zip", "-offline", fmt.Sprintf("%x", sha256.Sum256([]byte("broken"))), "not a valid zip"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			old := os.Args
			defer func() { os.Args = old }()
			os.Args = []string{"buildtools", tc.arg}
			if e := os.Mkdir("work", 0700); e != nil {
				t.Fatal(e)
			}
			if e := os.WriteFile("work/ffmpeg.zip", []byte("broken"), 0600); e != nil {
				t.Fatal(e)
			}
			if tc.sum != "" {
				if e := os.WriteFile("work/ffmpeg.zip.sha256", []byte(tc.sum), 0600); e != nil {
					t.Fatal(e)
				}
			}
			defer func() {
				if got := recover(); got == nil || !strings.Contains(fmt.Sprint(got), tc.want) {
					t.Fatalf("unexpected failure: %v", got)
				}
				if _, e := os.Stat("work/DeckReel.exe"); !os.IsNotExist(e) {
					t.Fatal("unexpected executable")
				}
			}()
			buildWindows()
		})
	}
}

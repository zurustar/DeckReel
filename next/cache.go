package main

import (
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// Write through a temporary file so readers never see partial media.
func copyClip(from, to, expected string) (string, error) {
	in, e := os.Open(from)
	if e != nil {
		return "", e
	}
	defer in.Close()
	out, e := os.CreateTemp(filepath.Dir(to), "clip-*")
	if e != nil {
		return "", e
	}
	defer os.Remove(out.Name())
	h := sha256.New()
	n, e := io.Copy(io.MultiWriter(out, h), in)
	closeErr := out.Close()
	if e != nil {
		return "", e
	}
	if closeErr != nil {
		return "", closeErr
	}
	sum := fmt.Sprintf("%x", h.Sum(nil))
	if n == 0 || expected != "" && expected != sum {
		return "", fmt.Errorf("キャッシュの破損")
	}
	return sum, os.Rename(out.Name(), to)
}
func restoreClip(cached, dest string) bool {
	sum, e := os.ReadFile(cached + ".sha256")
	if e != nil || len(sum) != 64 {
		return false
	}
	_, e = copyClip(cached, dest, string(sum))
	return e == nil
}
func storeClip(src, cached string) error {
	sum, e := copyClip(src, cached, "")
	if e != nil {
		return e
	}
	return os.WriteFile(cached+".sha256", []byte(sum), 0600)
}

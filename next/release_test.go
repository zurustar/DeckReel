package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"deckreel/internal/fftools"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type fakeRelease map[string]string

func (f fakeRelease) RoundTrip(req *http.Request) (*http.Response, error) {
	suffix := strings.TrimPrefix(req.URL.String(), fftools.URL)
	b, ok := f[suffix]
	if !ok {
		return nil, errors.New("offline")
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(b))}, nil
}
func TestReleaseFailures(t *testing.T) {
	t.Setenv("LocalAppData", t.TempDir())
	a := App{ctx: t.Context()}
	old := http.DefaultTransport
	defer func() { http.DefaultTransport = old }()
	latest := "99.1"
	for _, tc := range []struct {
		name      string
		responses fakeRelease
		want      string
	}{
		{"offline", fakeRelease{}, "offline"},
		{"bad version", fakeRelease{".ver": "garbage"}, "バージョン"},
		{"changed", fakeRelease{".ver": "99.2"}, "変更"},
		{"missing checksum", fakeRelease{".ver": latest}, "offline"},
		{"bad checksum", fakeRelease{".ver": latest, ".sha256": "---"}, "SHA256"},
		{"bad download", fakeRelease{".ver": latest, ".sha256": strings.Repeat("0", 64), "": "bad"}, "SHA256"},
		{"broken archive", fakeRelease{".ver": latest, ".sha256": fmt.Sprintf("%x", sha256.Sum256([]byte("bad"))), "": "bad"}, "zip"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			http.DefaultTransport = tc.responses
			if _, e := a.UpdateTools(latest); e == nil || !strings.Contains(e.Error(), tc.want) {
				t.Fatal(e)
			}
			if s, e := a.ToolInfo(false); e != nil || s.Current != bundled {
				t.Fatal(s, e)
			}
		})
	}
	http.DefaultTransport = fakeRelease{".ver": bundled}
	if s, e := a.UpdateTools(bundled); e != nil || s.Available || s.Current != bundled {
		t.Fatal(s, e)
	}
}
func TestSwitchVersion(t *testing.T) {
	root := t.TempDir()
	if e := checkTools(t.Context(), root, "99.1"); e == nil {
		t.Fatal("missing binaries accepted")
	}
	var data bytes.Buffer
	z := zip.NewWriter(&data)
	for _, n := range fftools.Names {
		w, e := z.Create("x/bin/" + n)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = io.WriteString(w, "example"); e != nil {
			t.Fatal(e)
		}
	}
	if e := z.Close(); e != nil {
		t.Fatal(e)
	}
	r := release{"99.1", fmt.Sprintf("%x", sha256.Sum256(data.Bytes()))}
	if e := os.WriteFile(r.path(root), data.Bytes(), 0600); e != nil {
		t.Fatal(e)
	}
	reject := errors.New("version mismatch")
	if e := install(root, r, func(string) error { return reject }); !errors.Is(e, reject) || active(root).Version != bundled {
		t.Fatal(e)
	}
	check := func(dir string) error {
		for _, n := range fftools.Names {
			if b, e := os.ReadFile(filepath.Join(dir, n)); e != nil || string(b) != "example" {
				t.Fatal(e)
			}
		}
		return nil
	}
	if e := install(root, r, check); e != nil || active(root) != r {
		t.Fatal(e)
	}
	if e := install(root, r, check); e == nil {
		t.Fatal("reinstalled same version")
	}
	if e := os.WriteFile(r.path(root), []byte("corrupt"), 0600); e != nil {
		t.Fatal(e)
	}
	if active(root).Version != bundled {
		t.Fatal("corrupt version activated")
	}
	if e := install(root, r, check); e == nil {
		t.Fatal("corruption ignored")
	}
}

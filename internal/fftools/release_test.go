package fftools

import (
	"archive/zip"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type fake func(*http.Request) (*http.Response, error)

func (f fake) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func reply(t *testing.T, status int, body string) {
	old := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = old })
	http.DefaultTransport = fake(func(r *http.Request) (*http.Response, error) {
		if !strings.HasPrefix(r.URL.String(), URL) {
			t.Fatal("wrong host")
		}
		return &http.Response{StatusCode: status, Status: http.StatusText(status), Body: io.NopCloser(strings.NewReader(body)), Header: http.Header{"Location": {"http://example.invalid/"}}}, nil
	})
}
func TestMetadata(t *testing.T) {
	for _, tc := range []struct {
		name, body, want string
		code             int
	}{
		{"sha", "ABC file.zip\n", "abc", 200}, {"empty", " ", "", 200}, {"too long", strings.Repeat("1", 1025), "", 200}, {"error", "", "", 500}, {"downgrade", "", "", 302},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reply(t, tc.code, tc.body)
			got, e := Metadata(t.Context(), URL+".sha256")
			if got != tc.want || (e == nil) != (tc.want != "") {
				t.Fatal(got, e)
			}
		})
	}
}
func TestDownload(t *testing.T) {
	dst := filepath.Join(t.TempDir(), "ffmpeg.zip")
	sum := fmt.Sprintf("%x", sha256.Sum256([]byte("good")))
	reply(t, 200, "good")
	if e := Download(t.Context(), URL, dst, sum); e != nil {
		t.Fatal(e)
	}
	reply(t, 503, "fail")
	if e := Download(t.Context(), URL, dst, sum); e != nil {
		t.Fatal("cache missed")
	}
	if e := Download(t.Context(), URL, dst, strings.Repeat("0", 64)); e == nil {
		t.Fatal("http error ignored")
	}
	reply(t, 200, "bad")
	for _, bad := range []string{"", strings.Repeat("z", 64), strings.Repeat("0", 64)} {
		if e := Download(t.Context(), URL, dst, bad); e == nil || !Verify(dst, sum) {
			t.Fatal("replaced good archive")
		}
	}
	if Verify(dst, "invalid") {
		t.Fatal("invalid checksum")
	}
	if files, _ := os.ReadDir(filepath.Dir(dst)); len(files) != 1 {
		t.Fatal(files)
	}
}
func TestExtract(t *testing.T) {
	for _, missing := range []bool{false, true} {
		dir := t.TempDir()
		p := filepath.Join(dir, "archive")
		if Extract(p, dir, Names...) == nil {
			t.Fatal("missing zip")
		}
		f, e := os.Create(p)
		if e != nil {
			t.Fatal(e)
		}
		z := zip.NewWriter(f)
		for _, n := range []string{"bin/" + Names[0], "bin/" + Names[1], "other.txt"} {
			if missing && n == "bin/"+Names[1] {
				continue
			}
			w, e := z.Create("root/" + n)
			if e != nil {
				t.Fatal(e)
			}
			if _, e = io.WriteString(w, n); e != nil {
				t.Fatal(e)
			}
		}
		if e = z.Close(); e != nil {
			t.Fatal(e)
		}
		if e = f.Close(); e != nil {
			t.Fatal(e)
		}
		if e = Extract(p, dir, Names...); (e != nil) != missing {
			t.Fatal(e)
		}
		if !missing {
			for _, name := range Names {
				b, e := os.ReadFile(filepath.Join(dir, name))
				if e != nil || string(b) != "bin/"+name {
					t.Fatal(e, name)
				}
			}
		}
		if _, e = os.Stat(filepath.Join(dir, "other.txt")); !os.IsNotExist(e) {
			t.Fatal("unexpected extraction")
		}
	}
}

func TestSources(t *testing.T) {
	old := http.DefaultTransport
	defer func() { http.DefaultTransport = old }()
	http.DefaultTransport = fake(func(r *http.Request) (*http.Response, error) {
		var body string
		switch r.URL.String() {
		case URL + ".ver":
			body = "9.1"
		case MacURL:
			body = `/download/macos/arm64/123_N-123/ffmpeg.zip" /download/macos/amd64/123_9.2/ffmpeg.zip" /download/macos/arm64/456_9.1/ffmpeg.zip"`
		default:
			t.Fatal(r.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	for platform, count := range map[string]int{"windows": 1, "darwin": 2} {
		s, e := Latest(t.Context(), platform)
		if e != nil || s.Version != "9.1" || len(s.Archives) != count {
			t.Fatal(s, e)
		}
		if platform == "darwin" && s.Archives[1] != MacURL+"download/macos/arm64/456_9.1/ffprobe.zip" {
			t.Fatal(s)
		}
	}
}

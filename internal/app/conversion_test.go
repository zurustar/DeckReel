package app

import (
	"bytes"
	"context"
	"deckreel/internal/pptx"
	"deckreel/internal/voicevox"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type fixture struct {
	pipeline
	job             Job
	slides          []pptx.Slide
	spoken          []string
	clips, fail     int
	probe, manifest string
	lengths, audio  []string // "-t" and "-af" of each clip
}

func (f *fixture) RoundTrip(req *http.Request) (*http.Response, error) {
	var data string
	switch req.URL.Path {
	case "/speakers":
		data = `[{"name":"声","styles":[{"id":3,"name":"普","type":"talk"}]}]`
	case "/audio_query":
		f.spoken = append(f.spoken, req.URL.Query().Get("text"))
		data = "{}"
	case "/synthesis":
		data = string(testWAV(24000, 28800)) // 1.2 seconds
	default:
		return nil, errors.New("unexpected request")
	}
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(data))}, nil
}
func newFixture(t *testing.T) *fixture {
	t.Helper()
	root := t.TempDir()
	isolateCache(t, root)
	f := &fixture{job: Job{Input: filepath.Join(root, "input.pptx"), Output: filepath.Join(root, "out.mp4"), Style: 3, Speed: 1, Overwrite: true}, slides: []pptx.Slide{
		{Position: 1, Notes: " A "}, {Position: 2, Hidden: true, Notes: "secret"}, {Position: 3, Notes: "B"}, {Position: 4}},
		probe: "h264,1920,1080,2/1\naac,0/0"}
	f.read = func(string) ([]pptx.Slide, error) { return f.slides, nil }
	f.voice = voicevox.Local()
	f.voice.HTTP.Transport = f
	f.prepare = func(string) (string, error) { return "9.1", nil }
	f.render = func(_ context.Context, dir, _ string, w, h int) error {
		var b bytes.Buffer
		if e := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 16, 9))); e != nil {
			return e
		}
		for _, s := range f.slides {
			if !s.Hidden {
				if e := os.WriteFile(filepath.Join(dir, fmt.Sprint(s.Position)+".png"), b.Bytes(), 0600); e != nil {
					return e
				}
			}
		}
		return nil
	}
	f.exec = func(_ context.Context, dir, name string, args ...string) ([]byte, error) {
		if strings.TrimSuffix(name, ".exe") == "ffprobe" {
			return []byte(f.probe), nil
		}
		dest := args[len(args)-1]
		if strings.HasSuffix(dest, ".mov") {
			for i, a := range args {
				switch a {
				case "-shortest":
					return nil, errors.New("-shortest overshoots long narration")
				case "-t":
					f.lengths = append(f.lengths, args[i+1])
				case "-af":
					f.audio = append(f.audio, args[i+1])
				}
			}
			f.clips++
			if f.clips == f.fail {
				return nil, errors.New("clip failed")
			}
			return nil, os.WriteFile(filepath.Join(dir, dest), []byte("clip"), 0600)
		}
		b, e := os.ReadFile(filepath.Join(dir, "clips.txt"))
		if e != nil {
			return nil, e
		}
		f.manifest = string(b)
		return nil, os.WriteFile(dest, []byte("result"), 0600)
	}
	return f
}
func (f *fixture) run(t *testing.T) error { return f.convert(t.Context(), f.job, func(string) {}) }
func TestFullRegeneration(t *testing.T) {
	f := newFixture(t)
	f.fail = 2
	if e := f.run(t); e == nil || !strings.Contains(e.Error(), "clip failed") {
		t.Fatal(e)
	}
	if _, e := os.Stat(f.job.Output); !os.IsNotExist(e) {
		t.Fatal(e)
	}
	if e := f.run(t); e != nil {
		t.Fatal(e)
	}
	if strings.Join(f.spoken, ",") != "A,B,A,B" || f.clips != 5 || strings.Count(f.manifest, "file ") != 3 {
		t.Fatal(f.spoken, f.clips, f.manifest)
	}
	first := f.manifest
	if e := f.run(t); e != nil || f.clips != 8 || strings.Join(f.spoken, ",") != "A,B,A,B,A,B" || first != f.manifest {
		t.Fatal(e, f.clips)
	}
	f.slides[0].Notes = "changed"
	f.job.Skip = true
	if e := f.run(t); e != nil || f.clips != 10 || strings.Count(f.manifest, "file ") != 2 {
		t.Fatal(e, f.clips)
	}
	f.job.Speed = 1.25
	if e := f.run(t); e != nil || f.clips != 12 {
		t.Fatal(e, f.clips)
	}
	f.job.Width = 768
	f.probe = "h264,768,432,2/1\naac,0/0"
	if e := f.run(t); e != nil || f.clips != 14 {
		t.Fatal(e, f.clips)
	}
}
func TestTemporaryClips(t *testing.T) {
	for _, mode := range []string{"success", "failure", "cancel"} {
		t.Run(mode, func(t *testing.T) {
			f := newFixture(t)
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			var work string
			f.prepare = func(dir string) (string, error) { work = dir; return "9.1", nil }
			if mode == "failure" {
				f.fail = 2
			}
			err := f.convert(ctx, f.job, func(msg string) {
				if mode == "cancel" && msg == "動画を結合中" {
					cancel()
				}
			})
			if (err == nil) != (mode == "success") || work == "" {
				t.Fatal(work, err)
			}
			if _, err := os.Stat(work); !os.IsNotExist(err) {
				t.Fatal("work directory not removed", err)
			}
			root, err := os.UserCacheDir()
			if err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(filepath.Join(root, "DeckReel")); !os.IsNotExist(err) {
				t.Fatal("unexpected persistent files", err)
			}
		})
	}
}
func TestIdenticalSlides(t *testing.T) {
	f := newFixture(t)
	f.slides[2].Notes = f.slides[0].Notes
	if err := f.run(t); err != nil || f.clips != 3 || strings.Join(f.spoken, ",") != "A,A" {
		t.Fatal(err, f.clips, f.spoken)
	}
}
func TestLateConflict(t *testing.T) {
	f := newFixture(t)
	f.job.Overwrite = false
	e := f.convert(t.Context(), f.job, func(msg string) {
		if msg == "動画を結合中" {
			if e := os.WriteFile(f.job.Output, []byte("competing writer"), 0600); e != nil {
				t.Fatal(e)
			}
		}
	})
	if e == nil {
		t.Fatal("overwrote competing writer")
	}
	if b, err := os.ReadFile(f.job.Output); err != nil || string(b) != "competing writer" {
		t.Fatal(err, string(b))
	}
}
func TestCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	a := App{ctx: t.Context(), cancel: cancel}
	defer cancel()
	if _, e := a.Create(Job{}); e == nil || e.Error() != "処理中です" {
		t.Fatal(e)
	}
	a.Cancel()
	if ctx.Err() != context.Canceled {
		t.Fatal("cancel not forwarded")
	}
	f := newFixture(t)
	if e := f.convert(ctx, f.job, func(string) { t.Fatal("started after cancellation") }); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
}
func TestInvalidJob(t *testing.T) {
	for name, change := range map[string]func(*fixture){
		"relative":           func(f *fixture) { f.job.Input = "input.pptx" },
		"output":             func(f *fixture) { f.job.Output = f.job.Input },
		"width":              func(f *fixture) { f.job.Width = 777 },
		"slow":               func(f *fixture) { f.job.Speed = .49 },
		"fast":               func(f *fixture) { f.job.Speed = 2.01 },
		"nan":                func(f *fixture) { f.job.Speed = math.NaN() },
		"unknown voice":      func(f *fixture) { f.job.Style = 20 },
		"no slides":          func(f *fixture) { f.slides = nil },
		"skip empty":         func(f *fixture) { f.slides = f.slides[3:]; f.job.Skip = true },
		"missing dictionary": func(f *fixture) { f.job.Dictionary = f.job.Input },
		"missing images":     func(f *fixture) { f.render = func(context.Context, string, string, int, int) error { return nil } },
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			change(f)
			if e := f.run(t); e == nil || f.clips != 0 {
				t.Fatal(e, f.clips)
			}
		})
	}
}
func TestPublish(t *testing.T) {
	for _, mode := range []string{"exists", "bad video", "bad audio", "cancel", "new", "replace"} {
		t.Run(mode, func(t *testing.T) {
			f := newFixture(t)
			if mode != "new" {
				if e := os.WriteFile(f.job.Output, []byte("old"), 0600); e != nil {
					t.Fatal(e)
				}
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			switch mode {
			case "exists", "new":
				f.job.Overwrite = false
			case "bad video":
				f.probe = "h264,1920,1080,2/10\naac,0/0"
			case "bad audio":
				f.probe = "h264,1920,1080,2/1\nnoaac"
			}
			e := f.convert(ctx, f.job, func(s string) {
				if mode == "cancel" && s == "動画を結合中" {
					cancel()
				}
			})
			success := mode == "new" || mode == "replace"
			if success != (e == nil) {
				t.Fatal(e)
			}
			if mode == "cancel" && !errors.Is(e, context.Canceled) {
				t.Fatal(e)
			}
			b, e := os.ReadFile(f.job.Output)
			want := "old"
			if success {
				want = "result"
			}
			if e != nil || string(b) != want {
				t.Fatal(e, string(b))
			}
			tmp, _ := filepath.Glob(filepath.Join(filepath.Dir(f.job.Output), ".deckreel-*"))
			if len(tmp) != 0 {
				t.Fatal(tmp)
			}
		})
	}
}
func TestDictionary(t *testing.T) {
	for _, data := range []string{"null", "[", `{}`, `[{"from":"","to":"a"}]`, `[{"from":"a"}]`, `[{"from":"A","to":"XY"},{"from":"XY","to":"声"}]`} {
		t.Run(data, func(t *testing.T) {
			f := newFixture(t)
			f.job.Dictionary = filepath.Join(filepath.Dir(f.job.Output), "dict.json")
			if e := os.WriteFile(f.job.Dictionary, []byte(data), 0600); e != nil {
				t.Fatal(e)
			}
			e := f.run(t)
			if strings.Contains(data, "声") {
				if e != nil || strings.Join(f.spoken, ",") != "声,B" || f.slides[0].Notes != " A " {
					t.Fatal(e, f.spoken)
				}
			} else if e == nil || f.clips != 0 {
				t.Fatal(e)
			}
		})
	}
	if got := script(" \tA　 B\r\nC\rD\n ", nil); got != "A B\nC\nD" {
		t.Fatal(got)
	}
}

func TestCredit(t *testing.T) {
	for _, tc := range []struct {
		name, text         string
		hidden, skip, warn bool
	}{
		{"missing", "", false, false, true},
		{"present", "VOICEVOX:声", false, false, false},
		{"variant", "voicevox ：　声", false, false, false},
		{"wrong speaker", "VOICEVOX:別", false, false, true},
		{"hidden", "VOICEVOX:声", true, false, true},
		{"excluded", "VOICEVOX:声", false, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			f.job.checkCredit = true
			f.slides[0].Notes = "VOICEVOX:声"
			f.slides[3].Text = tc.text
			f.slides[3].Hidden = tc.hidden
			f.job.Skip = tc.skip
			e := f.run(t)
			if tc.warn {
				if e != creditWarning("VOICEVOX:声") || f.clips != 0 || len(f.spoken) != 0 {
					t.Fatal(e)
				}
				f.job.ConfirmedCredit = e.Error()
				e = f.run(t)
			}
			if e != nil {
				t.Fatal(e)
			}
		})
	}
	if missingCredit([]pptx.Slide{{Position: 1}}, "声") != "" {
		t.Fatal("silent slide")
	}
}

func testWAV(rate, samples int) []byte {
	b := make([]byte, 44+2*samples)
	copy(b, "RIFF")
	binary.LittleEndian.PutUint32(b[4:], uint32(36+2*samples))
	copy(b[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(b[16:], 16)
	binary.LittleEndian.PutUint16(b[20:], 1) // PCM
	binary.LittleEndian.PutUint16(b[22:], 1) // mono
	binary.LittleEndian.PutUint32(b[24:], uint32(rate))
	binary.LittleEndian.PutUint32(b[28:], uint32(2*rate))
	binary.LittleEndian.PutUint16(b[32:], 2)
	binary.LittleEndian.PutUint16(b[34:], 16)
	copy(b[36:], "data")
	binary.LittleEndian.PutUint32(b[40:], uint32(2*samples))
	return b
}

// Each narrated clip starts with a 0.5 second pause and ends 0.5 seconds
// after its speech, rounded up to a 2fps frame. Long narration
// (38.8 seconds) used to get about 18 seconds of silence from -shortest.
func TestClipLength(t *testing.T) {
	f := newFixture(t)
	if err := f.run(t); err != nil {
		t.Fatal(err)
	}
	// Slides 1 and 3 speak 1.2 s; slide 4 has no note and lasts 3 s.
	if got := strings.Join(f.lengths, " "); got != "2.5 2.5 3.0" {
		t.Fatal("clip lengths", got)
	}
	if len(f.audio) != 2 || !strings.Contains(f.audio[0], "adelay=500:all=1") || !strings.Contains(f.audio[1], "adelay=500:all=1") {
		t.Fatal("lead pause", f.audio)
	}
}

func TestVoiceFrames(t *testing.T) {
	for _, c := range []struct{ rate, samples, frames int }{
		{24000, 0, 1},          // silence only
		{24000, 12000, 2},      // exactly one frame of speech
		{24000, 12001, 3},      // just over a frame
		{24000, 931200, 79},    // 38.8 s -> 39.5 s
		{48000, 48000 * 5, 11}, // other sample rates
	} {
		n, err := voiceFrames(testWAV(c.rate, c.samples))
		if err != nil || n != c.frames {
			t.Errorf("%d samples at %d Hz: %d frames, %v; want %d", c.samples, c.rate, n, err, c.frames)
		}
	}
	for _, bad := range [][]byte{nil, []byte("RIFF....WAVE"), []byte("RIFF....WAVEdata\x00\x00\x00\x00")} {
		if _, err := voiceFrames(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

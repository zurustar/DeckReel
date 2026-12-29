package app

import (
	"bytes"
	"context"
	"deckreel/internal/fftools"
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMovie(t *testing.T) {
	root := os.Getenv("DECKREEL_FIXTURE")
	if root == "" || os.Getenv("DECKREEL_MOVIE") != "1" {
		t.Skip()
	}
	if os.Getenv("DECKREEL_INSTALLED") != "1" {
		isolateCache(t, t.TempDir())
		a := App{ctx: t.Context()}
		info, err := a.ToolInfo(true)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := a.UpdateTools(info.Latest); err != nil {
			t.Fatal(err)
		}
	}
	j := Job{Input: filepath.Join(root, "720.pptx"), Output: filepath.Join(t.TempDir(), "test.mp4"), Speed: 1, Style: 3}
	for pass, width := range []int{0, 1280, 960, 768, 768} {
		j.Width = width
		t.Log("width", width)
		p := defaultPipeline()
		if images := os.Getenv("DECKREEL_IMAGES"); images != "" {
			p.render = func(ctx context.Context, dir, input string, w, h int) error {
				for _, n := range []int{1, 3} {
					src := filepath.Join(images, fmt.Sprintf("720-%d.png", n))
					data, err := command(ctx, dir, filepath.Join(dir, fftools.Names[0]), "-v", "error", "-i", src, "-vf", fmt.Sprintf("scale=%d:%d", h*4/3, h), fmt.Sprintf("%d.png", n)).CombinedOutput()
					if err != nil {
						return fmt.Errorf("%w: %s", err, data)
					}
				}
				return nil
			}
		}
		repeats := 1
		if pass == 4 && os.Getenv("DECKREEL_LONG") == "1" {
			repeats = 120
		}
		exec := p.exec
		var work string
		var clips []string
		var frames []int
		p.exec = func(ctx context.Context, dir, program string, args ...string) ([]byte, error) {
			work = dir
			dest := args[len(args)-1]
			if strings.HasSuffix(dest, ".mov") {
				clips = append(clips, dest)
				// The next narration replaces voice.wav. Capture its expected
				// duration here, before validating the decoded clips below.
				wav, err := os.ReadFile(filepath.Join(dir, "voice.wav"))
				if err != nil {
					t.Fatal(err)
				}
				n, err := voiceFrames(wav)
				if err != nil {
					t.Fatal(err)
				}
				frames = append(frames, n+1) // one silent frame before speech
			}
			// Stress the actual concat step without synthesizing the same narration 120 times.
			if repeats > 1 && program == fftools.Names[0] && strings.HasSuffix(dest, ".mp4") {
				path := filepath.Join(dir, "clips.txt")
				list, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				if err = os.WriteFile(path, []byte(strings.Repeat(string(list), repeats)), 0600); err != nil {
					t.Fatal(err)
				}
			}
			data, err := exec(ctx, dir, program, args...)
			if err == nil && program == fftools.Names[1] {
				w := width
				if w == 0 {
					w = 1920
				}
				verifyMovie(t, dir, dest, clips, frames, w, repeats)
			}
			return data, err
		}
		err := p.convert(t.Context(), j, func(s string) { t.Log(s) })
		if err != nil {
			t.Fatal(err)
		}
		if _, err := os.Stat(work); !os.IsNotExist(err) {
			t.Fatal("work folder remains", work, err)
		}
		j.Overwrite = true
	}
	j.Overwrite = false
	if convert(context.Background(), j, func(string) {}) == nil {
		t.Fatal("overwrite")
	}
}

func isolateCache(t *testing.T, root string) {
	t.Helper()
	t.Setenv("LocalAppData", root)
	t.Setenv("HOME", root)
}

// The 4:3 fixture has two white slides with black text, separated by a hidden slide.
// Compare decoded frames and AAC against the ordered lossless clip audio.
func verifyMovie(t *testing.T, dir, movie string, clips []string, frames []int, width, repeats int) {
	t.Helper()
	if len(clips) != 2 {
		t.Fatal("visible clips", clips)
	}
	decode := func(input string, args ...string) []byte {
		params := append([]string{"-v", "error", "-i", input}, args...)
		data, err := command(t.Context(), dir, filepath.Join(dir, fftools.Names[0]), append(params, "pipe:1")...).Output()
		if err != nil {
			t.Fatal(input, err)
		}
		return data
	}
	pcm := func(input string) []byte { return decode(input, "-vn", "-f", "s16le", "-ar", "48000", "-ac", "1") }
	gray := func(input string) []byte { return decode(input, "-an", "-pix_fmt", "gray", "-f", "rawvideo") }
	audio := pcm(movie)
	cmd := command(t.Context(), dir, filepath.Join(dir, fftools.Names[0]), "-v", "error", "-i", movie, "-an", "-pix_fmt", "gray", "-f", "rawvideo", "pipe:1")
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if cmd.ProcessState == nil {
			pipe.Close()
			cmd.Wait()
		}
	}()
	height := width * 9 / 16
	pad := width / 8
	size := width * height
	offset := 0
	frame := make([]byte, size)
	refs := [][]byte{gray("1.png"), gray("3.png")}
	sources := [][]byte{pcm(clips[0]), pcm(clips[1])}
	const frameBytes = 24000 * 2 // 0.5 s, 48 kHz mono PCM16
	for i, source := range sources {
		if len(source) != frames[i]*frameBytes {
			t.Fatalf("%s: got %d PCM bytes, expected %d frames", clips[i], len(source), frames[i])
		}
		if len(bytes.Trim(source[:frameBytes], "\x00")) != 0 {
			t.Fatalf("%s: audio in the first 0.5 seconds", clips[i])
		}
	}
	minCorr := 1.0
	for range repeats {
		for i, clip := range clips {
			ref := refs[i]
			if len(ref) != (width-2*pad)*height {
				t.Fatal("bad slide dimensions", len(ref))
			}
			source := sources[i]
			if len(source) == 0 || len(source)%frameBytes != 0 || len(audio) < offset+len(source) {
				t.Fatal("audio duration", offset, len(source), len(audio))
			}
			var xy, xx, yy float64
			for k := 0; k < len(source); k += 2 {
				x := float64(int16(binary.LittleEndian.Uint16(source[k:])))
				y := float64(int16(binary.LittleEndian.Uint16(audio[offset+k:])))
				xy += x * y
				xx += x * x
				yy += y * y
			}
			corr := xy / math.Sqrt(xx*yy)
			if !(corr > 0.95) {
				t.Fatal("audio out of sync", clip, corr)
			}
			minCorr = min(minCorr, corr)
			for k := 0; k < len(source)/frameBytes; k++ {
				if _, err := io.ReadFull(pipe, frame); err != nil {
					t.Fatal("missing video frame")
				}
				var delta, ink int64
				for y := 0; y < height; y++ {
					row := frame[y*width : (y+1)*width]
					for x := 0; x < pad; x++ {
						if row[x] > 16 || row[width-1-x] > 16 {
							t.Fatal("non-black side bar", x, y)
						}
					}
					for x, pixel := range row[pad : width-pad] {
						expected := int(ref[y*(width-2*pad)+x])
						ink += int64(255 - expected)
						delta += int64(absDiff(int(pixel), expected))
					}
				}
				if ink == 0 || delta*5 > ink {
					t.Fatal("wrong slide or padding", i, k, delta, ink)
				}
			}
			offset += len(source)
		}
	}
	if _, err := io.ReadFull(pipe, frame[:1]); err != io.EOF {
		t.Fatal("unexpected video data", err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
	t.Logf("%d clips, %.1fs, minimum audio correlation %.4f", 2*repeats, float64(offset)/96000, minCorr)
	// AAC decoders may retain the final partial packet.
	if len(audio)-offset >= 2048 {
		t.Fatal("extra audio", len(audio)-offset)
	}
}
func absDiff(a, b int) int {
	if a > b {
		return a - b
	}
	return b - a
}

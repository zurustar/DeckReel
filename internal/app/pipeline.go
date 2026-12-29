package app

import (
	"context"
	"deckreel/internal/fftools"
	"deckreel/internal/pptx"
	"deckreel/internal/voicevox"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
)

type Job struct {
	ConfirmedCredit           string
	checkCredit               bool
	Input, Output, Dictionary string
	Style                     int
	Width                     int
	Speed                     float64
	Skip, Overwrite           bool
}
type creditWarning string

func (c creditWarning) Error() string { return string(c) }
func missingCredit(slides []pptx.Slide, speaker string) string {
	normalize := func(s string) string {
		return strings.ToUpper(strings.Join(strings.Fields(strings.ReplaceAll(s, "：", ":")), ""))
	}
	credit := "VOICEVOX:" + speaker
	want := normalize(credit)
	narrated := false
	for _, s := range slides {
		if strings.Contains(normalize(s.Text), want) {
			return ""
		}
		narrated = narrated || s.Notes != ""
	}
	if narrated {
		return credit
	}
	return ""
}

type reading struct {
	From string
	To   *string
}

func script(text string, rules []reading) string {
	lines := strings.Split(strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n"), "\n")
	for i, l := range lines {
		lines[i] = strings.Join(strings.Fields(l), " ")
	}
	text = strings.TrimSpace(strings.Join(lines, "\n"))
	for _, r := range rules {
		text = strings.ReplaceAll(text, r.From, *r.To)
	}
	return strings.TrimSpace(text)
}

type pipeline struct {
	read    func(string) ([]pptx.Slide, error)
	render  func(context.Context, string, string, int, int) error
	voice   voicevox.Client
	prepare func(string) (string, error)
	exec    func(context.Context, string, string, ...string) ([]byte, error)
}

func prepareTools(dir string) (string, error) {
	root, e := updateRoot()
	if e != nil {
		return "", e
	}
	tool := active(root)
	if tool.Sum == "" {
		return "", errors.New("FFmpeg と FFprobe をインストールしてください")
	}
	return tool.Version, tool.extract(root, dir)
}
func defaultPipeline() pipeline {
	return pipeline{read: pptx.Read, render: render, voice: voicevox.Local(), prepare: prepareTools,
		exec: func(ctx context.Context, dir, name string, args ...string) ([]byte, error) {
			return command(ctx, dir, filepath.Join(dir, name), args...).CombinedOutput()
		}}
}
func convert(ctx context.Context, j Job, log func(string)) error {
	return defaultPipeline().convert(ctx, j, log)
}
func (p pipeline) convert(ctx context.Context, j Job, log func(string)) error {
	switch j.Width {
	case 0:
		j.Width = 1920
	case 1920, 1280, 960, 768:
	default:
		return errors.New("対応していない解像度です")
	}
	height := j.Width * 9 / 16
	filter := fmt.Sprintf("pad=%d:%d:(ow-iw)/2:(oh-ih)/2:black,format=yuv420p", j.Width, height)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if !filepath.IsAbs(j.Input) || !strings.EqualFold(filepath.Ext(j.Input), ".pptx") || !filepath.IsAbs(j.Output) || !strings.EqualFold(filepath.Ext(j.Output), ".mp4") || !(j.Speed >= 0.5 && j.Speed <= 2) {
		return errors.New("入力、出力先、速度を確認してください")
	}
	if _, e := os.Stat(j.Output); !j.Overwrite && !os.IsNotExist(e) {
		return errors.New("出力先にファイルが存在します")
	}
	slides, e := p.read(j.Input)
	if e != nil {
		return e
	}
	var rules []reading
	if j.Dictionary != "" {
		b, e := os.ReadFile(j.Dictionary)
		if e != nil {
			return e
		}
		if json.Unmarshal(b, &rules) != nil || rules == nil {
			return errors.New("辞書は JSON 配列を指定してください")
		}
		for _, r := range rules {
			if r.From == "" || r.To == nil {
				return errors.New("辞書の from / to が不正です")
			}
		}
	}
	var selected []pptx.Slide
	for _, s := range slides {
		if s.Hidden {
			continue
		}
		s.Notes = script(s.Notes, rules)
		if s.Notes != "" || !j.Skip {
			selected = append(selected, s)
		}
	}
	if len(selected) == 0 {
		return errors.New("対象スライドがありません")
	}
	client := p.voice
	list, e := client.Speakers(ctx)
	if e != nil {
		return errors.New("VOICEVOX に接続できません")
	}
	voice := ""
	var speaker string
	for _, sp := range list {
		for _, st := range sp.Styles {
			if st.ID == j.Style {
				speaker = sp.Name
				voice = sp.Name + "（" + st.Name + "）"
			}
		}
	}
	if voice == "" {
		return errors.New("選択した話者が見つかりません")
	}
	if j.checkCredit {
		if c := missingCredit(selected, speaker); c != "" && c != j.ConfirmedCredit {
			return creditWarning(c)
		}
	}
	dir, e := os.MkdirTemp("", "deckreel-run-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(dir)
	version, e := p.prepare(dir)
	if e != nil {
		return e
	}
	log("FFmpeg " + version)
	log("PowerPoint から画像を出力中")
	if e = p.render(ctx, dir, j.Input, j.Width, height); e != nil {
		return e
	}
	images, _ := filepath.Glob(filepath.Join(dir, "*.png"))
	visible := 0
	for _, s := range slides {
		if !s.Hidden {
			visible++
		}
	}
	if len(images) != visible {
		return errors.New("画像とスライドの数が一致しません")
	}
	run := func(args ...string) error {
		b, e := p.exec(ctx, dir, fftools.Names[0], append([]string{"-nostdin", "-v", "error"}, args...)...)
		if e != nil {
			return fmt.Errorf("FFmpeg: %w %s", e, b)
		}
		return nil
	}
	var manifest strings.Builder
	for i, s := range selected {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		log(fmt.Sprintf("スライド %d / %d　%s", i+1, len(selected), voice))
		image := fmt.Sprintf("%d.png", s.Position)
		file, e := os.Open(filepath.Join(dir, image))
		if e != nil {
			return e
		}
		cfg, e := png.DecodeConfig(file)
		file.Close()
		if e != nil {
			return e
		}
		if cfg.Width > j.Width || cfg.Height > height {
			return errors.New("画像サイズが不正です")
		}
		name := fmt.Sprintf("slide-%d.mov", i+1)
		fmt.Fprintf(&manifest, "file '%s'\n", name)
		audio := []string{"-f", "lavfi", "-i", "anullsrc=r=48000:cl=mono:d=3"}
		frames := 6 // 3 seconds for an empty note
		if s.Notes != "" {
			wav, e := client.Synthesize(ctx, s.Notes, j.Style, j.Speed)
			if e != nil {
				return e
			}
			if e = os.WriteFile(filepath.Join(dir, "voice.wav"), wav, 0600); e != nil {
				return e
			}
			if frames, e = voiceFrames(wav); e != nil {
				return e
			}
			// Start speaking one frame after the slide appears: players show a
			// 2fps frame slightly late, so speech at the cut seemed early.
			frames += leadFrames
			af := fmt.Sprintf("aresample=48000,adelay=%d:all=1,apad=pad_dur=0.5,asetnsamples=n=24000:p=1", leadFrames*500)
			audio = []string{"-i", "voice.wav", "-af", af}
		}
		// -shortest overshoots by many seconds with a looped image and long
		// audio, so the clip length is set from the frame count.
		length := fmt.Sprintf("%d.%d", frames/2, frames%2*5)
		args := append([]string{"-loop", "1", "-framerate", "2", "-i", image}, audio...)
		if e = run(append(args, "-vf", filter, "-c:v", "libx264", "-preset", "veryfast", "-tune", "stillimage", "-c:a", "pcm_s16le", "-ar", "48000", "-ac", "1", "-t", length, name)...); e != nil {
			return e
		}
	}
	log("動画を結合中")
	if e = os.WriteFile(filepath.Join(dir, "clips.txt"), []byte(manifest.String()), 0600); e != nil {
		return e
	}
	f, e := os.CreateTemp(filepath.Dir(j.Output), ".deckreel-*.mp4")
	if e != nil {
		return e
	}
	temp := f.Name()
	f.Close()
	defer os.Remove(temp)
	if e = run("-y", "-f", "concat", "-i", "clips.txt", "-c:v", "copy", "-c:a", "aac", "-b:a", "128k", "-movflags", "+faststart", temp); e != nil {
		return e
	}
	info, e := p.exec(ctx, dir, fftools.Names[1], "-v", "error", "-show_entries", "stream=codec_name,width,height,avg_frame_rate", "-of", "csv=p=0", temp)
	var video, audio bool
	for _, line := range strings.Fields(string(info)) {
		video = video || line == fmt.Sprintf("h264,%d,%d,2/1", j.Width, height)
		codec, _, _ := strings.Cut(line, ",")
		audio = audio || codec == "aac"
	}
	if e != nil || !video || !audio {
		return errors.New("動画の検査に失敗しました")
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if j.Overwrite {
		return os.Rename(temp, j.Output)
	}
	return publishNew(temp, j.Output)
}

// leadFrames is the silent start of every narrated slide (2fps).
const leadFrames = 1

// voiceFrames returns the 2fps frame count of a narration: the speech, 0.5
// seconds of silence, rounded up to the next frame.
func voiceFrames(wav []byte) (int, error) {
	if len(wav) < 12 || string(wav[:4]) != "RIFF" || string(wav[8:12]) != "WAVE" {
		return 0, errors.New("音声の形式が不正です")
	}
	var rate, block uint64
	for b := wav[12:]; len(b) >= 8; {
		id, size := string(b[:4]), uint64(binary.LittleEndian.Uint32(b[4:8]))
		b = b[8:]
		if size > uint64(len(b)) {
			size = uint64(len(b))
		}
		switch id {
		case "fmt ":
			if size < 16 {
				return 0, errors.New("音声の形式が不正です")
			}
			rate = uint64(binary.LittleEndian.Uint32(b[4:8]))
			block = uint64(binary.LittleEndian.Uint16(b[12:14]))
		case "data":
			if rate == 0 || block == 0 {
				return 0, errors.New("音声の形式が不正です")
			}
			samples := size / block
			return int((2*samples+rate-1)/rate) + 1, nil
		}
		if next := size + size%2; next < uint64(len(b)) {
			b = b[next:]
		} else {
			break
		}
	}
	return 0, errors.New("音声の形式が不正です")
}

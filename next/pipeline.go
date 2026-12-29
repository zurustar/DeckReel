package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"deckreel/internal/fftools"
	"deckreel/internal/pptx"
	"deckreel/internal/voicevox"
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
func convert(ctx context.Context, j Job, log func(string)) error {
	p := pipeline{read: pptx.Read, render: render, voice: voicevox.Local(), prepare: prepareTools,
		exec: func(ctx context.Context, dir, name string, args ...string) ([]byte, error) {
			return command(ctx, dir, filepath.Join(dir, name), args...).CombinedOutput()
		}}
	return p.convert(ctx, j, log)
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
	root, e := os.UserCacheDir()
	if e != nil {
		return e
	}
	cache := filepath.Join(root, "DeckReel", fmt.Sprintf("%x", sha256.Sum256([]byte(j.Input)))[:16])
	if e = os.MkdirAll(cache, 0700); e != nil {
		return e
	}
	dir, e := os.MkdirTemp(cache, "run-")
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
		data, e := os.ReadFile(filepath.Join(dir, image))
		if e != nil {
			return e
		}
		cfg, e := png.DecodeConfig(bytes.NewReader(data))
		if e != nil {
			return e
		}
		if cfg.Width > j.Width || cfg.Height > height {
			return errors.New("画像サイズが不正です")
		}
		key := fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("v3-2fps/%s/%s/%x/%d/%g/%s/%s", version, filter, sha256.Sum256(data), j.Style, j.Speed, voice, s.Notes))))
		name := key + ".mov"
		fmt.Fprintf(&manifest, "file '%s'\n", name)
		path := filepath.Join(dir, name)
		cached := filepath.Join(cache, name)
		if _, err := os.Stat(path); err == nil || restoreClip(cached, path) {
			log("キャッシュを使用")
			continue
		}
		audio := []string{"-f", "lavfi", "-i", "anullsrc=r=48000:cl=mono:d=3"}
		if s.Notes != "" {
			wav, e := client.Synthesize(ctx, s.Notes, j.Style, j.Speed)
			if e != nil {
				return e
			}
			if e = os.WriteFile(filepath.Join(dir, "voice.wav"), wav, 0600); e != nil {
				return e
			}
			audio = []string{"-i", "voice.wav", "-af", "aresample=48000,apad=pad_dur=0.5,asetnsamples=n=24000:p=1"}
		}
		args := append([]string{"-loop", "1", "-framerate", "2", "-i", image}, audio...)
		if e = run(append(args, "-vf", filter, "-c:v", "libx264", "-preset", "veryfast", "-tune", "stillimage", "-c:a", "pcm_s16le", "-ar", "48000", "-ac", "1", "-shortest", name)...); e != nil {
			return e
		}
		if e = storeClip(path, cached); e != nil {
			log("キャッシュ保存を省略")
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

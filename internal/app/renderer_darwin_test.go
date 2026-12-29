//go:build arm64

package app

import (
	"archive/zip"
	"bytes"
	"context"
	"deckreel/internal/pptx"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestExportedPDF(t *testing.T) {
	base := os.Getenv("DECKREEL_PDF_BASE")
	if base == "" {
		t.Skip("set DECKREEL_PDF_BASE to a fixture path without extension")
	}
	slides, err := pptx.Read(base + ".pptx")
	if err != nil || len(slides) != 3 || !slides[1].Hidden {
		t.Fatal(slides, err)
	}
	dir := t.TempDir()
	if err := renderPDF(t.Context(), dir, base+".pdf", slides, 1920, 1080); err != nil {
		t.Fatal(err)
	}
	for _, i := range []int{1, 3} {
		f, err := os.Open(filepath.Join(dir, fmt.Sprint(i, ".png")))
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		t.Log(slides[i-1].Notes, img.Bounds())
		if img.Bounds().Dx() != 1920 || img.Bounds().Dy() != 1080 || slides[i-1].Notes != fmt.Sprint("Note ", i) {
			t.Fatal("unexpected slide")
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "2.png")); !os.IsNotExist(err) {
		t.Fatal("hidden slide")
	}
}

func TestCancelledRender(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := render(ctx, t.TempDir(), "missing", 1920, 1080); err != context.Canceled {
		t.Fatal(err)
	}
}

// A three-page 4:3 PDF with red, green and blue pages includes the hidden slide.
func TestPDFWithHiddenPage(t *testing.T) {
	dir := t.TempDir()
	pdf := filepath.Join(dir, "slides.pdf")
	data := "%PDF-1.4\n"
	offsets := ""
	object := func(id int, body string) {
		offsets += fmt.Sprintf("%010d 00000 n \n", len(data))
		data += fmt.Sprintf("%d 0 obj\n%s\nendobj\n", id, body)
	}
	object(1, "<< /Type /Catalog /Pages 2 0 R >>")
	object(2, "<< /Type /Pages /Count 3 /Kids [3 0 R 5 0 R 7 0 R] >>")
	for i, color := range []string{"1 0 0", "0 1 0", "0 0 1"} {
		id := 3 + 2*i
		object(id, fmt.Sprintf("<< /Type /Page /Parent 2 0 R /Resources << >> /MediaBox [0 0 720 540] /Contents %d 0 R >>", id+1))
		stream := color + " rg 0 0 720 540 re f\n"
		object(id+1, fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(stream), stream))
	}
	data += fmt.Sprintf("xref\n0 9\n0000000000 65535 f \n%strailer\n<< /Size 9 /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", offsets, len(data))
	if err := os.WriteFile(pdf, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	slides := []pptx.Slide{{Position: 1}, {Position: 2, Hidden: true}, {Position: 3}}
	if err := renderPDF(t.Context(), dir, pdf, slides[:2], 1920, 1080); err == nil {
		t.Fatal("accepted extra page")
	}
	if err := renderPDF(t.Context(), dir, pdf, slides, 1920, 1080); err != nil {
		t.Fatal(err)
	}
	for _, i := range []int{1, 3} {
		f, err := os.Open(filepath.Join(dir, fmt.Sprint(i, ".png")))
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		for _, pt := range [][2]int{{10, 10}, {1430, 10}, {10, 1070}, {1430, 1070}, {720, 540}} {
			r, g, b, _ := img.At(pt[0], pt[1]).RGBA()
			if img.Bounds().Dx() != 1440 || img.Bounds().Dy() != 1080 || g > 1000 || i == 1 && r < 60000 || i == 3 && b < 60000 {
				t.Fatal(i, img.Bounds(), r, g, b)
			}
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "2.png")); !os.IsNotExist(err) {
		t.Fatal("hidden slide")
	}
}

// Opt in explicitly: this exercises the same PowerPoint automation as convert.
func TestMacPowerPoint(t *testing.T) {
	root := os.Getenv("DECKREEL_MAC_FIXTURE")
	if root == "" {
		t.Skip("set DECKREEL_MAC_FIXTURE to the directory containing 960.pptx and 720.pptx")
	}
	for _, w := range []int{960, 720} {
		input := filepath.Join(root, fmt.Sprint(w, ".pptx"))
		dir := t.TempDir()
		t.Log("rendering", input)
		if err := render(t.Context(), dir, input, 1920, 1080); err != nil {
			t.Fatal(err)
		}
		for _, n := range []int{1, 3} {
			path := filepath.Join(dir, fmt.Sprint(n, ".png"))
			f, err := os.Open(path)
			if err != nil {
				t.Fatal(err)
			}
			img, err := png.Decode(f)
			f.Close()
			if err != nil {
				t.Fatal(err)
			}
			t.Log(n, img.Bounds())
			if img.Bounds().Dx() != 2*w || img.Bounds().Dy() != 1080 {
				t.Fatal("wrong dimensions")
			}
			if out := os.Getenv("DECKREEL_MAC_OUTPUT"); out != "" {
				data, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				dst, err := os.OpenFile(filepath.Join(out, fmt.Sprintf("%d-%d.png", w, n)), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
				if err != nil {
					t.Fatal(err)
				}
				_, err = dst.Write(data)
				closeErr := dst.Close()
				if err != nil || closeErr != nil {
					t.Fatal(err, closeErr)
				}
			}
		}
		if _, err := os.Stat(filepath.Join(dir, "2.png")); !os.IsNotExist(err) {
			t.Fatal("hidden slide")
		}
	}
}

// Without an existing destination PowerPoint shows a folder access dialog
// instead of saving, so the PDF must exist before osascript runs.
func TestRenderCreatesPDFBeforePowerPoint(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(t.TempDir(), "deck.pptx")
	var deck bytes.Buffer
	w := zip.NewWriter(&deck)
	for part, data := range map[string]string{
		"ppt/presentation.xml":            `<presentation xmlns:r="urn:test/relationships"><sldIdLst><sldId id="256" r:id="a"/></sldIdLst></presentation>`,
		"ppt/_rels/presentation.xml.rels": `<Relationships><Relationship Id="a" Type="test/slide" Target="slides/1.xml"/></Relationships>`,
		"ppt/slides/1.xml":                "<sld/>",
	} {
		entry, err := w.Create(part)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write([]byte(data)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(input, deck.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	fake := filepath.Join(t.TempDir(), "osascript")
	// argv: -e script src pdf name
	if err := os.WriteFile(fake, []byte("#!/bin/sh\n[ -f \"$4\" ] || { echo missing \"$4\"; exit 3; }\n"), 0700); err != nil {
		t.Fatal(err)
	}
	old := osascript
	osascript = fake
	t.Cleanup(func() { osascript = old })
	err := render(t.Context(), dir, input, 1920, 1080)
	if err == nil || err.Error() != "PDF を開けません" {
		t.Fatalf("PowerPoint was called without the PDF placeholder: %v", err)
	}
}

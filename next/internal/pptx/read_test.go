package pptx

import (
	"archive/zip"
	"errors"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestPowerPointExport(t *testing.T) {
	dir := os.Getenv("DECKREEL_FIXTURE")
	if dir == "" {
		t.Skip("run tests/export.ps1 and set DECKREEL_FIXTURE")
	}
	for _, width := range []int{960, 720} {
		base := filepath.Join(dir, fmt.Sprint(width))
		slides, err := Read(base + ".pptx")
		if err != nil || len(slides) != 3 {
			t.Fatalf("%v %v", slides, err)
		}
		for i, s := range slides {
			if s.Position != i+1 || s.Hidden != (i == 1) || s.Notes != fmt.Sprint("Note ", i+1) {
				t.Fatalf("unexpected slide %+v", s)
			}
			f, err := os.Open(fmt.Sprintf("%s-%d.png", base, s.Position))
			if s.Hidden {
				if !errors.Is(err, os.ErrNotExist) {
					t.Fatal("expected hidden slide to be absent")
				}
				continue
			}
			if err != nil {
				t.Fatal(err)
			}
			img, err := png.Decode(f)
			f.Close()
			if err != nil {
				t.Fatal(err)
			}
			t.Log(s.Notes, img.Bounds())
			if img.Bounds().Dx() != width*2 || img.Bounds().Dy() != 1080 {
				t.Fatal("wrong dimensions")
			}
		}
	}
}

func TestOrderWithoutNotes(t *testing.T) {
	name := filepath.Join(t.TempDir(), "test.pptx")
	f, err := os.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(f)
	for part, data := range map[string]string{
		"ppt/presentation.xml":            `<presentation xmlns:r="urn:test/relationships"><sldIdLst><sldId id="300" r:id="b"/><sldId id="299" r:id="a"/></sldIdLst></presentation>`,
		"ppt/_rels/presentation.xml.rels": `<Relationships><Relationship Id="a" Type="test/slide" Target="slides/1.xml"/><Relationship Id="b" Type="test/slide" Target="slides/2.xml"/></Relationships>`,
		"ppt/slides/1.xml":                "<sld/>", "ppt/slides/2.xml": `<sld show="false"/>`,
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
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	s, err := Read(name)
	if err != nil || len(s) != 2 || s[0] != (Slide{ID: 300, Position: 1, Hidden: true}) || s[1] != (Slide{ID: 299, Position: 2}) {
		t.Fatal(s, err)
	}
}

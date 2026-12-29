package pptx

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	pres  = "ppt/presentation.xml"
	rel   = "ppt/_rels/presentation.xml.rels"
	slide = "ppt/slides/s.xml"
	refs  = "ppt/slides/_rels/s.xml.rels"
	notes = "ppt/notesSlides/n.xml"
)

func sample() map[string]string {
	return map[string]string{
		pres:  `<presentation xmlns:x="urn:test/relationships"><sldIdLst><sldId x:id="a" id="300"/></sldIdLst><extLst><sldIdLst><sldId id="300"/></sldIdLst></extLst></presentation>`,
		rel:   `<Relationships><Relationship Id="a" Type="t/slide" Target="/ppt/slides/s.xml"/><Relationship Id="b" Type="t/theme"/></Relationships>`,
		slide: `<sld show="0"/>`,
		refs:  `<Relationships><Relationship Id="n" Type="t/notesSlide" Target="../notesSlides/n.xml"/></Relationships>`,
		notes: `<notes><cSld><spTree><sp><nvSpPr><nvPr><ph type="hdr"/></nvPr></nvSpPr><txBody><p><r><t>Ignore</t></r></p></txBody></sp><sp><nvSpPr><nvPr><ph type="body"/></nvPr></nvSpPr><txBody><p><r><t> A &amp; </t></r><fld><t>B</t></fld><br/><r><t>日本語</t></r></p><p><r><t>End </t></r></p></txBody></sp></spTree></cSld></notes>`,
	}
}
func pack(t *testing.T, parts map[string]string, method uint16) string {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for n, s := range parts {
		f, e := w.CreateHeader(&zip.FileHeader{Name: n, Method: method})
		if e != nil {
			t.Fatal(e)
		}
		if _, e = f.Write([]byte(s)); e != nil {
			t.Fatal(e)
		}
	}
	if e := w.Close(); e != nil {
		t.Fatal(e)
	}
	file := filepath.Join(t.TempDir(), "日本語 資料.pptx")
	if e := os.WriteFile(file, b.Bytes(), 0600); e != nil {
		t.Fatal(e)
	}
	return file
}
func TestNotesAndSections(t *testing.T) {
	for label, method := range map[string]uint16{"stored": zip.Store, "compressed": zip.Deflate} {
		t.Run(label, func(t *testing.T) {
			got, e := Read(pack(t, sample(), method))
			if e != nil || len(got) != 1 || got[0] != (Slide{ID: 300, Position: 1, Hidden: true, Notes: "A & B\n日本語\nEnd"}) {
				t.Fatalf("%+v %v", got, e)
			}
		})
	}
}
func TestBadDeck(t *testing.T) {
	for _, tc := range []struct{ name, part, old, new string }{
		{"bad id", pres, "300", "text"}, {"missing relationship", pres, "x:id", "other"}, {"duplicate slide", pres, "</sldIdLst>", `<sldId x:id="a" id="300"/></sldIdLst>`},
		{"external", rel, "Target=", `TargetMode="External" Target=`}, {"bad xml", rel, "</Relationships>", ""},
		{"bad slide", slide, "/>", ">"}, {"bad notes", notes, "</notes>", ""},
		{"two notes", refs, "</Relationships>", `<Relationship Id="n2" Type="t/notesSlide" Target="b"/></Relationships>`},
		{"duplicate link", rel, "</Relationships>", `<Relationship Id="a" Type="t/slide" Target="b"/></Relationships>`},
		{"escaping absolute", rel, "/ppt/", "/../ppt/"}, {"query", rel, "/ppt/", "/ppt/?/../"}, {"invalid separator", rel, "/ppt/", `/ppt/\/../`},
		{"missing part", rel, "s.xml", "missing.xml"}, {"broken presentation", pres, "</presentation>", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := sample()
			m[tc.part] = strings.Replace(m[tc.part], tc.old, tc.new, 1)
			if _, e := Read(pack(t, m, zip.Deflate)); e == nil {
				t.Fatal("accepted invalid input")
			}
		})
	}
}
func TestBadArchive(t *testing.T) {
	if _, e := Read("missing.pptx"); e == nil {
		t.Fatal("missing file")
	}
	file := pack(t, sample(), zip.Store)
	b, e := os.ReadFile(file)
	if e != nil {
		t.Fatal(e)
	}
	b[bytes.Index(b, []byte("日本語"))] ^= 1
	if e = os.WriteFile(file, b, 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = Read(file); e == nil {
		t.Fatal("CRC")
	}
}

func TestSlideText(t *testing.T) {
	m := sample()
	m[slide] = `<sld><cSld><spTree><grpSp><sp><txBody><p><r><t>VOICE</t></r><r><t>VOX:声</t></r></p></txBody></sp></grpSp></spTree></cSld><ext><t>ignored</t></ext></sld>`
	slides, e := Read(pack(t, m, zip.Deflate))
	if e != nil || len(slides) != 1 || slides[0].Text != "VOICEVOX:声\n" {
		t.Fatal(slides, e)
	}
}

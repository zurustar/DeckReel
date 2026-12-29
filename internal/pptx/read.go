package pptx

import (
	"archive/zip"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"strconv"
	"strings"
)

type Slide struct {
	ID       uint32
	Position int
	Hidden   bool
	Notes    string
	Text     string
}

// Read text runs in the slide shape tree, including groups and tables.
type shapeText string

func (s *shapeText) UnmarshalXML(d *xml.Decoder, start xml.StartElement) error {
	var b strings.Builder
	for depth := 1; depth > 0; {
		token, e := d.Token()
		if e != nil {
			return e
		}
		switch t := token.(type) {
		case xml.StartElement:
			if t.Name.Local == "t" {
				var text string
				if e = d.DecodeElement(&text, &t); e != nil {
					return e
				}
				b.WriteString(text)
			} else {
				depth++
			}
		case xml.EndElement:
			if t.Name.Local == "p" {
				b.WriteByte('\n')
			}
			depth--
		}
	}
	*s = shapeText(b.String())
	return nil
}

type archive struct{ *zip.Reader }

func (a archive) read(name string, v any) error {
	f, err := a.Open(name)
	if err != nil {
		return err
	}
	defer f.Close()
	const limit = 16 << 20
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return err
	}
	if len(b) > limit {
		return fmt.Errorf("%s exceeds XML size limit", name)
	}
	return xml.Unmarshal(b, v)
}

type relationship struct {
	ID     string `xml:"Id,attr"`
	Type   string `xml:"Type,attr"`
	Target string `xml:"Target,attr"`
	Mode   string `xml:"TargetMode,attr"`
}

func (a archive) links(part, kind string) (map[string]string, error) {
	var r struct {
		Items []relationship `xml:"Relationship"`
	}
	name := path.Join(path.Dir(part), "_rels", path.Base(part)+".rels")
	out := map[string]string{}
	if err := a.read(name, &r); err != nil {
		if kind == "notesSlide" && errors.Is(err, fs.ErrNotExist) {
			return out, nil
		}
		return nil, err
	}
	for _, item := range r.Items {
		if !strings.HasSuffix(item.Type, "/"+kind) {
			continue
		}
		if item.Mode == "External" || strings.ContainsAny(item.Target, "\\?#:") || item.Target == "" || item.ID == "" || out[item.ID] != "" {
			return nil, fmt.Errorf("invalid relationship in %s", name)
		}
		target := item.Target
		if !strings.HasPrefix(target, "/") {
			target = path.Join(path.Dir(part), target)
		}
		target = path.Clean(strings.TrimPrefix(target, "/"))
		if !fs.ValidPath(target) || target == "." {
			return nil, fmt.Errorf("invalid target in %s", name)
		}
		out[item.ID] = target
	}
	return out, nil
}

func (a archive) notes(part string) (string, error) {
	links, err := a.links(part, "notesSlide")
	if err != nil {
		return "", err
	}
	if len(links) > 1 {
		return "", fmt.Errorf("multiple notes for %s", part)
	}
	var paragraphs []string
	for _, name := range links {
		var n struct {
			Shapes []struct {
				Placeholder struct {
					Type string `xml:"type,attr"`
				} `xml:"nvSpPr>nvPr>ph"`
				Lines []struct {
					Runs []struct {
						XMLName xml.Name
						Text    string `xml:"t"`
					} `xml:",any"`
				} `xml:"txBody>p"`
			} `xml:"cSld>spTree>sp"`
		}
		if err := a.read(name, &n); err != nil {
			return "", err
		}
		for _, shape := range n.Shapes {
			if shape.Placeholder.Type != "body" {
				continue
			}
			for _, line := range shape.Lines {
				var b strings.Builder
				for _, run := range line.Runs {
					switch run.XMLName.Local {
					case "r", "fld":
						b.WriteString(run.Text)
					case "br":
						b.WriteByte('\n')
					}
				}
				paragraphs = append(paragraphs, b.String())
			}
		}
	}
	return strings.TrimSpace(strings.Join(paragraphs, "\n")), nil
}

func Read(filename string) ([]Slide, error) {
	z, err := zip.OpenReader(filename)
	if err != nil {
		return nil, err
	}
	defer z.Close()
	a := archive{&z.Reader}
	const name = "ppt/presentation.xml"
	var pres struct {
		IDs []struct {
			Attrs []xml.Attr `xml:",any,attr"`
		} `xml:"sldIdLst>sldId"`
	}
	if err := a.read(name, &pres); err != nil {
		return nil, err
	}
	links, err := a.links(name, "slide")
	if err != nil {
		return nil, err
	}
	seen := map[uint32]bool{}
	var slides []Slide
	for i, entry := range pres.IDs {
		var s Slide
		var part string
		for _, attr := range entry.Attrs {
			if attr.Name.Local != "id" {
				continue
			}
			if attr.Name.Space == "" {
				id, err := strconv.ParseUint(attr.Value, 10, 32)
				s.ID = uint32(id)
				if err != nil {
					return nil, err
				}
			} else if strings.HasSuffix(attr.Name.Space, "/relationships") {
				part = links[attr.Value]
			}
		}
		if s.ID == 0 || seen[s.ID] || part == "" {
			return nil, fmt.Errorf("invalid slide %d", i+1)
		}
		seen[s.ID] = true
		var slide struct {
			Show string    `xml:"show,attr"`
			Text shapeText `xml:"cSld>spTree"`
		}
		if err := a.read(part, &slide); err != nil {
			return nil, err
		}
		s.Position = i + 1
		s.Text = string(slide.Text)
		s.Hidden = slide.Show == "0" || slide.Show == "false"
		s.Notes, err = a.notes(part)
		if err != nil {
			return nil, err
		}
		slides = append(slides, s)
	}
	return slides, nil
}

package tests

import (
	"archive/zip"
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// Opt-in fixtures for comparing image quality between the Mac PDF route and
// the Windows direct export. The deck is generated from any blank 16:9 PPTX
// so both OS can rebuild the same file without extra tools.
//
//	DECKREEL_QUALITY_BASE=base.pptx DECKREEL_QUALITY_OUT=dir go test -run '^TestQualityFixture$' ./tests
//	DECKREEL_COMPARE=ref,dirB[,dirC] DECKREEL_COMPARE_OUT=dir go test -run '^TestCompareRenders$' ./tests
const emu = 12700 // EMU per point

const (
	nsA       = "http://schemas.openxmlformats.org/drawingml/2006/main"
	nsP       = "http://schemas.openxmlformats.org/presentationml/2006/main"
	nsR       = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
	relSlide  = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/slide"
	relLayout = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideLayout"
	relImage  = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/image"
	ctSlide   = "application/vnd.openxmlformats-officedocument.presentationml.slide+xml"
)

// QualitySlides lists what each slide checks; slide 3 is hidden.
var QualitySlides = []string{
	"1: 3840x2160 photo-like image (zone plate up to the 1920px Nyquist limit, gradients, fine stripes)",
	"2: gradients, blurred shadow, glow, soft edges, 50% transparency, PNG with alpha",
	"3: hidden slide (must not be rendered)",
	"4: fonts (Japanese, OS-specific and missing fonts), 8-40pt text, hairlines",
}

func TestQualityFixture(t *testing.T) {
	base, out := os.Getenv("DECKREEL_QUALITY_BASE"), os.Getenv("DECKREEL_QUALITY_OUT")
	if base == "" || out == "" {
		t.Skip("set DECKREEL_QUALITY_BASE and DECKREEL_QUALITY_OUT")
	}
	data, err := buildQualityDeck(base)
	if err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(out, "quality.pptx")
	if err := os.WriteFile(dst, data, 0600); err != nil {
		t.Fatal(err)
	}
	t.Log("wrote", dst)
	for _, s := range QualitySlides {
		t.Log(s)
	}
}

func buildQualityDeck(base string) ([]byte, error) {
	zr, err := zip.OpenReader(base)
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	parts := map[string][]byte{}
	var order []string
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		b, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			return nil, err
		}
		parts[f.Name] = b
		order = append(order, f.Name)
	}
	pres := string(parts["ppt/presentation.xml"])
	if !strings.Contains(pres, `cx="12192000" cy="6858000"`) {
		return nil, fmt.Errorf("base deck must be 16:9 (12192000x6858000 EMU)")
	}
	layout := regexp.MustCompile(`Target="(\.\./slideLayouts/[^"]+)"`).FindStringSubmatch(string(parts["ppt/slides/_rels/slide1.xml.rels"]))
	if layout == nil {
		return nil, fmt.Errorf("base deck needs ppt/slides/slide1.xml with a layout")
	}
	// Drop existing slides and their notes; the masters and theme stay.
	keep := order[:0]
	for _, n := range order {
		if strings.HasPrefix(n, "ppt/slides/") || strings.HasPrefix(n, "ppt/notesSlides/") {
			delete(parts, n)
			continue
		}
		keep = append(keep, n)
	}
	order = keep

	photo, err := encodePNG(zonePlate(3840, 2160))
	if err != nil {
		return nil, err
	}
	badge, err := encodePNG(alphaBadge(600))
	if err != nil {
		return nil, err
	}
	slides := []struct {
		body   string
		hidden bool
		images map[string]string // rId -> media file
	}{
		{photoSlide(), false, map[string]string{"rIdImg1": "quality-photo.png"}},
		{effectsSlide(), false, map[string]string{"rIdImg1": "quality-alpha.png"}},
		{textBox(2, 60, 200, 840, 120, "Hidden slide", "Calibri", 54, "000000"), true, nil},
		{fontsSlide(), false, nil},
	}
	add := func(name string, b []byte) {
		if _, ok := parts[name]; !ok {
			order = append(order, name)
		}
		parts[name] = b
	}
	add("ppt/media/quality-photo.png", photo)
	add("ppt/media/quality-alpha.png", badge)

	relsName := "ppt/_rels/presentation.xml.rels"
	rels := regexp.MustCompile(`<Relationship [^>]*Type="`+regexp.QuoteMeta(relSlide)+`"[^>]*/>`).ReplaceAllString(string(parts[relsName]), "")
	ct := regexp.MustCompile(`<Override PartName="/ppt/(slides|notesSlides)/[^"]+"[^>]*/>`).ReplaceAllString(string(parts["[Content_Types].xml"]), "")
	if !strings.Contains(ct, `Extension="png"`) {
		ct = strings.Replace(ct, "<Default ", `<Default Extension="png" ContentType="image/png"/><Default `, 1)
	}
	var ids strings.Builder
	for i, s := range slides {
		n := i + 1
		show := ""
		if s.hidden {
			show = ` show="0"`
		}
		xml := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`+
			`<p:sld xmlns:a="%s" xmlns:p="%s" xmlns:r="%s"%s><p:cSld><p:spTree>`+
			`<p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr/>%s`+
			`</p:spTree></p:cSld><p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr></p:sld>`, nsA, nsP, nsR, show, s.body)
		add(fmt.Sprintf("ppt/slides/slide%d.xml", n), []byte(xml))
		var r strings.Builder
		r.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`)
		fmt.Fprintf(&r, `<Relationship Id="rIdLayout" Type="%s" Target="%s"/>`, relLayout, layout[1])
		for id, media := range s.images {
			fmt.Fprintf(&r, `<Relationship Id="%s" Type="%s" Target="../media/%s"/>`, id, relImage, media)
		}
		r.WriteString(`</Relationships>`)
		add(fmt.Sprintf("ppt/slides/_rels/slide%d.xml.rels", n), []byte(r.String()))
		rels = strings.Replace(rels, "</Relationships>", fmt.Sprintf(`<Relationship Id="rIdQSlide%d" Type="%s" Target="slides/slide%d.xml"/></Relationships>`, n, relSlide, n), 1)
		ct = strings.Replace(ct, "</Types>", fmt.Sprintf(`<Override PartName="/ppt/slides/slide%d.xml" ContentType="%s"/></Types>`, n, ctSlide), 1)
		fmt.Fprintf(&ids, `<p:sldId id="%d" r:id="rIdQSlide%d"/>`, 300+n, n)
	}
	parts[relsName] = []byte(rels)
	parts["[Content_Types].xml"] = []byte(ct)
	list := regexp.MustCompile(`<p:sldIdLst>.*?</p:sldIdLst>`)
	if !list.MatchString(pres) {
		return nil, fmt.Errorf("presentation.xml has no slide list")
	}
	parts["ppt/presentation.xml"] = []byte(list.ReplaceAllString(pres, "<p:sldIdLst>"+ids.String()+"</p:sldIdLst>"))

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, n := range order {
		w, err := zw.Create(n)
		if err != nil {
			return nil, err
		}
		if _, err := w.Write(parts[n]); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func xfrm(x, y, w, h float64) string {
	return fmt.Sprintf(`<a:xfrm><a:off x="%d" y="%d"/><a:ext cx="%d" cy="%d"/></a:xfrm>`,
		int(x*emu), int(y*emu), int(w*emu), int(h*emu))
}

func xmlEscape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;").Replace(s)
}

func textBox(id int, x, y, w, h float64, text, font string, size float64, rgb string) string {
	f := xmlEscape(font)
	return fmt.Sprintf(`<p:sp><p:nvSpPr><p:cNvPr id="%d" name="Text %d"/><p:cNvSpPr txBox="1"/><p:nvPr/></p:nvSpPr>`+
		`<p:spPr>%s<a:prstGeom prst="rect"><a:avLst/></a:prstGeom><a:noFill/></p:spPr>`+
		`<p:txBody><a:bodyPr wrap="none" lIns="0" tIns="0" rIns="0" bIns="0"/><a:lstStyle/><a:p><a:r>`+
		`<a:rPr lang="ja-JP" sz="%d"><a:solidFill><a:srgbClr val="%s"/></a:solidFill><a:latin typeface="%s"/><a:ea typeface="%s"/></a:rPr>`+
		`<a:t>%s</a:t></a:r></a:p></p:txBody></p:sp>`, id, id, xfrm(x, y, w, h), int(size*100), rgb, f, f, xmlEscape(text))
}

func shape(id int, prst string, x, y, w, h float64, fill, effects string) string {
	return fmt.Sprintf(`<p:sp><p:nvSpPr><p:cNvPr id="%d" name="Shape %d"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr>`+
		`<p:spPr>%s<a:prstGeom prst="%s"><a:avLst/></a:prstGeom>%s<a:ln><a:noFill/></a:ln>%s</p:spPr></p:sp>`,
		id, id, xfrm(x, y, w, h), prst, fill, effects)
}

func line(id int, x, y, w, h, width float64) string {
	return fmt.Sprintf(`<p:cxnSp><p:nvCxnSpPr><p:cNvPr id="%d" name="Line %d"/><p:cNvCxnSpPr/><p:nvPr/></p:nvCxnSpPr>`+
		`<p:spPr>%s<a:prstGeom prst="line"><a:avLst/></a:prstGeom><a:ln w="%d"><a:solidFill><a:srgbClr val="000000"/></a:solidFill></a:ln></p:spPr></p:cxnSp>`,
		id, id, xfrm(x, y, w, h), int(width*emu))
}

func picture(id int, rid string, x, y, w, h float64) string {
	return fmt.Sprintf(`<p:pic><p:nvPicPr><p:cNvPr id="%d" name="Picture %d"/><p:cNvPicPr><a:picLocks noChangeAspect="1"/></p:cNvPicPr><p:nvPr/></p:nvPicPr>`+
		`<p:blipFill><a:blip r:embed="%s"/><a:stretch><a:fillRect/></a:stretch></p:blipFill>`+
		`<p:spPr>%s<a:prstGeom prst="rect"><a:avLst/></a:prstGeom></p:spPr></p:pic>`, id, id, rid, xfrm(x, y, w, h))
}

func gradient(angle int, stops ...string) string {
	var b strings.Builder
	b.WriteString(`<a:gradFill rotWithShape="1"><a:gsLst>`)
	for i, s := range stops {
		fmt.Fprintf(&b, `<a:gs pos="%d">%s</a:gs>`, i*100000/(len(stops)-1), s)
	}
	fmt.Fprintf(&b, `</a:gsLst><a:lin ang="%d" scaled="0"/></a:gradFill>`, angle*60000)
	return b.String()
}

func rgb(hex string) string { return `<a:srgbClr val="` + hex + `"/>` }
func rgba(hex string, alpha int) string {
	return fmt.Sprintf(`<a:srgbClr val="%s"><a:alpha val="%d"/></a:srgbClr>`, hex, alpha*1000)
}
func solid(c string) string { return `<a:solidFill>` + c + `</a:solidFill>` }

func photoSlide() string {
	return picture(2, "rIdImg1", 0, 0, 960, 540) +
		textBox(3, 24, 500, 600, 30, "1: 3840x2160 image / zone plate", "Calibri", 16, "FFFFFF")
}

func effectsSlide() string {
	var b strings.Builder
	b.WriteString(shape(2, "rect", 0, 0, 960, 540, gradient(90, rgb("FFFFFF"), rgb("D8E4F0")), ""))
	b.WriteString(shape(3, "rect", 40, 40, 400, 120, gradient(0, rgb("FF0000"), rgb("FFFF00"), rgb("00FF00"), rgb("00FFFF"), rgb("0000FF"), rgb("FF00FF")), ""))
	b.WriteString(shape(4, "rect", 40, 180, 400, 60, gradient(0, rgb("000000"), rgb("FFFFFF")), ""))
	b.WriteString(shape(5, "roundRect", 500, 50, 180, 120, solid(rgb("4472C4")),
		`<a:effectLst><a:outerShdw blurRad="190500" dist="127000" dir="2700000" algn="tl" rotWithShape="0">`+rgba("000000", 60)+`</a:outerShdw></a:effectLst>`))
	b.WriteString(shape(6, "ellipse", 740, 50, 160, 120, solid(rgb("ED7D31")),
		`<a:effectLst><a:glow rad="228600">`+rgba("FFC000", 60)+`</a:glow></a:effectLst>`))
	b.WriteString(shape(7, "rect", 500, 230, 180, 120, solid(rgb("70AD47")), `<a:effectLst><a:softEdge rad="254000"/></a:effectLst>`))
	for i, c := range []string{"FF0000", "00B050", "0070C0"} {
		x := []float64{60, 150, 105}[i]
		y := []float64{280, 280, 360}[i]
		b.WriteString(shape(8+i, "ellipse", x, y, 160, 160, solid(rgba(c, 50)), ""))
	}
	b.WriteString(shape(11, "rect", 740, 230, 180, 120, gradient(0, rgba("7030A0", 100), rgba("7030A0", 0)), ""))
	b.WriteString(picture(12, "rIdImg1", 720, 370, 150, 150))
	b.WriteString(textBox(13, 500, 380, 200, 30, "2: effects", "Calibri", 16, "000000"))
	return b.String()
}

func fontsSlide() string {
	var b strings.Builder
	id := 2
	sample := "あア漢字 Aa 0123 永"
	fonts := []string{"Yu Gothic", "Meiryo", "Hiragino Sans", "MS Mincho", "Calibri", "Arial", "DeckReel Missing Font"}
	for i, f := range fonts {
		b.WriteString(textBox(id, 30, 20+float64(i)*44, 900, 40, f+": "+sample, f, 24, "000000"))
		id++
	}
	x := 30.0
	for _, size := range []float64{8, 10, 12, 16, 24, 40} {
		b.WriteString(textBox(id, x, 340, 300, 60, fmt.Sprintf("%g文字", size), "Yu Gothic", size, "000000"))
		id++
		x += size*3 + 40
	}
	for i, w := range []float64{0.25, 0.5, 0.75, 1, 2} {
		b.WriteString(line(id, 30, 420+float64(i)*20, 600, 0, w))
		id++
	}
	b.WriteString(textBox(id, 660, 470, 280, 30, "4: fonts / hairlines", "Calibri", 16, "000000"))
	return b.String()
}

// zonePlate peaks at 0.25 cycles per source pixel, which is the Nyquist limit
// after scaling 3840 to 1920: a direct render stays clean, while an image
// downsampled in the PDF loses or aliases the outer rings.
func zonePlate(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	cx, cy := float64(w)/2, float64(h)/2
	rmax := math.Hypot(cx, cy)
	c := 0.125 / rmax
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			dx, dy := float64(x)-cx, float64(y)-cy
			v := 0.5 + 0.5*math.Cos(2*math.Pi*c*(dx*dx+dy*dy))
			r := v*0.8 + 0.2*float64(x)/float64(w)
			g := v*0.8 + 0.2*float64(y)/float64(h)
			bl := v*0.8 + 0.2*(1-float64(x)/float64(w))
			if y > h*7/8 && x < w/2 { // 4px stripes: 2px after scaling
				s := float64((x / 4) % 2)
				r, g, bl = s, s, s
			}
			img.SetNRGBA(x, y, color.NRGBA{uint8(r * 255), uint8(g * 255), uint8(bl * 255), 255})
		}
	}
	return img
}

func alphaBadge(n int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, n, n))
	c := float64(n) / 2
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			d := math.Hypot(float64(x)-c, float64(y)-c) / c
			a := math.Max(0, 1-d)
			img.SetNRGBA(x, y, color.NRGBA{200, 30, 120, uint8(a * 255)})
		}
	}
	return img
}

func encodePNG(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	err := (&png.Encoder{CompressionLevel: png.BestCompression}).Encode(&buf, img)
	return buf.Bytes(), err
}

// TestCompareRenders reports PSNR and the worst 32x32 block of every image
// against the first directory, and writes enlarged crops and difference maps.
func TestCompareRenders(t *testing.T) {
	dirs := strings.Split(os.Getenv("DECKREEL_COMPARE"), ",")
	out := os.Getenv("DECKREEL_COMPARE_OUT")
	if len(dirs) < 2 || out == "" {
		t.Skip("set DECKREEL_COMPARE=ref,dir[,dir] and DECKREEL_COMPARE_OUT")
	}
	names, err := filepath.Glob(filepath.Join(dirs[0], "*.png"))
	if err != nil || len(names) == 0 {
		t.Fatal("no reference images", err)
	}
	sort.Slice(names, func(i, j int) bool { return slideNumber(names[i]) < slideNumber(names[j]) })
	for _, ref := range names {
		base := filepath.Base(ref)
		imgs := []image.Image{}
		for _, d := range dirs {
			img, err := readPNG(filepath.Join(d, base))
			if err != nil {
				t.Errorf("%s: %v", d, err)
				break
			}
			imgs = append(imgs, img)
		}
		if len(imgs) != len(dirs) {
			continue
		}
		for i := 1; i < len(imgs); i++ {
			if imgs[i].Bounds() != imgs[0].Bounds() {
				t.Errorf("%s %s: size %v, reference %v", base, dirs[i], imgs[i].Bounds().Size(), imgs[0].Bounds().Size())
				continue
			}
			psnr, worst, at := compare(imgs[0], imgs[i])
			t.Logf("%s %s: PSNR %.2f dB, worst 32px block mean diff %.1f at %v", base, dirs[i], psnr, worst, at)
			if err := writePNG(filepath.Join(out, fmt.Sprintf("diff-%d-%s", i, base)), diffMap(imgs[0], imgs[i])); err != nil {
				t.Fatal(err)
			}
		}
		if err := writePNG(filepath.Join(out, "crops-"+base), crops(imgs)); err != nil {
			t.Fatal(err)
		}
	}
}

func slideNumber(path string) int {
	n, _ := strconv.Atoi(strings.TrimSuffix(filepath.Base(path), ".png"))
	return n
}

func readPNG(path string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return png.Decode(f)
}

func writePNG(path string, img image.Image) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

func rgb8(c color.Color) (float64, float64, float64) {
	r, g, b, _ := c.RGBA()
	return float64(r >> 8), float64(g >> 8), float64(b >> 8)
}

func compare(a, b image.Image) (psnr, worst float64, at image.Point) {
	r := a.Bounds()
	var sum float64
	const block = 32
	for by := r.Min.Y; by < r.Max.Y; by += block {
		for bx := r.Min.X; bx < r.Max.X; bx += block {
			var bsum float64
			n := 0
			for y := by; y < by+block && y < r.Max.Y; y++ {
				for x := bx; x < bx+block && x < r.Max.X; x++ {
					r1, g1, b1 := rgb8(a.At(x, y))
					r2, g2, b2 := rgb8(b.At(x, y))
					sum += (r1-r2)*(r1-r2) + (g1-g2)*(g1-g2) + (b1-b2)*(b1-b2)
					bsum += (math.Abs(r1-r2) + math.Abs(g1-g2) + math.Abs(b1-b2)) / 3
					n++
				}
			}
			if m := bsum / float64(n); m > worst {
				worst, at = m, image.Pt(bx, by)
			}
		}
	}
	mse := sum / float64(3*r.Dx()*r.Dy())
	if mse == 0 {
		return math.Inf(1), worst, at
	}
	return 10 * math.Log10(255*255/mse), worst, at
}

func diffMap(a, b image.Image) image.Image {
	r := a.Bounds()
	out := image.NewGray(r)
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			r1, g1, b1 := rgb8(a.At(x, y))
			r2, g2, b2 := rgb8(b.At(x, y))
			d := (math.Abs(r1-r2) + math.Abs(g1-g2) + math.Abs(b1-b2)) / 3 * 4
			out.SetGray(x, y, color.Gray{uint8(255 - math.Min(255, d))})
		}
	}
	return out
}

// crops places three 320x180 regions (top-left, center, bottom-left) of each
// image side by side at 2x, one column per directory.
func crops(imgs []image.Image) image.Image {
	const cw, ch, s = 320, 180, 2
	r := imgs[0].Bounds()
	regions := []image.Point{{0, 0}, {r.Dx()/2 - cw/2, r.Dy()/2 - ch/2}, {0, r.Dy() - ch}}
	out := image.NewNRGBA(image.Rect(0, 0, len(imgs)*(cw*s+8), len(regions)*(ch*s+8)))
	for col, img := range imgs {
		for row, p := range regions {
			for y := 0; y < ch*s; y++ {
				for x := 0; x < cw*s; x++ {
					out.Set(col*(cw*s+8)+x, row*(ch*s+8)+y, img.At(img.Bounds().Min.X+p.X+x/s, img.Bounds().Min.Y+p.Y+y/s))
				}
			}
		}
	}
	return out
}

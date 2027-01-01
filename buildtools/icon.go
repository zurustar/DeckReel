package main

import (
	"bytes"
	_ "embed"
	"encoding/binary"
	"image"
	"image/draw"
	"image/png"
)

// アプリのアイコン。icon/deckreel.svg を 1024px の PNG にしたもの。
// Mac の .icns と Windows の .ico リソースは、ビルドのたびにこの PNG から作る。
//
//go:embed icon/deckreel.png
var iconPNG []byte

func iconSource() (*image.RGBA, error) {
	img, err := png.Decode(bytes.NewReader(iconPNG))
	if err != nil {
		return nil, err
	}
	dst := image.NewRGBA(img.Bounds())
	draw.Draw(dst, dst.Bounds(), img, img.Bounds().Min, draw.Src)
	return dst, nil
}

// resize は面積平均で縮小する。image.RGBA は乗算済みアルファなので、縁の色がにじまない。
func resize(src *image.RGBA, size int) *image.RGBA {
	sw, sh := src.Bounds().Dx(), src.Bounds().Dy()
	tmp := make([]float64, size*sh*4)
	for y := 0; y < sh; y++ {
		axis(size, sw, func(dx, sx int, w float64) {
			p := src.PixOffset(sx, y)
			for c := 0; c < 4; c++ {
				tmp[(y*size+dx)*4+c] += w * float64(src.Pix[p+c])
			}
		})
	}
	dst := image.NewRGBA(image.Rect(0, 0, size, size))
	acc := make([]float64, size*size*4)
	for x := 0; x < size; x++ {
		axis(size, sh, func(dy, sy int, w float64) {
			for c := 0; c < 4; c++ {
				acc[(dy*size+x)*4+c] += w * tmp[(sy*size+x)*4+c]
			}
		})
	}
	for i, v := range acc {
		dst.Pix[i] = uint8(min(255, v+0.5))
	}
	return dst
}

// axis は、縮小後の各画素 d に元の画素 s が占める割合 w を渡す（w の合計は 1）。
func axis(dn, sn int, f func(d, s int, w float64)) {
	scale := float64(sn) / float64(dn)
	for d := 0; d < dn; d++ {
		lo, hi := float64(d)*scale, float64(d+1)*scale
		for s := int(lo); s < sn && float64(s) < hi; s++ {
			w := min(hi, float64(s+1)) - max(lo, float64(s))
			f(d, s, w/scale)
		}
	}
}

func iconPNGs(sizes []int) ([][]byte, error) {
	src, err := iconSource()
	if err != nil {
		return nil, err
	}
	out := make([][]byte, len(sizes))
	for i, size := range sizes {
		img := src
		if size != src.Bounds().Dx() {
			img = resize(src, size)
		}
		var b bytes.Buffer
		if err := png.Encode(&b, img); err != nil {
			return nil, err
		}
		out[i] = b.Bytes()
	}
	return out, nil
}

// icns は Mac の .icns を作る。各項目は PNG をそのまま格納する。
func icns() ([]byte, error) {
	types := []string{"icp4", "icp5", "icp6", "ic07", "ic08", "ic09", "ic10", "ic11", "ic12", "ic13", "ic14"}
	sizes := []int{16, 32, 64, 128, 256, 512, 1024, 32, 64, 512, 1024}
	pngs, err := iconPNGs(sizes)
	if err != nil {
		return nil, err
	}
	var body bytes.Buffer
	for i, p := range pngs {
		body.WriteString(types[i])
		binary.Write(&body, binary.BigEndian, uint32(8+len(p)))
		body.Write(p)
	}
	var b bytes.Buffer
	b.WriteString("icns")
	binary.Write(&b, binary.BigEndian, uint32(8+body.Len()))
	b.Write(body.Bytes())
	return b.Bytes(), nil
}

var icoSizes = []int{256, 128, 64, 48, 32, 24, 16}

// icoEntry は .ico の ICONDIRENTRY と、リソースの GRPICONDIRENTRY に共通する前半部分。
func icoEntry(b *bytes.Buffer, size, length int) {
	b.WriteByte(byte(size % 256)) // 256 は 0 と書く
	b.WriteByte(byte(size % 256))
	b.Write([]byte{0, 0})
	binary.Write(b, binary.LittleEndian, [2]uint16{1, 32})
	binary.Write(b, binary.LittleEndian, uint32(length))
}

// syso は Windows の実行ファイルに埋め込むアイコンリソース（amd64 の COFF オブジェクト）を作る。
// Go のリンカーは、main パッケージにある .syso を実行ファイルの .rsrc に取り込む。
// 画像は RT_ICON の 1 番から、まとめは RT_GROUP_ICON の 3 番に置く。
// Wails は 3 番のアイコンをウインドウに使い、エクスプローラーも最初のアイコンまとめを使う。
func syso() ([]byte, error) {
	const (
		rtIcon, rtGroupIcon = 3, 14
		groupID             = 3
		lang                = 0x0409
	)
	pngs, err := iconPNGs(icoSizes)
	if err != nil {
		return nil, err
	}
	var group bytes.Buffer
	binary.Write(&group, binary.LittleEndian, [3]uint16{0, 1, uint16(len(pngs))})
	for i, p := range pngs {
		icoEntry(&group, icoSizes[i], len(p))
		binary.Write(&group, binary.LittleEndian, uint16(i+1))
	}
	type leaf struct {
		id   int
		data []byte
	}
	var icons []leaf
	for i, p := range pngs {
		icons = append(icons, leaf{i + 1, p})
	}
	types := []struct {
		id     int
		leaves []leaf
	}{{rtIcon, icons}, {rtGroupIcon, []leaf{{groupID, group.Bytes()}}}}

	// 配置：ルート → 種類ごとの目録 → ID ごとの言語目録 → データ項目 → データ本体
	dirSize := func(n int) int { return 16 + 8*n }
	off := dirSize(len(types))
	typeOff := make([]int, len(types))
	for i, t := range types {
		typeOff[i] = off
		off += dirSize(len(t.leaves))
	}
	var all []leaf
	for _, t := range types {
		all = append(all, t.leaves...)
	}
	langOff := off
	off += len(all) * dirSize(1)
	entryOff := off
	off += len(all) * 16
	dataOff := make([]int, len(all))
	for i, l := range all {
		dataOff[i] = off
		off += (len(l.data) + 7) &^ 7
	}
	raw := make([]byte, off)
	le := binary.LittleEndian
	dir := func(at, n int) { le.PutUint16(raw[at+14:], uint16(n)) } // ID で指定する項目の数
	item := func(at, id, target int, sub bool) {
		le.PutUint32(raw[at:], uint32(id))
		if sub {
			target |= 1 << 31
		}
		le.PutUint32(raw[at+4:], uint32(target))
	}
	dir(0, len(types))
	k := 0
	for i, t := range types {
		item(16+8*i, t.id, typeOff[i], true)
		dir(typeOff[i], len(t.leaves))
		for j, l := range t.leaves {
			lo := langOff + k*dirSize(1)
			item(typeOff[i]+16+8*j, l.id, lo, true)
			dir(lo, 1)
			item(lo+16, lang, entryOff+k*16, false)
			k++
		}
	}
	var relocs bytes.Buffer
	for i, l := range all {
		e := entryOff + i*16
		le.PutUint32(raw[e:], uint32(dataOff[i])) // リンク時に .rsrc の RVA が足される
		le.PutUint32(raw[e+4:], uint32(len(l.data)))
		copy(raw[dataOff[i]:], l.data)
		binary.Write(&relocs, le, uint32(e))
		binary.Write(&relocs, le, uint32(0))      // 記号 0 番（.rsrc）
		binary.Write(&relocs, le, uint16(0x0003)) // IMAGE_REL_AMD64_ADDR32NB
	}

	const headers = 20 + 40
	rawAt, relocAt := headers, headers+len(raw)
	symAt := relocAt + relocs.Len()
	var b bytes.Buffer
	binary.Write(&b, le, struct {
		Machine, Sections               uint16
		Time, SymbolTable, Symbols      uint32
		OptionalHeader, Characteristics uint16
	}{0x8664, 1, 0, uint32(symAt), 1, 0, 0})
	binary.Write(&b, le, struct {
		Name                            [8]byte
		VirtualSize, VirtualAddress     uint32
		RawSize, RawAt, RelocAt, LineAt uint32
		Relocs, Lines                   uint16
		Characteristics                 uint32
	}{[8]byte{'.', 'r', 's', 'r', 'c'}, 0, 0, uint32(len(raw)), uint32(rawAt), uint32(relocAt), 0,
		uint16(len(all)), 0, 0x40000040}) // 初期化済みデータ、読み取り可
	b.Write(raw)
	b.Write(relocs.Bytes())
	binary.Write(&b, le, struct {
		Name       [8]byte
		Value      uint32
		Section    int16
		Type       uint16
		Class, Aux uint8
	}{[8]byte{'.', 'r', 's', 'r', 'c'}, 0, 1, 0, 3, 0}) // 静的な記号
	binary.Write(&b, le, uint32(4)) // 空の文字列表
	return b.Bytes(), nil
}

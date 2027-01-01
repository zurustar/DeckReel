package main

import (
	"bytes"
	"debug/pe"
	"encoding/binary"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func checkPNG(t *testing.T, b []byte, size int) {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Dx() != size || img.Bounds().Dy() != size {
		t.Fatalf("size %v, want %d", img.Bounds(), size)
	}
	// 角は透明、中央は不透明（角丸の外側が塗られていない）
	if _, _, _, a := img.At(0, 0).RGBA(); a != 0 {
		t.Fatalf("%dpx corner alpha %d", size, a)
	}
	if _, _, _, a := img.At(size/2, size/2).RGBA(); a != 0xffff {
		t.Fatalf("%dpx center alpha %d", size, a)
	}
}

func TestIcns(t *testing.T) {
	b, err := icns()
	if err != nil {
		t.Fatal(err)
	}
	if string(b[:4]) != "icns" || int(binary.BigEndian.Uint32(b[4:])) != len(b) {
		t.Fatal("bad header")
	}
	want := map[string]int{"icp4": 16, "icp5": 32, "icp6": 64, "ic07": 128, "ic08": 256, "ic09": 512,
		"ic10": 1024, "ic11": 32, "ic12": 64, "ic13": 512, "ic14": 1024}
	for p := 8; p < len(b); {
		kind, n := string(b[p:p+4]), int(binary.BigEndian.Uint32(b[p+4:]))
		size, ok := want[kind]
		if !ok {
			t.Fatal("unexpected", kind)
		}
		delete(want, kind)
		checkPNG(t, b[p+8:p+n], size)
		p += n
	}
	if len(want) > 0 {
		t.Fatal("missing", want)
	}
}

// TestSyso は、リソースを埋め込んだ Windows 用の実行ファイルを実際にリンクし、
// RT_GROUP_ICON の 3 番から各サイズの画像をたどれることを確かめる。
func TestSyso(t *testing.T) {
	res, err := syso()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for name, body := range map[string][]byte{
		"go.mod":                  []byte("module probe\n\ngo 1.26\n"),
		"main.go":                 []byte("package main\n\nfunc main() {}\n"),
		"rsrc_windows_amd64.syso": res,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), body, 0644); err != nil {
			t.Fatal(err)
		}
	}
	exe := filepath.Join(dir, "probe.exe")
	cmd := exec.Command("go", "build", "-o", exe, ".")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOOS=windows", "GOARCH=amd64", "CGO_ENABLED=0", "GOFLAGS=")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	f, err := pe.Open(exe)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	sec := f.Section(".rsrc")
	if sec == nil {
		t.Fatal("no .rsrc")
	}
	data, err := sec.Data()
	if err != nil {
		t.Fatal(err)
	}
	le := binary.LittleEndian
	// find は目録 at から id の項目をたどり、その先の位置と、下位目録かどうかを返す
	find := func(at, id int) (int, bool) {
		n := int(le.Uint16(data[at+12:])) + int(le.Uint16(data[at+14:]))
		for i := 0; i < n; i++ {
			e := at + 16 + 8*i
			if id < 0 || int(le.Uint32(data[e:])) == id {
				v := le.Uint32(data[e+4:])
				return int(v &^ (1 << 31)), v&(1<<31) != 0
			}
		}
		t.Fatalf("resource %d not found at %d", id, at)
		return 0, false
	}
	resource := func(kind, id int) []byte {
		a, _ := find(0, kind)
		b, _ := find(a, id)
		c, sub := find(b, -1)
		if sub {
			t.Fatal("unexpected directory")
		}
		rva, size := int(le.Uint32(data[c:])), int(le.Uint32(data[c+4:]))
		at := rva - int(sec.VirtualAddress)
		return data[at : at+size]
	}
	group := resource(14, 3)
	if n := int(le.Uint16(group[4:])); n != len(icoSizes) {
		t.Fatalf("%d icons", n)
	}
	for i, size := range icoSizes {
		e := group[6+14*i:]
		if int(e[0]) != size%256 {
			t.Fatalf("entry %d width %d", i, e[0])
		}
		img := resource(3, int(le.Uint16(e[12:])))
		if int(le.Uint32(e[8:])) != len(img) {
			t.Fatal("size mismatch")
		}
		checkPNG(t, img, size)
	}
}

func TestResize(t *testing.T) {
	src, err := iconSource()
	if err != nil {
		t.Fatal(err)
	}
	// 背景の単色部分（右下の空き）は縮小しても同じ色のまま
	want := src.RGBAAt(720, 780)
	for _, size := range []int{512, 48, 24} {
		got := resize(src, size).RGBAAt(720*size/1024, 780*size/1024)
		if d := int(got.R) - int(want.R); d < -2 || d > 2 || got.A != 255 {
			t.Fatalf("%d: %v, want %v", size, got, want)
		}
	}
}

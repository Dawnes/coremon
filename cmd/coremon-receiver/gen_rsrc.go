//go:build ignore

// Writes rsrc_windows_amd64.syso: the program icon (the Coremon logo) and the
// manifest (Windows 11 look of buttons and fields, DPI aware) as Windows
// resources, which go build links into the exe. Run: go generate.
package main

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"log"
	"os"
)

const manifest = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<assembly xmlns="urn:schemas-microsoft-com:asm.v1" manifestVersion="1.0">
<assemblyIdentity type="win32" name="Coremon.Receiver" version="1.0.0.0" processorArchitecture="amd64"/>
<description>Coremon Receiver</description>
<dependency><dependentAssembly><assemblyIdentity type="win32" name="Microsoft.Windows.Common-Controls" version="6.0.0.0" processorArchitecture="*" publicKeyToken="6595b64144ccf1df" language="*"/></dependentAssembly></dependency>
<application xmlns="urn:schemas-microsoft-com:asm.v3"><windowsSettings>
<dpiAware xmlns="http://schemas.microsoft.com/SMI/2005/WindowsSettings">true</dpiAware>
</windowsSettings></application>
<compatibility xmlns="urn:schemas-microsoft-com:compatibility.v1"><application><supportedOS Id="{8e0f7a12-bfb3-4fe8-b9a5-48fd50a15a9a}"/></application></compatibility>
</assembly>
`

var iconSizes = []int{16, 20, 24, 32, 40, 48, 64, 256}

func pngOf(size int) []byte {
	px := drawLogo(size, nil)
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	for i := 0; i < size*size; i++ {
		img.Set(i%size, i/size, color.NRGBA{px[i*4+2], px[i*4+1], px[i*4], px[i*4+3]})
	}
	var b bytes.Buffer
	png.Encode(&b, img)
	return b.Bytes()
}

type res struct {
	typ, id uint16
	data    []byte
}

func main() {
	var rs []res
	group := new(bytes.Buffer)
	binary.Write(group, binary.LittleEndian, [3]uint16{0, 1, uint16(len(iconSizes))})
	for i, sz := range iconSizes {
		p := pngOf(sz)
		rs = append(rs, res{3, uint16(i + 1), p})
		w := byte(sz)
		if sz >= 256 {
			w = 0
		}
		group.Write([]byte{w, w, 0, 0})
		binary.Write(group, binary.LittleEndian, uint16(1))
		binary.Write(group, binary.LittleEndian, uint16(32))
		binary.Write(group, binary.LittleEndian, uint32(len(p)))
		binary.Write(group, binary.LittleEndian, uint16(i+1))
	}
	rs = append(rs, res{14, 1, group.Bytes()}, res{24, 1, []byte(manifest)})
	if err := os.WriteFile("rsrc_windows_amd64.syso", coff(rs), 0o644); err != nil {
		log.Fatal(err)
	}
}

// coff lays out a resource tree (type → id → language 0x409 → data) in a
// .rsrc section; the data addresses are relocated by the linker.
func coff(rs []res) []byte {
	type typ struct {
		id   uint16
		list []int
	}
	var types []typ
	for i, r := range rs {
		if len(types) == 0 || types[len(types)-1].id != r.typ {
			types = append(types, typ{id: r.typ})
		}
		types[len(types)-1].list = append(types[len(types)-1].list, i)
	}
	dir := func(n int) int { return 16 + 8*n }
	size := dir(len(types))
	nameAt := make([]int, len(types))
	for i, t := range types {
		nameAt[i] = size
		size += dir(len(t.list))
	}
	langAt := make([]int, len(rs))
	for i := range rs {
		langAt[i] = size
		size += dir(1)
	}
	entryAt := make([]int, len(rs))
	for i := range rs {
		entryAt[i] = size
		size += 16
	}
	dataAt := make([]int, len(rs))
	for i, r := range rs {
		size = (size + 7) &^ 7
		dataAt[i] = size
		size += len(r.data)
	}
	sec := make([]byte, (size+7)&^7)
	le := binary.LittleEndian
	putDir := func(at, n int) { le.PutUint16(sec[at+14:], uint16(n)) }
	putEnt := func(at int, id uint32, off int, sub bool) {
		v := uint32(off)
		if sub {
			v |= 0x80000000
		}
		le.PutUint32(sec[at:], id)
		le.PutUint32(sec[at+4:], v)
	}
	putDir(0, len(types))
	for i, t := range types {
		putEnt(16+8*i, uint32(t.id), nameAt[i], true)
		putDir(nameAt[i], len(t.list))
		for j, ri := range t.list {
			putEnt(nameAt[i]+16+8*j, uint32(rs[ri].id), langAt[ri], true)
		}
	}
	var relocs []int
	for i, r := range rs {
		putDir(langAt[i], 1)
		putEnt(langAt[i]+16, 0x409, entryAt[i], false)
		le.PutUint32(sec[entryAt[i]:], uint32(dataAt[i]))
		le.PutUint32(sec[entryAt[i]+4:], uint32(len(r.data)))
		relocs = append(relocs, entryAt[i])
		copy(sec[dataAt[i]:], r.data)
	}

	const hdr, shdr = 20, 40
	relocAt := hdr + shdr + len(sec)
	symAt := relocAt + 10*len(relocs)
	var b bytes.Buffer
	binary.Write(&b, le, struct {
		Machine, Sections        uint16
		Time, SymTab, Syms       uint32
		OptSize, Characteristics uint16
	}{0x8664, 1, 0, uint32(symAt), 1, 0, 0})
	var name [8]byte
	copy(name[:], ".rsrc")
	binary.Write(&b, le, struct {
		Name                          [8]byte
		VSize, VAddr, RawSize, RawPtr uint32
		RelocPtr, LinePtr             uint32
		Relocs, Lines                 uint16
		Characteristics               uint32
	}{name, 0, 0, uint32(len(sec)), hdr + shdr, uint32(relocAt), 0, uint16(len(relocs)), 0, 0x40000040})
	b.Write(sec)
	for _, at := range relocs {
		binary.Write(&b, le, struct {
			Addr, Sym uint32
			Type      uint16
		}{uint32(at), 0, 3}) // IMAGE_REL_AMD64_ADDR32NB
	}
	binary.Write(&b, le, struct {
		Name    [8]byte
		Value   uint32
		Section int16
		Type    uint16
		Class   uint8
		Aux     uint8
	}{name, 0, 1, 0, 3, 0})
	binary.Write(&b, le, uint32(4))
	return b.Bytes()
}

package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"

	mygoui "github.com/egoist/mygo/ui"
)

var (
	appIconSizes = []int{16, 24, 32, 48, 64, 128, 256, 512}
	icoSizes     = []int{16, 24, 32, 48, 64, 128, 256}
)

type icoFrame struct {
	size int
	png  []byte
}

func cmdIcons(root string) error {
	iconsDir := filepath.Join(root, "assets", "icons")
	appSVGPath := filepath.Join(iconsDir, "app-icon.svg")
	markSVGPath := filepath.Join(iconsDir, "mark.svg")

	appSVGBytes, err := os.ReadFile(appSVGPath)
	if err != nil {
		return fmt.Errorf("read %s: %w", appSVGPath, err)
	}
	appSVG, err := mygoui.ParseSVG(appSVGBytes)
	if err != nil {
		return fmt.Errorf("parse %s: %w", appSVGPath, err)
	}
	if unsup := appSVG.Unsupported(); len(unsup) > 0 {
		return fmt.Errorf("%s uses unsupported SVG features: %v", appSVGPath, unsup)
	}

	markSVGBytes, err := os.ReadFile(markSVGPath)
	if err != nil {
		return fmt.Errorf("read %s: %w", markSVGPath, err)
	}
	markSVG, err := mygoui.ParseSVG(markSVGBytes)
	if err != nil {
		return fmt.Errorf("parse %s: %w", markSVGPath, err)
	}
	if unsup := markSVG.Unsupported(); len(unsup) > 0 {
		return fmt.Errorf("%s uses unsupported SVG features: %v", markSVGPath, unsup)
	}

	pngBySize := make(map[int][]byte, len(appIconSizes))
	for _, sz := range appIconSizes {
		img := appSVG.Image(sz, sz, color.White)
		encoded, err := encodePNG(img)
		if err != nil {
			return fmt.Errorf("encode %dx%d PNG: %w", sz, sz, err)
		}
		pngBySize[sz] = encoded

		outPath := filepath.Join(iconsDir, fmt.Sprintf("icon-%d.png", sz))
		if err := os.WriteFile(outPath, encoded, 0o644); err != nil {
			return fmt.Errorf("write %s: %w", outPath, err)
		}
	}

	// Render monochrome template tray icon (32x32 @2x for crisp 16pt tray rendering).
	trayImg := markSVG.Image(32, 32, color.Black)
	trayPNG, err := encodePNG(trayImg)
	if err != nil {
		return fmt.Errorf("encode tray PNG: %w", err)
	}
	trayPath := filepath.Join(iconsDir, "tray-32.png")
	if err := os.WriteFile(trayPath, trayPNG, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", trayPath, err)
	}

	// Copy embedded runtime assets into internal/ui/assets/files so go:embed bundles them cleanly.
	embedDir := filepath.Join(root, "internal", "ui", "assets", "files")
	if err := os.MkdirAll(embedDir, 0o755); err != nil {
		return fmt.Errorf("create %s: %w", embedDir, err)
	}
	for name, data := range map[string][]byte{
		"app-icon.svg": appSVGBytes,
		"mark.svg":     markSVGBytes,
		"tray-32.png":  trayPNG,
		"icon-64.png":  pngBySize[64],
	} {
		if err := os.WriteFile(filepath.Join(embedDir, name), data, 0o644); err != nil {
			return fmt.Errorf("write embedded asset %s: %w", name, err)
		}
	}

	frames := make([]icoFrame, 0, len(icoSizes))
	for _, sz := range icoSizes {
		frames = append(frames, icoFrame{size: sz, png: pngBySize[sz]})
	}

	icoBytes := buildICO(frames)
	icoPath := filepath.Join(iconsDir, "tiny-rtsp.ico")
	if err := os.WriteFile(icoPath, icoBytes, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", icoPath, err)
	}

	sysoBytes := buildWindowsAMD64IconSYSO(frames)
	sysoPath := filepath.Join(root, "cmd", "tiny-rtsp", "rsrc_windows_amd64.syso")
	if err := os.WriteFile(sysoPath, sysoBytes, 0o644); err != nil {
		return fmt.Errorf("write %s: %w", sysoPath, err)
	}

	fmt.Printf("Generated HD icon suite (%d PNGs, tray-32.png, tiny-rtsp.ico, rsrc_windows_amd64.syso)\n", len(appIconSizes))
	return nil
}

func encodePNG(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	if err := enc.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func buildICO(frames []icoFrame) []byte {
	var buf bytes.Buffer
	_ = binary.Write(&buf, binary.LittleEndian, uint16(0))           // Reserved
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1))           // Type: 1 = ICO
	_ = binary.Write(&buf, binary.LittleEndian, uint16(len(frames))) // Count

	offset := uint32(6 + len(frames)*16)
	for _, f := range frames {
		dim := byte(f.size)
		if f.size >= 256 {
			dim = 0
		}
		buf.WriteByte(dim)
		buf.WriteByte(dim)
		buf.WriteByte(0)
		buf.WriteByte(0)
		_ = binary.Write(&buf, binary.LittleEndian, uint16(1))
		_ = binary.Write(&buf, binary.LittleEndian, uint16(32))
		_ = binary.Write(&buf, binary.LittleEndian, uint32(len(f.png)))
		_ = binary.Write(&buf, binary.LittleEndian, offset)
		offset += uint32(len(f.png))
	}

	for _, f := range frames {
		buf.Write(f.png)
	}
	return buf.Bytes()
}

func buildGroupIconResource(frames []icoFrame) []byte {
	var buf bytes.Buffer
	_ = binary.Write(&buf, binary.LittleEndian, uint16(0))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(len(frames)))

	for i, f := range frames {
		dim := byte(f.size)
		if f.size >= 256 {
			dim = 0
		}
		buf.WriteByte(dim)
		buf.WriteByte(dim)
		buf.WriteByte(0)
		buf.WriteByte(0)
		_ = binary.Write(&buf, binary.LittleEndian, uint16(1))
		_ = binary.Write(&buf, binary.LittleEndian, uint16(32))
		_ = binary.Write(&buf, binary.LittleEndian, uint32(len(f.png)))
		_ = binary.Write(&buf, binary.LittleEndian, uint16(i+1)) // RT_ICON resource ID
	}
	return buf.Bytes()
}

// buildWindowsAMD64IconSYSO constructs a minimal valid COFF x64 .rsrc object file
// containing RT_ICON (3) entries 1..N and RT_GROUP_ICON (14) entry 1.
func buildWindowsAMD64IconSYSO(frames []icoFrame) []byte {
	const (
		rtIcon      uint32 = 3
		rtGroupIcon uint32 = 14
		langENUS    uint32 = 0x0409
		dirFlag     uint32 = 0x80000000
	)

	groupData := buildGroupIconResource(frames)
	nIcons := len(frames)

	rootOff := uint32(0)
	rtIconDirOff := rootOff + 16 + 2*8
	rtGroupDirOff := rtIconDirOff + 16 + uint32(nIcons)*8
	iconLangBaseOff := rtGroupDirOff + 16 + 8
	groupLangOff := iconLangBaseOff + uint32(nIcons)*(16+8)
	dataEntriesBaseOff := groupLangOff + 16 + 8
	payloadBaseOff := dataEntriesBaseOff + uint32(nIcons+1)*16

	var rsrc bytes.Buffer
	writeDirHeader := func(numIDEntries uint16) {
		_ = binary.Write(&rsrc, binary.LittleEndian, uint32(0))
		_ = binary.Write(&rsrc, binary.LittleEndian, uint32(0))
		_ = binary.Write(&rsrc, binary.LittleEndian, uint16(0))
		_ = binary.Write(&rsrc, binary.LittleEndian, uint16(0))
		_ = binary.Write(&rsrc, binary.LittleEndian, uint16(0))
		_ = binary.Write(&rsrc, binary.LittleEndian, numIDEntries)
	}
	writeDirEntry := func(id, offset uint32) {
		_ = binary.Write(&rsrc, binary.LittleEndian, id)
		_ = binary.Write(&rsrc, binary.LittleEndian, offset)
	}

	// 1. Root directory
	writeDirHeader(2)
	writeDirEntry(rtIcon, dirFlag|rtIconDirOff)
	writeDirEntry(rtGroupIcon, dirFlag|rtGroupDirOff)

	// 2. RT_ICON name/ID directory
	writeDirHeader(uint16(nIcons))
	for i := range nIcons {
		writeDirEntry(uint32(i+1), dirFlag|(iconLangBaseOff+uint32(i)*24))
	}

	// 3. RT_GROUP_ICON name/ID directory
	writeDirHeader(1)
	writeDirEntry(1, dirFlag|groupLangOff)

	// 4. Lang directories for RT_ICON 1..N
	for i := range nIcons {
		writeDirHeader(1)
		writeDirEntry(langENUS, dataEntriesBaseOff+uint32(i)*16)
	}

	// 5. Lang directory for RT_GROUP_ICON 1
	writeDirHeader(1)
	writeDirEntry(langENUS, dataEntriesBaseOff+uint32(nIcons)*16)

	payloadOffsets := make([]uint32, nIcons+1)
	curPayloadOff := payloadBaseOff
	for i, f := range frames {
		payloadOffsets[i] = curPayloadOff
		curPayloadOff = align4(curPayloadOff + uint32(len(f.png)))
	}
	payloadOffsets[nIcons] = curPayloadOff

	relocOffsets := make([]uint32, 0, nIcons+1)
	writeDataEntry := func(dataRVA, size uint32) {
		relocOffsets = append(relocOffsets, uint32(rsrc.Len()))
		_ = binary.Write(&rsrc, binary.LittleEndian, dataRVA)
		_ = binary.Write(&rsrc, binary.LittleEndian, size)
		_ = binary.Write(&rsrc, binary.LittleEndian, uint32(0))
		_ = binary.Write(&rsrc, binary.LittleEndian, uint32(0))
	}
	for i, f := range frames {
		writeDataEntry(payloadOffsets[i], uint32(len(f.png)))
	}
	writeDataEntry(payloadOffsets[nIcons], uint32(len(groupData)))

	writeAlignedPayload := func(data []byte) {
		rsrc.Write(data)
		for rsrc.Len()%4 != 0 {
			rsrc.WriteByte(0)
		}
	}
	for _, f := range frames {
		writeAlignedPayload(f.png)
	}
	writeAlignedPayload(groupData)

	rsrcBytes := rsrc.Bytes()

	const (
		coffHeaderSize    = 20
		sectionHeaderSize = 40
		relocEntrySize    = 10
	)
	rawDataPtr := uint32(coffHeaderSize + sectionHeaderSize)
	relocPtr := rawDataPtr + uint32(len(rsrcBytes))
	symTabPtr := relocPtr + uint32(len(relocOffsets)*relocEntrySize)

	var out bytes.Buffer
	_ = binary.Write(&out, binary.LittleEndian, uint16(0x8664)) // IMAGE_FILE_MACHINE_AMD64
	_ = binary.Write(&out, binary.LittleEndian, uint16(1))
	_ = binary.Write(&out, binary.LittleEndian, uint32(0))
	_ = binary.Write(&out, binary.LittleEndian, symTabPtr)
	_ = binary.Write(&out, binary.LittleEndian, uint32(1))
	_ = binary.Write(&out, binary.LittleEndian, uint16(0))
	_ = binary.Write(&out, binary.LittleEndian, uint16(0))

	out.Write([]byte(".rsrc\x00\x00\x00"))
	_ = binary.Write(&out, binary.LittleEndian, uint32(len(rsrcBytes)))
	_ = binary.Write(&out, binary.LittleEndian, uint32(0))
	_ = binary.Write(&out, binary.LittleEndian, uint32(len(rsrcBytes)))
	_ = binary.Write(&out, binary.LittleEndian, rawDataPtr)
	_ = binary.Write(&out, binary.LittleEndian, relocPtr)
	_ = binary.Write(&out, binary.LittleEndian, uint32(0))
	_ = binary.Write(&out, binary.LittleEndian, uint16(len(relocOffsets)))
	_ = binary.Write(&out, binary.LittleEndian, uint16(0))
	_ = binary.Write(&out, binary.LittleEndian, uint32(0x40000040))

	out.Write(rsrcBytes)

	for _, off := range relocOffsets {
		_ = binary.Write(&out, binary.LittleEndian, off)
		_ = binary.Write(&out, binary.LittleEndian, uint32(0))
		_ = binary.Write(&out, binary.LittleEndian, uint16(0x0003)) // IMAGE_REL_AMD64_ADDR32NB
	}

	out.Write([]byte(".rsrc\x00\x00\x00"))
	_ = binary.Write(&out, binary.LittleEndian, uint32(0))
	_ = binary.Write(&out, binary.LittleEndian, int16(1))
	_ = binary.Write(&out, binary.LittleEndian, uint16(0))
	out.WriteByte(3) // IMAGE_SYM_CLASS_STATIC
	out.WriteByte(0)

	_ = binary.Write(&out, binary.LittleEndian, uint32(4))
	return out.Bytes()
}

func align4(n uint32) uint32 {
	if rem := n % 4; rem != 0 {
		return n + (4 - rem)
	}
	return n
}

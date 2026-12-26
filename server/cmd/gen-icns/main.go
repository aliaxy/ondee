// Command gen-icns renders the canonical "Lueur Pane" ondee application icon as a macOS .icns
// (256x256 + 512x512 PNG chunks) or a Windows multi-resolution .ico (32/64/128/256 PNG entries).
package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"image/png"
	"os"

	"github.com/aliaxy/ondee/server/internal/tray"
)

func main() {
	outPath := flag.String("o", "ondee.icns", "output .icns file path (ignored if -ico is set without -o)")
	icoPath := flag.String("ico", "", "optional output Windows .ico file path")
	flag.Parse()

	writeICNS := *icoPath == ""
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "o" {
			writeICNS = true
		}
	})

	if writeICNS {
		if err := buildICNS(*outPath); err != nil {
			fmt.Fprintf(os.Stderr, "%v\n", err)
			os.Exit(1)
		}
	}
	if *icoPath != "" {
		if err := buildICO(*icoPath); err != nil {
			fmt.Fprintf(os.Stderr, "%v\n", err)
			os.Exit(1)
		}
	}
}

func renderIconPNG(size int) ([]byte, error) {
	var buf bytes.Buffer
	if err := png.Encode(&buf, tray.RenderAppIcon(size)); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func buildICNS(outPath string) error {
	png256, err := renderIconPNG(256)
	if err != nil {
		return fmt.Errorf("render 256px icon: %w", err)
	}
	png512, err := renderIconPNG(512)
	if err != nil {
		return fmt.Errorf("render 512px icon: %w", err)
	}

	var body bytes.Buffer
	writeChunk(&body, "ic08", png256)
	writeChunk(&body, "ic09", png512)

	var icns bytes.Buffer
	icns.WriteString("icns")
	_ = binary.Write(&icns, binary.BigEndian, uint32(8+body.Len())) //nolint:gosec // bounded icon buffer
	icns.Write(body.Bytes())

	if err := os.WriteFile(outPath, icns.Bytes(), 0o600); err != nil {
		return fmt.Errorf("write %s: %w", outPath, err)
	}
	return nil
}

// buildICO writes a modern PNG-compressed Windows .ico containing 32/64/128/256px frames.
func buildICO(outPath string) error {
	sizes := []int{32, 64, 128, 256}
	frames := make([][]byte, 0, len(sizes))
	for _, sz := range sizes {
		raw, err := renderIconPNG(sz)
		if err != nil {
			return fmt.Errorf("render %dpx ico frame: %w", sz, err)
		}
		frames = append(frames, raw)
	}

	var buf bytes.Buffer
	// ICONDIR header: reserved(0), type(1=ICO), count
	_ = binary.Write(&buf, binary.LittleEndian, uint16(0))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(1))
	_ = binary.Write(&buf, binary.LittleEndian, uint16(len(frames))) //nolint:gosec // 4 frames

	offset := uint32(6 + 16*len(frames)) //nolint:gosec // small fixed header
	for i, sz := range sizes {
		dim := byte(sz) //nolint:gosec // 256 wraps to 0 per ICO spec
		if sz >= 256 {
			dim = 0
		}
		buf.WriteByte(dim)                                                  // width
		buf.WriteByte(dim)                                                  // height
		buf.WriteByte(0)                                                    // color palette
		buf.WriteByte(0)                                                    // reserved
		_ = binary.Write(&buf, binary.LittleEndian, uint16(1))              // color planes
		_ = binary.Write(&buf, binary.LittleEndian, uint16(32))             // bits per pixel
		_ = binary.Write(&buf, binary.LittleEndian, uint32(len(frames[i]))) //nolint:gosec // bounded png
		_ = binary.Write(&buf, binary.LittleEndian, offset)
		offset += uint32(len(frames[i])) //nolint:gosec // bounded png
	}
	for _, raw := range frames {
		buf.Write(raw)
	}

	if err := os.WriteFile(outPath, buf.Bytes(), 0o600); err != nil {
		return fmt.Errorf("write %s: %w", outPath, err)
	}
	return nil
}

func writeChunk(dst *bytes.Buffer, fourCC string, payload []byte) {
	dst.WriteString(fourCC)
	_ = binary.Write(dst, binary.BigEndian, uint32(8+len(payload))) //nolint:gosec // bounded chunk payload
	dst.Write(payload)
}

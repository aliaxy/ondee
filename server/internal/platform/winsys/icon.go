package winsys

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"math"
)

const maxIconDim = 1024

// ErrInvalidIconBitmap indicates invalid dimensions or truncated bitmap buffers.
var ErrInvalidIconBitmap = errors.New("invalid icon bitmap dimensions or buffer")

// DecodeBGRAIcon converts a top-down 32-bit BGRA Win32 DIB buffer (and optional
// 1-bit top-down AND mask for legacy icons lacking alpha) into an NRGBA image.
func DecodeBGRAIcon(colorBGRA, maskBits []byte, width, height int) (*image.NRGBA, error) {
	if width <= 0 || height <= 0 || width > maxIconDim || height > maxIconDim {
		return nil, ErrInvalidIconBitmap
	}
	if len(colorBGRA) < width*height*4 {
		return nil, ErrInvalidIconBitmap
	}

	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	hasAlpha := false
	for y := range height {
		rowOff := y * width * 4
		for x := range width {
			p := rowOff + x*4
			b := colorBGRA[p]
			g := colorBGRA[p+1]
			r := colorBGRA[p+2]
			a := colorBGRA[p+3]
			if a != 0 {
				hasAlpha = true
			}
			img.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: a})
		}
	}

	if !hasAlpha {
		maskStride := ((width + 31) / 32) * 4
		hasMask := len(maskBits) >= maskStride*height
		for y := range height {
			for x := range width {
				off := img.PixOffset(x, y)
				if hasMask {
					maskByte := maskBits[y*maskStride+x/8]
					maskBit := (maskByte >> (7 - uint(x%8))) & 1
					if maskBit == 1 {
						img.Pix[off+3] = 0
						continue
					}
				}
				img.Pix[off+3] = 255
			}
		}
	}

	return img, nil
}

// EncodeResizedPNG resizes src to size x size using premultiplied-alpha area
// averaging (for downscaling) or bilinear interpolation (for upscaling) and
// encodes the result as a compact PNG.
func EncodeResizedPNG(src image.Image, size int) ([]byte, error) {
	if src == nil || size <= 0 || size > maxIconDim {
		return nil, ErrInvalidIconBitmap
	}
	b := src.Bounds()
	if b.Dx() <= 0 || b.Dy() <= 0 {
		return nil, ErrInvalidIconBitmap
	}

	var dst image.Image
	if b.Dx() == size && b.Dy() == size {
		dst = src
	} else {
		dst = resizeNRGBA(src, size, size)
	}

	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	if err := enc.Encode(&buf, dst); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func resizeNRGBA(src image.Image, dstW, dstH int) *image.NRGBA {
	sb := src.Bounds()
	srcW := sb.Dx()
	srcH := sb.Dy()

	// Normalize source into NRGBA once for fast direct slice access.
	srcImg := image.NewNRGBA(image.Rect(0, 0, srcW, srcH))
	for y := range srcH {
		for x := range srcW {
			srcImg.Set(x, y, color.NRGBAModel.Convert(src.At(sb.Min.X+x, sb.Min.Y+y)))
		}
	}

	dst := image.NewNRGBA(image.Rect(0, 0, dstW, dstH))
	if srcW >= dstW && srcH >= dstH {
		scaleBoxAverage(srcImg, dst)
	} else {
		scaleBilinear(srcImg, dst)
	}
	return dst
}

func scaleBoxAverage(src, dst *image.NRGBA) {
	srcW := src.Bounds().Dx()
	srcH := src.Bounds().Dy()
	dstW := dst.Bounds().Dx()
	dstH := dst.Bounds().Dy()
	scaleX := float64(srcW) / float64(dstW)
	scaleY := float64(srcH) / float64(dstH)

	for dy := range dstH {
		y0 := float64(dy) * scaleY
		y1 := float64(dy+1) * scaleY
		iy0 := int(math.Floor(y0))
		iy1 := min(int(math.Ceil(y1)), srcH)

		for dx := range dstW {
			x0 := float64(dx) * scaleX
			x1 := float64(dx+1) * scaleX
			ix0 := int(math.Floor(x0))
			ix1 := min(int(math.Ceil(x1)), srcW)

			var sumR, sumG, sumB, sumA, totalW float64
			for sy := iy0; sy < iy1; sy++ {
				wy := min(float64(sy+1), y1) - max(float64(sy), y0)
				if wy <= 0 {
					continue
				}
				for sx := ix0; sx < ix1; sx++ {
					wx := min(float64(sx+1), x1) - max(float64(sx), x0)
					if wx <= 0 {
						continue
					}
					w := wx * wy
					off := src.PixOffset(sx, sy)
					a := float64(src.Pix[off+3]) / 255.0
					sumR += float64(src.Pix[off]) * a * w
					sumG += float64(src.Pix[off+1]) * a * w
					sumB += float64(src.Pix[off+2]) * a * w
					sumA += a * w
					totalW += w
				}
			}

			if totalW <= 0 || sumA <= 0 {
				continue
			}
			outA := sumA / totalW
			dst.SetNRGBA(dx, dy, color.NRGBA{
				R: clampByte(sumR / sumA),
				G: clampByte(sumG / sumA),
				B: clampByte(sumB / sumA),
				A: clampByte(outA * 255.0),
			})
		}
	}
}

func scaleBilinear(src, dst *image.NRGBA) {
	srcW := src.Bounds().Dx()
	srcH := src.Bounds().Dy()
	dstW := dst.Bounds().Dx()
	dstH := dst.Bounds().Dy()

	for dy := range dstH {
		sy := (float64(dy)+0.5)*float64(srcH)/float64(dstH) - 0.5
		sy = min(max(sy, 0), float64(srcH-1))
		y0 := int(math.Floor(sy))
		y1 := min(y0+1, srcH-1)
		fy := sy - float64(y0)

		for dx := range dstW {
			sx := (float64(dx)+0.5)*float64(srcW)/float64(dstW) - 0.5
			sx = min(max(sx, 0), float64(srcW-1))
			x0 := int(math.Floor(sx))
			x1 := min(x0+1, srcW-1)
			fx := sx - float64(x0)

			w00 := (1 - fx) * (1 - fy)
			w10 := fx * (1 - fy)
			w01 := (1 - fx) * fy
			w11 := fx * fy

			var sumR, sumG, sumB, sumA float64
			add := func(px, py int, w float64) {
				off := src.PixOffset(px, py)
				a := float64(src.Pix[off+3]) / 255.0
				sumR += float64(src.Pix[off]) * a * w
				sumG += float64(src.Pix[off+1]) * a * w
				sumB += float64(src.Pix[off+2]) * a * w
				sumA += a * w
			}
			add(x0, y0, w00)
			add(x1, y0, w10)
			add(x0, y1, w01)
			add(x1, y1, w11)

			if sumA <= 0 {
				continue
			}
			dst.SetNRGBA(dx, dy, color.NRGBA{
				R: clampByte(sumR / sumA),
				G: clampByte(sumG / sumA),
				B: clampByte(sumB / sumA),
				A: clampByte(sumA * 255.0),
			})
		}
	}
}

func clampByte(v float64) uint8 {
	r := math.Round(v)
	if r <= 0 {
		return 0
	}
	if r >= 255 {
		return 255
	}
	return uint8(r)
}

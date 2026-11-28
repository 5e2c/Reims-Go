package tray

import (
	"bytes"
	"image"
	"image/draw"
	"image/png"
)

// VMItem is a lightweight summary shown inside the system tray menu.
type VMItem struct {
	Name    string
	Running bool
}

// Snapshot holds the live state read each time the user opens the tray menu.
type Snapshot struct {
	LocaleZh bool
	VMs      []VMItem
}

// Callbacks wires tray actions back into the Wails application.
type Callbacks struct {
	OnShow          func()
	OnStartVM       func(name string)
	OnStopVM        func(name string)
	OnOpenSharedDir func(name string)
	OnQuit          func()
	GetSnapshot     func() Snapshot
}

// resizePNGIcon scales an embedded PNG (e.g. assets/logo.png) to size×size PNG
// bytes suitable for Windows CreateIconFromResourceEx.
func resizePNGIcon(srcPNG []byte, size int) ([]byte, error) {
	if len(srcPNG) == 0 || size <= 0 {
		return nil, nil
	}
	img, err := png.Decode(bytes.NewReader(srcPNG))
	if err != nil {
		return nil, err
	}
	sb := img.Bounds()
	sw, sh := sb.Dx(), sb.Dy()
	if sw == size && sh == size {
		return srcPNG, nil
	}
	src := image.NewNRGBA(image.Rect(0, 0, sw, sh))
	draw.Draw(src, src.Bounds(), img, sb.Min, draw.Src)

	dst := image.NewNRGBA(image.Rect(0, 0, size, size))
	// Box-filter downscale for crisp tray icon edges without external dependencies.
	for y := 0; y < size; y++ {
		y0 := y * sh / size
		y1 := (y + 1) * sh / size
		if y1 <= y0 {
			y1 = y0 + 1
		}
		if y1 > sh {
			y1 = sh
		}
		for x := 0; x < size; x++ {
			x0 := x * sw / size
			x1 := (x + 1) * sw / size
			if x1 <= x0 {
				x1 = x0 + 1
			}
			if x1 > sw {
				x1 = sw
			}
			var rSum, gSum, bSum, aSum, count uint64
			for sy := y0; sy < y1; sy++ {
				row := src.Pix[sy*src.Stride:]
				for sx := x0; sx < x1; sx++ {
					off := sx * 4
					a := uint64(row[off+3])
					rSum += uint64(row[off+0]) * a
					gSum += uint64(row[off+1]) * a
					bSum += uint64(row[off+2]) * a
					aSum += a
					count++
				}
			}
			doff := y*dst.Stride + x*4
			if aSum > 0 && count > 0 {
				dst.Pix[doff+0] = uint8(rSum / aSum)
				dst.Pix[doff+1] = uint8(gSum / aSum)
				dst.Pix[doff+2] = uint8(bSum / aSum)
				dst.Pix[doff+3] = uint8(aSum / count)
			}
		}
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, dst); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

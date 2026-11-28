package thumb

import (
	"bufio"
	"bytes"
	"fmt"
	"image"
	"image/color"
	"testing"
)

func ppm(w, h int, fill func(x, y int) [3]byte) []byte {
	var b bytes.Buffer
	fmt.Fprintf(&b, "P6\n# qemu\n%d %d\n255\n", w, h)
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			p := fill(x, y)
			b.Write(p[:])
		}
	}
	return b.Bytes()
}

func TestDecodePPM(t *testing.T) {
	data := ppm(3, 2, func(x, y int) [3]byte { return [3]byte{byte(x * 100), byte(y * 100), 7} })
	img, err := decodePPM(bufio.NewReader(bytes.NewReader(data)))
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Dx() != 3 || img.Bounds().Dy() != 2 {
		t.Fatalf("size %v", img.Bounds())
	}
	r, g, b, _ := img.At(2, 1).RGBA()
	if r>>8 != 200 || g>>8 != 100 || b>>8 != 7 {
		t.Fatalf("pixel (2,1) = %d,%d,%d", r>>8, g>>8, b>>8)
	}
}

func TestDecodePPMRejectsP3(t *testing.T) {
	if _, err := decodePPM(bufio.NewReader(bytes.NewReader([]byte("P3\n1 1\n255\n0 0 0\n")))); err == nil {
		t.Fatal("want error for ASCII PPM")
	}
}

func TestScaleKeepsAspect(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 1920, 1080))
	out := Scale(img, 640)
	if out.Bounds().Dx() != 640 || out.Bounds().Dy() != 360 {
		t.Fatalf("scaled to %v", out.Bounds())
	}
	if Scale(img, 4000) != image.Image(img) {
		t.Fatal("smaller-than-max image should pass through")
	}
}

func TestBlank(t *testing.T) {
	flat := image.NewRGBA(image.Rect(0, 0, 200, 100))
	if !Blank(flat) {
		t.Fatal("all-black frame should be blank")
	}
	busy := image.NewRGBA(image.Rect(0, 0, 200, 100))
	for y := 0; y < 100; y++ {
		for x := 0; x < 200; x++ {
			if (x/20+y/20)%2 == 0 {
				busy.Set(x, y, color.White)
			}
		}
	}
	if Blank(busy) {
		t.Fatal("checkerboard frame should not be blank")
	}
}

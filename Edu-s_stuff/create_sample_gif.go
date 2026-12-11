//go:build ignore

// Regenerates the sample GIFs in photosforuse/ with Go's own (valid) GIF encoder.
// Run from the project folder:  go run create_sample_gif.go
package main

import (
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"math"
	"os"
)

var palette = color.Palette{
	color.RGBA{A: 255},
	color.RGBA{R: 255, A: 255},
	color.RGBA{R: 255, G: 255, B: 255, A: 255},
	color.RGBA{G: 255, A: 255},
}

func newFrame(w, h int) *image.Paletted { return image.NewPaletted(image.Rect(0, 0, w, h), palette) }

func movingBars() *gif.GIF {
	const w, h, n = 64, 16, 8
	a := &gif.GIF{}
	for f := 0; f < n; f++ {
		fr := newFrame(w, h)
		for bar := 0; bar < 4; bar++ {
			x := (f*4 + bar*16) % w
			for y := 2; y < h-2; y++ {
				for dx := 0; dx < 4; dx++ {
					fr.SetColorIndex((x+dx)%w, y, uint8(1+bar%2))
				}
			}
		}
		a.Image, a.Delay = append(a.Image, fr), append(a.Delay, 8)
	}
	return a
}

func heartBlink() *gif.GIF {
	rows := []string{
		"................", "................", "..#####..#####..", "..############..",
		".##############.", ".##############.", ".##############.", ".##############.",
		"..############..", "...##########...", "....########....", ".....######.....",
		"......####......", ".......##.......", "................", "................",
	}
	a := &gif.GIF{}
	for f := 0; f < 2; f++ {
		fr := newFrame(16, 16)
		if f == 0 {
			for y, r := range rows {
				for x, c := range r {
					if c == '#' {
						fr.SetColorIndex(x, y, 1)
					}
				}
			}
		}
		a.Image, a.Delay = append(a.Image, fr), append(a.Delay, 50)
	}
	return a
}

func movingSignal() *gif.GIF {
	const w, h, n = 128, 16, 16
	a := &gif.GIF{}
	for f := 0; f < n; f++ {
		fr := newFrame(w, h)
		for x := 0; x < w; x++ {
			phase := 2*math.Pi*float64(x)/32 - 2*math.Pi*float64(f)/n
			y := int(math.Round(7.5 + 6*math.Sin(phase)))
			fr.SetColorIndex(x, y, 3)
		}
		a.Image, a.Delay = append(a.Image, fr), append(a.Delay, 8)
	}
	return a
}

func write(path string, a *gif.GIF) {
	f, err := os.Create(path)
	if err != nil {
		panic(err)
	}
	if err := gif.EncodeAll(f, a); err != nil {
		panic(err)
	}
	f.Close()
	c, _ := os.Open(path)
	d, err := gif.DecodeAll(c)
	c.Close()
	if err != nil {
		panic(err)
	}
	fmt.Printf("Wrote %s (%d frames)\n", path, len(d.Image))
}

func main() {
	write("photosforuse/mask-test-moving-bars.gif", movingBars())
	write("photosforuse/mask-test-moving-bars-valid.gif", movingBars())
	write("photosforuse/mask-test-heart-blink.gif", heartBlink())
	write("photosforuse/mask-test-moving-signal.gif", movingSignal())
}

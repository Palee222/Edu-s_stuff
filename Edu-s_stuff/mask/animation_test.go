package mask

import (
	"image"
	"image/color"
	"image/gif"
	"testing"
)

func TestEncodeGIFFramesCompositesFramesAndHonorsDisposal(t *testing.T) {
	palette := color.Palette{
		color.RGBA{A: 0},
		color.RGBA{R: 255, A: 255},
		color.RGBA{G: 255, A: 255},
	}
	first := image.NewPaletted(image.Rect(0, 0, diyImageWidth, diyImageHeight), palette)
	for y := 0; y < diyImageHeight; y++ {
		for x := 0; x < diyImageWidth; x++ {
			first.SetColorIndex(x, y, 1)
		}
	}
	second := image.NewPaletted(image.Rect(23, 29, 24, 30), palette)
	second.SetColorIndex(23, 29, 2)
	third := image.NewPaletted(image.Rect(23, 29, 24, 30), palette)
	third.SetColorIndex(23, 29, 0)

	animation := &gif.GIF{
		Image:    []*image.Paletted{first, second, third},
		Disposal: []byte{gif.DisposalNone, gif.DisposalPrevious, gif.DisposalNone},
		Config:   image.Config{ColorModel: palette, Width: diyImageWidth, Height: diyImageHeight},
	}

	frames, err := encodeGIFFrames(animation)
	if err != nil {
		t.Fatalf("encodeGIFFrames() error = %v", err)
	}
	if len(frames) != 3 {
		t.Fatalf("frame count = %d, want 3", len(frames))
	}
	if got, want := len(frames[0].diyData), diyImageWidth*diyImageHeight*3; got != want {
		t.Fatalf("DIY frame payload length = %d, want %d", got, want)
	}

	assertDIYPixelColor(t, frames[0], 3, 3, color.RGBA{R: 255, A: 255})
	assertDIYPixelColor(t, frames[1], 3, 3, color.RGBA{R: 255, A: 255})
	assertDIYPixelColor(t, frames[1], 23, 29, color.RGBA{G: 255, A: 255})
	assertDIYPixelColor(t, frames[2], 3, 3, color.RGBA{R: 255, A: 255})
	assertDIYPixelColor(t, frames[2], 23, 29, color.RGBA{R: 255, A: 255})
}

func TestEncodeGIFFramesRejectsNoFrames(t *testing.T) {
	if _, err := encodeGIFFrames(&gif.GIF{}); err == nil {
		t.Fatal("encodeGIFFrames() error = nil, want an error")
	}
}

func assertDIYPixelColor(t *testing.T, frame encodedGIFFrame, x, y int, want color.RGBA) {
	t.Helper()
	offset := (x*diyImageHeight + y) * 3
	got := frame.diyData[offset : offset+3]
	if got[0] != want.R || got[1] != want.G || got[2] != want.B {
		t.Errorf("pixel (%d, %d) color = %v, want RGB(%d, %d, %d)", x, y, got, want.R, want.G, want.B)
	}
}

package main

import (
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestDiscoverDJMediaAssignsSlotsInFilenameOrder(t *testing.T) {
	directory := t.TempDir()
	writeDJTestPNG(t, filepath.Join(directory, "b.png"))
	writeDJTestGIF(t, filepath.Join(directory, "a.gif"), 2)

	assets, err := discoverDJMedia(directory, 4)
	if err != nil {
		t.Fatalf("discoverDJMedia() error = %v", err)
	}
	if len(assets) != 2 {
		t.Fatalf("asset count = %d, want 2", len(assets))
	}
	if assets[0].name != "a" || !reflect.DeepEqual(assets[0].slots, []byte{4, 5}) {
		t.Errorf("first asset = %#v, want GIF a in slots 4-5", assets[0])
	}
	if assets[1].name != "b" || !reflect.DeepEqual(assets[1].slots, []byte{6}) {
		t.Errorf("second asset = %#v, want still b in slot 6", assets[1])
	}
}

func TestDiscoverDJMediaRejectsSlotOverflowBeforeUpload(t *testing.T) {
	directory := t.TempDir()
	writeDJTestGIF(t, filepath.Join(directory, "clip.gif"), 2)

	if _, err := discoverDJMedia(directory, 20); err == nil {
		t.Fatal("discoverDJMedia() error = nil, want slot overflow error")
	}
}

func TestCommandDJMediaName(t *testing.T) {
	got, err := commandDJMediaName(`dj "live set"`)
	if err != nil {
		t.Fatalf("commandDJMediaName() error = %v", err)
	}
	if got != "live set" {
		t.Fatalf("commandDJMediaName() = %q, want %q", got, "live set")
	}
}

func writeDJTestPNG(t *testing.T, path string) {
	t.Helper()
	file, err := os.Create(path)
	if err != nil {
		t.Fatalf("create PNG: %v", err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	img.Set(0, 0, color.White)
	if err := png.Encode(file, img); err != nil {
		file.Close()
		t.Fatalf("encode PNG: %v", err)
	}
	if err := file.Close(); err != nil {
		t.Fatalf("close PNG: %v", err)
	}
}

func writeDJTestGIF(t *testing.T, path string, frameCount int) {
	t.Helper()
	animation := &gif.GIF{}
	for i := 0; i < frameCount; i++ {
		frame := image.NewPaletted(image.Rect(0, 0, 1, 1), color.Palette{color.Black, color.White})
		frame.SetColorIndex(0, 0, uint8(i%2))
		animation.Image = append(animation.Image, frame)
		animation.Delay = append(animation.Delay, 1)
	}
	file, err := os.Create(path)
	if err != nil {
		t.Fatalf("create GIF: %v", err)
	}
	if err := gif.EncodeAll(file, animation); err != nil {
		file.Close()
		t.Fatalf("encode GIF: %v", err)
	}
	if err := file.Close(); err != nil {
		t.Fatalf("close GIF: %v", err)
	}
}

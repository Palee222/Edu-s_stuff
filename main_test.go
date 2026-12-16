package main

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestRemovePhotoFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "photo.png")
	file, err := os.Create(path)
	if err != nil {
		t.Fatalf("create image: %v", err)
	}
	img := image.NewRGBA(image.Rect(0, 0, 1, 1))
	img.Set(0, 0, color.White)
	if err := png.Encode(file, img); err != nil {
		file.Close()
		t.Fatalf("encode image: %v", err)
	}
	if err := file.Close(); err != nil {
		t.Fatalf("close image: %v", err)
	}

	if err := removePhotoFile(path); err != nil {
		t.Fatalf("removePhotoFile() error = %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("image still exists or stat failed unexpectedly: %v", err)
	}
}

func TestRemovePhotoFileRejectsNonImage(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notes.txt")
	if err := os.WriteFile(path, []byte("not an image"), 0600); err != nil {
		t.Fatalf("create test file: %v", err)
	}

	if err := removePhotoFile(path); err == nil {
		t.Fatal("removePhotoFile() error = nil, want an error")
	}
	if _, err := os.Stat(path); err != nil {
		t.Errorf("non-image file was removed: %v", err)
	}
}

func TestCommandPathAndSlot(t *testing.T) {
	path, slot, err := commandPathAndSlot(`animation "photos for use/test.gif" 6`)
	if err != nil {
		t.Fatalf("commandPathAndSlot() error = %v", err)
	}
	if path != "photos for use/test.gif" || slot != 6 {
		t.Fatalf("commandPathAndSlot() = (%q, %d), want (%q, 6)", path, slot, "photos for use/test.gif")
	}
}

func TestCommandPathAndSlotRequiresSlot(t *testing.T) {
	if _, _, err := commandPathAndSlot("animation photosforuse/test.gif"); err == nil {
		t.Fatal("commandPathAndSlot() error = nil, want missing-slot error")
	}
}

func TestCommandDIYSlots(t *testing.T) {
	slots, err := commandDIYSlots("playseq 1 2 10")
	if err != nil {
		t.Fatalf("commandDIYSlots() error = %v", err)
	}
	want := []byte{1, 2, 10}
	if len(slots) != len(want) {
		t.Fatalf("commandDIYSlots() = %v, want %v", slots, want)
	}
	for i := range want {
		if slots[i] != want[i] {
			t.Fatalf("commandDIYSlots() = %v, want %v", slots, want)
		}
	}
}

func TestCommandDIYSlotsRejectsMissingOrInvalidSlots(t *testing.T) {
	for _, cmd := range []string{"playseq", "playseq 1 nope"} {
		if _, err := commandDIYSlots(cmd); err == nil {
			t.Errorf("commandDIYSlots(%q) error = nil, want an error", cmd)
		}
	}
}

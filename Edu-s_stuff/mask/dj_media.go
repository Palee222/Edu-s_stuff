package mask

import (
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"os"
)

// PreloadDIYImageFromFile stores a still image in one DIY slot.
func PreloadDIYImageFromFile(path string, slot byte) error {
	if !IsConnected() {
		return fmt.Errorf("not connected")
	}
	if slot == 0 || slot > diyImageSlotCount {
		return fmt.Errorf("DIY slot must be between 1 and %d", diyImageSlotCount)
	}

	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("open image %q: %w", path, err)
	}
	img, _, decodeErr := image.Decode(file)
	closeErr := file.Close()
	if decodeErr != nil {
		return fmt.Errorf("decode image %q: %w", path, decodeErr)
	}
	if closeErr != nil {
		return fmt.Errorf("close image %q: %w", path, closeErr)
	}

	imageData, err := EncodeDIYImageForMask(img)
	if err != nil {
		return fmt.Errorf("encode image %q: %w", path, err)
	}
	if err := UploadDIYImage(imageData, slot); err != nil {
		return fmt.Errorf("upload image %q to DIY slot %d: %w", path, slot, err)
	}
	return nil
}

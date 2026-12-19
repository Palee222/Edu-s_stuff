package mask

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"os"
)

type encodedGIFFrame struct {
	diyData []byte
}

// PreloadGIFFromFile stores GIF frames in consecutive DIY slots without starting playback.
func PreloadGIFFromFile(path string, firstSlot byte) ([]byte, error) {
	if !IsConnected() {
		return nil, fmt.Errorf("not connected")
	}

	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open GIF %q: %w", path, err)
	}
	animation, decodeErr := gif.DecodeAll(file)
	closeErr := file.Close()
	if decodeErr != nil {
		return nil, fmt.Errorf("decode GIF %q: %w", path, decodeErr)
	}
	if closeErr != nil {
		return nil, fmt.Errorf("close GIF %q: %w", path, closeErr)
	}

	frames, err := encodeGIFFrames(animation)
	if err != nil {
		return nil, fmt.Errorf("prepare GIF %q: %w", path, err)
	}

	slots, err := consecutiveDIYSlots(firstSlot, len(frames))
	if err != nil {
		return nil, fmt.Errorf("prepare GIF %q: %w", path, err)
	}

	log.Warnf("GIF uses DIY slots %d-%d; images in these slots will be overwritten",
		slots[0], slots[len(slots)-1])
	for i, frame := range frames {
		log.Infof("Uploading GIF frame %d/%d to DIY slot %d (%d RGB bytes)",
			i+1, len(frames), slots[i], len(frame.diyData))
		if err := UploadDIYImage(frame.diyData, slots[i]); err != nil {
			return nil, fmt.Errorf("upload GIF frame %d to DIY slot %d: %w", i+1, slots[i], err)
		}
	}
	log.Infof("GIF preloaded into DIY slots %d-%d", slots[0], slots[len(slots)-1])
	return slots, nil
}

// PlayGIFFromFile stores GIF frames in consecutive DIY slots and starts mask-native playback.
func PlayGIFFromFile(path string, firstSlot byte) error {
	slots, err := PreloadGIFFromFile(path, firstSlot)
	if err != nil {
		return err
	}
	log.Info("Starting mask-native GIF playback")
	return PlayDIYSequence(slots)
}

func consecutiveDIYSlots(firstSlot byte, frameCount int) ([]byte, error) {
	if firstSlot == 0 || firstSlot > diyImageSlotCount {
		return nil, fmt.Errorf("starting DIY slot must be between 1 and %d", diyImageSlotCount)
	}
	if frameCount < 1 || frameCount > diyImageSlotCount-int(firstSlot)+1 {
		return nil, fmt.Errorf("%d frames do not fit from DIY slot %d; slots are numbered 1 through %d",
			frameCount, firstSlot, diyImageSlotCount)
	}

	slots := make([]byte, frameCount)
	for i := range slots {
		slots[i] = firstSlot + byte(i)
	}
	return slots, nil
}

func encodeGIFFrames(animation *gif.GIF) ([]encodedGIFFrame, error) {
	if animation == nil || len(animation.Image) == 0 {
		return nil, fmt.Errorf("GIF has no frames")
	}

	width, height := animation.Config.Width, animation.Config.Height
	if width <= 0 || height <= 0 {
		bounds := animation.Image[0].Bounds()
		width, height = bounds.Max.X, bounds.Max.Y
	}
	if width <= 0 || height <= 0 {
		return nil, fmt.Errorf("GIF has invalid dimensions")
	}

	canvas := image.NewRGBA(image.Rect(0, 0, width, height))
	frames := make([]encodedGIFFrame, 0, len(animation.Image))
	var previousCanvas *image.RGBA
	var previousBounds image.Rectangle
	var previousDisposal byte

	for i, frame := range animation.Image {
		if frame == nil {
			return nil, fmt.Errorf("frame %d is empty", i+1)
		}
		if i > 0 {
			switch previousDisposal {
			case gif.DisposalBackground:
				background := color.Color(color.Transparent)
				if palette, ok := animation.Config.ColorModel.(color.Palette); ok &&
					int(animation.BackgroundIndex) < len(palette) {
					background = palette[animation.BackgroundIndex]
				}
				draw.Draw(canvas, previousBounds, image.NewUniform(background), image.Point{}, draw.Src)
			case gif.DisposalPrevious:
				if previousCanvas != nil {
					canvas = previousCanvas
				}
			}
		}

		disposal := byte(gif.DisposalNone)
		if i < len(animation.Disposal) {
			disposal = animation.Disposal[i]
		}
		if disposal == gif.DisposalPrevious {
			previousCanvas = cloneRGBA(canvas)
		} else {
			previousCanvas = nil
		}

		draw.Draw(canvas, frame.Bounds(), frame, frame.Bounds().Min, draw.Over)
		diyData, err := EncodeDIYImageForMask(canvas)
		if err != nil {
			return nil, fmt.Errorf("encode DIY frame %d: %w", i+1, err)
		}
		frames = append(frames, encodedGIFFrame{diyData: diyData})
		previousBounds = frame.Bounds().Intersect(canvas.Bounds())
		previousDisposal = disposal
	}
	return frames, nil
}

func cloneRGBA(src *image.RGBA) *image.RGBA {
	dst := image.NewRGBA(src.Bounds())
	draw.Draw(dst, dst.Bounds(), src, src.Bounds().Min, draw.Src)
	return dst
}

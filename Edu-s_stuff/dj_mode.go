package main

import (
	"fmt"
	"image"
	"image/gif"
	_ "image/jpeg"
	_ "image/png"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	"github.com/GoneUp/mask-go/mask"
)

const djDIYSlotCount = 20

type djMediaAsset struct {
	name      string
	path      string
	firstSlot byte
	slots     []byte
	isGIF     bool
}

type djMediaMode struct {
	assets map[string][]byte
}

func discoverDJMedia(directory string, firstSlot byte) ([]djMediaAsset, error) {
	if firstSlot == 0 || firstSlot > djDIYSlotCount {
		return nil, fmt.Errorf("first DIY slot must be between 1 and %d", djDIYSlotCount)
	}
	entries, err := os.ReadDir(directory)
	if err != nil {
		return nil, fmt.Errorf("read DJ media directory %q: %w", directory, err)
	}

	assets := make([]djMediaAsset, 0, len(entries))
	names := make(map[string]struct{})
	nextSlot := int(firstSlot)
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		path := filepath.Join(directory, entry.Name())
		extension := strings.ToLower(filepath.Ext(entry.Name()))
		isGIF := extension == ".gif"
		if !isGIF && extension != ".png" && extension != ".jpg" && extension != ".jpeg" {
			continue
		}

		name := strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name()))
		if _, exists := names[name]; exists {
			return nil, fmt.Errorf("multiple DJ media files have the name %q", name)
		}
		names[name] = struct{}{}

		frameCount, err := countDJMediaFrames(path, isGIF)
		if err != nil {
			return nil, err
		}
		if frameCount > djDIYSlotCount-nextSlot+1 {
			return nil, fmt.Errorf("%q needs %d DIY slots from slot %d, but only %d remain",
				entry.Name(), frameCount, nextSlot, djDIYSlotCount-nextSlot+1)
		}
		slots := make([]byte, frameCount)
		for i := range slots {
			slots[i] = byte(nextSlot + i)
		}
		assets = append(assets, djMediaAsset{
			name:      name,
			path:      path,
			firstSlot: byte(nextSlot),
			slots:     slots,
			isGIF:     isGIF,
		})
		nextSlot += frameCount
	}
	if len(assets) == 0 {
		return nil, fmt.Errorf("no PNG, JPEG, or GIF files found in %q", directory)
	}
	return assets, nil
}

func countDJMediaFrames(path string, isGIF bool) (int, error) {
	file, err := os.Open(path)
	if err != nil {
		return 0, fmt.Errorf("open DJ media %q: %w", path, err)
	}
	if isGIF {
		animation, decodeErr := gif.DecodeAll(file)
		closeErr := file.Close()
		if decodeErr != nil {
			return 0, fmt.Errorf("decode GIF %q: %w", path, decodeErr)
		}
		if closeErr != nil {
			return 0, fmt.Errorf("close GIF %q: %w", path, closeErr)
		}
		if len(animation.Image) == 0 {
			return 0, fmt.Errorf("GIF %q has no frames", path)
		}
		return len(animation.Image), nil
	}

	_, format, decodeErr := image.DecodeConfig(file)
	closeErr := file.Close()
	if decodeErr != nil {
		return 0, fmt.Errorf("decode image %q: %w", path, decodeErr)
	}
	if closeErr != nil {
		return 0, fmt.Errorf("close image %q: %w", path, closeErr)
	}
	if format != "png" && format != "jpeg" {
		return 0, fmt.Errorf("%q has unsupported image format %q", path, format)
	}
	return 1, nil
}

func (mode *djMediaMode) preload(directory string, firstSlot byte) error {
	assets, err := discoverDJMedia(directory, firstSlot)
	if err != nil {
		return err
	}
	mode.assets = nil
	loaded := make(map[string][]byte, len(assets))
	for _, asset := range assets {
		if asset.isGIF {
			slots, err := mask.PreloadGIFFromFile(asset.path, asset.firstSlot)
			if err != nil {
				return fmt.Errorf("preload DJ GIF %q: %w", asset.name, err)
			}
			if len(slots) != len(asset.slots) {
				return fmt.Errorf("preloaded DJ GIF %q into an unexpected number of slots", asset.name)
			}
		} else if err := mask.PreloadDIYImageFromFile(asset.path, asset.firstSlot); err != nil {
			return fmt.Errorf("preload DJ image %q: %w", asset.name, err)
		}
		loaded[asset.name] = asset.slots
		fmt.Printf("Loaded DJ asset %q into DIY slots %v\n", asset.name, asset.slots)
	}
	mode.assets = loaded
	return nil
}

func (mode *djMediaMode) play(name string) error {
	slots, ok := mode.assets[name]
	if !ok {
		return fmt.Errorf("DJ media %q is not loaded; run djmode first", name)
	}
	return mask.PlayDIYSequence(slots)
}

func commandDJMediaName(cmd string) (string, error) {
	trimmed := strings.TrimSpace(cmd)
	separator := strings.IndexFunc(trimmed, unicode.IsSpace)
	if separator < 0 {
		return "", fmt.Errorf("provide an asset name")
	}
	name := strings.TrimSpace(trimmed[separator:])
	if strings.HasPrefix(name, `"`) {
		unquoted, err := strconv.Unquote(name)
		if err != nil {
			return "", fmt.Errorf("invalid quoted asset name: %w", err)
		}
		name = unquoted
	}
	if name == "" {
		return "", fmt.Errorf("provide an asset name")
	}
	return name, nil
}

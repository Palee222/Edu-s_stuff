package mask

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"math"
	"os"
	"time"

	xdraw "golang.org/x/image/draw"
)

const (
	maskImageHeight  = 16
	maskImageMaxCols = 4998
	maskPixelCutoff  = 64
	diyImageWidth    = 46
	diyImageHeight   = 58
)

// SetImageFromFile decodes an image file and uploads it in the mask's image format.
func SetImageFromFile(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("open image %q: %w", path, err)
	}
	defer file.Close()

	img, _, err := image.Decode(file)
	if err != nil {
		return fmt.Errorf("decode image %q: %w", path, err)
	}

	// Photos with a plain light background (white heart-on-white, logos, ...) would
	// otherwise turn every pixel on. Make that background "off" first.
	img = removeLightBackground(img)

	bitmap, colorArray, err := EncodeImageForMask(img)
	if err != nil {
		return err
	}

	done := make(chan error, 1)
	if err := initUpload(bitmap, colorArray, done); err != nil {
		return err
	}
	select {
	case err := <-done:
		if err != nil {
			return err
		}
	case <-time.After(30 * time.Second):
		return fmt.Errorf("timed out waiting for the mask to confirm the upload")
	}

	// Make sure the mask is showing the new image (a previous scroll/blink mode
	// could otherwise leave it looking wrong). Use `mode <n>` afterwards to change it.
	return SetMode(1)
}

// removeLightBackground detects a plain, light, opaque background by looking at
// the image border and turns the connected background area transparent.
// Images without such a background are returned unchanged.
func removeLightBackground(img image.Image) image.Image {
	b := img.Bounds()
	if b.Dx() < 3 || b.Dy() < 3 {
		return img
	}
	w, h := b.Dx(), b.Dy()
	rgba := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(rgba, rgba.Bounds(), img, b.Min, draw.Src)

	// Background reference = average of the four corners; they must agree and be light.
	corners := []color.RGBA{rgba.RGBAAt(0, 0), rgba.RGBAAt(w-1, 0), rgba.RGBAAt(0, h-1), rgba.RGBAAt(w-1, h-1)}
	var r, g, bl int
	for _, c := range corners {
		if c.A < 250 {
			return img // transparent corners already work as "off"
		}
		r += int(c.R)
		g += int(c.G)
		bl += int(c.B)
	}
	bg := color.RGBA{R: uint8(r / 4), G: uint8(g / 4), B: uint8(bl / 4), A: 255}
	for _, c := range corners {
		if colorDistance(c, bg) > 30 {
			return img
		}
	}
	if (299*int(bg.R)+587*int(bg.G)+114*int(bg.B))/1000 < 190 {
		return img // dark backgrounds are already "off"
	}

	const tolerance = 60
	isBG := func(x, y int) bool { return colorDistance(rgba.RGBAAt(x, y), bg) <= tolerance }

	visited := make([]bool, w*h)
	stack := make([]image.Point, 0, 2*(w+h))
	push := func(x, y int) {
		if x < 0 || y < 0 || x >= w || y >= h || visited[y*w+x] || !isBG(x, y) {
			return
		}
		visited[y*w+x] = true
		stack = append(stack, image.Pt(x, y))
	}
	for x := 0; x < w; x++ {
		push(x, 0)
		push(x, h-1)
	}
	for y := 0; y < h; y++ {
		push(0, y)
		push(w-1, y)
	}
	removed := 0
	for len(stack) > 0 {
		p := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		rgba.SetRGBA(p.X, p.Y, color.RGBA{})
		removed++
		push(p.X+1, p.Y)
		push(p.X-1, p.Y)
		push(p.X, p.Y+1)
		push(p.X, p.Y-1)
	}
	if removed == w*h {
		return img // the whole image is background; nothing to separate
	}
	return rgba
}

func colorDistance(a, b color.RGBA) int {
	abs := func(v int) int {
		if v < 0 {
			return -v
		}
		return v
	}
	return abs(int(a.R)-int(b.R)) + abs(int(a.G)-int(b.G)) + abs(int(a.B)-int(b.B))
}

// EncodeImageForMask scales an image to 16 pixels high and encodes its pixels
// and per-column colors for upload to the mask.
func EncodeImageForMask(img image.Image) ([]byte, []byte, error) {
	if img == nil {
		return nil, nil, fmt.Errorf("image is nil")
	}
	bounds := img.Bounds()
	if bounds.Empty() {
		return nil, nil, fmt.Errorf("image has no pixels")
	}

	width := int(math.Round(float64(bounds.Dx()) * maskImageHeight / float64(bounds.Dy())))
	if width < 1 {
		width = 1
	}
	if width > maskImageMaxCols {
		return nil, nil, fmt.Errorf("image is too wide for the mask after scaling (%d columns; maximum %d)", width, maskImageMaxCols)
	}

	resized := image.NewRGBA(image.Rect(0, 0, width, maskImageHeight))
	xdraw.CatmullRom.Scale(resized, resized.Bounds(), img, bounds, xdraw.Over, nil)

	pixelMap := make([][]byte, width)
	colorArray := make([]byte, 0, width*3)
	for x := 0; x < width; x++ {
		column := make([]byte, maskImageHeight)
		var red, green, blue uint64
		litPixels := uint64(0)

		for y := 0; y < maskImageHeight; y++ {
			pixel := resized.RGBAAt(x, y)
			luminance := (299*uint32(pixel.R) + 587*uint32(pixel.G) + 114*uint32(pixel.B)) / 1000
			if luminance < maskPixelCutoff {
				continue
			}

			column[y] = 1
			red += uint64(pixel.R)
			green += uint64(pixel.G)
			blue += uint64(pixel.B)
			litPixels++
		}

		pixelMap[x] = column
		if litPixels == 0 {
			colorArray = append(colorArray, 0, 0, 0)
		} else {
			colorArray = append(colorArray,
				byte(red/litPixels),
				byte(green/litPixels),
				byte(blue/litPixels))
		}
	}

	bitmap, err := EncodeBitmapForMask(pixelMap)
	if err != nil {
		return nil, nil, err
	}
	return bitmap, colorArray, nil
}

// EncodeDIYImageForMask encodes RGB pixels in the layout used by DIY-slot uploads.
func EncodeDIYImageForMask(img image.Image) ([]byte, error) {
	if img == nil {
		return nil, fmt.Errorf("image is nil")
	}
	bounds := img.Bounds()
	if bounds.Empty() {
		return nil, fmt.Errorf("image has no pixels")
	}

	sourceRect := bounds
	targetAspect := float64(diyImageWidth) / diyImageHeight
	sourceAspect := float64(bounds.Dx()) / float64(bounds.Dy())
	if sourceAspect > targetAspect {
		cropWidth := int(math.Round(float64(bounds.Dy()) * targetAspect))
		if cropWidth < 1 {
			cropWidth = 1
		}
		sourceRect.Min.X += (bounds.Dx() - cropWidth) / 2
		sourceRect.Max.X = sourceRect.Min.X + cropWidth
	} else if sourceAspect < targetAspect {
		cropHeight := int(math.Round(float64(bounds.Dx()) / targetAspect))
		if cropHeight < 1 {
			cropHeight = 1
		}
		sourceRect.Min.Y += (bounds.Dy() - cropHeight) / 2
		sourceRect.Max.Y = sourceRect.Min.Y + cropHeight
	}

	resized := image.NewRGBA(image.Rect(0, 0, diyImageWidth, diyImageHeight))
	xdraw.CatmullRom.Scale(resized, resized.Bounds(), img, sourceRect, draw.Src, nil)

	pixels := make([]byte, 0, diyImageWidth*diyImageHeight*3)
	for x := 0; x < diyImageWidth; x++ {
		for y := 0; y < diyImageHeight; y++ {
			pixel := color.NRGBAModel.Convert(resized.At(x, y)).(color.NRGBA)
			pixels = append(pixels, pixel.R, pixel.G, pixel.B)
		}
	}
	return pixels, nil
}

// ClearImage uploads a single blank column to replace the currently uploaded image.
func ClearImage() error {
	return InitUpload([]byte{0, 0}, []byte{0, 0, 0})
}

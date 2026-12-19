package mask

import (
	"embed"
	"encoding/binary"
	"fmt"
	"image"
	"image/color"

	"github.com/golang/freetype"
	"github.com/golang/freetype/truetype"
	"golang.org/x/image/math/fixed"
)

//go:embed NotoSans-Regular.ttf
var textFont embed.FS

// GetTextImage renders text into a 16-pixel-high column bitmap. It returns nil on failure.
func GetTextImage(text string) [][]byte {
	fontData, err := textFont.ReadFile("NotoSans-Regular.ttf")
	if err != nil {
		log.Errorf("read embedded font: %v", err)
		return nil
	}
	font, err := truetype.Parse(fontData)
	if err != nil {
		log.Errorf("parse embedded font: %v", err)
		return nil
	}
	c := freetype.NewContext()
	c.SetDPI(72)
	c.SetFont(font)
	c.SetFontSize(14)
	c.SetClip(image.Rectangle{})
	measured, err := c.DrawString(text, fixed.Point26_6{})
	if err != nil {
		log.Errorf("measure text: %v", err)
		return nil
	}
	width := measured.X.Ceil()
	if width < 1 {
		width = 1
	}
	img := image.NewGray(image.Rect(0, 0, width, 16))
	c.SetClip(img.Bounds())
	c.SetDst(img)
	c.SetSrc(image.White)
	_, err = c.DrawString(text, freetype.Pt(0, 12))
	if err != nil {
		log.Errorf("draw text: %v", err)
		return nil
	}
	pixelMap, err := getPixels(img, image.NewRGBA(img.Bounds()))
	if err != nil {
		log.Errorf("convert text pixels: %v", err)
		return nil
	}
	return pixelMap
}

// getPixels converts the grayscale image to a binary pixel map.
func getPixels(img image.Image, grayImg *image.RGBA) ([][]byte, error) {
	bounds := img.Bounds()
	width, height := bounds.Dx(), 16
	pixels := make([][]byte, width)
	for x := 0; x < width; x++ {
		column := make([]byte, height)
		for y := 0; y < height; y++ {
			r, g, b, _ := img.At(bounds.Min.X+x, bounds.Min.Y+y).RGBA()
			gry := 0.299*float64(r) + 0.587*float64(g) + 0.114*float64(b)
			if gry > 25000 {
				column[y] = 1
				grayImg.Set(x, y, img.At(bounds.Min.X+x, bounds.Min.Y+y))
			} else {
				grayImg.Set(x, y, color.Black)
			}
		}
		pixels[x] = column
	}
	return pixels, nil
}

func getWidthOfString(c *freetype.Context, s string) (fixed.Point26_6, error) {
	c.SetClip(image.Rectangle{})
	return c.DrawString(s, fixed.Point26_6{})
}

// EncodeBitmapForMask converts a 16-pixel-high column bitmap to the mask wire format.
func EncodeBitmapForMask(bitmap [][]byte) ([]byte, error) {
	results := make([]byte, 0, len(bitmap)*2)
	for i, column := range bitmap {
		if len(column) != 16 {
			return nil, fmt.Errorf("column %d has height %d, expected 16", i, len(column))
		}
		var val uint16
		for y, pixel := range column {
			if pixel == 1 {
				if y < 8 {
					val |= uint16(1 << (7 - y))
				} else {
					val |= uint16(1 << (15 - (y - 8)))
				}
			}
		}
		buf := make([]byte, 2)
		binary.LittleEndian.PutUint16(buf, val)
		results = append(results, buf...)
	}
	return results, nil
}

// EncodeColorArrayForMask creates a white RGB triplet for every column.
func EncodeColorArrayForMask(columns int) []byte {
	results := make([]byte, 0, columns*3)
	for i := 0; i < columns; i++ {
		results = append(results, 0xff, 0xff, 0xff)
	}
	return results
}

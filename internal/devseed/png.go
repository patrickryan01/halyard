//go:build demo

package devseed

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
)

// demoPNG draws a small picture for the demo image attachment, so the image viewer has something to open.
func demoPNG() []byte {
	im := image.NewRGBA(image.Rect(0, 0, 640, 400))
	for y := 0; y < 400; y++ {
		for x := 0; x < 640; x++ {
			im.Set(x, y, color.RGBA{uint8(40 + y/4), uint8(90 + x/8), 150, 255})
		}
	}
	for y := 240; y < 400; y++ {
		for x := 200; x < 440; x++ {
			im.Set(x, y, color.RGBA{230, 200, 60, 255})
		}
	}
	var b bytes.Buffer
	_ = png.Encode(&b, im)
	return b.Bytes()
}

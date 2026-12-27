// Package pdftools writes onto PDFs for the phone: it places a signature picture on a page and builds a PDF from scanned pages. It uses
// pdfcpu (Apache-2.0), the same library the desktop command line uses for merge, split and form fill.
package pdftools

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

func init() {
	// pdfcpu keeps a config folder under the user's config directory, which a phone app does not have: it must not try to make one.
	api.DisableConfigDir()
}

func conf() *model.Configuration {
	c := model.NewDefaultConfiguration()
	c.ValidationMode = model.ValidationRelaxed
	// the plainest file format: every viewer reads it, including the one built into Android
	c.WriteObjectStream = false
	c.WriteXRefStream = false
	return c
}

// PageCount is the number of pages.
func PageCount(pdf []byte) (int, error) {
	d, err := api.PageDims(context.Background(), bytes.NewReader(pdf), conf())
	return len(d), err
}

// Stamp places the picture on page (1 based). x, y, w, h are fractions of the page measured from the top left; rot is degrees counter
// clockwise about the picture's centre. The picture is flattened into the page, so any viewer shows it.
func Stamp(pdf []byte, page int, img []byte, x, y, w, h, rot float64) ([]byte, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(img))
	if err != nil {
		return nil, fmt.Errorf("the signature picture is not a picture: %w", err)
	}
	if w <= 0 || h <= 0 || cfg.Width == 0 {
		return nil, errors.New("the signature has no size")
	}
	ctx, err := signedContext(pdf)
	if err != nil {
		return nil, err
	}
	if ctx != nil {
		// a signature covers the bytes of the file as they were: the picture is added after them, and the file before it is left exactly as it was
		if page < 1 || page > ctx.PageCount {
			return nil, errors.New("that page is not in the PDF")
		}
		return stampSigned(pdf, ctx, page, img, x, y, w, h, rot)
	}
	dims, err := api.PageDims(context.Background(), bytes.NewReader(pdf), conf())
	if err != nil {
		return nil, err
	}
	if page < 1 || page > len(dims) {
		return nil, errors.New("that page is not in the PDF")
	}
	pw, ph := dims[page-1].Width, dims[page-1].Height
	// absolute scale: 1 picture pixel is 1 point at scale 1
	scale := w * pw / float64(cfg.Width)
	// offset of the picture's centre from the page centre, in points, y up
	dx := (x+w/2)*pw - pw/2
	dy := ph/2 - (y+h/2)*ph
	desc := fmt.Sprintf("pos:c, off:%.3f %.3f, scale:%.6f abs, rot:%.3f, op:1", dx, dy, scale, rot)
	wm, err := api.ImageWatermarkForReader(context.Background(), bytes.NewReader(img), desc, true, false, types.POINTS)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	if err := api.AddWatermarksMap(context.Background(), bytes.NewReader(pdf), &out, map[int]*model.Watermark{page: wm}, conf()); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// FromImages makes one PDF with a page per picture, each page A4 wide and as tall as the picture needs.
func FromImages(pages [][]byte) ([]byte, error) {
	if len(pages) == 0 {
		return nil, errors.New("there are no pages to write")
	}
	var cur []byte
	for i, p := range pages {
		cfg, _, err := image.DecodeConfig(bytes.NewReader(p))
		if err != nil || cfg.Width == 0 {
			return nil, fmt.Errorf("page %d is not a picture", i+1)
		}
		const pw = 595.0
		imp := pdfcpu.DefaultImportConfig()
		imp.PageDim = &types.Dim{Width: pw, Height: pw * float64(cfg.Height) / float64(cfg.Width)}
		imp.UserDim, imp.Pos, imp.InpUnit = true, types.Full, types.POINTS
		var rs io.ReadSeeker
		if cur != nil {
			rs = bytes.NewReader(cur)
		}
		var out bytes.Buffer
		if err := api.ImportImages(context.Background(), rs, &out, []io.Reader{bytes.NewReader(p)}, imp, conf()); err != nil {
			return nil, fmt.Errorf("page %d: %w", i+1, err)
		}
		cur = out.Bytes()
	}
	return cur, nil
}

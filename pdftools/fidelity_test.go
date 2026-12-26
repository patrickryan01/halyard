package pdftools

import (
	"bytes"
	"context"
	"image/color"
	"image/png"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/pdfcpu/pdfcpu/pkg/api"
)

// OFFICEFIDELITY: signing or stamping a PDF changes nothing the person did not touch. form-signed.pdf (made by testdata/mkpdf.py) is a fillable form
// with a text field holding a value, a ticked box, a link, a highlight with its note, a signed signature field, a rotated first page and an A4
// second page with a crop box. inventory lists what a PDF holds so a before and an after can be compared.

func inventory(t *testing.T, pdf []byte) []string {
	t.Helper()
	ctx, err := api.ReadContext(context.Background(), bytes.NewReader(pdf), conf())
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	if cat, err := ctx.XRefTable.Catalog(); err == nil {
		if _, ok := cat.Find("AcroForm"); ok {
			out = append(out, "AcroForm")
		}
	}
	for n := 1; n <= ctx.PageCount; n++ {
		d, _, _, err := ctx.XRefTable.PageDict(context.Background(), n, false)
		if err != nil {
			t.Fatal(err)
		}
		pre := "page" + string(rune('0'+n)) + " "
		if v, ok := d.Find("Rotate"); ok {
			out = append(out, pre+"Rotate "+v.String())
		}
		if _, ok := d.Find("CropBox"); ok {
			out = append(out, pre+"CropBox")
		}
		if arr, err := ctx.XRefTable.DereferenceArray(d["Annots"]); err == nil {
			for _, a := range arr {
				ad, err := ctx.XRefTable.DereferenceDict(a)
				if err != nil || ad == nil {
					continue
				}
				kind := ""
				if s, ok := ad.Find("Subtype"); ok {
					kind = s.String()
				}
				if ft, ok := ad.Find("FT"); ok {
					kind += "/" + ft.String()
				}
				if v, ok := ad.Find("V"); ok {
					vd, _ := ctx.XRefTable.DereferenceDict(v)
					if vd != nil {
						if _, ok := vd.Find("ByteRange"); ok {
							kind += " signed"
						}
					} else {
						kind += " V=" + v.String()
					}
				}
				if c, ok := ad.Find("Contents"); ok {
					kind += " note=" + c.String()
				}
				if _, ok := ad.Find("A"); ok {
					kind += " action"
				}
				out = append(out, pre+kind)
			}
		}
	}
	sort.Strings(out)
	return out
}

func stampPNG(t *testing.T) []byte {
	var b bytes.Buffer
	if err := png.Encode(&b, solid(200, 80, color.Black)); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestStampKeepsFormsAnnotationsAndPageSetup(t *testing.T) {
	src, err := os.ReadFile("testdata/form-signed.pdf")
	if err != nil {
		t.Fatal(err)
	}
	before := inventory(t, src)
	out, err := Stamp(src, 2, stampPNG(t), 0.1, 0.1, 0.3, 0.1, 0)
	if err != nil {
		t.Fatal(err)
	}
	after := inventory(t, out)
	if strings.Join(before, "\n") != strings.Join(after, "\n") {
		t.Errorf("stamping changed what the PDF holds\nbefore:\n  %s\nafter:\n  %s", strings.Join(before, "\n  "), strings.Join(after, "\n  "))
	}
}

package pdftools

import (
	"bytes"
	"compress/zlib"
	"context"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"math"
	"regexp"
	"sort"
	"strconv"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// ErrSignedField is returned when a change would land inside a field that has been signed, which would void that signature.
var ErrSignedField = errors.New("that spot is inside a signed field, so changing it would void the signature; place it somewhere else on the page")

// ErrCertified is returned when the PDF was certified so that no change is allowed.
var ErrCertified = errors.New("this PDF was certified so that no change is allowed; any change would void its signature")

// ErrLocked is returned for a signed PDF that is also password protected.
var ErrLocked = errors.New("this signed PDF is password protected, so it cannot be changed without voiding its signature")

var reStartXref = regexp.MustCompile(`startxref\s+(\d+)\s*(?:%%EOF)?\s*$`)

// signed reports whether the PDF carries a signature: a signature value with a byte range.
func signed(ctx *model.Context) bool {
	for _, e := range ctx.XRefTable.Table {
		if e == nil || e.Object == nil {
			continue
		}
		if d, ok := e.Object.(types.Dict); ok {
			if _, ok := d.Find("ByteRange"); ok {
				return true
			}
		}
	}
	return false
}

// certifiedNoChanges is whether the document's own permission signature (DocMDP) allows no change at all.
func certifiedNoChanges(ctx *model.Context) bool {
	cat, err := ctx.XRefTable.Catalog()
	if err != nil {
		return false
	}
	perms, _ := ctx.XRefTable.DereferenceDict(cat["Perms"])
	if perms == nil {
		return false
	}
	sig, _ := ctx.XRefTable.DereferenceDict(perms["DocMDP"])
	if sig == nil {
		return false
	}
	refs, _ := ctx.XRefTable.DereferenceArray(sig["Reference"])
	for _, r := range refs {
		rd, _ := ctx.XRefTable.DereferenceDict(r)
		if rd == nil {
			continue
		}
		if tp, _ := ctx.XRefTable.DereferenceDict(rd["TransformParams"]); tp != nil {
			if p := tp.IntEntry("P"); p != nil && *p == 1 {
				return true
			}
		}
	}
	return false
}

func nums(ctx *model.Context, o types.Object) []float64 {
	arr, err := ctx.XRefTable.DereferenceArray(o)
	if err != nil || len(arr) == 0 {
		return nil
	}
	out := make([]float64, 0, len(arr))
	for _, v := range arr {
		f, err := ctx.XRefTable.DereferenceNumber(v)
		if err != nil {
			return nil
		}
		out = append(out, f)
	}
	return out
}

// signedFieldOn finds a signed signature field on the page whose box the given box of the page touches.
func signedFieldOn(ctx *model.Context, page types.Dict, u0, v0, u1, v1 float64) bool {
	annots, _ := ctx.XRefTable.DereferenceArray(page["Annots"])
	for _, a := range annots {
		ad, _ := ctx.XRefTable.DereferenceDict(a)
		if ad == nil {
			continue
		}
		look := func(key string) types.Object {
			if v, ok := ad.Find(key); ok {
				return v
			}
			if p, _ := ctx.XRefTable.DereferenceDict(ad["Parent"]); p != nil {
				if v, ok := p.Find(key); ok {
					return v
				}
			}
			return nil
		}
		ft, _ := ctx.XRefTable.Dereference(look("FT"))
		if n, ok := ft.(types.Name); !ok || n.Value() != "Sig" {
			continue
		}
		vd, _ := ctx.XRefTable.DereferenceDict(look("V"))
		if vd == nil {
			continue
		}
		if _, ok := vd.Find("ByteRange"); !ok {
			continue
		}
		r := nums(ctx, ad["Rect"])
		if len(r) != 4 {
			continue
		}
		x0, x1 := math.Min(r[0], r[2]), math.Max(r[0], r[2])
		y0, y1 := math.Min(r[1], r[3]), math.Max(r[1], r[3])
		if u0 < x1 && u1 > x0 && v0 < y1 && v1 > y0 {
			return true
		}
	}
	return false
}

// stampSigned places the picture on the page of a signed PDF as an incremental update: every byte of the file stays as it was and the change is added after
// it, so the signature, which covers the bytes that were there when it was made, still verifies.
func stampSigned(pdf []byte, ctx *model.Context, page int, img []byte, x, y, w, h, rot float64) ([]byte, error) {
	if ctx.Encrypt != nil {
		return nil, ErrLocked
	}
	if certifiedNoChanges(ctx) {
		return nil, ErrCertified
	}
	xt := ctx.XRefTable
	pd, pref, inh, err := xt.PageDict(context.Background(), page, false)
	if err != nil || pref == nil || inh == nil {
		return nil, errors.New("that page is not in the PDF")
	}
	box := inh.MediaBox
	if inh.CropBox != nil {
		box = inh.CropBox
	}
	if box == nil {
		return nil, errors.New("that page has no size")
	}
	bx, by := box.LL.X, box.LL.Y
	bw, bh := box.Width(), box.Height()
	dw, dh := bw, bh
	rotate := ((inh.Rotate % 360) + 360) % 360
	if rotate == 90 || rotate == 270 {
		dw, dh = bh, bw
	}
	pic, _, err := image.Decode(bytes.NewReader(img))
	if err != nil {
		return nil, fmt.Errorf("the signature picture is not a picture: %w", err)
	}
	iw, ih := pic.Bounds().Dx(), pic.Bounds().Dy()
	if iw == 0 || ih == 0 || w <= 0 || h <= 0 {
		return nil, errors.New("the signature has no size")
	}
	// the picture as it is shown: its width is w of the page, its height follows the picture, and it turns counter clockwise about its centre
	sw := w * dw
	sh := sw * float64(ih) / float64(iw)
	cx, cy := (x+w/2)*dw, (y+h/2)*dh
	th := rot * math.Pi / 180
	cs, sn := math.Cos(th), math.Sin(th)
	toUser := func(e, f float64) (float64, float64) { // e right and f up in the picture, in the picture's own units from its centre
		ox, oy := e*sw, -f*sh
		X := cx + ox*cs + oy*sn
		Y := cy - ox*sn + oy*cs
		switch rotate {
		case 90:
			return bx + Y, by + X
		case 180:
			return bx + bw - X, by + Y
		case 270:
			return bx + bw - Y, by + bh - X
		}
		return bx + X, by + bh - Y
	}
	p00x, p00y := toUser(-0.5, -0.5)
	p10x, p10y := toUser(0.5, -0.5)
	p01x, p01y := toUser(-0.5, 0.5)
	p11x, p11y := toUser(0.5, 0.5)
	minU := math.Min(math.Min(p00x, p10x), math.Min(p01x, p11x))
	maxU := math.Max(math.Max(p00x, p10x), math.Max(p01x, p11x))
	minV := math.Min(math.Min(p00y, p10y), math.Min(p01y, p11y))
	maxV := math.Max(math.Max(p00y, p10y), math.Max(p01y, p11y))
	if signedFieldOn(ctx, pd, minU, minV, maxU, maxV) {
		return nil, ErrSignedField
	}

	// the picture as the PDF holds it: its colors, and its transparency as a mask
	rgba := image.NewNRGBA(pic.Bounds())
	draw.Draw(rgba, rgba.Bounds(), pic, pic.Bounds().Min, draw.Src)
	rgb := make([]byte, 0, iw*ih*3)
	alpha := make([]byte, 0, iw*ih)
	opaque := true
	for j := 0; j < ih; j++ {
		for i := 0; i < iw; i++ {
			c := rgba.NRGBAAt(rgba.Bounds().Min.X+i, rgba.Bounds().Min.Y+j)
			rgb = append(rgb, c.R, c.G, c.B)
			alpha = append(alpha, c.A)
			if c.A != 255 {
				opaque = false
			}
		}
	}
	flate := func(b []byte) []byte {
		var z bytes.Buffer
		zw := zlib.NewWriter(&z)
		zw.Write(b)
		zw.Close()
		return z.Bytes()
	}

	size := 0
	if xt.Size != nil {
		size = *xt.Size
	}
	for n := range xt.Table {
		size = max(size, n+1)
	}
	next := size
	alloc := func() int { n := next; next++; return n }
	pgNo := int(pref.ObjectNumber)
	pgGen := int(pref.GenerationNumber)
	nImg, nQ, nStamp := alloc(), alloc(), alloc()
	nMask := 0
	if !opaque {
		nMask = alloc()
	}
	// a name for the picture that nothing on the page uses
	res := types.Dict{}
	if inh.Resources != nil {
		res = inh.Resources.Clone().(types.Dict)
	}
	xo := types.Dict{}
	if o, ok := res["XObject"]; ok {
		if d, _ := xt.DereferenceDict(o); d != nil {
			xo = d.Clone().(types.Dict)
		}
	}
	name := "HearthSig1"
	for i := 2; ; i++ {
		if _, used := xo[name]; !used {
			break
		}
		name = "HearthSig" + strconv.Itoa(i)
	}
	xo[name] = *types.NewIndirectRef(nImg, 0)
	res["XObject"] = xo

	contents := types.Array{*types.NewIndirectRef(nQ, 0)}
	switch c := pd["Contents"].(type) {
	case types.IndirectRef:
		if a, _ := xt.DereferenceArray(c); a != nil {
			contents = append(contents, a...)
		} else {
			contents = append(contents, c)
		}
	case types.Array:
		contents = append(contents, c...)
	}
	contents = append(contents, *types.NewIndirectRef(nStamp, 0))
	np := pd.Clone().(types.Dict)
	np["Contents"] = contents
	np["Resources"] = res
	// inherited settings the page took from its parents are written on the page, so the new version of the page reads the same
	if _, ok := np["MediaBox"]; !ok && inh.MediaBox != nil {
		np["MediaBox"] = types.Array{types.Float(inh.MediaBox.LL.X), types.Float(inh.MediaBox.LL.Y), types.Float(inh.MediaBox.UR.X), types.Float(inh.MediaBox.UR.Y)}
	}
	if _, ok := np["CropBox"]; !ok && inh.CropBox != nil {
		np["CropBox"] = types.Array{types.Float(inh.CropBox.LL.X), types.Float(inh.CropBox.LL.Y), types.Float(inh.CropBox.UR.X), types.Float(inh.CropBox.UR.Y)}
	}
	if _, ok := np["Rotate"]; !ok && inh.Rotate != 0 {
		np["Rotate"] = types.Integer(inh.Rotate)
	}

	var tail bytes.Buffer
	if !bytes.HasSuffix(pdf, []byte("\n")) {
		tail.WriteString("\n")
	}
	base := len(pdf)
	offs := map[int]int{}
	gens := map[int]int{}
	obj := func(n, gen int, body string, stream []byte) {
		offs[n], gens[n] = base+tail.Len(), gen
		fmt.Fprintf(&tail, "%d %d obj\n%s", n, gen, body)
		if stream != nil {
			tail.WriteString("\nstream\n")
			tail.Write(stream)
			tail.WriteString("\nendstream")
		}
		tail.WriteString("\nendobj\n")
	}
	zi := flate(rgb)
	smask := ""
	if nMask != 0 {
		smask = fmt.Sprintf(" /SMask %d 0 R", nMask)
		za := flate(alpha)
		obj(nMask, 0, fmt.Sprintf("<< /Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /DeviceGray /BitsPerComponent 8 /Filter /FlateDecode /Length %d >>", iw, ih, len(za)), za)
	}
	obj(nImg, 0, fmt.Sprintf("<< /Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /FlateDecode%s /Length %d >>", iw, ih, smask, len(zi)), zi)
	q := []byte("q")
	obj(nQ, 0, fmt.Sprintf("<< /Length %d >>", len(q)), q)
	a, b := p10x-p00x, p10y-p00y
	c, d := p01x-p00x, p01y-p00y
	st := []byte(fmt.Sprintf("Q q %s %s %s %s %s %s cm /%s Do Q", num(a), num(b), num(c), num(d), num(p00x), num(p00y), name))
	obj(nStamp, 0, fmt.Sprintf("<< /Length %d >>", len(st)), st)
	obj(pgNo, pgGen, np.PDFString(), nil)

	// the cross reference of the update
	prev := 0
	if m := reStartXref.FindSubmatch(pdf[max(0, len(pdf)-1024):]); m != nil {
		prev, _ = strconv.Atoi(string(m[1]))
	} else {
		return nil, errors.New("this PDF has no cross reference to add to")
	}
	var nums2 []int
	for n := range offs {
		nums2 = append(nums2, n)
	}
	sort.Ints(nums2)
	root := ""
	if xt.Root != nil {
		root = fmt.Sprintf(" /Root %s", xt.Root.PDFString())
	}
	info := ""
	if xt.Info != nil {
		info = fmt.Sprintf(" /Info %s", xt.Info.PDFString())
	}
	id := ""
	if xt.ID != nil {
		id = " /ID " + xt.ID.PDFString()
	}
	xrefAt := base + tail.Len()
	if ctx.Read != nil && ctx.Read.UsingXRefStreams {
		nx := alloc()
		offs[nx], gens[nx] = xrefAt, 0
		nums2 = append(nums2, nx)
		var idx string
		var data bytes.Buffer
		for i := 0; i < len(nums2); {
			j := i
			for j+1 < len(nums2) && nums2[j+1] == nums2[j]+1 {
				j++
			}
			idx += fmt.Sprintf("%d %d ", nums2[i], j-i+1)
			for k := i; k <= j; k++ {
				o := offs[nums2[k]]
				data.Write([]byte{1, byte(o >> 24), byte(o >> 16), byte(o >> 8), byte(o), byte(gens[nums2[k]] >> 8), byte(gens[nums2[k]])})
			}
			i = j + 1
		}
		fmt.Fprintf(&tail, "%d 0 obj\n<< /Type /XRef /Size %d /W [1 4 2] /Index [%s]%s%s%s /Prev %d /Length %d >>\nstream\n", nx, next, idx, root, info, id, prev, data.Len())
		tail.Write(data.Bytes())
		tail.WriteString("\nendstream\nendobj\n")
	} else {
		tail.WriteString("xref\n")
		for i := 0; i < len(nums2); {
			j := i
			for j+1 < len(nums2) && nums2[j+1] == nums2[j]+1 {
				j++
			}
			fmt.Fprintf(&tail, "%d %d\n", nums2[i], j-i+1)
			for k := i; k <= j; k++ {
				fmt.Fprintf(&tail, "%010d %05d n \n", offs[nums2[k]], gens[nums2[k]])
			}
			i = j + 1
		}
		fmt.Fprintf(&tail, "trailer\n<< /Size %d%s%s%s /Prev %d >>\n", next, root, info, id, prev)
	}
	fmt.Fprintf(&tail, "startxref\n%d\n%%%%EOF\n", xrefAt)
	return append(append(make([]byte, 0, len(pdf)+tail.Len()), pdf...), tail.Bytes()...), nil
}

func num(f float64) string {
	s := strconv.FormatFloat(f, 'f', 4, 64)
	return s
}

// signedContext reads the PDF when it carries a signature, nil when it does not. A signed PDF that cannot be read is refused: rewriting it would void the signature.
func signedContext(pdf []byte) (*model.Context, error) {
	if !bytes.Contains(pdf, []byte("/ByteRange")) {
		return nil, nil
	}
	ctx, err := api.ReadAndValidate(context.Background(), bytes.NewReader(pdf), conf())
	if err != nil {
		return nil, fmt.Errorf("this PDF carries a signature and could not be read safely, so it was left as it was: %w", err)
	}
	if !signed(ctx) {
		return nil, nil
	}
	return ctx, nil
}

// VerifyEdit says whether saved is a fair save of original, the file as it was opened. A PDF with no signature is any change at all. A signed one must come back as
// the original bytes with the change added after them, because a signature covers the bytes that were there when it was made, and nothing added may land in a
// field that has been signed. The error says in plain words what to do.
func VerifyEdit(original, saved []byte) error {
	octx, err := signedContext(original)
	if err != nil || octx == nil {
		return err
	}
	if bytes.Equal(original, saved) {
		return nil
	}
	if octx.Encrypt != nil {
		return ErrLocked
	}
	if certifiedNoChanges(octx) {
		return ErrCertified
	}
	if !bytes.HasPrefix(saved, original) {
		return ErrRewritten
	}
	sctx, err := api.ReadAndValidate(context.Background(), bytes.NewReader(saved), conf())
	if err != nil {
		return fmt.Errorf("the edited PDF could not be read back, so it was not saved: %w", err)
	}
	// every object the update added or changed, and for each annotation among them the page it sits on
	added := map[int]bool{}
	for nr, e := range sctx.XRefTable.Table {
		if e == nil || e.Free || e.Offset == nil || *e.Offset < int64(len(original)) {
			continue
		}
		if o, ok := octx.XRefTable.Table[nr]; ok && o != nil && o.Object != nil && e.Object != nil && o.Object.PDFString() == e.Object.PDFString() {
			continue
		}
		added[nr] = true
	}
	xt := sctx.XRefTable
	for p := 1; p <= sctx.PageCount; p++ {
		pd, _, _, err := xt.PageDict(context.Background(), p, false)
		if err != nil || pd == nil {
			continue
		}
		refs, _ := xt.DereferenceArray(pd["Annots"])
		for _, a := range refs {
			ir, ok := a.(types.IndirectRef)
			if !ok || !added[ir.ObjectNumber.Value()] {
				continue
			}
			ad, _ := xt.DereferenceDict(ir)
			if ad == nil {
				continue
			}
			if ft, _ := xt.Dereference(ad["FT"]); ft != nil {
				if n, ok := ft.(types.Name); ok && n.Value() == "Sig" {
					continue // a signature field the update carries along is the field itself
				}
			}
			r := nums(sctx, ad["Rect"])
			if len(r) != 4 {
				continue
			}
			if signedFieldOn(sctx, pd, math.Min(r[0], r[2]), math.Min(r[1], r[3]), math.Max(r[0], r[2]), math.Max(r[1], r[3])) {
				return ErrSignedField
			}
		}
	}
	return nil
}

// ErrRewritten is returned when a signed PDF came back from the editor as a whole new file, which would void its signature.
var ErrRewritten = errors.New("this PDF is signed and the editor wrote it out as a new file, which would void the signature; it was not saved")

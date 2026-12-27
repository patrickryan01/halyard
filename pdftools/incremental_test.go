package pdftools

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/smallstep/pkcs7"
)

// signedPDF writes a PDF with two pages and a signature field on the first, signed with a real certificate over the bytes the byte range names. page 2 is turned
// a quarter turn with a crop box that does not start at the corner. xrefStream writes its cross reference as a stream rather than a table.
func signedPDF(t *testing.T, xrefStream bool) []byte {
	t.Helper()
	const hexLen = 8192
	objs := []string{
		"<< /Type /Catalog /Pages 2 0 R /AcroForm << /Fields [4 0 R] /SigFlags 3 >> >>",
		"<< /Type /Pages /Kids [3 0 R 6 0 R] /Count 2 >>",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /Contents 5 0 R /Resources << /Font << /F1 << /Type /Font /Subtype /Type1 /BaseFont /Helvetica >> >> >> /Annots [4 0 R] >>",
		"<< /Type /Annot /Subtype /Widget /FT /Sig /T (Signature1) /V 7 0 R /Rect [320 500 520 560] /F 4 /P 3 0 R >>",
		"STREAM BT /F1 18 Tf 72 700 Td (Signed agreement) Tj ET",
		"<< /Type /Page /Parent 2 0 R /MediaBox [0 0 612 792] /CropBox [50 40 562 740] /Rotate 90 /Contents 8 0 R /Resources << /Font << /F1 << /Type /Font /Subtype /Type1 /BaseFont /Helvetica >> >> >> >>",
		"SIG",
		"STREAM BT /F1 14 Tf 72 700 Td (Second page) Tj ET",
	}
	var buf bytes.Buffer
	buf.WriteString("%PDF-1.7\n%\xe2\xe3\xcf\xd3\n")
	offs := make([]int, len(objs)+1)
	var sigAt, sigEnd int
	for i, o := range objs {
		offs[i+1] = buf.Len()
		fmt.Fprintf(&buf, "%d 0 obj\n", i+1)
		switch {
		case strings.HasPrefix(o, "STREAM "):
			c := strings.TrimPrefix(o, "STREAM ")
			fmt.Fprintf(&buf, "<< /Length %d >>\nstream\n%s\nendstream", len(c), c)
		case o == "SIG":
			buf.WriteString("<< /Type /Sig /Filter /Adobe.PPKLite /SubFilter /adbe.pkcs7.detached /ByteRange [0 0000000000 0000000000 0000000000] /M (D:20261226120000Z) /Name (Signer) /Contents <")
			sigAt = buf.Len() - 1
			buf.WriteString(strings.Repeat("0", hexLen))
			buf.WriteString(">")
			sigEnd = buf.Len()
			buf.WriteString(" >>")
		default:
			buf.WriteString(o)
		}
		buf.WriteString("\nendobj\n")
	}
	xrefAt := buf.Len()
	if xrefStream {
		n := len(objs) + 1
		offs = append(offs, xrefAt) // the xref stream is object n+1... number it len(objs)+1
		var data bytes.Buffer
		data.Write([]byte{0, 0, 0, 0, 0, 0xff, 0xff})
		for i := 1; i <= len(objs); i++ {
			data.Write([]byte{1, byte(offs[i] >> 24), byte(offs[i] >> 16), byte(offs[i] >> 8), byte(offs[i]), 0, 0})
		}
		data.Write([]byte{1, byte(xrefAt >> 24), byte(xrefAt >> 16), byte(xrefAt >> 8), byte(xrefAt), 0, 0})
		fmt.Fprintf(&buf, "%d 0 obj\n<< /Type /XRef /Size %d /W [1 4 2] /Root 1 0 R /Length %d >>\nstream\n", n, n+1, data.Len())
		buf.Write(data.Bytes())
		buf.WriteString("\nendstream\nendobj\n")
	} else {
		fmt.Fprintf(&buf, "xref\n0 %d\n0000000000 65535 f \n", len(objs)+1)
		for i := 1; i <= len(objs); i++ {
			fmt.Fprintf(&buf, "%010d 00000 n \n", offs[i])
		}
		fmt.Fprintf(&buf, "trailer\n<< /Size %d /Root 1 0 R >>\n", len(objs)+1)
	}
	fmt.Fprintf(&buf, "startxref\n%d\n%%%%EOF\n", xrefAt)
	b := buf.Bytes()
	// the byte range: everything but the signature value
	br := fmt.Sprintf("[0 %010d %010d %010d]", sigAt, sigEnd, len(b)-sigEnd)
	b = bytes.Replace(b, []byte("[0 0000000000 0000000000 0000000000]"), []byte(br), 1)
	signed := append(append([]byte{}, b[:sigAt]...), b[sigEnd:]...)
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	tpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Test Signer"}, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(24 * time.Hour), KeyUsage: x509.KeyUsageDigitalSignature}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	cert, _ := x509.ParseCertificate(der)
	sd, err := pkcs7.NewSignedData(signed)
	if err != nil {
		t.Fatal(err)
	}
	sd.SetDigestAlgorithm(pkcs7.OIDDigestAlgorithmSHA256)
	if err := sd.AddSigner(cert, key, pkcs7.SignerInfoConfig{}); err != nil {
		t.Fatal(err)
	}
	sd.Detach()
	sig, err := sd.Finish()
	if err != nil {
		t.Fatal(err)
	}
	h := fmt.Sprintf("%X", sig)
	if len(h) > hexLen {
		t.Fatalf("signature of %d hex digits does not fit", len(h))
	}
	copy(b[sigAt+1:], h)
	return b
}

var reByteRange = regexp.MustCompile(`/ByteRange\s*\[\s*(\d+)\s+(\d+)\s+(\d+)\s+(\d+)\s*\]`)

// signatureVerifies checks the signature the way a reader does: the digest over the byte range of the file, against the value in /Contents.
func signatureVerifies(t *testing.T, pdf []byte) error {
	t.Helper()
	m := reByteRange.FindSubmatch(pdf)
	if m == nil {
		return errors.New("no byte range")
	}
	var r [4]int
	for i := range r {
		r[i], _ = strconv.Atoi(string(m[i+1]))
	}
	if r[2]+r[3] > len(pdf) {
		return errors.New("the byte range runs past the file")
	}
	content := append(append([]byte{}, pdf[r[0]:r[0]+r[1]]...), pdf[r[2]:r[2]+r[3]]...)
	hexv := string(pdf[r[1]+1 : r[2]-1])
	var all []byte
	for i := 0; i+1 < len(hexv); i += 2 {
		v, _ := strconv.ParseUint(hexv[i:i+2], 16, 8)
		all = append(all, byte(v))
	}
	// the value is padded with zeros to the room the file left for it, so its own length is read from its header, never from where the zeros start
	der := all
	if len(all) > 2 && all[0] == 0x30 {
		n, off := int(all[1]), 2
		if all[1]&0x80 != 0 {
			k := int(all[1] & 0x7f)
			n, off = 0, 2+k
			for _, c := range all[2 : 2+k] {
				n = n<<8 | int(c)
			}
		}
		if off+n <= len(all) {
			der = all[:off+n]
		}
	}
	p7, err := pkcs7.Parse(der)
	if err != nil {
		return err
	}
	p7.Content = content
	return p7.Verify()
}

func blackBox(w, h int) []byte {
	im := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			im.Set(x, y, color.NRGBA{0, 0, 0, 255})
		}
	}
	var b bytes.Buffer
	png.Encode(&b, im)
	return b.Bytes()
}

// render draws a page with pdftoppm at 72 dpi, so one pixel is one point as the page is shown. The test is skipped when the tool is not there.
func render(t *testing.T, pdf []byte, page int) image.Image {
	t.Helper()
	bin, err := exec.LookPath("pdftoppm")
	if err != nil {
		t.Skip("pdftoppm is not installed")
	}
	dir := t.TempDir()
	in := filepath.Join(dir, "in.pdf")
	os.WriteFile(in, pdf, 0o600)
	if out, err := exec.Command(bin, "-r", "72", "-cropbox", "-f", strconv.Itoa(page), "-l", strconv.Itoa(page), "-png", in, filepath.Join(dir, "p")).CombinedOutput(); err != nil {
		t.Fatalf("pdftoppm: %v %s", err, out)
	}
	files, _ := filepath.Glob(filepath.Join(dir, "p*.png"))
	if len(files) != 1 {
		t.Fatalf("no page rendered: %v", files)
	}
	f, _ := os.Open(files[0])
	defer f.Close()
	im, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	return im
}

func dark(im image.Image, x, y int) bool {
	r, g, b, _ := im.At(x, y).RGBA()
	return r < 0x4000 && g < 0x4000 && b < 0x4000
}

func TestStampOnASignedPDFLeavesTheSignatureValid(t *testing.T) {
	for _, xrefStream := range []bool{false, true} {
		t.Run(fmt.Sprintf("xrefStream=%v", xrefStream), func(t *testing.T) {
			src := signedPDF(t, xrefStream)
			if err := signatureVerifies(t, src); err != nil {
				t.Fatalf("the test file's own signature does not verify: %v", err)
			}
			if n, err := PageCount(src); err != nil || n != 2 {
				t.Fatalf("the test file does not read: %d %v", n, err)
			}
			out, err := Stamp(src, 1, blackBox(60, 20), 0.1, 0.1, 0.3, 0.1, 0)
			if err != nil {
				t.Fatal(err)
			}
			if d := os.Getenv("PDFSIG_OUT"); d != "" { // for a reader's own check of the signature: pdfsig, qpdf
				os.WriteFile(filepath.Join(d, fmt.Sprintf("signed-xrefstream-%v.pdf", xrefStream)), src, 0o644)
				os.WriteFile(filepath.Join(d, fmt.Sprintf("stamped-xrefstream-%v.pdf", xrefStream)), out, 0o644)
			}
			if !bytes.HasPrefix(out, src) {
				t.Fatal("the signed bytes of the file were changed")
			}
			if err := signatureVerifies(t, out); err != nil {
				t.Fatalf("the signature no longer verifies: %v", err)
			}
			if n, err := PageCount(out); err != nil || n != 2 {
				t.Fatalf("the stamped file does not read: %d %v", n, err)
			}
			// and what was asked for is on the page: 0.1 and 0.1 of 612 x 792 from the top left, 0.3 of the width across
			im := render(t, out, 1)
			fx, fy := (0.1+0.15)*612, (0.1+0.05)*792
			cx, cy := int(fx), int(fy)
			if !dark(im, cx, cy) {
				t.Errorf("the picture is not on page 1 at %d,%d", cx, cy)
			}
			if dark(im, cx, cy+120) || dark(im, 500, 700) {
				t.Error("something outside the picture is dark")
			}
			// the stamp can be made again on the stamped file, and the signature still verifies
			out2, err := Stamp(out, 1, blackBox(60, 20), 0.1, 0.5, 0.3, 0.1, 0)
			if err != nil || !bytes.HasPrefix(out2, out) || signatureVerifies(t, out2) != nil {
				t.Fatalf("a second stamp: %v", err)
			}
		})
	}
}

func TestStampOnATurnedPageWithACropBoxLandsWhereItWasAskedFor(t *testing.T) {
	src := signedPDF(t, false)
	out, err := Stamp(src, 2, blackBox(60, 20), 0.2, 0.3, 0.3, 0.1, 0)
	if err != nil {
		t.Fatal(err)
	}
	if err := signatureVerifies(t, out); err != nil {
		t.Fatalf("the signature no longer verifies: %v", err)
	}
	im := render(t, out, 2)
	// the page is shown turned: 700 wide and 512 high (the crop box turned a quarter)
	if b := im.Bounds(); b.Dx() != 700 || b.Dy() != 512 {
		t.Fatalf("page 2 is shown %dx%d", b.Dx(), b.Dy())
	}
	fx, fy := (0.2+0.15)*700, (0.3+0.05)*512
	cx, cy := int(fx), int(fy)
	if !dark(im, cx, cy) {
		t.Errorf("the picture is not on the turned page at %d,%d", cx, cy)
	}
	if dark(im, cx, cy+150) || dark(im, 650, 480) {
		t.Error("something outside the picture is dark")
	}
}

func TestStampInsideASignedFieldIsRefused(t *testing.T) {
	src := signedPDF(t, false)
	// the field is at 320..520 across and 500..560 up the page, which is 0.52..0.85 of the width and 0.29..0.37 from the top
	out, err := Stamp(src, 1, blackBox(60, 20), 0.55, 0.3, 0.2, 0.05, 0)
	if !errors.Is(err, ErrSignedField) || out != nil {
		t.Fatalf("a stamp on the signed field: %v", err)
	}
	// next to it is fine
	if _, err := Stamp(src, 1, blackBox(60, 20), 0.05, 0.3, 0.2, 0.05, 0); err != nil {
		t.Fatal(err)
	}
}

func TestStampOnAPDFWithNoSignatureIsWrittenAsBefore(t *testing.T) {
	un, err := FromImages([][]byte{blackBox(300, 400)})
	if err != nil {
		t.Fatal(err)
	}
	out, err := Stamp(un, 1, blackBox(60, 20), 0.1, 0.1, 0.3, 0.1, 0)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.HasPrefix(out, un) {
		t.Error("an unsigned PDF was changed by an update at the end, where it is rewritten as it always was")
	}
	if n, err := PageCount(out); err != nil || n != 1 {
		t.Errorf("the stamped file does not read: %d %v", n, err)
	}
}

// a signed PDF that cannot be read is left alone and reported, never rewritten
func TestStampRefusesASignedPDFItCannotRead(t *testing.T) {
	bad := []byte("%PDF-1.7\n1 0 obj\n<< /ByteRange [0 1 2 3] >>\nendobj\n")
	if out, err := Stamp(bad, 1, blackBox(60, 20), 0.1, 0.1, 0.3, 0.1, 0); err == nil || out != nil {
		t.Errorf("a signed PDF that does not read was written: %v", err)
	}
}

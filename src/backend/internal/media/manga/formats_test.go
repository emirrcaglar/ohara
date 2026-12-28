package manga

import (
	"archive/zip"
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"
)

func buildTestEPUB(t *testing.T, layout string, withCover bool) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	writeEntry := func(name string, data []byte) {
		t.Helper()
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("create zip entry %s: %v", name, err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatalf("write zip entry %s: %v", name, err)
		}
	}

	writeEntry("mimetype", []byte("application/epub+zip"))
	writeEntry("META-INF/container.xml", []byte(`<?xml version="1.0"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles>
    <rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/>
  </rootfiles>
</container>`))

	coverManifest := ""
	coverMeta := ""
	if withCover {
		var imgBuf bytes.Buffer
		img := image.NewRGBA(image.Rect(0, 0, 16, 24))
		for y := range 24 {
			for x := range 16 {
				img.Set(x, y, color.RGBA{R: 255, G: 85, B: 0, A: 255})
			}
		}
		if err := jpeg.Encode(&imgBuf, img, &jpeg.Options{Quality: 85}); err != nil {
			t.Fatalf("encode cover jpeg: %v", err)
		}
		writeEntry("OEBPS/images/cover.jpg", imgBuf.Bytes())
		coverMeta = `<meta name="cover" content="cover-img"/>`
		coverManifest = `<item id="cover-img" href="images/cover.jpg" media-type="image/jpeg" properties="cover-image"/>`
	}

	layoutMeta := ""
	if layout != "" {
		layoutMeta = `<meta property="rendition:layout">` + layout + `</meta>`
	}

	opf := `<?xml version="1.0" encoding="utf-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="3.0">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/">
    <dc:title>Test Book Title</dc:title>
    <dc:creator>Test Author</dc:creator>
    ` + coverMeta + `
    ` + layoutMeta + `
  </metadata>
  <manifest>
    ` + coverManifest + `
    <item id="ch1" href="ch1.xhtml" media-type="application/xhtml+xml"/>
    <item id="ch2" href="ch2.xhtml" media-type="application/xhtml+xml"/>
    <item id="ch3" href="ch3.xhtml" media-type="application/xhtml+xml"/>
  </manifest>
  <spine>
    <itemref idref="ch1"/>
    <itemref idref="ch2"/>
    <itemref idref="ch3"/>
  </spine>
</package>`
	writeEntry("OEBPS/content.opf", []byte(opf))
	writeEntry("OEBPS/ch1.xhtml", []byte("<html><body><p>Ch 1</p></body></html>"))
	writeEntry("OEBPS/ch2.xhtml", []byte("<html><body><p>Ch 2</p></body></html>"))
	writeEntry("OEBPS/ch3.xhtml", []byte("<html><body><p>Ch 3</p></body></html>"))

	if err := zw.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	return buf.Bytes()
}

func buildTestPDF(pages int) []byte {
	var buf bytes.Buffer
	buf.WriteString("%PDF-1.4\n")
	buf.WriteString("1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n")
	buf.WriteString("2 0 obj\n<< /Type /Pages /Count " + itoa(pages) + " /Kids [3 0 R] >>\nendobj\n")
	buf.WriteString("3 0 obj\n<< /Type /Page /Parent 2 0 R >>\nendobj\n")
	buf.WriteString("%%EOF\n")
	return buf.Bytes()
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var out []byte
	for n > 0 {
		out = append([]byte{byte('0' + n%10)}, out...)
		n /= 10
	}
	return string(out)
}

func TestFormatHelpers(t *testing.T) {
	cases := []struct {
		path string
		want string
	}{
		{"a.cbz", FormatCBZ},
		{"b.CBZ", FormatCBZ},
		{"c.epub", FormatEPUB},
		{"d.PDF", FormatPDF},
		{"e.txt", ""},
	}
	for _, tc := range cases {
		if got := FormatForPath(tc.path); got != tc.want {
			t.Errorf("FormatForPath(%q) = %q, want %q", tc.path, got, tc.want)
		}
		if got := IsSupportedFile(tc.path); got != (tc.want != "") {
			t.Errorf("IsSupportedFile(%q) = %v, want %v", tc.path, got, tc.want != "")
		}
	}
}

func TestInspectReflowableEPUBWithCover(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "Dune.epub")
	if err := os.WriteFile(path, buildTestEPUB(t, "reflowable", true), 0644); err != nil {
		t.Fatal(err)
	}

	res, err := Inspect(context.Background(), path)
	if err != nil {
		t.Fatalf("Inspect reflowable epub: %v", err)
	}
	if res.Format != FormatEPUB || res.Title != "Test Book Title" || res.Author != "Test Author" {
		t.Fatalf("unexpected inspect result: %+v", res)
	}
	if res.Layout != "reflowable" || res.PageCount != 100 {
		t.Fatalf("expected reflowable with PageCount=100, got %+v", res)
	}
	if len(res.Fingerprint) != 64 {
		t.Fatalf("expected 64-hex fingerprint, got %q", res.Fingerprint)
	}

	cover, contentType, err := ExtractEPUBCover(path)
	if err != nil {
		t.Fatalf("ExtractEPUBCover: %v", err)
	}
	if contentType != "image/jpeg" || len(cover) == 0 {
		t.Fatalf("unexpected cover result: type=%q len=%d", contentType, len(cover))
	}

	fp, err := FingerprintPath(context.Background(), path)
	if err != nil || fp != res.Fingerprint {
		t.Fatalf("FingerprintPath mismatch: got %q err=%v want %q", fp, err, res.Fingerprint)
	}
}

func TestInspectFixedLayoutEPUBWithoutCover(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "Artbook.epub")
	if err := os.WriteFile(path, buildTestEPUB(t, "pre-paginated", false), 0644); err != nil {
		t.Fatal(err)
	}

	res, err := Inspect(context.Background(), path)
	if err != nil {
		t.Fatalf("Inspect fixed-layout epub: %v", err)
	}
	if res.Layout != "pre-paginated" || res.PageCount != 3 {
		t.Fatalf("expected pre-paginated with PageCount=3, got %+v", res)
	}

	_, _, err = ExtractEPUBCover(path)
	if !os.IsNotExist(err) {
		t.Fatalf("expected os.ErrNotExist for missing cover, got %v", err)
	}
}

func TestInspectPDF(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "Spec.pdf")
	if err := os.WriteFile(path, buildTestPDF(14), 0644); err != nil {
		t.Fatal(err)
	}

	res, err := Inspect(context.Background(), path)
	if err != nil {
		t.Fatalf("Inspect pdf: %v", err)
	}
	if res.Format != FormatPDF || res.PageCount != 14 || res.Title != "Spec" {
		t.Fatalf("unexpected pdf result: %+v", res)
	}
	if len(res.Fingerprint) != 64 {
		t.Fatalf("expected 64-hex fingerprint, got %q", res.Fingerprint)
	}
}

func TestParseSeriesMetadataStandaloneVsSeries(t *testing.T) {
	if series, _ := ParseSeriesMetadata("Designing Data-Intensive Applications.pdf"); series != "" {
		t.Errorf("expected standalone PDF to have empty seriesTitle, got %q", series)
	}
	if series, _ := ParseSeriesMetadata("Dune.epub"); series != "" {
		t.Errorf("expected standalone EPUB to have empty seriesTitle, got %q", series)
	}
	if series, meta := ParseSeriesMetadata("Mushoku Tensei Vol. 01.epub"); series == "" || meta.Volume == nil {
		t.Errorf("expected series EPUB to keep seriesTitle & volume, got series=%q meta=%+v", series, meta)
	}
	if series, _ := ParseSeriesMetadata("One Piece Ch. 001.cbz"); series == "" {
		t.Errorf("expected CBZ to keep seriesTitle")
	}
}

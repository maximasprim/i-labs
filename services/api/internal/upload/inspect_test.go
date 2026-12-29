package upload

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"encoding/binary"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"strings"
	"testing"
)

const limit = 5 << 20

// ---------- builders for good and bad files ----------

func pdf(extra string) []byte {
	return []byte("%PDF-1.4\n1 0 obj\n<< /Type /Catalog >>\nendobj\n" + extra + "\ntrailer\n<< /Root 1 0 R >>\n%%EOF\n")
}

func pngOf(w, h int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	img.Set(0, 0, color.RGBA{255, 0, 0, 255})
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	return b.Bytes()
}

func jpgOf(w, h int) []byte {
	var b bytes.Buffer
	_ = jpeg.Encode(&b, image.NewRGBA(image.Rect(0, 0, w, h)), nil)
	return b.Bytes()
}

type part = struct{ name, body string }

func zipOf(files []part) []byte {
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for _, f := range files {
		w, _ := zw.Create(f.name)
		_, _ = w.Write([]byte(f.body))
	}
	_ = zw.Close()
	return b.Bytes()
}

func office(kind string, extra ...part) []byte {
	ct := `<?xml version="1.0"?><Types><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>`
	main := part{"word/document.xml", "<w:document/>"}
	if kind == "xlsx" {
		ct = `<?xml version="1.0"?><Types><Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/></Types>`
		main = part{"xl/workbook.xml", "<workbook/>"}
	}
	return zipOf(append([]part{{"[Content_Types].xml", ct}, main}, extra...))
}

// pngChunk builds one PNG chunk with a correct checksum, so a test can break exactly one thing.
func pngChunk(typ string, body []byte) []byte {
	var b bytes.Buffer
	_ = binary.Write(&b, binary.BigEndian, uint32(len(body)))
	b.WriteString(typ)
	b.Write(body)
	_ = binary.Write(&b, binary.BigEndian, crc32.ChecksumIEEE(append([]byte(typ), body...)))
	return b.Bytes()
}

func ihdr(w, h uint32) []byte {
	body := make([]byte, 13)
	binary.BigEndian.PutUint32(body[0:], w)
	binary.BigEndian.PutUint32(body[4:], h)
	body[8], body[9] = 8, 2
	return pngChunk("IHDR", body)
}

const pngSig = "\x89PNG\r\n\x1a\n"

func accept(t *testing.T, name string, data []byte) *Result {
	t.Helper()
	r, rej := Inspect(name, data, limit)
	if rej != nil {
		t.Fatalf("%s should be accepted: %v", name, rej)
	}
	return r
}

func refuse(t *testing.T, label string, name string, data []byte, wantCode string) {
	t.Helper()
	r, rej := Inspect(name, data, limit)
	if rej == nil {
		t.Errorf("%s: must be refused, but was accepted as %s", label, r.Kind)
		return
	}
	if wantCode != "" && rej.Code != wantCode {
		t.Errorf("%s: want %s, got %s (%s)", label, wantCode, rej.Code, rej.Message)
	}
	if rej.Message == "" || strings.Contains(rej.Message, "panic") {
		t.Errorf("%s: needs a message a person can read: %q", label, rej.Message)
	}
}

// ---------- what is accepted ----------

func TestAcceptsEachAllowedKindAndDescribesItFromItsContent(t *testing.T) {
	for _, c := range []struct {
		file         []byte
		kind, ext, t string
	}{
		{pdf(""), "pdf", "pdf", "application/pdf"},
		{pngOf(40, 30), "png", "png", "image/png"},
		{jpgOf(40, 30), "jpeg", "jpg", "image/jpeg"},
		{[]byte("Hello,\nthis is plain text.\té ü 日本語\r\n"), "txt", "txt", "text/plain; charset=utf-8"},
		{[]byte("\xef\xbb\xbfA file with a byte order mark."), "txt", "txt", "text/plain; charset=utf-8"},
		{office("docx"), "docx", "docx", "application/vnd.openxmlformats-officedocument.wordprocessingml.document"},
		{office("xlsx"), "xlsx", "xlsx", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"},
	} {
		r := accept(t, "whatever", c.file)
		if r.Kind != c.kind || r.Ext != c.ext || r.ContentType != c.t || r.Size != len(c.file) || len(r.SHA256) != 64 || !strings.HasSuffix(r.Name, "."+c.ext) {
			t.Errorf("%s: %+v", c.kind, r)
		}
	}
}

func TestTheSameBytesAlwaysGiveTheSameFingerprint(t *testing.T) {
	a, b := accept(t, "a.pdf", pdf("x")), accept(t, "b.pdf", pdf("x"))
	c := accept(t, "a.pdf", pdf("y"))
	if a.SHA256 != b.SHA256 || a.SHA256 == c.SHA256 {
		t.Errorf("fingerprint: %s %s %s", a.SHA256, b.SHA256, c.SHA256)
	}
}

func TestTheNameAndTheClaimedTypeAreNeverTrusted(t *testing.T) {
	// a real PDF called .exe is a PDF; it is stored and offered as one
	if r := accept(t, "setup.exe", pdf("")); r.Kind != "pdf" || r.Name != "setup.pdf" {
		t.Errorf("%+v", r)
	}
	// a web page called .pdf is only ever plain text, never HTML or SVG
	html := []byte("<html><script>alert(1)</script></html>")
	if r := accept(t, "invoice.pdf", html); r.Kind != "txt" || r.ContentType != "text/plain; charset=utf-8" || r.Name != "invoice.txt" {
		t.Errorf("html must be kept as plain text: %+v", r)
	}
	svg := []byte(`<svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"><script>alert(1)</script></svg>`)
	if r := accept(t, "logo.svg", svg); r.Kind != "txt" || r.Ext != "txt" {
		t.Errorf("svg must be kept as plain text: %+v", r)
	}
	if r := accept(t, "run.sh", []byte("#!/bin/sh\nrm -rf /\n")); r.Kind != "txt" || r.Ext != "txt" {
		t.Errorf("a script is only ever stored as text: %+v", r)
	}
	// a PNG called .jpg is a PNG
	if r := accept(t, "photo.jpg", pngOf(4, 4)); r.Kind != "png" || r.Name != "photo.png" {
		t.Errorf("%+v", r)
	}
}

// ---------- what is refused ----------

func TestRefusesFilesThatAreNotOnTheList(t *testing.T) {
	gif := []byte("GIF89a\x01\x00\x01\x00\x00\x00\x00;")
	cases := map[string][]byte{
		"a Windows program":    append([]byte("MZ\x90\x00\x03\x00\x00\x00"), make([]byte, 200)...),
		"a Linux program":      append([]byte("\x7fELF\x02\x01\x01\x00"), make([]byte, 200)...),
		"a GIF":                gif,
		"a generic zip":        zipOf([]part{{"readme.txt", "hello"}}),
		"a zip with a program": zipOf([]part{{"setup.exe", "MZ"}}),
		"a presentation":       zipOf([]part{{"[Content_Types].xml", "<Types/>"}, {"ppt/presentation.xml", "<p/>"}}),
		"random bytes":         {0x00, 0x01, 0x02, 0x03, 0xfe, 0xfd},
		"a Java class":         {0xCA, 0xFE, 0xBA, 0xBE, 0, 0, 0, 52},
		"a gzip":               {0x1f, 0x8b, 0x08, 0, 0, 0, 0, 0},
		"a RAR":                []byte("Rar!\x1a\x07\x00"),
	}
	for label, data := range cases {
		refuse(t, label, "file.pdf", data, "type_not_allowed")
	}
}

func TestRefusesEmptyAndOversizedFiles(t *testing.T) {
	refuse(t, "empty", "a.pdf", nil, "empty")
	refuse(t, "empty slice", "a.pdf", []byte{}, "empty")
	atLimit := append(pdf(""), bytes.Repeat([]byte(" "), limit-len(pdf("")))...)
	atLimit = append(atLimit[:len(atLimit)-6], []byte("%%EOF\n")...)
	if len(atLimit) != limit {
		t.Fatalf("test file is %d bytes", len(atLimit))
	}
	if _, rej := Inspect("a.pdf", atLimit, limit); rej != nil {
		t.Errorf("exactly at the limit is fine: %v", rej)
	}
	refuse(t, "one byte over", "a.pdf", append(atLimit, '\n'), "too_large")
	if _, rej := Inspect("a.pdf", pdf(""), 10); rej == nil || rej.Code != "too_large" || !strings.Contains(rej.Message, "KB") {
		t.Errorf("a configured smaller limit is honoured, and the message says it: %v", rej)
	}
}

func TestPDFs(t *testing.T) {
	refuse(t, "no end marker", "a.pdf", []byte("%PDF-1.4\n1 0 obj\n<< >>\nendobj\n"), "damaged")
	for label, extra := range map[string]string{
		"javascript":                "2 0 obj\n<< /S /JavaScript /JS (app.alert(1)) >>\nendobj",
		"obfuscated javascript":     "2 0 obj\n<< /S /J#61vaScr#69pt >>\nendobj",
		"short js":                  "2 0 obj\n<< /JS(app.alert(1)) >>\nendobj",
		"launch":                    "2 0 obj\n<< /S /Launch /F (cmd.exe) >>\nendobj",
		"embedded file":             "2 0 obj\n<< /Type /EmbeddedFile >>\nendobj",
		"rich media":                "2 0 obj\n<< /Subtype /RichMedia >>\nendobj",
		"submit form":               "2 0 obj\n<< /S /SubmitForm >>\nendobj",
		"go to remote":              "2 0 obj\n<< /S /GoToR /F (x) >>\nendobj",
		"fully hex-escaped /Launch": "2 0 obj\n<< /S /#4c#61#75#6e#63#68 >>\nendobj",
	} {
		refuse(t, label, "a.pdf", pdf(extra), "active_content")
	}
	// ordinary content is not mistaken for active content
	accept(t, "a.pdf", pdf("2 0 obj\n<< /Type /Page /Contents 3 0 R /OpenAction [1 0 R /Fit] /Title (JSON and JavaScript are words) >>\nendobj"))
	accept(t, "a.pdf", pdf("2 0 obj\n<< /JSONData true >>\nendobj"))
}

func TestPNGs(t *testing.T) {
	good := pngOf(10, 10)
	accept(t, "a.png", good)
	refuse(t, "data after the end", "a.png", append(append([]byte{}, good...), []byte("PK\x03\x04hidden zip")...), "damaged")
	refuse(t, "one byte after the end", "a.png", append(append([]byte{}, good...), 0), "damaged")
	refuse(t, "truncated", "a.png", good[:len(good)-20], "damaged")
	refuse(t, "just the signature", "a.png", []byte(pngSig), "damaged")
	bad := append([]byte{}, good...)
	bad[30] ^= 0xff // inside a chunk, so its checksum no longer matches
	refuse(t, "wrong checksum in the header chunk", "a.png", bad, "damaged")
	// the standard library reads only the header, so a flaw in the picture data is only caught by our own checksum check
	later := append([]byte{}, good...)
	later[len(later)-20] ^= 0xff
	refuse(t, "wrong checksum in the picture data", "a.png", later, "damaged")
	hugeDims := []byte(pngSig + string(ihdr(50000, 50000)) + string(pngChunk("IEND", nil)))
	refuse(t, "50000 by 50000 pixels", "a.png", hugeDims, "too_large")
	manyPixels := []byte(pngSig + string(ihdr(11000, 11000)) + string(pngChunk("IEND", nil)))
	refuse(t, "121 million pixels", "a.png", manyPixels, "too_large")
	refuse(t, "zero size", "a.png", []byte(pngSig+string(ihdr(0, 5))+string(pngChunk("IEND", nil))), "too_large")
	refuse(t, "header chunk missing", "a.png", []byte(pngSig+string(pngChunk("tEXt", []byte("k\x00v")))+string(pngChunk("IEND", nil))), "damaged")
	refuse(t, "a chunk that claims to be huge", "a.png", []byte(pngSig+"\x7f\xff\xff\xffIHDR"+strings.Repeat("x", 30)), "damaged")
	refuse(t, "no end chunk", "a.png", []byte(pngSig+string(ihdr(5, 5))), "damaged")
}

func TestJPEGs(t *testing.T) {
	good := jpgOf(10, 10)
	accept(t, "a.jpg", good)
	refuse(t, "data after the end", "a.jpg", append(append([]byte{}, good...), []byte("PK\x03\x04hidden")...), "damaged")
	refuse(t, "truncated", "a.jpg", good[:len(good)/2], "damaged")
	refuse(t, "just the start", "a.jpg", []byte{0xFF, 0xD8, 0xFF, 0xD9}, "damaged")
	if r, rej := Inspect("a.jpg", jpgOf(13000, 4), limit); rej == nil || rej.Code != "too_large" {
		t.Errorf("a 13000 pixel wide image is refused: %v %v", r, rej)
	}
}

func TestText(t *testing.T) {
	refuse(t, "a NUL byte", "a.txt", []byte("hello\x00world"), "type_not_allowed")
	refuse(t, "invalid UTF-8", "a.txt", []byte("caf\xe9 not utf8"), "type_not_allowed")
	refuse(t, "an escape character", "a.txt", []byte("hello \x1b[31mred"), "type_not_allowed")
	refuse(t, "a bell", "a.txt", []byte("ring\x07"), "type_not_allowed")
	accept(t, "a.txt", []byte("tabs\tand\r\nnewlines\nare fine"))
	// a multi-byte character cut by the 4096 byte peek must not make a good file look binary
	accept(t, "a.txt", []byte(strings.Repeat("é", 3000)))
	accept(t, "a.txt", []byte(strings.Repeat("a", 4095)+"日本語"))
	// a NUL hidden after the part used for detection is still found
	refuse(t, "a NUL after 5000 good bytes", "a.txt", append([]byte(strings.Repeat("a", 5000)), 0), "type_not_allowed")
	refuse(t, "a bad byte after 5000 good bytes", "a.txt", append([]byte(strings.Repeat("a", 5000)), 0xff), "type_not_allowed")
}

func TestOfficeFiles(t *testing.T) {
	refuse(t, "a macro project", "a.docx", office("docx", part{"word/vbaProject.bin", "\xd0\xcf\x11"}), "active_content")
	refuse(t, "any .bin part", "a.docx", office("docx", part{"word/something.bin", "x"}), "active_content")
	refuse(t, "an ActiveX control", "a.xlsx", office("xlsx", part{"xl/activeX/activeX1.xml", "<x/>"}), "active_content")
	refuse(t, "a script part", "a.docx", office("docx", part{"word/evil.js", "alert(1)"}), "active_content")
	refuse(t, "an embedded program", "a.docx", office("docx", part{"word/embeddings/setup.exe", "MZ"}), "active_content")
	macroCT := `<?xml version="1.0"?><Types><Override PartName="/word/document.xml" ContentType="application/vnd.ms-word.document.macroEnabled.main+xml"/></Types>`
	refuse(t, "a macro-enabled content type", "a.docx", zipOf([]part{{"[Content_Types].xml", macroCT}, {"word/document.xml", "<w/>"}}), "active_content")
	for _, evil := range []string{"../evil.txt", "word/../../evil.txt", "/etc/passwd", `word\..\evil`, "a\x00b"} {
		refuse(t, "an entry named "+fmt.Sprintf("%q", evil), "a.docx", office("docx", part{evil, "x"}), "damaged")
	}
	refuse(t, "no content types", "a.docx", zipOf([]part{{"word/document.xml", "<w/>"}}), "damaged")
	refuse(t, "a truncated file", "a.docx", office("docx")[:60], "type_not_allowed")

	// damage the content of one entry (stored uncompressed so the bytes can be found) and its checksum no longer matches
	var raw bytes.Buffer
	zw := zip.NewWriter(&raw)
	for _, p := range []part{{"[Content_Types].xml", `<?xml version="1.0"?><Types><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>`}, {"word/document.xml", "<w:document>unmistakable body text</w:document>"}} {
		w, _ := zw.CreateHeader(&zip.FileHeader{Name: p.name, Method: zip.Store})
		_, _ = w.Write([]byte(p.body))
	}
	_ = zw.Close()
	intact := append([]byte{}, raw.Bytes()...)
	accept(t, "a.docx", intact)
	i := bytes.Index(intact, []byte("unmistakable"))
	damaged := append([]byte{}, intact...)
	damaged[i] ^= 0x20
	refuse(t, "an entry whose checksum no longer matches", "a.docx", damaged, "damaged")

	var many []part
	for i := 0; i < maxZipEntry+5; i++ {
		many = append(many, part{fmt.Sprintf("word/p%d.xml", i), ""})
	}
	refuse(t, "thousands of entries", "a.docx", office("docx", many...), "too_complex")
}

func TestZipBombsAndFilesThatLieAboutThemselves(t *testing.T) {
	// 5 MB of zeros squeezes to a few KB: far above the allowed squeeze ratio
	refuse(t, "a very compressible entry", "a.docx", office("docx", part{"word/media/big.xml", strings.Repeat("\x00", 5<<20)}), "too_complex")

	// claims to be 200 MB when opened
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	w, _ := zw.CreateRaw(&zip.FileHeader{Name: "[Content_Types].xml", Method: zip.Store, CRC32: 0, CompressedSize64: 4, UncompressedSize64: 200 << 20})
	_, _ = w.Write([]byte("abcd"))
	w2, _ := zw.Create("word/document.xml")
	_, _ = w2.Write([]byte("<w/>"))
	_ = zw.Close()
	refuse(t, "a declared size of 200 MB", "a.docx", b.Bytes(), "too_complex")

	// declares 10 bytes but really inflates to far more
	var fl bytes.Buffer
	fw, _ := flate.NewWriter(&fl, flate.BestCompression)
	_, _ = fw.Write(bytes.Repeat([]byte("A"), 400_000))
	_ = fw.Close()
	var lying bytes.Buffer
	lz := zip.NewWriter(&lying)
	w3, _ := lz.CreateRaw(&zip.FileHeader{Name: "[Content_Types].xml", Method: zip.Deflate, CRC32: crc32.ChecksumIEEE(bytes.Repeat([]byte("A"), 400_000)), CompressedSize64: uint64(fl.Len()), UncompressedSize64: 10})
	_, _ = w3.Write(fl.Bytes())
	w4, _ := lz.Create("word/document.xml")
	_, _ = w4.Write([]byte("<w/>"))
	_ = lz.Close()
	refuse(t, "an entry that lies about its size", "a.docx", lying.Bytes(), "damaged")
}

// ---------- names ----------

func TestSafeName(t *testing.T) {
	for in, want := range map[string]string{
		"report.pdf":                         "report.pdf",
		"../../etc/passwd":                   "passwd.pdf",
		`C:\Users\me\Desktop\evil.exe`:       "evil.pdf",
		"invoice.pdf.exe":                    "invoice.pdf",
		"photo.jpg":                          "photo.pdf",
		"inv\u202Eoice.pdf":                  "invoice.pdf",
		"a\u200bb\u200fc.pdf":                "abc.pdf",
		"a<b>c:d?e*f|g\"h.pdf":               "a_b_c_d_e_f_g_h.pdf",
		"tab\there\nand\x00nul.pdf":          "tabhereandnul.pdf",
		"   spaced    out   .pdf":            "spaced out.pdf",
		"résumé 履歴書 😀.pdf":                   "résumé 履歴書 😀.pdf",
		"CON.pdf":                            "_CON.pdf",
		"nul":                                "_nul.pdf",
		"lpt1.txt":                           "_lpt1.pdf",
		"":                                   "file.pdf",
		"   ":                                "file.pdf",
		"...":                                "file.pdf",
		".pdf":                               "file.pdf",
		"\x00\x01\x02":                       "file.pdf",
		"name with dots...pdf":               "name with dots.pdf",
		"report.finalversion":                "report.finalversion.pdf",
		"archive.tar.gz":                     "archive.tar.pdf",
		strings.Repeat("long", 100) + ".pdf": strings.Repeat("long", 20) + ".pdf",
	} {
		if got := SafeName(in, "pdf"); got != want {
			t.Errorf("SafeName(%q) = %q, want %q", in, got, want)
		}
	}
	for _, name := range []string{"x", "../x", `a\b`, "con", strings.Repeat("é", 500), "\u202e\u202d", "a:b", "x.exe.pdf.exe"} {
		got := SafeName(name, "txt")
		if strings.ContainsAny(got, `/\:*?"<>|`) || strings.ContainsRune(got, 0) || strings.HasPrefix(got, ".") || !strings.HasSuffix(got, ".txt") || len([]rune(got)) > 90 || strings.Contains(got, "..") {
			t.Errorf("SafeName(%q) = %q is not safe", name, got)
		}
	}
}

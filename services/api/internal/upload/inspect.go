// Package upload decides whether a file a visitor sends is acceptable, and handles it from there.
//
// The rule that matters most: the CONTENT of the file decides what it is. The name the visitor gave and the type the browser
// claims are never trusted. A file is accepted only if it is one of a short list of kinds and is well formed for that kind.
// Everything is checked in memory, before anything is stored.
//
// What this is not: a virus scanner. It rejects files that are not what they say they are, that hide data in odd places, that
// carry macros or script in the places it can see, and that are built to blow up when opened. A file can pass and still be
// harmful, so staff are told to open attachments with care, and a scanner can be added later.
package upload

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"hash/crc32"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"path"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Rejection says why a file was refused, in words a visitor can act on.
type Rejection struct {
	Code    string
	Message string
}

func (r *Rejection) Error() string { return r.Message }

func reject(code, msg string) *Rejection { return &Rejection{Code: code, Message: msg} }

// Result describes an accepted file. Everything in it was decided by inspecting the content.
type Result struct {
	Kind        string // pdf, png, jpeg, txt, docx or xlsx
	Ext         string
	ContentType string
	Name        string // a safe name to show, with the extension of the real type
	Size        int
	SHA256      string
}

var kinds = map[string]struct{ ext, ctype string }{
	"pdf":  {"pdf", "application/pdf"},
	"png":  {"png", "image/png"},
	"jpeg": {"jpg", "image/jpeg"},
	"txt":  {"txt", "text/plain; charset=utf-8"},
	"docx": {"docx", "application/vnd.openxmlformats-officedocument.wordprocessingml.document"},
	"xlsx": {"xlsx", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"},
}

// AllowedKinds is what the website tells visitors it accepts.
func AllowedKinds() []string { return []string{"pdf", "png", "jpeg", "txt", "docx", "xlsx"} }

const (
	maxPixels    = 25_000_000
	maxDimension = 12_000
	maxZipEntry  = 2000
	maxZipTotal  = 100 << 20
	maxZipRatio  = 200
)

// Inspect checks a file and returns what it really is, or why it was refused. maxBytes is the size limit.
func Inspect(name string, data []byte, maxBytes int) (*Result, *Rejection) {
	if len(data) == 0 {
		return nil, reject("empty", "That file is empty.")
	}
	if len(data) > maxBytes {
		return nil, reject("too_large", fmt.Sprintf("That file is larger than %s.", humanSize(maxBytes)))
	}
	kind := detect(data)
	if kind == "" {
		return nil, reject("type_not_allowed", "That kind of file is not accepted. Please send a PDF, image (PNG or JPEG), Word, Excel or plain text file.")
	}
	var rej *Rejection
	switch kind {
	case "pdf":
		rej = checkPDF(data)
	case "png":
		rej = checkPNG(data)
	case "jpeg":
		rej = checkJPEG(data)
	case "txt":
		rej = checkText(data)
	case "docx", "xlsx":
		rej = checkOffice(data, kind)
	}
	if rej != nil {
		return nil, rej
	}
	sum := sha256.Sum256(data)
	k := kinds[kind]
	return &Result{Kind: kind, Ext: k.ext, ContentType: k.ctype, Name: SafeName(name, k.ext), Size: len(data), SHA256: hex.EncodeToString(sum[:])}, nil
}

// detect looks only at the content. Plain text has no signature, so it is whatever is left and passes checkText.
func detect(b []byte) string {
	switch {
	case bytes.HasPrefix(b, []byte("%PDF-")):
		return "pdf"
	case bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")):
		return "png"
	case bytes.HasPrefix(b, []byte{0xFF, 0xD8, 0xFF}):
		return "jpeg"
	case bytes.HasPrefix(b, []byte("PK\x03\x04")):
		return officeKind(b)
	}
	if looksLikeText(b) {
		return "txt"
	}
	return ""
}

// officeKind tells a Word file from an Excel file by what is inside the zip. Anything else that is a zip is not accepted.
func officeKind(b []byte) string {
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return ""
	}
	for _, f := range zr.File {
		switch f.Name {
		case "word/document.xml":
			return "docx"
		case "xl/workbook.xml":
			return "xlsx"
		}
	}
	return ""
}

func looksLikeText(b []byte) bool {
	n := len(b)
	if n > 4096 {
		n = 4096
	}
	return utf8.Valid(trimPartialRune(b[:n])) && !bytes.Contains(b[:n], []byte{0})
}

func trimPartialRune(b []byte) []byte {
	for i := 0; i < 3 && len(b) > 0 && !utf8.Valid(b); i++ {
		b = b[:len(b)-1]
	}
	return b
}

// ---------- PDF ----------

var (
	pdfEOF    = []byte("%%EOF")
	hexEscape = regexp.MustCompile(`#([0-9a-fA-F]{2})`)
	pdfActive = regexp.MustCompile(`(?i)/(javascript|js|launch|embeddedfile|embeddedfiles|richmedia|submitform|importdata|gotor|gotoe)[\s()<>\[\]/%]`)
)

func checkPDF(b []byte) *Rejection {
	tail := b
	if len(tail) > 2048 {
		tail = tail[len(tail)-2048:]
	}
	if !bytes.Contains(tail, pdfEOF) {
		return reject("damaged", "That PDF looks damaged or incomplete.")
	}
	// Names in a PDF can be spelled with #xx escapes (/J#61vaScript), so undo those before looking for active content.
	plain := hexEscape.ReplaceAllFunc(b, func(m []byte) []byte {
		v, _ := hex.DecodeString(string(m[1:]))
		return v
	})
	if pdfActive.Match(plain) {
		return reject("active_content", "That PDF contains scripts or embedded files, which we cannot accept. Please send a plain PDF.")
	}
	return nil
}

// ---------- PNG ----------

func checkPNG(b []byte) *Rejection {
	bad := reject("damaged", "That image looks damaged.")
	pos := 8
	first := true
	for {
		if pos+12 > len(b) {
			return bad
		}
		length := int(binary.BigEndian.Uint32(b[pos : pos+4]))
		if length < 0 || length > len(b) || pos+12+length > len(b) {
			return bad
		}
		ctype := b[pos+4 : pos+8]
		body := b[pos+8 : pos+8+length]
		if crc32.ChecksumIEEE(b[pos+4:pos+8+length]) != binary.BigEndian.Uint32(b[pos+8+length:pos+12+length]) {
			return bad
		}
		if first {
			if string(ctype) != "IHDR" || length != 13 {
				return bad
			}
			w, h := binary.BigEndian.Uint32(body[0:4]), binary.BigEndian.Uint32(body[4:8])
			if w == 0 || h == 0 || w > maxDimension || h > maxDimension || uint64(w)*uint64(h) > maxPixels {
				return reject("too_large", "That image is too large in pixels. Please send a smaller one.")
			}
			first = false
		}
		pos += 12 + length
		if string(ctype) == "IEND" {
			break
		}
	}
	if pos != len(b) {
		return reject("damaged", "That image has extra data after its end, which we cannot accept.")
	}
	if _, err := png.DecodeConfig(bytes.NewReader(b)); err != nil {
		return bad
	}
	return nil
}

// ---------- JPEG ----------

func checkJPEG(b []byte) *Rejection {
	if len(b) < 4 || b[len(b)-2] != 0xFF || b[len(b)-1] != 0xD9 {
		return reject("damaged", "That image looks damaged or has extra data after its end.")
	}
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(b))
	if err != nil {
		return reject("damaged", "That image looks damaged.")
	}
	return checkDimensions(cfg)
}

func checkDimensions(cfg image.Config) *Rejection {
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > maxDimension || cfg.Height > maxDimension || cfg.Width*cfg.Height > maxPixels {
		return reject("too_large", "That image is too large in pixels. Please send a smaller one.")
	}
	return nil
}

// ---------- plain text ----------

func checkText(b []byte) *Rejection {
	if !utf8.Valid(b) {
		return reject("type_not_allowed", "That text file is not valid UTF-8 text. Please save it as plain text, or send a PDF.")
	}
	for _, r := range string(b) {
		if r == 0 || (r < 0x20 && r != '\t' && r != '\n' && r != '\r') || r == 0x7f {
			return reject("type_not_allowed", "That looks like a binary file, not plain text.")
		}
	}
	return nil
}

// ---------- Word and Excel (zip based) ----------

func checkOffice(b []byte, kind string) *Rejection {
	bad := reject("damaged", "That document looks damaged.")
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return bad
	}
	if len(zr.File) > maxZipEntry {
		return reject("too_complex", "That document is too complex to accept.")
	}
	var total uint64
	var contentTypes []byte
	hasMain := false
	main := map[string]string{"docx": "word/document.xml", "xlsx": "xl/workbook.xml"}[kind]
	for _, f := range zr.File {
		n := f.Name
		lower := strings.ToLower(n)
		if n == "" || strings.HasPrefix(n, "/") || strings.Contains(n, "\\") || strings.Contains(n, "\x00") || strings.Contains(n, "..") {
			return reject("damaged", "That document is not built correctly, so we cannot accept it.")
		}
		if strings.HasSuffix(lower, "vbaproject.bin") || strings.HasSuffix(lower, ".bin") || strings.Contains(lower, "activex") || strings.Contains(lower, "/macros/") ||
			strings.HasSuffix(lower, ".exe") || strings.HasSuffix(lower, ".dll") || strings.HasSuffix(lower, ".js") || strings.HasSuffix(lower, ".vbs") {
			return reject("active_content", "That document contains macros or program code, which we cannot accept. Please save it without macros, or send a PDF.")
		}
		if f.UncompressedSize64 > maxZipTotal {
			return reject("too_complex", "That document is too large once opened.")
		}
		if f.CompressedSize64 > 0 && f.UncompressedSize64/f.CompressedSize64 > maxZipRatio && f.UncompressedSize64 > 1<<20 {
			return reject("too_complex", "That document is built in a way we cannot accept.")
		}
		total += f.UncompressedSize64
		if total > maxZipTotal {
			return reject("too_complex", "That document is too large once opened.")
		}
		if n == main {
			hasMain = true
		}
		// Read every entry in full, against a hard cap, so a file that lies about its own size or checksum is caught here.
		rc, err := f.Open()
		if err != nil {
			return bad
		}
		var buf bytes.Buffer
		w := io.Writer(io.Discard)
		if n == "[Content_Types].xml" {
			w = &buf
		}
		read, err := io.Copy(w, io.LimitReader(rc, int64(maxZipTotal)+1))
		rc.Close()
		if err != nil || uint64(read) != f.UncompressedSize64 {
			return bad
		}
		if n == "[Content_Types].xml" {
			contentTypes = buf.Bytes()
		}
	}
	if !hasMain || len(contentTypes) == 0 {
		return bad
	}
	if bytes.Contains(bytes.ToLower(contentTypes), []byte("macroenabled")) || bytes.Contains(bytes.ToLower(contentTypes), []byte("vbaproject")) {
		return reject("active_content", "That document is macro-enabled, which we cannot accept. Please save it without macros, or send a PDF.")
	}
	return nil
}

// ---------- names ----------

var reserved = map[string]bool{"con": true, "prn": true, "aux": true, "nul": true, "com1": true, "com2": true, "com3": true, "com4": true, "com5": true,
	"com6": true, "com7": true, "com8": true, "com9": true, "lpt1": true, "lpt2": true, "lpt3": true, "lpt4": true, "lpt5": true, "lpt6": true, "lpt7": true, "lpt8": true, "lpt9": true}

// SafeName turns whatever name came with the file into something safe to show and to offer for download: no path, no control or
// direction-changing characters, no characters that are special in file names, never hidden or reserved, and always ending in the
// extension of the file's real type (so "invoice.pdf.exe" becomes "invoice.pdf" and a PNG called "photo.pdf" becomes "photo.png").
func SafeName(name, ext string) string {
	name = name[strings.LastIndexAny(name, `/\`)+1:]
	var b strings.Builder
	for _, r := range name {
		switch {
		case r < 0x20 || r == 0x7f || unicode.Is(unicode.Cf, r) || unicode.Is(unicode.Zl, r) || unicode.Is(unicode.Zp, r) || unicode.Is(unicode.Co, r) || r == utf8.RuneError:
			continue
		case strings.ContainsRune(`<>:"/\|?*`, r):
			b.WriteRune('_')
		default:
			b.WriteRune(r)
		}
	}
	base := strings.Join(strings.Fields(b.String()), " ")
	if e := path.Ext(base); e != "" && len(e) <= 6 {
		base = strings.TrimSuffix(base, e)
	}
	base = strings.TrimSuffix(base, "."+ext) // "invoice.pdf.exe" must not become "invoice.pdf.pdf"
	base = strings.Trim(base, ". ")
	if r := []rune(base); len(r) > 80 {
		base = strings.TrimRight(string(r[:80]), ". ")
	}
	if base == "" {
		base = "file"
	}
	if reserved[strings.ToLower(base)] {
		base = "_" + base
	}
	return base + "." + ext
}

func humanSize(n int) string {
	if n >= 1<<20 {
		return fmt.Sprintf("%d MB", n>>20)
	}
	return fmt.Sprintf("%d KB", n>>10)
}

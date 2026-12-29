package upload

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/jpeg"
	"image/png"
)

// Pictures that staff publish on the website are public, and phone photos usually carry hidden data: where and when they were taken,
// the camera, sometimes a name. StripImageMetadata removes that and returns the picture's size. It never changes how the picture looks
// (apart from turning a photo that relies on an "orientation" note upright, so it does not appear sideways once the note is gone).

// ImageSize reports the width and height of a PNG or JPEG.
func ImageSize(kind string, data []byte) (w, h int, err error) {
	var cfg image.Config
	switch kind {
	case "png":
		cfg, err = png.DecodeConfig(bytes.NewReader(data))
	case "jpeg":
		cfg, err = jpeg.DecodeConfig(bytes.NewReader(data))
	default:
		return 0, 0, errors.New("not a picture")
	}
	return cfg.Width, cfg.Height, err
}

// StripImageMetadata returns the picture without text notes, timestamps, location, camera and editing-software data.
// Colour information that changes how the picture looks (colour profile, gamma, transparency) is kept.
func StripImageMetadata(kind string, data []byte) ([]byte, error) {
	switch kind {
	case "png":
		return stripPNG(data)
	case "jpeg":
		return stripJPEG(data)
	}
	return nil, errors.New("not a picture")
}

// ---- PNG: keep the chunks needed to draw the picture and its colours, drop every other optional chunk ----

var pngKeep = map[string]bool{
	"IHDR": true, "PLTE": true, "IDAT": true, "IEND": true, // required
	"tRNS": true, "gAMA": true, "cHRM": true, "sRGB": true, "iCCP": true, "sBIT": true, "pHYs": true, "bKGD": true, "cICP": true, "sPLT": false,
	"acTL": true, "fcTL": true, "fdAT": true, // animation, if any
}

func stripPNG(data []byte) ([]byte, error) {
	sig := []byte("\x89PNG\r\n\x1a\n")
	if !bytes.HasPrefix(data, sig) {
		return nil, errors.New("not a PNG")
	}
	out := append([]byte{}, sig...)
	b := data[len(sig):]
	sawEnd := false
	for len(b) > 0 {
		if len(b) < 12 {
			return nil, errors.New("damaged PNG")
		}
		n := int(binary.BigEndian.Uint32(b[:4]))
		if n < 0 || n > len(b)-12 {
			return nil, errors.New("damaged PNG")
		}
		chunk := b[:12+n]
		typ := string(chunk[4:8])
		if crc32.ChecksumIEEE(chunk[4:8+n]) != binary.BigEndian.Uint32(chunk[8+n:]) {
			return nil, errors.New("damaged PNG")
		}
		if pngKeep[typ] {
			out = append(out, chunk...)
		}
		b = b[12+n:]
		if typ == "IEND" {
			sawEnd = true
			break // anything after the end of the picture is dropped
		}
	}
	if !sawEnd {
		return nil, errors.New("damaged PNG")
	}
	return out, nil
}

// ---- JPEG ----

func stripJPEG(data []byte) ([]byte, error) {
	if len(data) < 4 || data[0] != 0xFF || data[1] != 0xD8 {
		return nil, errors.New("not a JPEG")
	}
	orientation := 1
	out := []byte{0xFF, 0xD8}
	i := 2
	for i < len(data) {
		if data[i] != 0xFF {
			return nil, errors.New("damaged JPEG")
		}
		for i < len(data) && data[i] == 0xFF { // padding
			i++
		}
		if i >= len(data) {
			return nil, errors.New("damaged JPEG")
		}
		m := data[i]
		i++
		if m == 0xD9 { // end of picture
			out = append(out, 0xFF, 0xD9)
			return finishJPEG(out, orientation)
		}
		if m == 0x01 || (m >= 0xD0 && m <= 0xD8) { // markers with no length
			out = append(out, 0xFF, m)
			continue
		}
		if i+2 > len(data) {
			return nil, errors.New("damaged JPEG")
		}
		n := int(binary.BigEndian.Uint16(data[i : i+2]))
		if n < 2 || i+n > len(data) {
			return nil, errors.New("damaged JPEG")
		}
		seg := data[i : i+n]
		if m == 0xDA { // start of scan: the picture data follows, copy the rest as it is
			out = append(out, 0xFF, m)
			out = append(out, data[i:]...)
			return finishJPEG(out, orientation)
		}
		switch {
		case m == 0xE1: // EXIF and XMP: read the orientation, then drop the segment
			if o := exifOrientation(seg[2:]); o != 0 {
				orientation = o
			}
		case m == 0xED, m == 0xFE, m >= 0xE3 && m <= 0xEC: // Photoshop/IPTC, comments, other application data
		default: // APP0 (JFIF), APP2 (colour profile), APP14 (Adobe colour), and every segment that draws the picture
			out = append(out, 0xFF, m)
			out = append(out, seg...)
		}
		i += n
	}
	return nil, errors.New("damaged JPEG")
}

func finishJPEG(out []byte, orientation int) ([]byte, error) {
	if orientation <= 1 || orientation > 8 {
		return out, nil
	}
	// The photo relied on a note saying "turn me". The note is gone, so turn the pixels instead.
	img, err := jpeg.Decode(bytes.NewReader(out))
	if err != nil {
		return nil, errors.New("damaged JPEG")
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, orient(img, orientation), &jpeg.Options{Quality: 92}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// exifOrientation reads the orientation (1 to 8) from an EXIF block, or 0 if there is none.
func exifOrientation(seg []byte) int {
	if !bytes.HasPrefix(seg, []byte("Exif\x00\x00")) {
		return 0
	}
	t := seg[6:]
	if len(t) < 8 {
		return 0
	}
	var bo binary.ByteOrder
	switch string(t[:2]) {
	case "II":
		bo = binary.LittleEndian
	case "MM":
		bo = binary.BigEndian
	default:
		return 0
	}
	off := int(bo.Uint32(t[4:8]))
	if off < 8 || off+2 > len(t) {
		return 0
	}
	n := int(bo.Uint16(t[off : off+2]))
	for k := 0; k < n; k++ {
		e := off + 2 + 12*k
		if e+12 > len(t) {
			return 0
		}
		if bo.Uint16(t[e:e+2]) == 0x0112 {
			if v := int(bo.Uint16(t[e+8 : e+10])); v >= 1 && v <= 8 {
				return v
			}
			return 0
		}
	}
	return 0
}

// orient applies an EXIF orientation (2 to 8) to an image.
func orient(src image.Image, o int) image.Image {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	swap := o >= 5
	dw, dh := w, h
	if swap {
		dw, dh = h, w
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var nx, ny int
			switch o {
			case 2:
				nx, ny = w-1-x, y
			case 3:
				nx, ny = w-1-x, h-1-y
			case 4:
				nx, ny = x, h-1-y
			case 5:
				nx, ny = y, x
			case 6:
				nx, ny = h-1-y, x
			case 7:
				nx, ny = h-1-y, w-1-x
			case 8:
				nx, ny = y, w-1-x
			default:
				nx, ny = x, y
			}
			dst.Set(nx, ny, src.At(b.Min.X+x, b.Min.Y+y))
		}
	}
	return dst
}

package upload

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math/rand"
	"testing"
)

func gradient(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{uint8(40 + x*7%200), uint8(60 + y*5%180), uint8(90 + (x+y)*3%150), 255})
		}
	}
	return img
}

func jpegBytes(t testing.TB, img image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func pngBytes(t testing.TB, img image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func segment(marker byte, payload []byte) []byte {
	out := []byte{0xFF, marker, 0, 0}
	binary.BigEndian.PutUint16(out[2:], uint16(len(payload)+2))
	return append(out, payload...)
}

// exif builds an EXIF block with an orientation and some data that must not survive (a place name standing in for GPS).
func exif(orientation uint16, bigEndian bool) []byte {
	var bo binary.ByteOrder = binary.LittleEndian
	head := "II"
	if bigEndian {
		bo, head = binary.BigEndian, "MM"
	}
	tiff := []byte(head + "\x00\x00\x00\x00\x00\x00")
	bo.PutUint16(tiff[2:], 42)
	bo.PutUint32(tiff[4:], 8)
	ifd := make([]byte, 2+12+4)
	bo.PutUint16(ifd[0:], 1)
	bo.PutUint16(ifd[2:], 0x0112)
	bo.PutUint16(ifd[4:], 3)
	bo.PutUint32(ifd[6:], 1)
	bo.PutUint16(ifd[10:], orientation)
	tiff = append(tiff, ifd...)
	tiff = append(tiff, []byte("GPSLatitude=-4.0435 GPSLongitude=39.6682 Camera=PhoneX Owner=Amina")...)
	return append([]byte("Exif\x00\x00"), tiff...)
}

// withSegments inserts segments right after the start-of-image marker.
func withSegments(jpg []byte, segs ...[]byte) []byte {
	out := append([]byte{}, jpg[:2]...)
	for _, s := range segs {
		out = append(out, s...)
	}
	return append(out, jpg[2:]...)
}

var secrets = []string{"GPSLatitude", "Owner=Amina", "PhoneX", "secret-author", "secret comment", "Photoshop", "Exif"}

func assertClean(t *testing.T, b []byte) {
	t.Helper()
	for _, s := range secrets {
		if bytes.Contains(b, []byte(s)) {
			t.Errorf("hidden data %q survived", s)
		}
	}
}

func pixels(t *testing.T, kind string, b []byte) image.Image {
	t.Helper()
	var img image.Image
	var err error
	if kind == "png" {
		img, err = png.Decode(bytes.NewReader(b))
	} else {
		img, err = jpeg.Decode(bytes.NewReader(b))
	}
	if err != nil {
		t.Fatalf("result does not decode: %v", err)
	}
	return img
}

func sameImage(t *testing.T, a, b image.Image) {
	t.Helper()
	if a.Bounds() != b.Bounds() {
		t.Fatalf("size changed: %v to %v", a.Bounds(), b.Bounds())
	}
	for y := a.Bounds().Min.Y; y < a.Bounds().Max.Y; y++ {
		for x := a.Bounds().Min.X; x < a.Bounds().Max.X; x++ {
			ar, ag, ab, aa := a.At(x, y).RGBA()
			br, bg, bb, ba := b.At(x, y).RGBA()
			if ar != br || ag != bg || ab != bb || aa != ba {
				t.Fatalf("pixel (%d,%d) changed", x, y)
			}
		}
	}
}

func TestJPEGHiddenDataIsRemovedAndThePictureIsUntouched(t *testing.T) {
	plain := jpegBytes(t, gradient(40, 30))
	dirty := withSegments(plain,
		segment(0xE1, exif(1, false)),
		segment(0xE1, []byte("http://ns.adobe.com/xap/1.0/\x00<x:xmpmeta>secret-author</x:xmpmeta>")),
		segment(0xFE, []byte("secret comment")),
		segment(0xED, []byte("Photoshop 3.0\x00secret")),
	)
	if !bytes.Contains(dirty, []byte("GPSLatitude")) {
		t.Fatal("test file should carry hidden data")
	}
	out, err := StripImageMetadata("jpeg", dirty)
	if err != nil {
		t.Fatal(err)
	}
	assertClean(t, out)
	if len(out) >= len(dirty) {
		t.Error("result should be smaller")
	}
	sameImage(t, pixels(t, "jpeg", dirty), pixels(t, "jpeg", out)) // not recompressed: identical pixels
	if !bytes.Equal(out, plain) {
		t.Error("with orientation 1 the result should be exactly the clean original, byte for byte")
	}
}

func TestJPEGKeepsWhatChangesHowItLooks(t *testing.T) {
	plain := jpegBytes(t, gradient(20, 20))
	dirty := withSegments(plain, segment(0xE2, []byte("ICC_PROFILE\x00\x01\x01profile-bytes")), segment(0xEE, []byte("Adobe\x00\x64\x00\x00\x00\x00\x00")), segment(0xE1, exif(1, true)))
	out, err := StripImageMetadata("jpeg", dirty)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(out, []byte("ICC_PROFILE")) || !bytes.Contains(out, []byte("Adobe")) {
		t.Error("the colour profile and Adobe colour segment must be kept")
	}
	assertClean(t, out)
}

func TestAPhotoThatReliedOnARotationNoteIsTurnedUpright(t *testing.T) {
	// 4 wide, 2 tall, with a red top-left pixel, as a camera would store a photo it wants turned.
	src := image.NewRGBA(image.Rect(0, 0, 4, 2))
	for y := 0; y < 2; y++ {
		for x := 0; x < 4; x++ {
			src.Set(x, y, color.RGBA{0, 0, 255, 255})
		}
	}
	src.Set(0, 0, color.RGBA{255, 0, 0, 255})
	for o := 2; o <= 8; o++ {
		for _, be := range []bool{false, true} {
			out, err := StripImageMetadata("jpeg", withSegments(jpegBytes(t, src), segment(0xE1, exif(uint16(o), be))))
			if err != nil {
				t.Fatalf("orientation %d: %v", o, err)
			}
			assertClean(t, out)
			w, h, err := ImageSize("jpeg", out)
			if err != nil {
				t.Fatal(err)
			}
			wantW, wantH := 4, 2
			if o >= 5 {
				wantW, wantH = 2, 4
			}
			if w != wantW || h != wantH {
				t.Errorf("orientation %d: size %dx%d, want %dx%d", o, w, h, wantW, wantH)
			}
		}
	}
	// Orientation 6 means "turn 90 degrees clockwise": a red block in the top-left corner must end up in the top-right corner.
	big := image.NewRGBA(image.Rect(0, 0, 32, 16))
	for y := 0; y < 16; y++ {
		for x := 0; x < 32; x++ {
			if x < 8 && y < 8 {
				big.Set(x, y, color.RGBA{255, 0, 0, 255})
			} else {
				big.Set(x, y, color.RGBA{0, 0, 255, 255})
			}
		}
	}
	out, _ := StripImageMetadata("jpeg", withSegments(jpegBytes(t, big), segment(0xE1, exif(6, false))))
	img := pixels(t, "jpeg", out)
	if img.Bounds().Dx() != 16 || img.Bounds().Dy() != 32 {
		t.Fatalf("size after turning: %v", img.Bounds())
	}
	isRed := func(x, y int) bool { r, g, b, _ := img.At(x, y).RGBA(); return r>>8 > 180 && g>>8 < 90 && b>>8 < 90 }
	if !isRed(12, 4) || isRed(3, 4) || isRed(12, 20) {
		t.Error("the red block should be in the top-right corner after turning 90 degrees clockwise")
	}
}

func TestDamagedJPEGsAreRefusedNotGuessed(t *testing.T) {
	good := jpegBytes(t, gradient(16, 16))
	cases := map[string][]byte{
		"empty":             {},
		"no start marker":   []byte("not a jpeg at all"),
		"cut off":           good[:len(good)/2][:30],
		"segment too long":  append(append([]byte{0xFF, 0xD8}, 0xFF, 0xE1, 0xFF, 0xFF), []byte("short")...),
		"segment too short": {0xFF, 0xD8, 0xFF, 0xE1, 0x00, 0x01, 0xFF, 0xD9},
		"junk between":      {0xFF, 0xD8, 0x12, 0x34, 0xFF, 0xD9},
		"marker at the end": {0xFF, 0xD8, 0xFF},
	}
	for name, b := range cases {
		if _, err := StripImageMetadata("jpeg", b); err == nil {
			t.Errorf("%s: should be refused", name)
		}
	}
}

func chunk(typ string, data []byte) []byte {
	out := make([]byte, 8, 12+len(data))
	binary.BigEndian.PutUint32(out, uint32(len(data)))
	copy(out[4:], typ)
	out = append(out, data...)
	crc := crc32.ChecksumIEEE(out[4:])
	return binary.BigEndian.AppendUint32(out, crc)
}

// pngWith inserts chunks right after IHDR.
func pngWith(t *testing.T, base []byte, extra ...[]byte) []byte {
	ihdrEnd := 8 + 12 + 13
	out := append([]byte{}, base[:ihdrEnd]...)
	for _, c := range extra {
		out = append(out, c...)
	}
	return append(out, base[ihdrEnd:]...)
}

func TestPNGTextTimestampsAndExifAreRemovedColourDataIsKept(t *testing.T) {
	plain := pngBytes(t, gradient(24, 24))
	dirty := pngWith(t, plain,
		chunk("tEXt", []byte("Comment\x00secret comment")),
		chunk("iTXt", []byte("XML:com.adobe.xmp\x00\x00\x00\x00\x00secret-author")),
		chunk("zTXt", []byte("Software\x00\x00secret")),
		chunk("tIME", []byte{0x07, 0xea, 1, 2, 3, 4, 5}),
		chunk("eXIf", []byte("MM\x00*Owner=Amina GPSLatitude Exif PhoneX")),
		chunk("gAMA", []byte{0, 1, 0x86, 0xa0}),
		chunk("pHYs", []byte{0, 0, 0x0e, 0xc4, 0, 0, 0x0e, 0xc4, 1}),
	)
	dirty = append(dirty, []byte("TRAILING-SECRET-AFTER-END")...)
	out, err := StripImageMetadata("png", dirty)
	if err != nil {
		t.Fatal(err)
	}
	assertClean(t, out)
	for _, gone := range []string{"tEXt", "iTXt", "zTXt", "tIME", "eXIf", "TRAILING-SECRET"} {
		if bytes.Contains(out, []byte(gone)) {
			t.Errorf("%s should be gone", gone)
		}
	}
	for _, kept := range []string{"gAMA", "pHYs", "IHDR", "IDAT", "IEND"} {
		if !bytes.Contains(out, []byte(kept)) {
			t.Errorf("%s should be kept", kept)
		}
	}
	sameImage(t, pixels(t, "png", dirty), pixels(t, "png", out))
	if !bytes.Equal(mustStrip(t, "png", out), out) {
		t.Error("stripping twice should change nothing")
	}
}

func mustStrip(t *testing.T, kind string, b []byte) []byte {
	t.Helper()
	out, err := StripImageMetadata(kind, b)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestPNGKeepsTransparency(t *testing.T) {
	// A palette picture with a see-through colour stores its transparency in a tRNS chunk: dropping it would turn clear areas solid.
	pal := color.Palette{color.NRGBA{0, 0, 0, 0}, color.NRGBA{200, 10, 10, 255}, color.NRGBA{10, 10, 200, 128}}
	img := image.NewPaletted(image.Rect(0, 0, 8, 8), pal)
	img.SetColorIndex(3, 3, 1)
	img.SetColorIndex(4, 4, 2)
	plain := pngBytes(t, img)
	if !bytes.Contains(plain, []byte("tRNS")) {
		t.Fatal("the test picture should have a tRNS chunk")
	}
	out := mustStrip(t, "png", pngWith(t, plain, chunk("tEXt", []byte("a\x00b"))))
	if !bytes.Contains(out, []byte("tRNS")) {
		t.Error("the transparency chunk must be kept")
	}
	sameImage(t, pixels(t, "png", plain), pixels(t, "png", out))
	_, _, _, a := pixels(t, "png", out).At(0, 0).RGBA()
	if a != 0 {
		t.Error("the clear corner must stay clear")
	}
}

func TestDamagedPNGsAreRefused(t *testing.T) {
	good := pngBytes(t, gradient(16, 16))
	bad := append([]byte{}, good...)
	bad[8+8+3] ^= 0xFF // flip a bit inside IHDR: the checksum no longer matches
	noEnd := good[:len(good)-12]
	lying := append(append([]byte{}, good[:8]...), []byte{0x7f, 0xff, 0xff, 0xff, 'I', 'H', 'D', 'R'}...)
	for name, b := range map[string][]byte{"wrong checksum": bad, "no end chunk": noEnd, "absurd length": lying, "not a png": []byte("GIF89a"), "empty": {}, "cut mid chunk": good[:40]} {
		if _, err := StripImageMetadata("png", b); err == nil {
			t.Errorf("%s: should be refused", name)
		}
	}
}

func TestImageSizeAndKinds(t *testing.T) {
	if w, h, err := ImageSize("png", pngBytes(t, gradient(31, 17))); err != nil || w != 31 || h != 17 {
		t.Errorf("png size: %d %d %v", w, h, err)
	}
	if w, h, err := ImageSize("jpeg", jpegBytes(t, gradient(13, 29))); err != nil || w != 13 || h != 29 {
		t.Errorf("jpeg size: %d %d %v", w, h, err)
	}
	if _, _, err := ImageSize("pdf", []byte("%PDF")); err == nil {
		t.Error("only pictures have a size")
	}
	if _, err := StripImageMetadata("pdf", []byte("%PDF")); err == nil {
		t.Error("only pictures can be stripped")
	}
	if _, _, err := ImageSize("png", []byte("junk")); err == nil {
		t.Error("junk has no size")
	}
}

// Whatever bytes arrive, stripping must refuse or succeed, never crash and never loop forever.
func TestStrippingNeverCrashesOnDamagedInput(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	seeds := map[string][]byte{
		"jpeg": withSegments(jpegBytes(t, gradient(24, 18)), segment(0xE1, exif(6, false)), segment(0xFE, []byte("c"))),
		"png":  pngWith(t, pngBytes(t, gradient(24, 18)), chunk("tEXt", []byte("a\x00b"))),
	}
	for kind, seed := range seeds {
		for i := 0; i < 3000; i++ {
			b := append([]byte{}, seed...)
			for j := 0; j < 1+rng.Intn(6); j++ {
				switch rng.Intn(3) {
				case 0:
					b[rng.Intn(len(b))] = byte(rng.Intn(256))
				case 1:
					b = b[:rng.Intn(len(b))+1]
				default:
					p := rng.Intn(len(b))
					b = append(b[:p], append([]byte{byte(rng.Intn(256))}, b[p:]...)...)
				}
			}
			func() {
				defer func() {
					if r := recover(); r != nil {
						t.Fatalf("%s mutation %d crashed: %v", kind, i, r)
					}
				}()
				_, _ = StripImageMetadata(kind, b)
			}()
		}
	}
}

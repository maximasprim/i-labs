package media

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	_ "github.com/lib/pq"
	"github.com/primus-solutions/api/internal/attachment"
	"github.com/primus-solutions/api/internal/storage"
)

// These tests need a real PostgreSQL with the migrations applied (TEST_DATABASE_URL).

type countingStore struct {
	storage.Store
	gets       atomic.Int32
	failPut    bool
	failDelete bool
}

func (c *countingStore) Get(ctx context.Context, k string) (io.ReadCloser, error) {
	c.gets.Add(1)
	return c.Store.Get(ctx, k)
}
func (c *countingStore) Put(ctx context.Context, k string, d []byte, ct string) error {
	if c.failPut {
		return errors.New("disk full")
	}
	return c.Store.Put(ctx, k, d, ct)
}
func (c *countingStore) Delete(ctx context.Context, k string) error {
	if c.failDelete {
		return errors.New("storage down")
	}
	return c.Store.Delete(ctx, k)
}

type env struct {
	t   *testing.T
	db  *sql.DB
	mem *storage.Memory
	st  *countingStore
	svc *Service
}

func setup(t *testing.T) *env {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	db, err := sql.Open("postgres", url)
	if err != nil {
		t.Fatal(err)
	}
	started := time.Now().Add(-time.Second)
	clean := func() {
		db.Exec(`delete from articles where slug like 'zz-%'`)
		db.Exec(`delete from projects where slug like 'zz-%'`)
		db.Exec(`delete from products where slug like 'zz-%'`)
		db.Exec(`delete from authors where slug like 'zz-%'`)
		db.Exec(`delete from media where display_name like 'zz-%'`)
		db.Exec(`delete from inquiry_attachments where display_name like 'zz-%'`)
		db.Exec(`delete from storage_orphans where queued_at >= $1`, started)
	}
	clean()
	t.Cleanup(func() { clean(); db.Close() })
	mem := storage.NewMemory()
	st := &countingStore{Store: mem}
	return &env{t: t, db: db, mem: mem, st: st, svc: &Service{DB: db, Store: st, MaxBytes: 1 << 20, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}}
}

func gradient(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{uint8(30 + x*5%200), uint8(50 + y*7%180), uint8(80 + (x+y)*3%150), 255})
		}
	}
	return img
}

// jpegWithGPS is a photo carrying the kind of hidden data a phone adds.
func jpegWithGPS(t testing.TB, w, h int) []byte {
	var b bytes.Buffer
	if err := jpeg.Encode(&b, gradient(w, h), &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	raw := b.Bytes()
	tiff := []byte("II\x2a\x00\x08\x00\x00\x00\x01\x00\x12\x01\x03\x00\x01\x00\x00\x00\x01\x00\x00\x00\x00\x00\x00\x00GPSLatitude=-4.0435 Owner=Amina")
	payload := append([]byte("Exif\x00\x00"), tiff...)
	seg := []byte{0xFF, 0xE1, 0, 0}
	binary.BigEndian.PutUint16(seg[2:], uint16(len(payload)+2))
	seg = append(seg, payload...)
	return append(append(append([]byte{}, raw[:2]...), seg...), raw[2:]...)
}

// noisePNG does not compress, so it is reliably larger than a small size limit.
func noisePNG(t testing.TB, w, h int) []byte {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	rng := uint32(12345)
	for i := range img.Pix {
		rng = rng*1664525 + 1013904223
		img.Pix[i] = byte(rng >> 24)
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func pngBytes(t testing.TB, w, h int) []byte {
	var b bytes.Buffer
	if err := png.Encode(&b, gradient(w, h)); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func (e *env) create(name, alt string, data []byte) *Item {
	e.t.Helper()
	it, err := e.svc.Create(context.Background(), name, alt, data, "")
	if err != nil {
		e.t.Fatalf("create %s: %v", name, err)
	}
	return it
}

func (e *env) key(id string) (k string) {
	e.db.QueryRow(`select storage_path from media where id = $1`, id).Scan(&k)
	return
}

func (e *env) stored(id string) []byte {
	e.t.Helper()
	r, err := e.mem.Get(context.Background(), e.key(id))
	if err != nil {
		e.t.Fatal(err)
	}
	defer r.Close()
	b, _ := io.ReadAll(r)
	return b
}

func (e *env) count(q string, args ...any) (n int) {
	e.db.QueryRow(q, args...).Scan(&n)
	return
}

func TestAddingAPictureStoresACleanCopyAndRecordsIt(t *testing.T) {
	e := setup(t)
	dirty := jpegWithGPS(t, 64, 48)
	it := e.create("zz-Team Photo.JPG", "The PriMus team at the Nairobi office", dirty)
	if it.Kind != "jpeg" || it.Width != 64 || it.Height != 48 || it.Alt != "The PriMus team at the Nairobi office" || it.URL != "/media/"+it.ID || !strings.HasSuffix(it.Name, ".jpg") {
		t.Fatalf("item: %+v", it)
	}
	got := e.stored(it.ID)
	for _, secret := range []string{"GPSLatitude", "Owner=Amina", "Exif"} {
		if bytes.Contains(got, []byte(secret)) {
			t.Errorf("%q was published with the picture", secret)
		}
	}
	if len(got) >= len(dirty) {
		t.Error("the stored copy should be smaller than the photo as it arrived")
	}
	var sha, ctype, path string
	var size int
	e.db.QueryRow(`select sha256, mime_type, storage_path, size_bytes from media where id = $1`, it.ID).Scan(&sha, &ctype, &path, &size)
	if ctype != "image/jpeg" || size != len(got) || !storage.ValidKey(path) || !strings.HasSuffix(path, ".jpg") || strings.Contains(path, "team") {
		t.Errorf("row: %s %d %s", ctype, size, path)
	}
	if sum := attachmentSHA(got); sum != sha {
		t.Errorf("the recorded fingerprint must describe what is stored, not the original upload")
	}
	if p := e.create("zz-logo.png", "PriMus logo", pngBytes(t, 20, 10)); p.Kind != "png" || p.Width != 20 || p.Height != 10 || !strings.HasSuffix(e.key(p.ID), ".png") {
		t.Errorf("png: %+v", p)
	}
}

func attachmentSHA(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func TestOnlyPicturesAreAcceptedAndBadOnesLeaveNothingBehind(t *testing.T) {
	e := setup(t)
	pdf := []byte("%PDF-1.4\n1 0 obj\n<< /Type /Catalog >>\nendobj\ntrailer\n<< /Root 1 0 R >>\n%%EOF\n")
	if _, err := e.svc.Create(context.Background(), "zz-doc.pdf", "A document", pdf, ""); !errors.Is(err, ErrNotImage) {
		t.Errorf("a PDF is a valid file but not a picture: %v", err)
	}
	for name, data := range map[string][]byte{
		"a program called .jpg":           []byte("MZ\x90\x00 this is a program"),
		"an empty file":                   {},
		"a damaged jpeg":                  jpegWithGPS(t, 8, 8)[:40],
		"text pretending to be a picture": []byte("<svg onload=alert(1)></svg>"),
	} {
		if _, err := e.svc.Create(context.Background(), "zz-x.jpg", "Some picture", data, ""); err == nil {
			t.Errorf("%s must be refused", name)
		}
	}
	e.svc.MaxBytes = 2048
	if _, err := e.svc.Create(context.Background(), "zz-big.png", "Too big", noisePNG(t, 100, 100), ""); err == nil {
		t.Error("a picture over the size limit must be refused")
	}
	if e.count(`select count(*) from media where display_name like 'zz-%'`) != 0 || e.mem.Count() != 0 {
		t.Error("refused pictures must leave no record and no file")
	}
}

func TestAFailedStoreLeavesNoRecord(t *testing.T) {
	e := setup(t)
	e.st.failPut = true
	if _, err := e.svc.Create(context.Background(), "zz-a.png", "A picture", pngBytes(t, 8, 8), ""); err == nil {
		t.Fatal("should fail")
	}
	if e.count(`select count(*) from media where display_name like 'zz-%'`) != 0 {
		t.Error("a picture whose file could not be stored must not be recorded")
	}
}

func serve(e *env, id string, hdr ...string) *httptest.ResponseRecorder {
	r := chi.NewRouter()
	r.Get("/api/v1/media/{id}", Handler{Svc: e.svc}.Serve)
	r.Head("/api/v1/media/{id}", Handler{Svc: e.svc}.Serve)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/media/"+id, nil)
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	rr := httptest.NewRecorder()
	r.ServeHTTP(rr, req)
	return rr
}

func TestThePublicGetsThePictureWithSafeAndCacheableHeaders(t *testing.T) {
	e := setup(t)
	it := e.create("zz-a.jpg", "A photo", jpegWithGPS(t, 32, 32))
	rr := serve(e, it.ID)
	h := rr.Header()
	if rr.Code != 200 || !bytes.Equal(rr.Body.Bytes(), e.stored(it.ID)) {
		t.Fatalf("serve: %d, %d bytes", rr.Code, rr.Body.Len())
	}
	if h.Get("Content-Type") != "image/jpeg" || h.Get("X-Content-Type-Options") != "nosniff" || !strings.Contains(h.Get("Content-Security-Policy"), "sandbox") ||
		!strings.Contains(h.Get("Cache-Control"), "immutable") || !strings.Contains(h.Get("Cache-Control"), "public") || h.Get("ETag") == "" {
		t.Errorf("headers: %v", h)
	}
	if h.Get("Content-Length") == "" || strings.Contains(rr.Body.String(), "GPSLatitude") {
		t.Errorf("length or content wrong")
	}
	// A repeat visit with the same ETag costs no storage read.
	before := e.st.gets.Load()
	rr = serve(e, it.ID, "If-None-Match", h.Get("ETag"))
	if rr.Code != http.StatusNotModified || rr.Body.Len() != 0 || e.st.gets.Load() != before {
		t.Errorf("a matching ETag must give 304 without reading storage: %d, reads %d->%d", rr.Code, before, e.st.gets.Load())
	}
	if rr = serve(e, it.ID, "If-None-Match", `"something-else"`); rr.Code != 200 {
		t.Errorf("a different ETag must get the picture: %d", rr.Code)
	}
}

func TestOnlyRealPicturesCanBeReachedByAddress(t *testing.T) {
	e := setup(t)
	it := e.create("zz-a.png", "A picture", pngBytes(t, 8, 8))
	for _, bad := range []string{"not-an-id", "..%2f..%2fetc%2fpasswd", strings.ToUpper(it.ID), it.ID + "x", "00000000-0000-4000-8000-000000000000", e.key(it.ID)} {
		if rr := serve(e, bad); rr.Code != 404 {
			t.Errorf("%q: want 404, got %d", bad, rr.Code)
		}
	}
	// A visitor's attachment lives in the same storage but is never reachable from here, even if its id is known.
	var attID, attKey string
	attKey = attachment.NewKey("pdf")
	e.mem.Put(context.Background(), attKey, []byte("%PDF-1.4 secret"), "application/pdf")
	e.db.QueryRow(`insert into inquiry_attachments (storage_key, display_name, kind, content_type, size_bytes, sha256, expires_at)
		values ($1,'zz-secret.pdf','pdf','application/pdf',15,repeat('a',64), now() + interval '1 hour') returning id`, attKey).Scan(&attID)
	if rr := serve(e, attID); rr.Code != 404 || strings.Contains(rr.Body.String(), "secret") {
		t.Errorf("an attachment must not be served as a picture: %d", rr.Code)
	}
	// With storage off, nothing is served at all.
	rr := httptest.NewRecorder()
	r := chi.NewRouter()
	r.Get("/api/v1/media/{id}", Handler{}.Serve)
	r.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/api/v1/media/"+it.ID, nil))
	if rr.Code != 404 {
		t.Errorf("storage off: %d", rr.Code)
	}
}

func TestAMissingFileIsNotFoundAndIsNotCached(t *testing.T) {
	e := setup(t)
	it := e.create("zz-a.png", "A picture", pngBytes(t, 8, 8))
	e.mem.Delete(context.Background(), e.key(it.ID))
	rr := serve(e, it.ID)
	if rr.Code != 404 || rr.Header().Get("ETag") != "" || !strings.Contains(rr.Header().Get("Cache-Control"), "no-store") {
		t.Errorf("a record with no file must be a 404 that browsers do not remember: %d %v", rr.Code, rr.Header())
	}
}

func TestListingSearchesAndPages(t *testing.T) {
	e := setup(t)
	a := e.create("zz-alpha.png", "Nairobi skyline at dusk", pngBytes(t, 8, 8))
	time.Sleep(5 * time.Millisecond)
	b := e.create("zz-beta.png", "100% organic_farm field", pngBytes(t, 8, 8))
	time.Sleep(5 * time.Millisecond)
	c := e.create("zz-gamma.png", "Team lunch", pngBytes(t, 8, 8))
	items, total, err := e.svc.List(context.Background(), "zz-", 2, 0)
	if err != nil || total != 3 || len(items) != 2 || items[0].ID != c.ID || items[1].ID != b.ID {
		t.Fatalf("newest first, paged: %v %d %+v", err, total, items)
	}
	if items, _, _ = e.svc.List(context.Background(), "zz-", 2, 2); len(items) != 1 || items[0].ID != a.ID {
		t.Errorf("second page: %+v", items)
	}
	for q, want := range map[string]string{"skyline": a.ID, "ZZ-GAMMA": c.ID, "100%": b.ID, "organic_farm": b.ID} {
		if items, _, _ = e.svc.List(context.Background(), q, 10, 0); len(items) != 1 || items[0].ID != want {
			t.Errorf("search %q: %+v", q, items)
		}
	}
	// % and _ are searched for literally, not as wildcards.
	if items, _, _ = e.svc.List(context.Background(), "%", 10, 0); len(items) != 1 {
		t.Errorf("a lone %% must match only text that contains it: %d", len(items))
	}
	if items, _, _ = e.svc.List(context.Background(), "organic_farm", 10, 0); len(items) != 1 {
		t.Errorf("_ must be literal")
	}
	if items, _, _ = e.svc.List(context.Background(), "organicXfarm", 10, 0); len(items) != 0 {
		t.Errorf("_ must not act as a wildcard")
	}
}

func TestEveryPlaceAPictureAppearsIsFound(t *testing.T) {
	e := setup(t)
	it := e.create("zz-a.png", "A picture", pngBytes(t, 8, 8))
	other := e.create("zz-b.png", "Another", pngBytes(t, 8, 8))
	if u, err := UsedBy(context.Background(), e.db, it.ID); err != nil || len(u) != 0 {
		t.Fatalf("unused: %v %v", u, err)
	}
	ref := "/media/" + it.ID
	mustExec(t, e.db, `insert into articles (slug, title, body_md, status) values ('zz-art','The Article', 'Text ![alt]('||$1||') more','published')`, ref)
	mustExec(t, e.db, `insert into projects (slug, name, designation, images, status) values ('zz-proj','The Project','client', jsonb_build_array(jsonb_build_object('url',$1::text,'alt','x')),'published')`, ref)
	mustExec(t, e.db, `insert into projects (slug, name, designation, cover_media_id, status) values ('zz-proj2','Cover Project','client', $1::uuid,'published')`, it.ID)
	mustExec(t, e.db, `insert into products (slug, name, category, images, status) values ('zz-prod','The Product','c', jsonb_build_array(jsonb_build_object('url',$1::text,'alt','x')),'published')`, ref)
	mustExec(t, e.db, `insert into products (slug, name, category, logo_url, status) values ('zz-prod2','Logo Product','c', $1,'published')`, ref)
	mustExec(t, e.db, `insert into authors (slug, name, avatar_url) values ('zz-auth','The Author', $1)`, ref)
	u, err := UsedBy(context.Background(), e.db, it.ID)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, x := range u {
		got[x.Kind+":"+x.Title] = true
	}
	for _, want := range []string{"article:The Article", "project:The Project", "project:Cover Project", "product:The Product", "product:Logo Product", "author:The Author"} {
		if !got[want] {
			t.Errorf("missing use %q in %v", want, u)
		}
	}
	if u, _ := UsedBy(context.Background(), e.db, other.ID); len(u) != 0 {
		t.Errorf("a different picture must not be reported as used: %v", u)
	}
}

func mustExec(t *testing.T, db *sql.DB, q string, args ...any) {
	t.Helper()
	if _, err := db.Exec(q, args...); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
}

func TestDeletingAPictureQueuesItsFileForRemoval(t *testing.T) {
	e := setup(t)
	it := e.create("zz-a.png", "A picture", pngBytes(t, 8, 8))
	key := e.key(it.ID)
	mustExec(t, e.db, `delete from media where id = $1`, it.ID)
	if e.count(`select count(*) from storage_orphans where storage_key = $1`, key) != 1 || !e.mem.Has(key) {
		t.Fatal("the file must be queued, not forgotten and not yet removed")
	}
	att := &attachment.Service{DB: e.db, Store: e.st, Log: e.svc.Log}
	e.st.failDelete = true
	if n, _ := att.DrainOrphans(context.Background()); n != 0 || !e.mem.Has(key) {
		t.Error("with storage down the file must stay queued")
	}
	e.st.failDelete = false
	if n, err := att.DrainOrphans(context.Background()); err != nil || n < 1 || e.mem.Has(key) {
		t.Errorf("once storage works the file must go: %d %v", n, err)
	}
}

func TestTheDatabaseRefusesBadPictureRows(t *testing.T) {
	e := setup(t)
	ins := func(path, kind, mime string, size int, alt any, name any, sha string, w int) error {
		_, err := e.db.Exec(`insert into media (storage_path, display_name, alt_text, kind, mime_type, size_bytes, sha256, width, height)
			values ($1,$2,$3,$4,$5,$6,$7,$8,$8)`, path, name, alt, kind, mime, size, sha, w)
		return err
	}
	good := attachment.NewKey("png")
	sha := strings.Repeat("a", 64)
	for name, err := range map[string]error{
		"no alt text":        ins(good, "png", "image/png", 10, nil, "zz-a.png", sha, 5),
		"alt too short":      ins(good, "png", "image/png", 10, "ab", "zz-a.png", sha, 5),
		"alt too long":       ins(good, "png", "image/png", 10, strings.Repeat("x", 201), "zz-a.png", sha, 5),
		"a pdf as a picture": ins(good, "pdf", "application/pdf", 10, "Alt text", "zz-a.png", sha, 5),
		"svg mime":           ins(good, "png", "image/svg+xml", 10, "Alt text", "zz-a.png", sha, 5),
		"empty file":         ins(good, "png", "image/png", 0, "Alt text", "zz-a.png", sha, 5),
		"huge file":          ins(good, "png", "image/png", 17<<20, "Alt text", "zz-a.png", sha, 5),
		"a path as the key":  ins("../../etc/passwd", "png", "image/png", 10, "Alt text", "zz-a.png", sha, 5),
		"a bad fingerprint":  ins(good, "png", "image/png", 10, "Alt text", "zz-a.png", "xyz", 5),
		"zero width":         ins(good, "png", "image/png", 10, "Alt text", "zz-a.png", sha, 0),
		"no name":            ins(good, "png", "image/png", 10, "Alt text", nil, sha, 5),
	} {
		if err == nil {
			t.Errorf("%s: the database must refuse it", name)
		}
	}
	if err := ins(good, "png", "image/png", 10, "Alt text", "zz-a.png", sha, 5); err != nil {
		t.Errorf("a valid row must be accepted: %v", err)
	}
}

package admin

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/primus-solutions/api/internal/attachment"
	"github.com/primus-solutions/api/internal/auth"
	"github.com/primus-solutions/api/internal/consult"
	"github.com/primus-solutions/api/internal/media"
)

func photoWithGPS(t *testing.T) []byte {
	img := image.NewRGBA(image.Rect(0, 0, 40, 30))
	for y := 0; y < 30; y++ {
		for x := 0; x < 40; x++ {
			img.Set(x, y, color.RGBA{uint8(x * 6), uint8(y * 8), 120, 255})
		}
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	raw := b.Bytes()
	payload := append([]byte("Exif\x00\x00"), []byte("II\x2a\x00\x08\x00\x00\x00\x00\x00\x00\x00\x00\x00GPSLatitude=-4.0435 Owner=Amina")...)
	seg := []byte{0xFF, 0xE1, 0, 0}
	binary.BigEndian.PutUint16(seg[2:], uint16(len(payload)+2))
	seg = append(seg, payload...)
	return append(append(append([]byte{}, raw[:2]...), seg...), raw[2:]...)
}

func smallPNG(t *testing.T) []byte {
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 6, 6))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

type formPart struct {
	field, filename string
	data            []byte
}

// upload sends a multipart request as a signed-in person.
func (e *env) upload(who string, parts ...formPart) (int, map[string]any, []byte) {
	e.t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for _, p := range parts {
		if p.filename == "" {
			_ = w.WriteField(p.field, string(p.data))
			continue
		}
		fw, _ := w.CreateFormFile(p.field, p.filename)
		_, _ = fw.Write(p.data)
	}
	_ = w.Close()
	req := httptest.NewRequest(http.MethodPost, "/admin/media", &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	if tk := e.tokens[who]; tk != "" {
		req.Header.Set("Authorization", "Bearer "+tk)
	}
	rr := httptest.NewRecorder()
	e.h.ServeHTTP(rr, req)
	var out map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &out)
	return rr.Code, out, rr.Body.Bytes()
}

func (e *env) addPicture(who, name, alt string, data []byte) string {
	e.t.Helper()
	code, out, raw := e.upload(who, formPart{"alt", "", []byte(alt)}, formPart{"file", name, data})
	if code != http.StatusCreated {
		e.t.Fatalf("add picture: %d %s", code, raw)
	}
	return data0(out)["id"].(string)
}

func data0(m map[string]any) map[string]any { d, _ := m["data"].(map[string]any); return d }

func (e *env) mediaAudit(action string) int {
	return e.count(`select count(*) from audit_logs where action = $1 and entity = 'media'`, action)
}

func TestWhoMayManagePictures(t *testing.T) {
	e := setup(t)
	pic := e.addPicture("editor", "zz-seed.png", "A seed picture", smallPNG(t))
	for who, want := range map[string]int{"": 401, "client": 403, "inactive": 403, "salesa": 403, "editor": 200, "admin": 200, "owner": 200} {
		if got, _, _ := e.do("GET", "/media", who, nil); got != want {
			t.Errorf("list as %q: want %d got %d", who, want, got)
		}
		if got, _, _ := e.upload(who, formPart{"alt", "", []byte("A description")}, formPart{"file", "zz-" + who + ".png", smallPNG(t)}); got != map[int]int{200: 201, 401: 401, 403: 403}[want] {
			t.Errorf("add as %q: want %d got %d", who, map[int]int{200: 201, 401: 401, 403: 403}[want], got)
		}
		if got, _, _ := e.do("PATCH", "/media/"+pic, who, map[string]string{"alt": "A new description"}); got != want {
			t.Errorf("describe as %q: want %d got %d", who, want, got)
		}
	}
	for _, who := range []string{"", "client", "inactive", "salesa"} {
		if got, _, _ := e.do("POST", "/media/"+pic+"/erase", who, map[string]any{}); got != map[string]int{"": 401, "client": 403, "inactive": 403, "salesa": 403}[who] {
			t.Errorf("erase as %q: got %d", who, got)
		}
	}
	if e.count(`select count(*) from media where id = $1`, pic) != 1 {
		t.Fatal("refused erase attempts must leave the picture")
	}
	for _, who := range []string{"editor", "admin", "owner"} {
		id := e.addPicture(who, "zz-"+who+"-erase.png", "To be erased", smallPNG(t))
		if got, _, _ := e.do("POST", "/media/"+id+"/erase", who, map[string]any{}); got != 200 {
			t.Errorf("erase as %s: %d", who, got)
		}
	}
}

func TestAddingAPictureAsStaff(t *testing.T) {
	e := setup(t)
	code, out, raw := e.upload("editor", formPart{"alt", "", []byte("  The team at the Nairobi office  ")}, formPart{"file", "zz-Team.JPG", photoWithGPS(t)})
	if code != 201 {
		t.Fatalf("add: %d %s", code, raw)
	}
	d := data0(out)
	id, _ := d["id"].(string)
	if d["kind"] != "jpeg" || d["alt"] != "The team at the Nairobi office" || d["url"] != "/media/"+id || d["width"] != float64(40) || d["height"] != float64(30) || d["uploadedBy"] == "" {
		t.Fatalf("item: %v", d)
	}
	for _, leak := range []string{"storage", "sha256", "mime", "path"} {
		if bytes.Contains(raw, []byte(leak)) {
			t.Errorf("the reply must not expose %q", leak)
		}
	}
	var key string
	e.db.QueryRow(`select storage_path from media where id = $1`, id).Scan(&key)
	f, err := e.mem.Get(contextBackground(), key)
	if err != nil {
		t.Fatal(err)
	}
	buf := new(bytes.Buffer)
	buf.ReadFrom(f)
	f.Close()
	if bytes.Contains(buf.Bytes(), []byte("GPSLatitude")) || bytes.Contains(buf.Bytes(), []byte("Exif")) {
		t.Error("the place the photo was taken must not be published")
	}
	if e.mediaAudit("media.uploaded") != 1 {
		t.Error("adding a picture must be audited")
	}
	var detail string
	e.db.QueryRow(`select detail::text from audit_logs where action = 'media.uploaded' and entity_id = $1`, id).Scan(&detail)
	if strings.Contains(detail, "Team") || strings.Contains(detail, "Nairobi") {
		t.Errorf("the audit entry should not hold names or descriptions: %s", detail)
	}
	// The same picture is then served to the public through the public handler, and listed for staff.
	_, listed, _ := e.do("GET", "/media?q=nairobi", "admin", nil)
	if items := list(listed); len(items) != 1 || items[0].(map[string]any)["id"] != id {
		t.Errorf("listing: %v", listed)
	}
}

func TestAddingAPictureIsValidated(t *testing.T) {
	e := setup(t)
	good := smallPNG(t)
	pdf := []byte("%PDF-1.4\n1 0 obj\n<< /Type /Catalog >>\nendobj\ntrailer\n<< /Root 1 0 R >>\n%%EOF\n")
	noise := make([]byte, 2<<20)
	// A picture that is tiny as a file but enormous when opened (it would use gigabytes of memory to display).
	var wide bytes.Buffer
	_ = png.Encode(&wide, image.NewGray(image.Rect(0, 0, 12001, 1)))
	cases := []struct {
		name  string
		parts []formPart
		code  int
		field string
	}{
		{"no description", []formPart{{"file", "zz-a.png", good}}, 422, "alt"},
		{"a description that is too short", []formPart{{"alt", "", []byte("ab")}, {"file", "zz-a.png", good}}, 422, "alt"},
		{"a description that is too long", []formPart{{"alt", "", []byte(strings.Repeat("x", 201))}, {"file", "zz-a.png", good}}, 422, "alt"},
		{"only spaces as a description", []formPart{{"alt", "", []byte("      ")}, {"file", "zz-a.png", good}}, 422, "alt"},
		{"no file", []formPart{{"alt", "", []byte("A description")}}, 422, "file"},
		{"two files", []formPart{{"alt", "", []byte("A description")}, {"file", "zz-a.png", good}, {"file", "zz-b.png", good}}, 422, "file"},
		{"a pdf", []formPart{{"alt", "", []byte("A description")}, {"file", "zz-a.pdf", pdf}}, 422, "file"},
		{"a program called .png", []formPart{{"alt", "", []byte("A description")}, {"file", "zz-a.png", []byte("MZ\x90\x00 program")}}, 422, "file"},
		{"an svg", []formPart{{"alt", "", []byte("A description")}, {"file", "zz-a.svg", []byte("<svg onload=alert(1)></svg>")}}, 422, "file"},
		{"enormous in pixels", []formPart{{"alt", "", []byte("A description")}, {"file", "zz-wide.png", wide.Bytes()}}, 422, "file"},
		{"too large", []formPart{{"alt", "", []byte("A description")}, {"file", "zz-a.png", noise}}, 413, "file"},
	}
	for _, c := range cases {
		code, out, raw := e.upload("editor", c.parts...)
		if code != c.code {
			t.Errorf("%s: want %d got %d %s", c.name, c.code, code, raw)
			continue
		}
		if f, _ := out["error"].(map[string]any)["fields"].(map[string]any); f[c.field] == nil {
			t.Errorf("%s: the problem should be on the %q field: %s", c.name, c.field, raw)
		}
		if c.name == "enormous in pixels" && (!strings.Contains(string(raw), "pixels") || strings.Contains(string(raw), " MB")) {
			t.Errorf("the pixel limit must be explained as pixels, not as a size in MB: %s", raw)
		}
	}
	if e.count(`select count(*) from media where display_name like 'zz-%'`) != 0 || e.mem.Count() != 0 {
		t.Error("refused pictures must leave nothing behind")
	}
}

func TestDescribingAPicture(t *testing.T) {
	e := setup(t)
	id := e.addPicture("editor", "zz-a.png", "First description", smallPNG(t))
	code, out, _ := e.do("PATCH", "/media/"+id, "editor", map[string]string{"alt": "  A better description "})
	if code != 200 || data0(out)["alt"] != "A better description" {
		t.Fatalf("describe: %d %v", code, out)
	}
	if e.mediaAudit("media.updated") != 1 {
		t.Error("changing a description must be audited")
	}
	for name, body := range map[string]any{"too short": map[string]string{"alt": "no"}, "empty": map[string]string{"alt": ""}, "unknown field": map[string]string{"alt": "A description", "url": "x"}} {
		if got, _, _ := e.do("PATCH", "/media/"+id, "editor", body); got != 422 && got != 400 {
			t.Errorf("%s: got %d", name, got)
		}
	}
	if got, _, _ := e.do("PATCH", "/media/00000000-0000-4000-8000-000000000000", "editor", map[string]string{"alt": "A description"}); got != 404 {
		t.Errorf("unknown picture: %d", got)
	}
	if got, _, _ := e.do("PATCH", "/media/not-an-id", "editor", map[string]string{"alt": "A description"}); got != 404 {
		t.Errorf("bad id: %d", got)
	}
	var alt string
	e.db.QueryRow(`select alt_text from media where id = $1`, id).Scan(&alt)
	if alt != "A better description" {
		t.Errorf("the failed attempts must not change the description: %q", alt)
	}
}

func TestErasingAPictureThatIsInUseIsRefused(t *testing.T) {
	e := setup(t)
	id := e.addPicture("editor", "zz-a.png", "A picture", smallPNG(t))
	var key string
	e.db.QueryRow(`select storage_path from media where id = $1`, id).Scan(&key)
	if _, err := e.db.Exec(`insert into articles (slug, title, body_md, status) values ('zz-uses-it','Our Big Launch','Look: ![x](/media/` + id + `)','draft')`); err != nil {
		t.Fatal(err)
	}
	code, out, raw := e.do("POST", "/media/"+id+"/erase", "editor", map[string]any{})
	if code != 409 || out["error"].(map[string]any)["code"] != "media_in_use" || !strings.Contains(string(raw), "Our Big Launch") {
		t.Fatalf("an used picture must be refused with the page named: %d %s", code, raw)
	}
	if e.count(`select count(*) from media where id = $1`, id) != 1 || !e.mem.Has(key) {
		t.Fatal("a refused erase must leave the picture and its file")
	}
	e.db.Exec(`update articles set body_md = 'No picture any more' where slug = 'zz-uses-it'`)
	if code, _, raw := e.do("POST", "/media/"+id+"/erase", "editor", map[string]any{}); code != 200 {
		t.Fatalf("once unused it can be erased: %d %s", code, raw)
	}
	if e.count(`select count(*) from media where id = $1`, id) != 0 || e.mem.Has(key) {
		t.Error("the record and the stored file must both be gone")
	}
	if e.mediaAudit("media.erased") != 1 {
		t.Error("erasing must be audited")
	}
	if code, _, _ := e.do("POST", "/media/"+id+"/erase", "editor", map[string]any{}); code != 404 {
		t.Errorf("erasing twice: %d", code)
	}
}

func TestAnErasedPicturesFileIsRemovedLaterIfStorageIsDown(t *testing.T) {
	e := setup(t)
	id := e.addPicture("editor", "zz-a.png", "A picture", smallPNG(t))
	var key string
	e.db.QueryRow(`select storage_path from media where id = $1`, id).Scan(&key)
	down := &brokenDelete{Store: e.mem, fail: true}
	e.files.Store = down
	if code, _, _ := e.do("POST", "/media/"+id+"/erase", "editor", map[string]any{}); code != 200 {
		t.Fatalf("erase must succeed even if storage is down: %d", code)
	}
	if !e.mem.Has(key) || e.count(`select count(*) from storage_orphans where storage_key = $1`, key) != 1 {
		t.Fatal("the file must stay queued")
	}
	down.fail = false
	if _, err := e.files.DrainOrphans(contextBackground()); err != nil || e.mem.Has(key) {
		t.Errorf("the purge must finish the job: %v", err)
	}
}

func TestWithoutStorageThePictureLibraryIsOffAndSaysSo(t *testing.T) {
	e := setup(t)
	e.rebuild(nil, nil)
	for _, c := range []struct{ m, p string }{{"GET", "/media"}, {"PATCH", "/media/00000000-0000-4000-8000-000000000000"}, {"POST", "/media/00000000-0000-4000-8000-000000000000/erase"}} {
		code, out, _ := e.do(c.m, c.p, "editor", map[string]any{"alt": "A description"})
		if code != 503 || out["error"].(map[string]any)["code"] != "storage_unavailable" {
			t.Errorf("%s %s: %d %v", c.m, c.p, code, out)
		}
	}
	if code, _, _ := e.upload("editor", formPart{"alt", "", []byte("A description")}, formPart{"file", "zz-a.png", smallPNG(t)}); code != 503 {
		t.Errorf("add without storage: %d", code)
	}
}

func TestPicturesFromTheLibraryAreAcceptedWhereImagesGo(t *testing.T) {
	e := setup(t)
	id := e.addPicture("editor", "zz-a.png", "A picture", smallPNG(t))
	base := func(imgs any) map[string]any {
		return map[string]any{"name": "ZZ Library Project", "designation": "demonstration", "industrySlug": "fintech", "solutionType": "platform",
			"challenge": "Teams tracked everything in spreadsheets.", "solution": "A small web platform with roles.", "technologies": []string{"ZZ Golang"}, "images": imgs}
	}
	img := func(u string) []map[string]string { return []map[string]string{{"url": u, "alt": "A library picture"}} }
	for _, bad := range []string{"/media/not-an-id", "/media/" + strings.ToUpper(id), "/media/" + id + "/extra", "/media/../" + id, "//evil.example/x.png", "/other/" + id, "javascript:alert(1)", "http://example.com/a.png", "media/" + id, " /media/" + id} {
		if code, _, _ := e.do("POST", "/projects", "editor", base(img(bad))); code != 422 {
			t.Errorf("%q must be refused as an image: %d", bad, code)
		}
	}
	for _, ok := range []string{"/media/" + id, "https://example.com/a.png"} {
		code, m, _ := e.do("POST", "/projects", "editor", base(img(ok)))
		if code != 201 {
			t.Fatalf("%q should be accepted: %d %v", ok, code, m)
		}
		e.db.Exec(`delete from projects where slug like 'zz-%'`)
	}
	product := func(logo string) map[string]any {
		return map[string]any{"name": "ZZ Library Product", "category": "ai-tool", "stage": "beta", "ownership": "owned", "problem": "A problem worth solving.", "logoUrl": logo, "images": []map[string]string{}}
	}
	if code, _, raw := e.do("POST", "/products", "editor", product("/media/"+id)); code != 201 {
		t.Errorf("a library picture as a logo: %d %s", code, raw)
	}
	e.db.Exec(`delete from products where slug like 'zz-%'`)
	for _, bad := range []string{"/media/nope", "http://x.example/l.png", "/etc/passwd"} {
		if code, _, _ := e.do("POST", "/products", "editor", product(bad)); code != 422 {
			t.Errorf("logo %q must be refused: %d", bad, code)
		}
	}
}

func contextBackground() context.Context { return context.Background() }

// rebuild serves the admin routes again with the given storage-backed services (nil means storage is not configured).
func (e *env) rebuild(files *attachment.Service, pics *media.Service) {
	r := chi.NewRouter()
	v := auth.NewVerifier(auth.Config{HS256Secret: testSecret}, auth.PGProfiles{DB: e.db}, quiet())
	svc := Service{DB: e.db, Log: quiet(), Consult: &consult.Service{DB: e.db, Log: quiet()}, Files: files, Media: pics}
	r.Route("/admin", func(r chi.Router) { r.Use(v.Middleware); svc.Routes(r) })
	e.h = r
}

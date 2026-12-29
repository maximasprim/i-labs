package attachment

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/lib/pq"
	"github.com/primus-solutions/api/internal/storage"
)

// These tests need a real PostgreSQL with the migrations applied (TEST_DATABASE_URL), like the other database tests.

type flaky struct {
	storage.Store
	failPut, failDelete bool
}

func (f *flaky) Put(ctx context.Context, k string, d []byte, ct string) error {
	if f.failPut {
		return errors.New("disk full")
	}
	return f.Store.Put(ctx, k, d, ct)
}
func (f *flaky) Delete(ctx context.Context, k string) error {
	if f.failDelete {
		return errors.New("storage unreachable")
	}
	return f.Store.Delete(ctx, k)
}

type env struct {
	t   *testing.T
	db  *sql.DB
	mem *storage.Memory
	fl  *flaky
	svc *Service
	h   Handler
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
		db.Exec(`delete from inquiry_attachments where display_name like 'zz-%'`)
		db.Exec(`delete from project_inquiries where full_name like 'ZZ %'`)
		db.Exec(`delete from storage_orphans where queued_at >= $1`, started)
	}
	clean()
	t.Cleanup(func() { clean(); db.Close() })
	mem := storage.NewMemory()
	fl := &flaky{Store: mem}
	svc := &Service{DB: db, Store: fl, Log: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Set: Settings{MaxBytes: 1 << 20, MaxFiles: 3, PendingTTL: time.Hour, MaxPending: 1_000_000}}
	return &env{t: t, db: db, mem: mem, fl: fl, svc: svc, h: Handler{Svc: svc}}
}

func pdfBytes(tag string) []byte {
	return []byte("%PDF-1.4\n1 0 obj\n<< /Type /Catalog >>\nendobj\n% " + tag + "\ntrailer\n<< /Root 1 0 R >>\n%%EOF\n")
}

func pngBytes() []byte {
	var b bytes.Buffer
	_ = png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 4, 4)))
	return b.Bytes()
}

type mpPart struct {
	field, filename string
	data            []byte
}

func multipartBody(parts ...mpPart) (*bytes.Buffer, string) {
	var b bytes.Buffer
	w := multipart.NewWriter(&b)
	for _, p := range parts {
		if p.filename == "" {
			_ = w.WriteField(p.field, string(p.data))
			continue
		}
		fw, _ := w.CreateFormFile(p.field, p.filename)
		_, _ = fw.Write(p.data)
	}
	_ = w.Close()
	return &b, w.FormDataContentType()
}

type reply struct {
	Status int
	Data   map[string]any
	Err    struct{ Code, Message string }
	Raw    string
}

func (e *env) post(parts ...mpPart) reply {
	e.t.Helper()
	body, ct := multipartBody(parts...)
	return e.postRaw(body, ct)
}

func (e *env) postRaw(body io.Reader, ct string) reply {
	e.t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/uploads", body)
	req.Header.Set("Content-Type", ct)
	rec := httptest.NewRecorder()
	e.h.Upload(rec, req)
	var out struct {
		Data  map[string]any `json:"data"`
		Error struct{ Code, Message string }
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	return reply{Status: rec.Code, Data: out.Data, Err: struct{ Code, Message string }{out.Error.Code, out.Error.Message}, Raw: rec.Body.String()}
}

func (e *env) upload(name string, data []byte) string {
	e.t.Helper()
	r := e.post(mpPart{"file", name, data})
	if r.Status != http.StatusCreated {
		e.t.Fatalf("upload of %s failed: %d %s", name, r.Status, r.Raw)
	}
	return r.Data["id"].(string)
}

func (e *env) inquiry() string {
	e.t.Helper()
	var id string
	ref := fmt.Sprintf("ZZ-%d", time.Now().UnixNano())
	if err := e.db.QueryRow(`insert into project_inquiries (reference, full_name, email, description, consent_at) values ($1,'ZZ Tester','zz@test.local','A description that is long enough.', now()) returning id`, ref).Scan(&id); err != nil {
		e.t.Fatal(err)
	}
	return id
}

func (e *env) claim(inquiry string, ids ...string) error {
	e.t.Helper()
	tx, err := e.db.Begin()
	if err != nil {
		e.t.Fatal(err)
	}
	if err := Claim(context.Background(), tx, inquiry, ids); err != nil {
		tx.Rollback()
		return err
	}
	if err := tx.Commit(); err != nil {
		e.t.Fatal(err)
	}
	return nil
}

func (e *env) count(q string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.db.QueryRow(q, args...).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

func (e *env) pendingRows() int {
	return e.count(`select count(*) from inquiry_attachments where display_name like 'zz-%' and inquiry_id is null`)
}
func (e *env) allRows() int {
	return e.count(`select count(*) from inquiry_attachments where display_name like 'zz-%'`)
}

func TestUploadStoresARecordAndThePrivateFile(t *testing.T) {
	e := setup(t)
	r := e.post(mpPart{"file", "zz-brief.pdf", pdfBytes("a")})
	if r.Status != http.StatusCreated || r.Data["kind"] != "pdf" || r.Data["name"] != "zz-brief.pdf" {
		t.Fatalf("unexpected reply: %d %s", r.Status, r.Raw)
	}
	id := r.Data["id"].(string)
	var key, ct string
	var claimed sql.NullTime
	var inquiry sql.NullString
	var ttl float64
	if err := e.db.QueryRow(`select storage_key, content_type, claimed_at, inquiry_id, extract(epoch from expires_at - created_at) from inquiry_attachments where id = $1`, id).Scan(&key, &ct, &claimed, &inquiry, &ttl); err != nil {
		t.Fatal(err)
	}
	if claimed.Valid || inquiry.Valid {
		t.Error("a new upload must be pending, not attached to anything")
	}
	if !storage.ValidKey(key) || strings.Contains(key, "zz-") || strings.Contains(key, "brief") {
		t.Errorf("storage key %q must be a random identifier, never visitor text", key)
	}
	if ct != "application/pdf" || !e.mem.Has(key) {
		t.Errorf("file not stored with its real type: %q", ct)
	}
	if ttl < 3599 || ttl > 3601 {
		t.Errorf("pending expiry should follow the setting (1 hour), got %v seconds", ttl)
	}
	if strings.Contains(r.Raw, key) {
		t.Error("the reply must not reveal the storage key")
	}
}

func TestTheContentDecidesWhatAFileIsNotItsNameOrClaimedType(t *testing.T) {
	e := setup(t)
	// A program pretending to be a PDF is refused, and nothing is kept.
	r := e.post(mpPart{"file", "zz-invoice.pdf", []byte("MZ\x90\x00 this is a program, not a pdf")})
	if r.Status != http.StatusUnprocessableEntity || r.Err.Code != "file_rejected" {
		t.Fatalf("want 422 file_rejected, got %d %s", r.Status, r.Raw)
	}
	if e.mem.Count() != 0 || e.allRows() != 0 {
		t.Error("a refused file must leave no record and no stored file")
	}
	// A real PNG with a hostile name is accepted under a safe name with the right extension.
	r = e.post(mpPart{"file", "zz-../../etc/passwd.exe", pngBytes()})
	if r.Status != http.StatusCreated {
		t.Fatalf("a real PNG should be accepted: %d %s", r.Status, r.Raw)
	}
	name := r.Data["name"].(string)
	if strings.ContainsAny(name, `/\`) || !strings.HasSuffix(name, ".png") || r.Data["kind"] != "png" {
		t.Errorf("name %q must be cleaned and carry the real type's extension", name)
	}
}

func TestSizeLimits(t *testing.T) {
	e := setup(t)
	e.svc.Set.MaxBytes = 2048
	r := e.post(mpPart{"file", "zz-big.pdf", pdfBytes(strings.Repeat("x", 4000))})
	if r.Status != http.StatusRequestEntityTooLarge || r.Err.Code != "file_too_large" {
		t.Fatalf("want 413, got %d %s", r.Status, r.Raw)
	}
	// A request far beyond the limit is cut off, not read to the end.
	body := io.MultiReader(strings.NewReader("--b\r\nContent-Disposition: form-data; name=\"file\"; filename=\"zz-a.pdf\"\r\n\r\n"), io.LimitReader(zeros{}, 50<<20))
	r = e.postRaw(body, "multipart/form-data; boundary=b")
	if r.Status != http.StatusRequestEntityTooLarge {
		t.Fatalf("a huge body must be refused with 413, got %d %s", r.Status, r.Raw)
	}
	if e.mem.Count() != 0 || e.allRows() != 0 {
		t.Error("oversized uploads must leave nothing behind")
	}
}

type zeros struct{}

func (zeros) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = 'x'
	}
	return len(p), nil
}

func TestOnlyOneFileInTheExpectedFieldIsAccepted(t *testing.T) {
	e := setup(t)
	cases := map[string][]mpPart{
		"two files":         {{"file", "zz-a.pdf", pdfBytes("1")}, {"file", "zz-b.pdf", pdfBytes("2")}},
		"wrong field name":  {{"upload", "zz-a.pdf", pdfBytes("1")}},
		"a text field only": {{"file", "", []byte("not a file")}},
		"extra field first": {{"note", "", []byte("hi")}, {"file", "zz-a.pdf", pdfBytes("1")}},
	}
	for name, parts := range cases {
		if r := e.post(parts...); r.Status != http.StatusBadRequest || r.Err.Code != "invalid_upload" {
			t.Errorf("%s: want 400 invalid_upload, got %d %s", name, r.Status, r.Raw)
		}
	}
	if r := e.postRaw(strings.NewReader(`{"file":"x"}`), "application/json"); r.Status != http.StatusBadRequest {
		t.Errorf("a non-multipart body must be refused, got %d", r.Status)
	}
	if e.mem.Count() != 0 || e.allRows() != 0 {
		t.Error("badly shaped requests must leave nothing behind")
	}
}

func TestSwitchedOffAndConfig(t *testing.T) {
	off := Handler{}
	rec := httptest.NewRecorder()
	off.Upload(rec, httptest.NewRequest(http.MethodPost, "/api/v1/uploads", nil))
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "uploads_disabled") {
		t.Errorf("with no storage the upload must say 503 uploads_disabled: %d %s", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	off.Config(rec, httptest.NewRequest(http.MethodGet, "/api/v1/uploads/config", nil))
	if !strings.Contains(rec.Body.String(), `"enabled":false`) || strings.Contains(rec.Body.String(), "maxBytes") {
		t.Errorf("config when off: %s", rec.Body.String())
	}
	on := Handler{Svc: &Service{Set: Settings{MaxBytes: 4 << 20, MaxFiles: 3, PendingTTL: 24 * time.Hour}}}
	rec = httptest.NewRecorder()
	on.Config(rec, httptest.NewRequest(http.MethodGet, "/api/v1/uploads/config", nil))
	var got struct {
		Data struct {
			Enabled      bool
			MaxBytes     int
			MaxFiles     int
			Accept       []string
			PendingHours int
		}
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	d := got.Data
	if !d.Enabled || d.MaxBytes != 4<<20 || d.MaxFiles != 3 || d.PendingHours != 24 || len(d.Accept) != 6 || d.Accept[0] != ".pdf" {
		t.Errorf("config when on: %s", rec.Body.String())
	}
}

func TestTheCapOnWaitingFilesProtectsTheDisk(t *testing.T) {
	e := setup(t)
	e.svc.Set.MaxPending = e.count(`select count(*) from inquiry_attachments where inquiry_id is null and expires_at > now()`)
	r := e.post(mpPart{"file", "zz-a.pdf", pdfBytes("1")})
	if r.Status != http.StatusServiceUnavailable || r.Err.Code != "uploads_busy" {
		t.Fatalf("want 503 uploads_busy, got %d %s", r.Status, r.Raw)
	}
	if e.mem.Count() != 0 || e.allRows() != 0 {
		t.Error("a refused upload must leave nothing behind")
	}
}

func TestAFailingStoreLeavesNoRecordBehind(t *testing.T) {
	e := setup(t)
	e.fl.failPut = true
	r := e.post(mpPart{"file", "zz-a.pdf", pdfBytes("1")})
	if r.Status != http.StatusInternalServerError || r.Err.Code != "upload_failed" {
		t.Fatalf("want 500 upload_failed, got %d %s", r.Status, r.Raw)
	}
	if strings.Contains(r.Raw, "disk full") {
		t.Error("internal errors must not reach the visitor")
	}
	if e.allRows() != 0 {
		t.Error("a file that could not be stored must not leave a record that points at nothing")
	}
}

func TestClaimingIsAllOrNothingAndOnlyOnce(t *testing.T) {
	e := setup(t)
	a, b := e.upload("zz-a.pdf", pdfBytes("a")), e.upload("zz-b.pdf", pdfBytes("b"))
	inq := e.inquiry()

	// One good file and one that does not exist: nothing is claimed.
	if err := e.claim(inq, a, "00000000-0000-4000-8000-000000000000"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("an unknown file must refuse the whole claim, got %v", err)
	}
	if e.pendingRows() != 2 {
		t.Fatal("a refused claim must leave every file still pending")
	}
	// Both files: claimed, and listed in upload order.
	if err := e.claim(inq, a, b); err != nil {
		t.Fatal(err)
	}
	list, err := List(context.Background(), e.db, inq)
	if err != nil || len(list) != 2 || list[0].ID != a || list[1].ID != b {
		t.Fatalf("list = %+v, %v", list, err)
	}
	// A file belongs to one inquiry only: another inquiry cannot take it.
	other := e.inquiry()
	if err := e.claim(other, a); !errors.Is(err, ErrInvalid) {
		t.Errorf("an already attached file must not be claimable again, got %v", err)
	}
	if got, _ := List(context.Background(), e.db, other); len(got) != 0 {
		t.Error("the other inquiry must have no files")
	}
}

func TestAnExpiredFileCannotBeClaimed(t *testing.T) {
	e := setup(t)
	a := e.upload("zz-a.pdf", pdfBytes("a"))
	e.db.Exec(`update inquiry_attachments set expires_at = now() - interval '1 minute' where id = $1`, a)
	if err := e.claim(e.inquiry(), a); !errors.Is(err, ErrInvalid) {
		t.Fatalf("an expired file must not be claimable, got %v", err)
	}
}

func TestTwoInquiriesRacingForOneFileProduceExactlyOneWinner(t *testing.T) {
	e := setup(t)
	a := e.upload("zz-a.pdf", pdfBytes("a"))
	i1, i2 := e.inquiry(), e.inquiry()
	res := make(chan error, 2)
	start := make(chan struct{})
	for _, inq := range []string{i1, i2} {
		go func(inq string) {
			<-start
			tx, _ := e.db.Begin()
			err := Claim(context.Background(), tx, inq, []string{a})
			if err != nil {
				tx.Rollback()
			} else {
				err = tx.Commit()
			}
			res <- err
		}(inq)
	}
	close(start)
	ok, refused := 0, 0
	for i := 0; i < 2; i++ {
		if err := <-res; err == nil {
			ok++
		} else if errors.Is(err, ErrInvalid) {
			refused++
		} else {
			t.Fatal(err)
		}
	}
	if ok != 1 || refused != 1 {
		t.Fatalf("want one winner and one refusal, got %d and %d", ok, refused)
	}
}

func TestPurgeDeletesOnlyExpiredPendingFilesAndTheirStoredCopies(t *testing.T) {
	e := setup(t)
	kept := e.upload("zz-kept.pdf", pdfBytes("k"))   // attached: must survive
	gone := e.upload("zz-gone.pdf", pdfBytes("g"))   // pending and expired: must go
	fresh := e.upload("zz-fresh.pdf", pdfBytes("f")) // pending, not expired: must stay
	if err := e.claim(e.inquiry(), kept); err != nil {
		t.Fatal(err)
	}
	var goneKey string
	e.db.QueryRow(`select storage_key from inquiry_attachments where id = $1`, gone).Scan(&goneKey)
	e.db.Exec(`update inquiry_attachments set expires_at = now() - interval '1 second' where id in ($1, $2)`, gone, kept)

	expired, removed, err := e.svc.Purge(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if expired < 1 || removed < 1 {
		t.Errorf("expected at least one expired and one removed, got %d and %d", expired, removed)
	}
	if e.count(`select count(*) from inquiry_attachments where id = $1`, gone) != 0 || e.mem.Has(goneKey) {
		t.Error("the expired pending file must be gone from the database and from storage")
	}
	if e.count(`select count(*) from inquiry_attachments where id in ($1, $2)`, kept, fresh) != 2 || e.mem.Count() != 2 {
		t.Error("an attached file must never be purged, even if its old pending expiry has passed, and a fresh one must stay")
	}
}

func TestAFileThatCannotBeRemovedStaysQueuedUntilItCan(t *testing.T) {
	e := setup(t)
	a := e.upload("zz-a.pdf", pdfBytes("a"))
	var key string
	e.db.QueryRow(`select storage_key from inquiry_attachments where id = $1`, a).Scan(&key)
	e.db.Exec(`update inquiry_attachments set expires_at = now() - interval '1 second' where id = $1`, a)

	e.fl.failDelete = true
	if _, removed, err := e.svc.Purge(context.Background()); err != nil || removed != 0 {
		t.Fatalf("with storage down nothing can be removed: removed=%d err=%v", removed, err)
	}
	if !e.mem.Has(key) || e.count(`select count(*) from storage_orphans where storage_key = $1 and attempts >= 1`, key) != 1 {
		t.Fatal("the file must stay in storage and stay queued, with the failed attempt counted")
	}
	e.fl.failDelete = false
	if _, removed, err := e.svc.Purge(context.Background()); err != nil || removed < 1 {
		t.Fatalf("once storage works the file must go: removed=%d err=%v", removed, err)
	}
	if e.mem.Has(key) || e.count(`select count(*) from storage_orphans where storage_key = $1`, key) != 0 {
		t.Error("the file and its queue entry must both be gone")
	}
}

func TestDeletingAnInquiryAlsoRemovesItsFiles(t *testing.T) {
	e := setup(t)
	a := e.upload("zz-a.pdf", pdfBytes("a"))
	inq := e.inquiry()
	if err := e.claim(inq, a); err != nil {
		t.Fatal(err)
	}
	var key string
	e.db.QueryRow(`select storage_key from inquiry_attachments where id = $1`, a).Scan(&key)
	if _, err := e.db.Exec(`delete from project_inquiries where id = $1`, inq); err != nil {
		t.Fatal(err)
	}
	if e.allRows() != 0 {
		t.Fatal("the attachment record must go with its inquiry")
	}
	if _, err := e.svc.DrainOrphans(context.Background()); err != nil {
		t.Fatal(err)
	}
	if e.mem.Has(key) {
		t.Error("the stored file must be removed too, or it would stay forever")
	}
}

func TestOnlyAttachedFilesCanBeOpenedForDownload(t *testing.T) {
	e := setup(t)
	data := pdfBytes("download me")
	a := e.upload("zz-a.pdf", data)
	if _, err := e.svc.Open(context.Background(), a); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a file still waiting for an inquiry must not be downloadable, got %v", err)
	}
	inq := e.inquiry()
	if err := e.claim(inq, a); err != nil {
		t.Fatal(err)
	}
	f, err := e.svc.Open(context.Background(), a)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(f.Body)
	f.Body.Close()
	if !bytes.Equal(got, data) || f.InquiryID != inq || f.ContentType != "application/pdf" || f.Size != len(data) {
		t.Errorf("opened file does not match what was uploaded: %+v", f.Info)
	}
	// The record exists but the stored file has gone missing.
	var key string
	e.db.QueryRow(`select storage_key from inquiry_attachments where id = $1`, a).Scan(&key)
	e.mem.Delete(context.Background(), key)
	if _, err := e.svc.Open(context.Background(), a); !errors.Is(err, ErrNotFound) {
		t.Errorf("a missing stored file must read as not found, got %v", err)
	}
	if _, err := e.svc.Open(context.Background(), "00000000-0000-4000-8000-000000000000"); !errors.Is(err, ErrNotFound) {
		t.Errorf("an unknown id must read as not found, got %v", err)
	}
}

func TestDatabaseRulesRejectBadRows(t *testing.T) {
	e := setup(t)
	ins := func(key, kind string, size int, inq any, claimed any) error {
		_, err := e.db.Exec(`insert into inquiry_attachments (storage_key, display_name, kind, content_type, size_bytes, sha256, inquiry_id, claimed_at, expires_at)
			values ($1,'zz-x.pdf',$2,'application/pdf',$3,repeat('a',64),$4,$5, now() + interval '1 hour')`, key, kind, size, inq, claimed)
		return err
	}
	good := NewKey("pdf")
	if err := ins("../../etc/passwd", "pdf", 10, nil, nil); err == nil {
		t.Error("a storage key that is not a random identifier must be refused")
	}
	if err := ins(good, "exe", 10, nil, nil); err == nil {
		t.Error("a kind that is not on the list must be refused")
	}
	if err := ins(good, "pdf", 0, nil, nil); err == nil {
		t.Error("an empty file must be refused")
	}
	if err := ins(good, "pdf", 30<<20, nil, nil); err == nil {
		t.Error("a file above the hard ceiling must be refused")
	}
	if err := ins(good, "pdf", 10, nil, time.Now()); err == nil {
		t.Error("a claim time without an inquiry must be refused")
	}
	if err := ins(good, "pdf", 10, nil, nil); err != nil {
		t.Errorf("a valid pending row must be accepted: %v", err)
	}
	if err := ins(good, "pdf", 10, nil, nil); err == nil {
		t.Error("the same storage key must never be recorded twice")
	}
}

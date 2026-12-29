package admin

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/primus-solutions/api/internal/attachment"
	"github.com/primus-solutions/api/internal/auth"
	"github.com/primus-solutions/api/internal/consult"
	"github.com/primus-solutions/api/internal/storage"
)

var samplePDF = []byte("%PDF-1.4\n1 0 obj\n<< /Type /Catalog >>\nendobj\ntrailer\n<< /Root 1 0 R >>\n%%EOF\n")

// attach puts an attached file on a lead, the way an inquiry with an attachment would have left it.
func (e *env) attach(lead, name string, data []byte) string {
	e.t.Helper()
	key := attachment.NewKey("pdf")
	if err := e.mem.Put(context.Background(), key, data, "application/pdf"); err != nil {
		e.t.Fatal(err)
	}
	var id string
	err := e.db.QueryRow(`insert into inquiry_attachments (storage_key, display_name, kind, content_type, size_bytes, sha256, inquiry_id, claimed_at, expires_at)
		values ($1,$2,'pdf','application/pdf',$3,repeat('b',64),$4,now(), now() + interval '1 hour') returning id`, key, name, len(data), lead).Scan(&id)
	if err != nil {
		e.t.Fatal(err)
	}
	return id
}

func (e *env) raw(method, path, who string) *httptest.ResponseRecorder {
	e.t.Helper()
	req := httptest.NewRequest(method, "/admin"+path, bytes.NewReader([]byte("{}")))
	if tk := e.tokens[who]; tk != "" {
		req.Header.Set("Authorization", "Bearer "+tk)
	}
	rr := httptest.NewRecorder()
	e.h.ServeHTTP(rr, req)
	return rr
}

func (e *env) auditCount(action, lead string) int {
	var n int
	e.db.QueryRow(`select count(*) from audit_logs where action = $1 and entity = 'lead' and entity_id = $2`, action, lead).Scan(&n)
	return n
}

func TestWhoMayDownloadAndWhoMayErase(t *testing.T) {
	e := setup(t)
	id := e.attach(e.leads["one"], "zz-brief.pdf", samplePDF)
	dl := "/uploads/" + id + "/download"
	for who, want := range map[string]int{"": 401, "client": 403, "inactive": 403, "editor": 403, "salesa": 200, "admin": 200, "owner": 200} {
		if got := e.raw("GET", dl, who).Code; got != want {
			t.Errorf("download as %q: want %d got %d", who, want, got)
		}
	}
	// Erasing is for owners and admins only. Sales can read files but never destroy them.
	for who, want := range map[string]int{"": 401, "client": 403, "editor": 403, "salesa": 403} {
		if got := e.raw("POST", "/uploads/"+id+"/erase", who).Code; got != want {
			t.Errorf("erase as %q: want %d got %d", who, want, got)
		}
	}
	if e.count(`select count(*) from inquiry_attachments where id = $1`, id) != 1 || !e.mem.Has(e.keyOf(id)) {
		t.Fatal("refused erase attempts must leave the file untouched")
	}
	for _, who := range []string{"admin", "owner"} {
		again := e.attach(e.leads["one"], "zz-"+who+".pdf", samplePDF)
		if got := e.raw("POST", "/uploads/"+again+"/erase", who).Code; got != 200 {
			t.Errorf("erase as %s: got %d", who, got)
		}
	}
}

func (e *env) count(q string, args ...any) (n int) {
	e.db.QueryRow(q, args...).Scan(&n)
	return
}
func (e *env) keyOf(id string) (k string) {
	e.db.QueryRow(`select storage_key from inquiry_attachments where id = $1`, id).Scan(&k)
	return
}

func TestADownloadIsAlwaysAFileAndNeverPageContent(t *testing.T) {
	e := setup(t)
	id := e.attach(e.leads["one"], "zz-brief.pdf", samplePDF)
	rr := e.raw("GET", "/uploads/"+id+"/download", "salesa")
	h := rr.Header()
	if rr.Code != 200 || !bytes.Equal(rr.Body.Bytes(), samplePDF) {
		t.Fatalf("download: %d, %d bytes", rr.Code, rr.Body.Len())
	}
	if !strings.HasPrefix(h.Get("Content-Disposition"), "attachment;") || !strings.Contains(h.Get("Content-Disposition"), "zz-brief.pdf") {
		t.Errorf("must be sent as an attachment with its safe name: %q", h.Get("Content-Disposition"))
	}
	if h.Get("Content-Type") != "application/pdf" || h.Get("X-Content-Type-Options") != "nosniff" ||
		!strings.Contains(h.Get("Content-Security-Policy"), "sandbox") || !strings.Contains(h.Get("Cache-Control"), "no-store") ||
		h.Get("Content-Length") != strconv.Itoa(len(samplePDF)) {
		t.Errorf("headers that keep a file from ever running or being cached are missing: %v", h)
	}
}

func TestEveryDownloadAndEraseIsAuditedWithoutTheFileName(t *testing.T) {
	e := setup(t)
	lead := e.leads["one"]
	id := e.attach(lead, "zz-secret-merger-plan.pdf", samplePDF)
	e.raw("GET", "/uploads/"+id+"/download", "salesa")
	e.raw("GET", "/uploads/"+id+"/download", "admin")
	if got := e.auditCount("attachment.downloaded", lead); got != 2 {
		t.Fatalf("two downloads must leave two audit entries, got %d", got)
	}
	e.raw("POST", "/uploads/"+id+"/erase", "admin")
	if got := e.auditCount("attachment.erased", lead); got != 1 {
		t.Fatalf("an erase must be audited, got %d", got)
	}
	var detail string
	e.db.QueryRow(`select string_agg(detail::text, ' ') from audit_logs where entity = 'lead' and entity_id = $1 and action like 'attachment.%'`, lead).Scan(&detail)
	if strings.Contains(detail, "secret") || strings.Contains(detail, "merger") || strings.Contains(detail, ".pdf") || !strings.Contains(detail, id) {
		t.Errorf("audit detail should name the attachment by id only, never by file name: %s", detail)
	}
	// And staff see it on the lead's own activity list.
	_, d, _ := e.do("GET", "/leads/"+lead, "salesa", nil)
	var seen []string
	for _, a := range data(d)["activity"].([]any) {
		seen = append(seen, a.(map[string]any)["action"].(string))
	}
	if !strings.Contains(strings.Join(seen, ","), "attachment.downloaded") || !strings.Contains(strings.Join(seen, ","), "attachment.erased") {
		t.Errorf("the lead's activity should show downloads and erasures, got %v", seen)
	}
}

func TestIfTheAuditEntryCannotBeWrittenNothingIsSent(t *testing.T) {
	e := setup(t)
	id := e.attach(e.leads["one"], "zz-a.pdf", samplePDF)
	if _, err := e.db.Exec(`alter table audit_logs add constraint zz_block_dl check (action <> 'attachment.downloaded') not valid`); err != nil {
		t.Fatal(err)
	}
	defer e.db.Exec(`alter table audit_logs drop constraint zz_block_dl`)
	rr := e.raw("GET", "/uploads/"+id+"/download", "salesa")
	if rr.Code != http.StatusInternalServerError || bytes.Contains(rr.Body.Bytes(), []byte("%PDF")) {
		t.Fatalf("an unauditable download must fail closed: %d, body has file=%v", rr.Code, bytes.Contains(rr.Body.Bytes(), []byte("%PDF")))
	}
}

func TestOnlyAttachedFilesAreReachable(t *testing.T) {
	e := setup(t)
	// A file still waiting for an inquiry has no lead, so no staff route can reach it.
	var pending string
	key := attachment.NewKey("pdf")
	e.mem.Put(context.Background(), key, samplePDF, "application/pdf")
	e.db.QueryRow(`insert into inquiry_attachments (storage_key, display_name, kind, content_type, size_bytes, sha256, expires_at)
		values ($1,'zz-pending.pdf','pdf','application/pdf',10,repeat('c',64), now() + interval '1 hour') returning id`, key).Scan(&pending)
	for _, p := range []struct{ m, path string }{
		{"GET", "/uploads/" + pending + "/download"}, {"POST", "/uploads/" + pending + "/erase"},
		{"GET", "/uploads/00000000-0000-4000-8000-000000000000/download"}, {"GET", "/uploads/not-an-id/download"},
		{"POST", "/uploads/not-an-id/erase"}, {"GET", "/uploads/..%2f..%2fleads/download"},
	} {
		if got := e.raw(p.m, p.path, "owner").Code; got != 404 {
			t.Errorf("%s %s: want 404, got %d", p.m, p.path, got)
		}
	}
	if !e.mem.Has(key) {
		t.Error("a refused erase must not touch the file")
	}
}

func TestErasingRemovesTheRecordAndTheStoredFile(t *testing.T) {
	e := setup(t)
	lead := e.leads["one"]
	id := e.attach(lead, "zz-a.pdf", samplePDF)
	key := e.keyOf(id)
	code, out, _ := e.do("POST", "/uploads/"+id+"/erase", "admin", map[string]any{})
	if code != 200 || data(out)["erased"] != true {
		t.Fatalf("erase: %d %v", code, out)
	}
	if e.count(`select count(*) from inquiry_attachments where id = $1`, id) != 0 || e.mem.Has(key) {
		t.Fatal("both the record and the stored file must be gone")
	}
	if code, _, _ := e.do("GET", "/uploads/"+id+"/download", "admin", nil); code != 404 {
		t.Errorf("an erased file must not be downloadable, got %d", code)
	}
	if code, _, _ := e.do("POST", "/uploads/"+id+"/erase", "admin", map[string]any{}); code != 404 {
		t.Errorf("erasing twice must say not found, got %d", code)
	}
}

func TestErasingSucceedsEvenIfStorageIsDownAndTheFileIsRemovedLater(t *testing.T) {
	e := setup(t)
	id := e.attach(e.leads["one"], "zz-a.pdf", samplePDF)
	key := e.keyOf(id)
	down := &brokenDelete{Store: e.mem, fail: true}
	e.files.Store = down
	if code, _, _ := e.do("POST", "/uploads/"+id+"/erase", "owner", map[string]any{}); code != 200 {
		t.Fatalf("the staff member's erase must succeed even if storage is down, got %d", code)
	}
	if e.count(`select count(*) from inquiry_attachments where id = $1`, id) != 0 {
		t.Fatal("the record must be gone at once")
	}
	if !e.mem.Has(key) || e.count(`select count(*) from storage_orphans where storage_key = $1`, key) != 1 {
		t.Fatal("the file must stay queued for removal, not be forgotten")
	}
	down.fail = false
	if _, err := e.files.DrainOrphans(context.Background()); err != nil || e.mem.Has(key) {
		t.Fatalf("the periodic purge must finish the job: %v", err)
	}
}

type brokenDelete struct {
	storage.Store
	fail bool
}

func (b *brokenDelete) Delete(ctx context.Context, k string) error {
	if !b.fail {
		return b.Store.Delete(ctx, k)
	}
	return context.DeadlineExceeded
}

func TestTheLeadShowsItsFilesWithoutInternals(t *testing.T) {
	e := setup(t)
	lead := e.leads["one"]
	a := e.attach(lead, "zz-a.pdf", samplePDF)
	e.attach(lead, "zz-b.pdf", samplePDF)
	code, out, raw := e.do("GET", "/leads/"+lead, "salesa", nil)
	files, _ := data(out)["attachments"].([]any)
	if code != 200 || len(files) != 2 || files[0].(map[string]any)["id"] != a || files[0].(map[string]any)["name"] != "zz-a.pdf" || files[0].(map[string]any)["kind"] != "pdf" {
		t.Fatalf("lead detail attachments: %d %s", code, raw)
	}
	for _, leak := range []string{"storage", "sha256", "content_type", "contentType"} {
		if bytes.Contains(raw, []byte(leak)) {
			t.Errorf("the lead must not expose %q", leak)
		}
	}
	// A lead with no files has an empty list, not null.
	_, out, _ = e.do("GET", "/leads/"+e.leads["two"], "salesa", nil)
	if files, ok := data(out)["attachments"].([]any); !ok || len(files) != 0 {
		t.Errorf("no files must be [] not null, got %v", data(out)["attachments"])
	}
}

func TestWithoutStorageFilesCannotBeDownloadedButLeadsStillWork(t *testing.T) {
	e := setup(t)
	id := e.attach(e.leads["one"], "zz-a.pdf", samplePDF)
	r := chi.NewRouter()
	v := auth.NewVerifier(auth.Config{HS256Secret: testSecret}, auth.PGProfiles{DB: e.db}, quiet())
	svc := Service{DB: e.db, Log: quiet(), Consult: &consult.Service{DB: e.db, Log: quiet()}} // Files is nil
	r.Route("/admin", func(r chi.Router) { r.Use(v.Middleware); svc.Routes(r) })
	e.h = r
	if rr := e.raw("GET", "/uploads/"+id+"/download", "owner"); rr.Code != 503 || !strings.Contains(rr.Body.String(), "storage_unavailable") {
		t.Errorf("download without storage: %d %s", rr.Code, rr.Body.String())
	}
	if rr := e.raw("POST", "/uploads/"+id+"/erase", "owner"); rr.Code != 503 {
		t.Errorf("erase without storage must refuse rather than orphan the file: %d", rr.Code)
	}
	if e.count(`select count(*) from inquiry_attachments where id = $1`, id) != 1 {
		t.Error("a refused erase must keep the record")
	}
	if code, out, _ := e.do("GET", "/leads/"+e.leads["one"], "owner", nil); code != 200 || len(data(out)["attachments"].([]any)) != 1 {
		t.Errorf("the lead must still list its files: %d", code)
	}
}

package admin

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// ---- helpers ----

// postForm sends a multipart request to a staff API path, as a signed-in person.
func (e *env) postForm(path, who string, parts ...formPart) (int, map[string]any, []byte) {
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
	req := httptest.NewRequest(http.MethodPost, "/admin"+path, &buf)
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

// get returns the full response, for downloads.
func (e *env) get(prefix, path, who string) *httptest.ResponseRecorder {
	e.t.Helper()
	req := httptest.NewRequest(http.MethodGet, prefix+path, nil)
	if tk := e.tokens[who]; tk != "" {
		req.Header.Set("Authorization", "Bearer "+tk)
	}
	rr := httptest.NewRecorder()
	e.h.ServeHTTP(rr, req)
	return rr
}

// mailTo waits for emails (they are sent in the background after a change commits) and returns those sent to an address.
func (e *env) mailTo(addr string, want int) []string {
	e.t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for {
		e.mail.mu.Lock()
		var got []string
		for _, m := range e.mail.sent {
			if m.To == addr {
				got = append(got, m.Subject+"\n"+m.Text)
			}
		}
		e.mail.mu.Unlock()
		if len(got) >= want || time.Now().After(deadline) {
			return got
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func (e *env) mailCount() int { e.mail.mu.Lock(); defer e.mail.mu.Unlock(); return len(e.mail.sent) }

func tf(b bool) []byte { return []byte(map[bool]string{true: "true", false: "false"}[b]) }

func (e *env) addDoc(project, who string, share, approval bool, title string) string {
	e.t.Helper()
	c, m, raw := e.postForm("/portal/projects/"+project+"/documents", who, formPart{"title", "", []byte(title)}, formPart{"share", "", tf(share)}, formPart{"requiresApproval", "", tf(approval)}, formPart{"file", "plan.pdf", samplePDF})
	if c != 201 {
		e.t.Fatalf("add document: %d %s", c, raw)
	}
	return data(m)["id"].(string)
}

// ---- uploading ----

func TestUploadingDocuments(t *testing.T) {
	e := setup(t)
	w := e.world()
	path := "/portal/projects/" + w.projA + "/documents"
	file := formPart{"file", "Project plan.pdf", samplePDF}

	for who, want := range map[string]int{"": 401, "client": 403, "editor": 403, "salesa": 403, "ca1": 403} {
		if c, _, _ := e.postForm(path, who, formPart{"title", "", []byte("x")}, file); c != want {
			t.Errorf("upload as %q: want %d got %d", who, want, c)
		}
	}
	c, m, raw := e.postForm(path, "pm", formPart{"title", "", []byte("  Project plan ")}, formPart{"description", "", []byte("The v1 plan")}, file)
	if c != 201 {
		t.Fatalf("upload: %d %s", c, raw)
	}
	d := data(m)
	if d["title"] != "Project plan" || d["fileName"] != "Project plan.pdf" || d["kind"] != "pdf" || d["shared"] != false || d["requiresApproval"] != false {
		t.Errorf("a new document is hidden from clients by default: %v", d)
	}
	for _, leak := range []string{"storage", "sha256", "uploaded"} {
		if strings.Contains(strings.ToLower(string(raw)), leak) {
			t.Errorf("the response must not reveal storage details: %s", leak)
		}
	}
	_, m2, _ := e.postForm(path, "pm", file) // the title defaults to the file name
	if data(m2)["title"] != "Project plan" {
		t.Errorf("title from the file name: %v", data(m2)["title"])
	}
	if _, cm, _ := e.pdo("GET", "/projects/"+w.projA, "ca1", nil); len(data(cm)["documents"].([]any)) != 0 {
		t.Error("a document nobody has shared is invisible to the client")
	}
	// What is refused
	for name, f := range map[string]formPart{
		"a program renamed to .pdf": {"file", "plan.pdf", append([]byte("MZ\x90\x00\x03"), bytes.Repeat([]byte{0}, 200)...)},
		"a file of random bytes":    {"file", "data.pdf", bytes.Repeat([]byte{0x00, 0xff, 0x13, 0x07}, 100)},
		"an empty file":             {"file", "empty.pdf", nil},
	} {
		if c, _, _ := e.postForm(path, "pm", formPart{"title", "", []byte("x")}, f); c != 422 {
			t.Errorf("%s must be refused: %d", name, c)
		}
	}
	if c, _, _ := e.postForm(path, "pm", formPart{"title", "", []byte("x")}, formPart{"file", "big.pdf", append(append([]byte{}, samplePDF...), bytes.Repeat([]byte("a"), 2<<20)...)}); c != 413 {
		t.Errorf("a file over the limit: %d", c)
	}
	if c, _, _ := e.postForm(path, "pm", formPart{"title", "", []byte("x")}); c != 422 {
		t.Errorf("no file: %d", c)
	}
	if c, _, _ := e.postForm(path, "pm", formPart{"title", "", []byte(strings.Repeat("t", 161))}, file); c != 422 {
		t.Errorf("a very long title: %d", c)
	}
	if c, _, _ := e.postForm("/portal/projects/00000000-0000-0000-0000-000000000000/documents", "pm", file); c != 404 {
		t.Errorf("unknown project: %d", c)
	}
	// Plain text is an accepted kind, decided by content alone. Whatever it is called, it is stored as inert .txt and only ever
	// served as a plain-text attachment, so a script or a web page uploaded this way cannot run or render.
	for name, f := range map[string]formPart{
		"a script called .sh":        {"file", "run.sh", []byte("#!/bin/sh\necho hi\n")},
		"a web page":                 {"file", "page.html", []byte("<html><script>alert(1)</script></html>")},
		"text claiming to be a .pdf": {"file", "plan.pdf", []byte("just some text, not a pdf at all")},
	} {
		c, m, raw := e.postForm(path, "pm", formPart{"share", "", []byte("true")}, f)
		if c != 201 {
			t.Errorf("%s: plain text is accepted by content: %d %s", name, c, raw)
			continue
		}
		d := data(m)
		if d["kind"] != "txt" || !strings.HasSuffix(d["fileName"].(string), ".txt") {
			t.Errorf("%s must be stored as inert .txt: %v", name, d)
		}
		r := e.get("/portal", "/documents/"+d["id"].(string)+"/download", "ca1")
		if r.Code != 200 || !strings.HasPrefix(r.Header().Get("Content-Type"), "text/plain") || strings.Contains(r.Header().Get("Content-Type"), "html") ||
			!strings.HasPrefix(r.Header().Get("Content-Disposition"), "attachment") || r.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("%s is served as a plain-text attachment that cannot be sniffed: %d %v", name, r.Code, r.Header())
		}
	}
	if got := e.count(`select count(*) from project_documents where project_id = '` + w.projA + `'`); got != 5 {
		t.Errorf("only the accepted uploads are recorded (2 PDFs and 3 plain-text files): %d", got)
	}
	if e.count(`select count(*) from audit_logs where action = 'portal.document_added' and actor_id = '`+e.ids["pm"]+`'`) != 5 {
		t.Error("each upload is audited against the staff member")
	}
}

// ---- who can download ----

func TestOnlyTheRightClientsCanDownload(t *testing.T) {
	e := setup(t)
	w := e.world()
	shared := e.addDoc(w.projA, "pm", true, false, "Shared plan")
	hidden := e.addDoc(w.projA, "pm", false, false, "Staff only")
	later := e.addDoc(w.projA, "pm", true, false, "Scheduled")
	e.db.Exec(`update project_documents set shared_at = now() + interval '1 day' where id = $1`, later)

	rr := e.get("/portal", "/documents/"+shared+"/download", "ca1")
	if rr.Code != 200 || !bytes.Equal(rr.Body.Bytes(), samplePDF) {
		t.Fatalf("a member downloads the file: %d", rr.Code)
	}
	h := rr.Header()
	if !strings.HasPrefix(h.Get("Content-Disposition"), "attachment") || h.Get("X-Content-Type-Options") != "nosniff" || h.Get("Cache-Control") != "no-store" || !strings.Contains(h.Get("Content-Security-Policy"), "sandbox") || h.Get("Content-Type") != "application/pdf" {
		t.Errorf("a download must be an attachment that cannot be sniffed, run or cached: %v", h)
	}
	// Not theirs, not shared, not yet shared: all exactly like a document that does not exist.
	missing := e.get("/portal", "/documents/00000000-0000-0000-0000-000000000000/download", "ca1").Body.Bytes()
	for name, c := range map[string]struct{ id, who string }{
		"another organization's member": {shared, "cb1"}, "a staff-only document": {hidden, "ca1"}, "a scheduled document": {later, "ca1"},
	} {
		r := e.get("/portal", "/documents/"+c.id+"/download", c.who)
		if r.Code != 404 || !bytes.Equal(r.Body.Bytes(), missing) {
			t.Errorf("%s: want a plain 404 identical to a missing document, got %d %s", name, r.Code, r.Body.String())
		}
	}
	if r := e.get("/portal", "/documents/not-an-id/download", "ca1"); r.Code != 404 {
		t.Errorf("malformed id: %d", r.Code)
	}
	for who, want := range map[string]int{"": 401, "cout": 403, "owner": 403, "pm": 403, "cdead": 403} {
		if r := e.get("/portal", "/documents/"+shared+"/download", who); r.Code != want {
			t.Errorf("%q: want %d got %d", who, want, r.Code)
		}
	}
	// Removing access, then archiving the organization, stops downloads at once.
	e.db.Exec(`update organization_members set is_active = false where user_id = $1`, e.ids["ca1"])
	if r := e.get("/portal", "/documents/"+shared+"/download", "ca1"); r.Code != 403 {
		t.Errorf("a removed member: %d", r.Code)
	}
	e.db.Exec(`update organization_members set is_active = true where user_id = $1`, e.ids["ca1"])
	e.db.Exec(`update organizations set status = 'archived' where id = $1`, w.orgA)
	if r := e.get("/portal", "/documents/"+shared+"/download", "ca1"); r.Code != 403 {
		t.Errorf("an archived organization: %d", r.Code)
	}
	e.db.Exec(`update organizations set status = 'active' where id = $1`, w.orgA)
	// A staff download works for any document; no one else gets in.
	if r := e.get("/admin", "/portal/documents/"+hidden+"/download", "pm"); r.Code != 200 || !bytes.Equal(r.Body.Bytes(), samplePDF) {
		t.Errorf("staff download: %d", r.Code)
	}
	for who, want := range map[string]int{"editor": 403, "salesa": 403, "ca1": 403, "": 401} {
		if r := e.get("/admin", "/portal/documents/"+hidden+"/download", who); r.Code != want {
			t.Errorf("staff download as %q: want %d got %d", who, want, r.Code)
		}
	}
	// If the stored file has gone missing, the answer is a plain 404 and nothing about storage.
	key := e.sqlOne(`select storage_key from project_documents where id = $1`, shared)
	_ = e.mem.Delete(nil, key)
	r := e.get("/portal", "/documents/"+shared+"/download", "ca1")
	if r.Code != 404 || strings.Contains(r.Body.String(), key) {
		t.Errorf("a missing file: %d %s", r.Code, r.Body.String())
	}
}

func TestWhatAClientSeesOfDocuments(t *testing.T) {
	e := setup(t)
	w := e.world()
	d := e.addDoc(w.projA, "pm", true, true, "Contract draft")
	e.addDoc(w.projA, "pm", false, false, "Staff only")
	e.addDoc(w.projB, "pm", true, false, "Other client's")
	_, m, raw := e.pdo("GET", "/projects/"+w.projA, "ca2", nil)
	docs := data(m)["documents"].([]any)
	if len(docs) != 1 || docs[0].(map[string]any)["id"] != d || docs[0].(map[string]any)["canApprove"] != true {
		t.Fatalf("an approver sees the one shared document, and may approve it: %v", docs)
	}
	for _, leak := range []string{"Staff only", "Other client", "storage", "sha256", "uploadedBy"} {
		if strings.Contains(string(raw), leak) {
			t.Errorf("leaked to a client: %q", leak)
		}
	}
	_, m, _ = e.pdo("GET", "/projects/"+w.projA, "ca1", nil)
	if docs := data(m)["documents"].([]any); docs[0].(map[string]any)["canApprove"] != false {
		t.Errorf("a plain member may not approve: %v", docs)
	}
	_, sm, _ := e.do("GET", "/portal/projects/"+w.projA, "pm", nil)
	if len(data(sm)["documents"].([]any)) != 2 {
		t.Error("staff see every document, shared or not")
	}
}

// ---- approving, editing, deleting ----

func TestApprovingDocuments(t *testing.T) {
	e := setup(t)
	w := e.world()
	d := e.addDoc(w.projA, "pm", true, true, "Design pack")
	plain := e.addDoc(w.projA, "pm", true, false, "Notes")
	hidden := e.addDoc(w.projA, "pm", false, true, "Not shared yet")
	other := e.addDoc(w.projB, "pm", true, true, "B's pack")
	path := func(id string) string { return "/documents/" + id + "/approve" }

	if c, _, _ := e.pdo("POST", path(d), "", map[string]any{}); c != 401 {
		t.Errorf("signed out: %d", c)
	}
	if c, _, _ := e.pdo("POST", path(d), "ca1", map[string]any{}); c != 403 {
		t.Errorf("a plain member cannot approve: %d", c)
	}
	_, _, a := e.pdo("POST", path(other), "ca2", map[string]any{})
	_, _, b := e.pdo("POST", path("00000000-0000-0000-0000-000000000000"), "ca2", map[string]any{})
	if !bytes.Equal(a, b) {
		t.Errorf("another organization's document looks exactly like a missing one:\n%s\n%s", a, b)
	}
	if c, _, _ := e.pdo("POST", path(hidden), "ca2", map[string]any{}); c != 404 {
		t.Errorf("an unshared document does not exist for a client: %d", c)
	}
	if c, _, _ := e.pdo("POST", path(plain), "ca2", map[string]any{}); c != 409 {
		t.Errorf("a document that needs no approval: %d", c)
	}
	if c, _, _ := e.pdo("POST", path(d), "ca2", map[string]any{"comment": strings.Repeat("x", 1001)}); c != 422 {
		t.Errorf("a long comment: %d", c)
	}
	c, m, raw := e.pdo("POST", path(d), "ca2", map[string]any{"comment": " Approved. "})
	if c != 200 || data(m)["approvedBy"] != "ZZ Approver Client" || data(m)["approvalComment"] != "Approved." || data(m)["approvedAt"] == nil {
		t.Fatalf("approve: %d %s", c, raw)
	}
	if c, _, _ := e.pdo("POST", path(d), "ca2", map[string]any{}); c != 409 {
		t.Errorf("twice: %d", c)
	}
	if e.count(`select count(*) from audit_logs where action = 'portal.document_approved' and client_actor_id = '`+e.ids["ca2"]+`' and actor_id is null`) != 1 {
		t.Error("audited against the client, once")
	}
	// An approved document is a record.
	if c, _, _ := e.do("PATCH", "/portal/documents/"+d, "pm", map[string]any{"title": "Renamed"}); c != 409 {
		t.Errorf("an approved document is locked: %d", c)
	}
	if c, _, _ := e.do("PATCH", "/portal/documents/"+d, "pm", map[string]any{"shared": false}); c != 409 {
		t.Errorf("and cannot be hidden again: %d", c)
	}
	if c, _, _ := e.do("DELETE", "/portal/documents/"+d, "pm", nil); c != 409 {
		t.Errorf("or deleted: %d", c)
	}
}

func TestSimultaneousDocumentApprovalsRecordOnlyOne(t *testing.T) {
	e := setup(t)
	w := e.world()
	d := e.addDoc(w.projA, "pm", true, true, "Pack")
	e.db.Exec(`insert into client_accounts (id, full_name) values ($1,'ZZ Second')`, e.ids["cnew"])
	e.db.Exec(`insert into organization_members (org_id, user_id, role) values ($1,$2,'approver')`, w.orgA, e.ids["cnew"])
	codes := make([]int, 8)
	var wg sync.WaitGroup
	for i := range codes {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			who := "ca2"
			if i%2 == 1 {
				who = "cnew"
			}
			codes[i], _, _ = e.pdo("POST", "/documents/"+d+"/approve", who, map[string]any{})
		}(i)
	}
	wg.Wait()
	ok := 0
	for _, c := range codes {
		if c == 200 {
			ok++
		} else if c != 409 {
			t.Errorf("unexpected %d in %v", c, codes)
		}
	}
	if ok != 1 || e.count(`select count(*) from audit_logs where action = 'portal.document_approved'`) != 1 {
		t.Errorf("exactly one approval wins: %v", codes)
	}
}

func TestEditingAndDeletingDocuments(t *testing.T) {
	e := setup(t)
	w := e.world()
	d := e.addDoc(w.projA, "pm", false, false, "Draft doc")
	if c, m, _ := e.do("PATCH", "/portal/documents/"+d, "pm", map[string]any{"title": "  Final plan ", "description": "v2", "requiresApproval": true, "shared": true}); c != 200 || data(m)["title"] != "Final plan" || data(m)["shared"] != true || data(m)["requiresApproval"] != true {
		t.Fatalf("edit and share: %d %v", c, m)
	}
	if _, cm, _ := e.pdo("GET", "/projects/"+w.projA, "ca1", nil); len(data(cm)["documents"].([]any)) != 1 {
		t.Error("shared: visible to the client")
	}
	if c, m, _ := e.do("PATCH", "/portal/documents/"+d, "pm", map[string]any{"shared": false}); c != 200 || data(m)["shared"] != false {
		t.Errorf("hide again: %d", c)
	}
	if _, cm, _ := e.pdo("GET", "/projects/"+w.projA, "ca1", nil); len(data(cm)["documents"].([]any)) != 0 {
		t.Error("hidden: gone from the client at once")
	}
	for name, body := range map[string]map[string]any{"empty": {}, "empty title": {"title": " "}, "long description": {"description": strings.Repeat("a", 1001)}} {
		if c, _, _ := e.do("PATCH", "/portal/documents/"+d, "pm", body); c != 422 {
			t.Errorf("%s: want 422 got %d", name, c)
		}
	}
	if c, _, _ := e.do("PATCH", "/portal/documents/00000000-0000-0000-0000-000000000000", "pm", map[string]any{"title": "x"}); c != 404 {
		t.Errorf("unknown: %d", c)
	}
	for _, who := range []string{"editor", "salesa", "ca1"} {
		if c, _, _ := e.do("PATCH", "/portal/documents/"+d, who, map[string]any{"title": "x"}); c != 403 {
			t.Errorf("%s cannot edit: %d", who, c)
		}
	}
	key := e.sqlOne(`select storage_key from project_documents where id = $1`, d)
	if c, _, _ := e.do("DELETE", "/portal/documents/"+d, "pm", nil); c != 204 {
		t.Fatalf("delete: %d", c)
	}
	if e.count(`select count(*) from storage_orphans where storage_key = '`+key+`'`) != 1 {
		t.Error("deleting a document queues its stored file for removal, so no file is left behind")
	}
	if c, _, _ := e.do("DELETE", "/portal/documents/"+d, "pm", nil); c != 404 {
		t.Errorf("twice: %d", c)
	}
	e.db.Exec(`delete from storage_orphans where storage_key = $1`, key)
}

// ---- the discussion ----

func TestTheProjectDiscussion(t *testing.T) {
	e := setup(t)
	w := e.world()
	if c, m, raw := e.pdo("POST", "/projects/"+w.projA+"/messages", "ca1", map[string]any{"body": "  Can we move the review to Friday?  "}); c != 201 || data(m)["authorName"] != "ZZ Ann Client" || data(m)["fromStaff"] != false || data(m)["body"] != "Can we move the review to Friday?" {
		t.Fatalf("a client posts: %d %s", c, raw)
	}
	if c, m, _ := e.do("POST", "/portal/projects/"+w.projA+"/messages", "pm", map[string]any{"body": "Yes, Friday works."}); c != 201 || data(m)["fromStaff"] != true || data(m)["authorName"] != "ZZ pm" {
		t.Fatalf("staff reply: %d %v", c, m)
	}
	_, m, _ := e.pdo("GET", "/projects/"+w.projA, "ca2", nil) // a colleague in the same organization sees the thread
	msgs := data(m)["messages"].([]any)
	if len(msgs) != 2 || msgs[0].(map[string]any)["body"] != "Can we move the review to Friday?" || msgs[1].(map[string]any)["fromStaff"] != true {
		t.Errorf("both sides see one thread, oldest first: %v", msgs)
	}
	_, bm, braw := e.pdo("GET", "/projects/"+w.projB, "cb1", nil)
	if len(data(bm)["messages"].([]any)) != 0 || strings.Contains(string(braw), "Friday") {
		t.Error("another organization never sees the thread")
	}
	for name, body := range map[string]string{"empty": " ", "too long": strings.Repeat("a", 3001), "control": "a\x00b"} {
		if c, _, _ := e.pdo("POST", "/projects/"+w.projA+"/messages", "ca1", map[string]any{"body": body}); c != 422 {
			t.Errorf("%s: want 422 got %d", name, c)
		}
	}
	if c, _, _ := e.pdo("POST", "/projects/"+w.projB+"/messages", "ca1", map[string]any{"body": "hi"}); c != 404 {
		t.Errorf("posting to another organization's project: %d", c)
	}
	if c, _, _ := e.pdo("POST", "/projects/"+w.projA+"/messages", "cout", map[string]any{"body": "hi"}); c != 403 {
		t.Errorf("a person with no organization: %d", c)
	}
	if c, _, _ := e.pdo("POST", "/projects/"+w.projA+"/messages", "pm", map[string]any{"body": "hi"}); c != 403 {
		t.Errorf("staff use the staff API: %d", c)
	}
	for _, who := range []string{"editor", "salesa", "ca1"} {
		if c, _, _ := e.do("POST", "/portal/projects/"+w.projA+"/messages", who, map[string]any{"body": "hi"}); c != 403 {
			t.Errorf("%s cannot post as staff: %d", who, c)
		}
	}
	if c, _, _ := e.do("POST", "/portal/projects/00000000-0000-0000-0000-000000000000/messages", "pm", map[string]any{"body": "hi"}); c != 404 {
		t.Errorf("unknown project: %d", c)
	}
	// A removed member can no longer post, and a removed account's old messages keep their author's name.
	e.db.Exec(`update organization_members set is_active = false where user_id = $1`, e.ids["ca1"])
	if c, _, _ := e.pdo("POST", "/projects/"+w.projA+"/messages", "ca1", map[string]any{"body": "hi"}); c != 403 {
		t.Errorf("a removed member: %d", c)
	}
	e.db.Exec(`delete from client_accounts where id = $1`, e.ids["ca1"])
	_, sm, _ := e.do("GET", "/portal/projects/"+w.projA, "pm", nil)
	if sm := data(sm)["messages"].([]any); sm[0].(map[string]any)["authorName"] != "ZZ Ann Client" {
		t.Errorf("the author's name is kept with the message: %v", sm[0])
	}
}

// ---- change requests ----

func TestChangeRequests(t *testing.T) {
	e := setup(t)
	w := e.world()
	c, m, raw := e.pdo("POST", "/projects/"+w.projA+"/change-requests", "ca1", map[string]any{"title": " Add a booking page ", "description": "Patients should book online."})
	if c != 201 || data(m)["status"] != "submitted" || data(m)["requestedBy"] != "ZZ Ann Client" || data(m)["canWithdraw"] != true {
		t.Fatalf("submit: %d %s", c, raw)
	}
	cr := data(m)["id"].(string)
	for name, body := range map[string]map[string]any{"no title": {"title": " ", "description": "x"}, "no description": {"title": "x", "description": ""}, "huge": {"title": "x", "description": strings.Repeat("a", 3001)}} {
		if c, _, _ := e.pdo("POST", "/projects/"+w.projA+"/change-requests", "ca1", body); c != 422 {
			t.Errorf("%s: want 422 got %d", name, c)
		}
	}
	if c, _, _ := e.pdo("POST", "/projects/"+w.projB+"/change-requests", "ca1", map[string]any{"title": "x", "description": "y"}); c != 404 {
		t.Errorf("another organization's project: %d", c)
	}
	_, pm, _ := e.pdo("GET", "/projects/"+w.projA, "ca2", nil)
	if crs := data(pm)["changeRequests"].([]any); len(crs) != 1 || crs[0].(map[string]any)["title"] != "Add a booking page" {
		t.Errorf("the organization's colleagues see it: %v", crs)
	}
	if _, bm, braw := e.pdo("GET", "/projects/"+w.projB, "cb1", nil); len(data(bm)["changeRequests"].([]any)) != 0 || strings.Contains(string(braw), "booking") {
		t.Error("another organization never sees it")
	}
	for _, who := range []string{"editor", "salesa", "ca1", ""} {
		want := 403
		if who == "" {
			want = 401
		}
		if c, _, _ := e.do("PATCH", "/portal/change-requests/"+cr, who, map[string]any{"status": "accepted"}); c != want {
			t.Errorf("%q cannot decide: %d", who, c)
		}
	}
	if c, _, _ := e.do("PATCH", "/portal/change-requests/"+cr, "pm", map[string]any{"status": "declined"}); c != 422 {
		t.Errorf("declining needs a reason: %d", c)
	}
	if c, _, _ := e.do("PATCH", "/portal/change-requests/"+cr, "pm", map[string]any{"status": "withdrawn"}); c != 422 {
		t.Errorf("staff cannot withdraw on the client's behalf: %d", c)
	}
	if c, m, _ := e.do("PATCH", "/portal/change-requests/"+cr, "pm", map[string]any{"status": "under_review", "response": "Looking at the cost."}); c != 200 || data(m)["status"] != "under_review" || data(m)["decidedAt"] != nil {
		t.Errorf("under review: %d %v", c, m)
	}
	if c, m, _ := e.do("PATCH", "/portal/change-requests/"+cr, "pm", map[string]any{"status": "accepted", "response": "Agreed. We will add 5 days."}); c != 200 || data(m)["status"] != "accepted" || data(m)["decidedAt"] == nil || data(m)["staffResponse"] != "Agreed. We will add 5 days." {
		t.Fatalf("accept: %d %v", c, m)
	}
	if c, _, _ := e.do("PATCH", "/portal/change-requests/"+cr, "pm", map[string]any{"status": "declined", "response": "Changed my mind"}); c != 409 {
		t.Errorf("a decision is final: %d", c)
	}
	if c, _, _ := e.pdo("POST", "/change-requests/"+cr+"/withdraw", "ca1", nil); c != 409 {
		t.Errorf("an answered request cannot be withdrawn: %d", c)
	}
	_, vm, _ := e.pdo("GET", "/projects/"+w.projA, "ca1", nil)
	got := data(vm)["changeRequests"].([]any)[0].(map[string]any)
	if got["staffResponse"] != "Agreed. We will add 5 days." || got["canWithdraw"] != false {
		t.Errorf("the client sees the answer: %v", got)
	}
	_, m, _ = e.pdo("POST", "/projects/"+w.projA+"/change-requests", "ca2", map[string]any{"title": "Second idea", "description": "Another change"})
	cr2 := data(m)["id"].(string)
	if c, _, _ := e.pdo("POST", "/change-requests/"+cr2+"/withdraw", "cb1", nil); c != 404 {
		t.Errorf("another organization cannot withdraw it: %d", c)
	}
	if c, m, _ := e.pdo("POST", "/change-requests/"+cr2+"/withdraw", "ca1", nil); c != 200 || data(m)["status"] != "withdrawn" {
		t.Errorf("a colleague in the organization may withdraw: %d %v", c, m)
	}
	if c, _, _ := e.do("PATCH", "/portal/change-requests/"+cr2, "pm", map[string]any{"status": "accepted"}); c != 409 {
		t.Errorf("a withdrawn request cannot be decided: %d", c)
	}
	if c, _, _ := e.pdo("POST", "/change-requests/"+cr2+"/withdraw", "ca1", nil); c != 409 {
		t.Errorf("twice: %d", c)
	}
	if c, _, _ := e.pdo("POST", "/change-requests/00000000-0000-0000-0000-000000000000/withdraw", "ca1", nil); c != 404 {
		t.Errorf("unknown: %d", c)
	}
	var all string
	rows, _ := e.db.Query(`select detail::text from audit_logs where action like 'portal.change_request%' or action like 'portal.document%'`)
	for rows.Next() {
		var s string
		rows.Scan(&s)
		all += s
	}
	rows.Close()
	if !strings.Contains(all, "changeRequestId") {
		t.Error("change requests are audited")
	}
	for _, leak := range []string{"booking", "Patients", "Agreed", "ZZ", "plan.pdf"} {
		if strings.Contains(all, leak) {
			t.Errorf("audit details hold ids only, found %q: %s", leak, all)
		}
	}
}

// ---- notifications ----

func TestNotificationsSayThatSomethingIsNewAndNothingMore(t *testing.T) {
	e := setup(t)
	w := e.world()
	// Two kinds of "gone": a deactivated account (cdead), and a member whose ACCESS was removed although their account is fine (ca1).
	// Each must independently stop emails.
	e.db.Exec(`update organization_members set is_active = false where user_id = $1`, e.ids["ca1"])
	c, m, _ := e.do("POST", "/portal/projects/"+w.projA+"/updates", "pm", map[string]any{"title": "Secret milestone title", "body": "SECRET-BODY-TEXT", "publish": false})
	if c != 201 {
		t.Fatal(c, m)
	}
	time.Sleep(150 * time.Millisecond)
	if n := e.mailCount(); n != 0 {
		t.Fatalf("saving a draft must send nothing: %d emails", n)
	}
	upd := data(m)["id"].(string)
	e.do("PATCH", "/portal/updates/"+upd, "pm", map[string]any{"publish": true})
	got := e.mailTo("zz-ca2@test.local", 1)
	if len(got) != 1 {
		t.Fatalf("the active member should be told once: %v", got)
	}
	if !strings.Contains(got[0], "ZZ Project A") || !strings.Contains(got[0], "https://site.test/portal/projects/"+w.projA) || !strings.Contains(got[0], "progress update was published") {
		t.Errorf("the email names the project, links to it and says what happened: %s", got[0])
	}
	for _, secret := range []string{"Secret milestone title", "SECRET-BODY-TEXT"} {
		if strings.Contains(got[0], secret) {
			t.Errorf("an email must never carry what a person wrote: %q", secret)
		}
	}
	for _, who := range []string{"zz-ca1@test.local", "zz-cb1@test.local", "zz-cdead@test.local", "zz-cout@test.local", "zz-pm@test.local"} {
		if got := e.mailTo(who, 0); len(got) != 0 {
			t.Errorf("%s must not be told (removed member, other organization, deactivated account, outsider, staff): %v", who, got)
		}
	}
	before := e.mailCount()
	e.do("PATCH", "/portal/updates/"+upd, "pm", map[string]any{"title": "Edited title"}) // an edit is not news
	time.Sleep(150 * time.Millisecond)
	if e.mailCount() != before {
		t.Error("editing an already published update sends nothing")
	}
}

func TestNotificationsForApprovalsDocumentsAndMessages(t *testing.T) {
	e := setup(t)
	w := e.world()
	e.do("PATCH", "/portal/milestones/"+w.msPlain, "pm", map[string]any{"requiresApproval": true, "status": "awaiting_approval"})
	if got := e.mailTo("zz-ca2@test.local", 1); len(got) != 1 || !strings.Contains(got[0], "milestone is waiting for your approval") {
		t.Errorf("milestone awaiting approval: %v", got)
	}
	e.addDoc(w.projA, "pm", true, false, "Plain doc")
	e.addDoc(w.projA, "pm", true, true, "Needs sign-off")
	e.addDoc(w.projA, "pm", false, false, "Hidden doc")
	time.Sleep(200 * time.Millisecond)
	got := e.mailTo("zz-ca1@test.local", 3)
	joined := strings.Join(got, "\n---\n")
	if len(got) != 3 || !strings.Contains(joined, "A document was shared with you") || !strings.Contains(joined, "A document is waiting for your approval") || strings.Contains(joined, "Plain doc") || strings.Contains(joined, "Needs sign-off") || strings.Contains(joined, "plan.pdf") {
		t.Errorf("clients hear about shared documents (not hidden ones) without seeing their names: %d %s", len(got), joined)
	}
	e.do("POST", "/portal/projects/"+w.projA+"/messages", "pm", map[string]any{"body": "Hello from the team"})
	if got := e.mailTo("zz-ca1@test.local", 4); len(got) != 4 || !strings.Contains(strings.Join(got, ""), "The project team posted a message") || strings.Contains(strings.Join(got, ""), "Hello from the team") {
		t.Errorf("staff message: %d", len(got))
	}
	before := len(e.mailTo("zz-ca1@test.local", 0))
	e.pdo("POST", "/projects/"+w.projA+"/messages", "ca1", map[string]any{"body": "Client private words"})
	pm := e.mailTo("zz-pm@test.local", 1)
	if len(pm) != 1 || !strings.Contains(pm[0], "A client posted a message") || !strings.Contains(pm[0], "https://site.test/admin/clients/projects/"+w.projA) || strings.Contains(pm[0], "Client private words") {
		t.Errorf("the project manager is told, with a link, without the words: %v", pm)
	}
	if after := len(e.mailTo("zz-ca1@test.local", 0)); after != before {
		t.Error("a client's own message does not email the clients")
	}
	e.pdo("POST", "/milestones/"+w.msApprove+"/approve", "ca2", map[string]any{})
	e.pdo("POST", "/projects/"+w.projA+"/change-requests", "ca1", map[string]any{"title": "T", "description": "D"})
	if pm := e.mailTo("zz-pm@test.local", 3); len(pm) != 3 {
		t.Errorf("message, approval and change request: %d", len(pm))
	}
	e.db.Exec(`update client_projects set manager_id = null where id = $1`, w.projA)
	e.pdo("POST", "/projects/"+w.projA+"/messages", "ca2", map[string]any{"body": "Anyone there?"})
	if got := e.mailTo("team@test.local", 1); len(got) != 1 {
		t.Errorf("fallback recipients: %v", got)
	}
	_, cm, _ := e.pdo("GET", "/projects/"+w.projA, "ca1", nil)
	cr := data(cm)["changeRequests"].([]any)[0].(map[string]any)["id"].(string)
	n := len(e.mailTo("zz-ca1@test.local", 0))
	e.do("PATCH", "/portal/change-requests/"+cr, "pm", map[string]any{"status": "under_review"})
	time.Sleep(150 * time.Millisecond)
	if len(e.mailTo("zz-ca1@test.local", 0)) != n {
		t.Error("under review is not an answer, so nobody is emailed")
	}
	e.do("PATCH", "/portal/change-requests/"+cr, "pm", map[string]any{"status": "accepted", "response": "OK"})
	if got := e.mailTo("zz-ca1@test.local", n+1); len(got) != n+1 || !strings.Contains(got[len(got)-1], "Your change request has an answer") {
		t.Errorf("decision email: %d", len(got))
	}
}

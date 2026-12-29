package inquiry

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/primus-solutions/api/internal/attachment"
)

const (
	idA = "11111111-1111-4111-8111-111111111111"
	idB = "22222222-2222-4222-8222-222222222222"
)

func body(ids string) string {
	return `{"fullName":"Amina Otieno","email":"amina@example.com","description":"We need a customer portal for our SME.","consent":true,"attachmentIds":` + ids + `}`
}

func TestAttachmentIdsAreCheckedForShape(t *testing.T) {
	in := valid()
	in.AttachmentIDs = []string{idA, idB}
	if e := Validate(in); len(e) != 0 {
		t.Fatalf("two well formed ids are fine, got %v", e)
	}
	for name, ids := range map[string][]string{
		"not an id":         {"../../etc/passwd"},
		"upper case":        {"AAAAAAAA-AAAA-4AAA-8AAA-AAAAAAAAAAAA"},
		"an empty string":   {""},
		"the same id twice": {idA, idA},
		"too many":          {idA, idB, "33333333-3333-4333-8333-333333333333", "44444444-4444-4444-8444-444444444444", "55555555-5555-4555-8555-555555555555", "66666666-6666-4666-8666-666666666666", "77777777-7777-4777-8777-777777777777", "88888888-8888-4888-8888-888888888888", "99999999-9999-4999-8999-999999999999", "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa", "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"},
	} {
		in := valid()
		in.AttachmentIDs = ids
		if Validate(in)["attachmentIds"] == "" {
			t.Errorf("%s must be refused", name)
		}
	}
}

type failingStore struct{ err error }

func (f failingStore) Save(Record) error { return f.err }

func TestTheOperatorsLimitOnAttachmentsIsEnforced(t *testing.T) {
	store := &MemoryStore{}
	// Attachments off (the default): any listed file is refused, and nothing is saved.
	h := Handler{Store: store, Log: quiet()}
	rr := post(h, body(`["`+idA+`"]`))
	if rr.Code != http.StatusUnprocessableEntity || !strings.Contains(rr.Body.String(), "attachmentIds") || store.Count() != 0 {
		t.Fatalf("attachments off: code=%d count=%d body=%s", rr.Code, store.Count(), rr.Body.String())
	}
	// No attachments at all still works when they are off.
	if rr := post(h, body(`[]`)); rr.Code != http.StatusCreated {
		t.Fatalf("an empty list must be fine when attachments are off: %d", rr.Code)
	}
	// On, with a limit of one.
	h.MaxAttachments = 1
	if rr := post(h, body(`["`+idA+`","`+idB+`"]`)); rr.Code != http.StatusUnprocessableEntity || !strings.Contains(rr.Body.String(), "up to 1 files") {
		t.Fatalf("over the limit must be refused: %d %s", rr.Code, rr.Body.String())
	}
	if rr := post(h, body(`["`+idA+`"]`)); rr.Code != http.StatusCreated {
		t.Fatalf("within the limit must be accepted: %d %s", rr.Code, rr.Body.String())
	}
}

func TestAnUnusableAttachmentIsAFieldErrorNotAServerError(t *testing.T) {
	h := Handler{Store: failingStore{err: ErrAttachments}, Log: quiet(), MaxAttachments: 3}
	rr := post(h, body(`["`+idA+`"]`))
	if rr.Code != http.StatusUnprocessableEntity || !strings.Contains(rr.Body.String(), `"attachmentIds"`) || !strings.Contains(rr.Body.String(), "attach it again") {
		t.Fatalf("an expired or used file must say so on the attachments field: %d %s", rr.Code, rr.Body.String())
	}
	h.Store = failingStore{err: errors.New("connection refused: db.internal:5432")}
	rr = post(h, body(`[]`))
	if rr.Code != http.StatusInternalServerError || strings.Contains(rr.Body.String(), "db.internal") {
		t.Fatalf("other failures stay generic: %d %s", rr.Code, rr.Body.String())
	}
}

func TestTheTeamEmailMentionsAttachmentsWithoutNamingOrLinkingThem(t *testing.T) {
	for n, want := range map[int]string{0: "", 1: "attached 1 file", 2: "attached 2 files"} {
		fs := &fakeSender{}
		in := Input{FullName: "Amina", Email: "a@example.com", Description: "Details here."}
		for i := 0; i < n; i++ {
			in.AttachmentIDs = append(in.AttachmentIDs, idA)
		}
		EmailNotifier{Sender: fs, NotifyTo: "team@example.com", Log: quiet()}.Notify(Record{Reference: "PM-1", Input: in})
		team, client := fs.msgs[1].Text, fs.msgs[0].Text
		if want == "" && strings.Contains(team, "attached") || want != "" && !strings.Contains(team, want) {
			t.Errorf("n=%d: team email %q", n, team)
		}
		if strings.Contains(team, idA) || strings.Contains(client, "attached") || strings.Contains(team, "http") {
			t.Errorf("n=%d: no ids or links in email, and the client email stays unchanged: %q / %q", n, team, client)
		}
	}
}

// ----- with a real database -----

func pending(t *testing.T, db *sql.DB, name string, expires string) string {
	t.Helper()
	var id string
	err := db.QueryRow(`insert into inquiry_attachments (storage_key, display_name, kind, content_type, size_bytes, sha256, expires_at)
		values ($1,$2,'pdf','application/pdf',10,repeat('a',64), now() + $3::interval) returning id`,
		attachment.NewKey("pdf"), name, expires).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestSavingAnInquiryAttachesItsFilesAllOrNothing(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	s, err := NewPGStore(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	clean := func() {
		s.DB.Exec(`delete from project_inquiries where full_name = 'ZZ Attach'`)
		s.DB.Exec(`delete from inquiry_attachments where display_name like 'zz-%'`)
	}
	clean()
	t.Cleanup(clean)
	rec := func(ids ...string) Record {
		return Record{Reference: fmt.Sprintf("ZZ-%d", time.Now().UnixNano()), CreatedAt: time.Now().UTC(),
			Input: Input{FullName: "ZZ Attach", Email: "zz@test.local", Description: "Integration test inquiry text.", Consent: true, AttachmentIDs: ids}}
	}
	inquiries := func() (n int) {
		s.DB.QueryRow(`select count(*) from project_inquiries where full_name = 'ZZ Attach'`).Scan(&n)
		return
	}

	a, b := pending(t, s.DB, "zz-a.pdf", "1 hour"), pending(t, s.DB, "zz-b.pdf", "1 hour")
	good := rec(a, b)
	if err := s.Save(good); err != nil {
		t.Fatal(err)
	}
	var n int
	s.DB.QueryRow(`select count(*) from inquiry_attachments a join project_inquiries i on i.id = a.inquiry_id where i.reference = $1 and a.claimed_at is not null`, good.Reference).Scan(&n)
	if n != 2 {
		t.Fatalf("both files must be attached to the saved inquiry, got %d", n)
	}

	// An attachment that is already used: the inquiry must NOT be saved at all.
	before := inquiries()
	if err := s.Save(rec(a)); !errors.Is(err, ErrAttachments) {
		t.Fatalf("a used file must give ErrAttachments, got %v", err)
	}
	if inquiries() != before {
		t.Fatal("an inquiry whose attachment is unusable must not be saved without it")
	}
	// An expired one, and a good one alongside it: neither is attached, and no inquiry is saved.
	fresh, stale := pending(t, s.DB, "zz-c.pdf", "1 hour"), pending(t, s.DB, "zz-d.pdf", "-1 minute")
	if err := s.Save(rec(fresh, stale)); !errors.Is(err, ErrAttachments) {
		t.Fatalf("an expired file must give ErrAttachments, got %v", err)
	}
	var stillPending int
	s.DB.QueryRow(`select count(*) from inquiry_attachments where id = $1 and inquiry_id is null`, fresh).Scan(&stillPending)
	if inquiries() != before || stillPending != 1 {
		t.Fatalf("a refused save must change nothing: inquiries %d->%d, good file pending=%d", before, inquiries(), stillPending)
	}
	// And an inquiry with no attachments is unaffected.
	if err := s.Save(rec()); err != nil {
		t.Fatal(err)
	}
}

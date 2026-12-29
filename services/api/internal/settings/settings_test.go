package settings

import (
	"context"
	"database/sql"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	_ "github.com/lib/pq"
)

func testDB(t *testing.T) *sql.DB {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	db, err := sql.Open("postgres", url)
	if err != nil {
		t.Fatal(err)
	}
	clean := func() { _, _ = db.Exec(`delete from site_settings where key in ('company','notifications')`) }
	clean()
	t.Cleanup(func() { clean(); db.Close() })
	return db
}

func TestPlainAddress(t *testing.T) {
	for _, ok := range []string{"hello@example.com", "a.b+c@sub.example.co.ke"} {
		if !PlainAddress(ok) {
			t.Errorf("%q should be accepted", ok)
		}
	}
	for _, bad := range []string{"", "no-at-sign", "a@b", "a@b.", "Name <a@b.com>", "a@b.com, c@d.com", "a@b.com\nBcc: x@y.com", "a @b.com", "\"x\"@b.com", "a@b.com\r", strings.Repeat("a", 200) + "@b.com"} {
		if PlainAddress(bad) {
			t.Errorf("%q should be refused", bad)
		}
	}
}

func TestCompanyValidation(t *testing.T) {
	good := Company{Email: " hello@example.com ", Phone: "+254 700 000000", Address: "1 Example Road\nMombasa", Social: Social{"https://www.linkedin.com/company/primus", "https://github.com/primus", "https://x.com/primus"}}
	if bad := good.Clean(); len(bad) != 0 {
		t.Fatalf("a good set was refused: %v", bad)
	}
	if good.Email != "hello@example.com" {
		t.Errorf("not trimmed: %q", good.Email)
	}
	if bad := (&Company{}).Clean(); len(bad) != 0 {
		t.Errorf("an empty set must be fine (nothing is invented): %v", bad)
	}
	cases := map[string]Company{
		"email":           {Email: "not an email"},
		"phone":           {Phone: "call me maybe"},
		"address":         {Address: "a\x00b"},
		"social.linkedin": {Social: Social{LinkedIn: "javascript:alert(1)"}},
	}
	for field, c := range cases {
		c := c
		if bad := c.Clean(); bad[field] == "" {
			t.Errorf("%s: expected a message, got %v", field, bad)
		}
	}
	for name, s := range map[string]Social{
		"http not https":    {LinkedIn: "http://linkedin.com/in/x"},
		"wrong network":     {LinkedIn: "https://github.com/x"},
		"look-alike host":   {GitHub: "https://github.com.evil.example/x"},
		"suffix trick":      {GitHub: "https://evilgithub.com/x"},
		"credentials":       {X: "https://user:pw@x.com/p"},
		"port":              {X: "https://x.com:8443/p"},
		"data url":          {LinkedIn: "data:text/html,x"},
		"protocol relative": {GitHub: "//github.com/x"},
		"too long":          {X: "https://x.com/" + strings.Repeat("a", 300)},
	} {
		c := Company{Social: s}
		if bad := c.Clean(); len(bad) == 0 {
			t.Errorf("%s should be refused: %+v", name, s)
		}
	}
	tooManyLines := Company{Address: "1\n2\n3\n4\n5"}
	if bad := tooManyLines.Clean(); bad["address"] == "" {
		t.Error("five lines should be refused")
	}
	tw := Company{Social: Social{X: "https://twitter.com/primus"}}
	if bad := tw.Clean(); len(bad) != 0 {
		t.Errorf("twitter.com is still a valid X address: %v", bad)
	}
}

func TestNotificationsValidation(t *testing.T) {
	n := Notifications{Recipients: []string{" Sales@Example.com ", "sales@example.com", "", "ops@example.com"}}
	if bad := n.Clean(); len(bad) != 0 {
		t.Fatal(bad)
	}
	if len(n.Recipients) != 2 || n.Recipients[0] != "sales@example.com" {
		t.Errorf("lower-cased and de-duplicated expected: %v", n.Recipients)
	}
	for name, list := range map[string][]string{
		"not an address": {"nope"},
		"header attack":  {"a@b.com\nBcc: evil@x.com"},
		"two in one":     {"a@b.com,c@d.com"},
		"too many":       {"1@x.com", "2@x.com", "3@x.com", "4@x.com", "5@x.com", "6@x.com"},
	} {
		n := Notifications{Recipients: list}
		if bad := n.Clean(); bad["recipients"] == "" {
			t.Errorf("%s should be refused", name)
		}
	}
}

func TestParseList(t *testing.T) {
	got := ParseList("A@x.com, b@x.com; junk  c@x.com\n")
	if strings.Join(got, "|") != "a@x.com|b@x.com|c@x.com" {
		t.Errorf("got %v", got)
	}
	if len(ParseList("")) != 0 {
		t.Error("empty setting gives no recipients")
	}
}

func TestCompanyRoundTripAndHostileRow(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	if c, err := LoadCompany(ctx, db); err != nil || c != (Company{}) {
		t.Fatalf("nothing saved should give an empty company: %+v %v", c, err)
	}
	want := Company{Email: "hello@example.com", Phone: "+254 700 000000", Social: Social{GitHub: "https://github.com/primus"}}
	if err := SaveCompany(ctx, db, want); err != nil {
		t.Fatal(err)
	}
	if got, _ := LoadCompany(ctx, db); got != want {
		t.Fatalf("round trip: %+v", got)
	}
	// Someone edits the table directly with bad values: each bad field is dropped, the good ones survive.
	_, err := db.Exec(`update site_settings set value = $1 where key = 'company'`, `{"email":"hello@example.com","phone":"<script>","address":"ok","social":{"linkedin":"javascript:alert(1)","github":"https://github.com/primus","x":"http://x.com/p"}}`)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := LoadCompany(ctx, db)
	if got.Phone != "" || got.Social.LinkedIn != "" || got.Social.X != "" {
		t.Errorf("hostile values must be dropped on read: %+v", got)
	}
	if got.Email != "hello@example.com" || got.Address != "ok" || got.Social.GitHub == "" {
		t.Errorf("valid values must survive: %+v", got)
	}
	_, _ = db.Exec(`update site_settings set value = '"just a string"' where key = 'company'`)
	if c, err := LoadCompany(ctx, db); err != nil || c != (Company{}) {
		t.Errorf("unreadable data gives an empty company, not an error: %+v %v", c, err)
	}
}

func TestRecipientsPriorityAndFallback(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	if got := Recipients(ctx, db, "env@example.com"); len(got) != 1 || got[0] != "env@example.com" {
		t.Errorf("with nothing saved the deployment setting is used: %v", got)
	}
	if err := SaveNotifications(ctx, db, Notifications{Recipients: []string{"a@example.com", "b@example.com"}}); err != nil {
		t.Fatal(err)
	}
	if got := Recipients(ctx, db, "env@example.com"); strings.Join(got, ",") != "a@example.com,b@example.com" {
		t.Errorf("the saved list wins: %v", got)
	}
	if err := SaveNotifications(ctx, db, Notifications{Recipients: []string{}}); err != nil {
		t.Fatal(err)
	}
	if got := Recipients(ctx, db, "env@example.com"); len(got) != 1 {
		t.Errorf("an empty saved list means the deployment setting again: %v", got)
	}
	_, _ = db.Exec(`update site_settings set value = '{"recipients":["good@example.com","bad address"]}' where key='notifications'`)
	if got := Recipients(ctx, db, "env@example.com"); len(got) != 1 || got[0] != "env@example.com" {
		t.Errorf("a damaged saved list is ignored as a whole: %v", got)
	}
	if got := Recipients(ctx, nil, "x@example.com"); len(got) != 1 {
		t.Errorf("no database: deployment setting: %v", got)
	}
	if got := Recipients(ctx, nil, ""); len(got) != 0 {
		t.Errorf("nothing configured anywhere: no recipients, no error: %v", got)
	}
}

func TestPublicHandlerNeverShowsRecipients(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	_ = SaveCompany(ctx, db, Company{Email: "hello@example.com"})
	_ = SaveNotifications(ctx, db, Notifications{Recipients: []string{"secret-inbox@example.com"}})
	rec := httptest.NewRecorder()
	Handler{DB: db, Log: slog.Default()}.Company(rec, httptest.NewRequest(http.MethodGet, "/site/company", nil))
	if rec.Code != 200 {
		t.Fatalf("status %d", rec.Code)
	}
	body := rec.Body.String()
	if strings.Contains(body, "secret-inbox") || strings.Contains(body, "recipients") {
		t.Fatalf("recipients leaked into the public response: %s", body)
	}
	var out struct{ Data Company }
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || out.Data.Email != "hello@example.com" {
		t.Fatalf("%s %v", body, err)
	}
	if rec.Header().Get("Cache-Control") != "public, max-age=60" {
		t.Errorf("cache header: %q", rec.Header().Get("Cache-Control"))
	}
}

func TestPublicHandlerWithoutDatabaseIsEmptyNotAnError(t *testing.T) {
	rec := httptest.NewRecorder()
	Handler{Log: slog.Default()}.Company(rec, httptest.NewRequest(http.MethodGet, "/site/company", nil))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"email":""`) {
		t.Fatalf("%d %s", rec.Code, rec.Body.String())
	}
}

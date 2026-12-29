package admin

import (
	"fmt"
	"strings"
	"testing"
)

type conv struct{ id, session string }

// seedConversation inserts a saved conversation directly (the recording itself is tested in the assistant package).
func seedConversation(t *testing.T, e *env, key string, escalated bool, ageDays int, expiresInDays int, visitor string) conv {
	t.Helper()
	session := "zzconv" + key + strings.Repeat("x", 20)
	var id string
	if err := e.db.QueryRow(`insert into assistant_conversations (session_id, started_at, last_message_at, expires_at, message_count, escalated)
		values ($1, now() - make_interval(days => $2), now() - make_interval(days => $2), now() + make_interval(days => $3), 4, $4) returning id`,
		session, ageDays, expiresInDays, escalated).Scan(&id); err != nil {
		t.Fatal(err)
	}
	for i, m := range []struct{ role, text string }{{"visitor", visitor}, {"assistant", "Reply to: " + key}, {"visitor", "second " + key}, {"assistant", "second reply"}} {
		mode := any(nil)
		if m.role == "assistant" {
			mode = "ai"
		}
		if _, err := e.db.Exec(`insert into assistant_messages (conversation_id, role, content, mode, created_at) values ($1,$2,$3,$4, now() + make_interval(secs => $5))`, id, m.role, m.text, mode, i); err != nil {
			t.Fatal(err)
		}
	}
	return conv{id, session}
}

func withConversations(t *testing.T) (*env, map[string]conv) {
	e := setup(t)
	clean := func() { _, _ = e.db.Exec(`delete from assistant_conversations where session_id like 'zzconv%'`) }
	clean()
	t.Cleanup(clean)
	cs := map[string]conv{
		"alpha":   seedConversation(t, e, "alpha", false, 1, 29, "We need a <script>alert(1)</script> portal for 100% of clinics_all"),
		"beta":    seedConversation(t, e, "beta", true, 2, 28, "What would this cost?"),
		"expired": seedConversation(t, e, "expired", false, 40, -1, "Old expired chat about hospitals"),
		"long":    seedConversation(t, e, "long", false, 3, 27, strings.Repeat("long text ", 60)),
	}
	return e, cs
}

func auditCount(t *testing.T, e *env, action, id string) int {
	t.Helper()
	var n int
	if err := e.db.QueryRow(`select count(*) from audit_logs where action = $1 and entity_id = $2`, action, id).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestConversationAccessControl(t *testing.T) {
	e, cs := withConversations(t)
	id := cs["alpha"].id
	cases := []struct {
		method, path, who string
		want              int
	}{
		{"GET", "/conversations", "", 401}, {"GET", "/conversations/" + id, "", 401}, {"GET", "/conversations/summary", "", 401},
		{"GET", "/conversations", "client", 403}, {"GET", "/conversations/" + id, "client", 403},
		{"GET", "/conversations", "inactive", 403}, {"GET", "/conversations", "editor", 403}, {"GET", "/conversations/" + id, "editor", 403},
		{"GET", "/conversations/summary", "editor", 403},
		{"POST", "/conversations/" + id + "/erase", "", 401}, {"POST", "/conversations/" + id + "/erase", "client", 403},
		{"POST", "/conversations/" + id + "/erase", "editor", 403}, {"POST", "/conversations/" + id + "/erase", "salesa", 403},
		{"GET", "/conversations", "salesa", 200}, {"GET", "/conversations/" + id, "salesa", 200},
		{"GET", "/conversations", "admin", 200}, {"GET", "/conversations", "owner", 200}, {"GET", "/conversations/summary", "salesb", 200},
	}
	for _, c := range cases {
		if code, _, _ := e.do(c.method, c.path, c.who, nil); code != c.want {
			t.Errorf("%s %s as %q: got %d, want %d", c.method, c.path, c.who, code, c.want)
		}
	}
	var n int
	_ = e.db.QueryRow(`select count(*) from assistant_conversations where id = $1`, id).Scan(&n)
	if n != 1 {
		t.Error("a refused erase must leave the conversation in place")
	}
}

func TestListConversations(t *testing.T) {
	e, cs := withConversations(t)
	ids := func(path string) map[string]bool {
		code, m, _ := e.do("GET", path, "salesa", nil)
		if code != 200 {
			t.Fatalf("%s: %d %v", path, code, m)
		}
		out := map[string]bool{}
		for _, r := range list(m) {
			out[r.(map[string]any)["id"].(string)] = true
		}
		return out
	}
	all := ids("/conversations")
	for _, k := range []string{"alpha", "beta", "long"} {
		if !all[cs[k].id] {
			t.Errorf("%s should be listed", k)
		}
	}
	if all[cs["expired"].id] {
		t.Error("an expired conversation must be hidden even before the purge runs")
	}
	if esc := ids("/conversations?escalated=true"); !esc[cs["beta"].id] || esc[cs["alpha"].id] {
		t.Errorf("escalated filter wrong: %v", esc)
	}
	if s := ids("/conversations?q=PORTAL"); !s[cs["alpha"].id] || s[cs["beta"].id] {
		t.Errorf("search should be case-insensitive: %v", s)
	}
	if s := ids("/conversations?q=" + "100%25"); !s[cs["alpha"].id] || len(s) != 1 {
		t.Errorf("a percent sign must be matched literally: %v", s)
	}
	if s := ids("/conversations?q=clinics_all"); !s[cs["alpha"].id] || len(s) != 1 {
		t.Errorf("an underscore must be matched literally: %v", s)
	}
	if s := ids("/conversations?q=" + "%25"); !s[cs["alpha"].id] || len(s) != 1 {
		t.Errorf("a lone percent is a literal character (only the chat containing one), not a wildcard: %v", s)
	}
	if s := ids("/conversations?q=hospitals"); len(s) != 0 {
		t.Errorf("search must not reveal expired conversations: %v", s)
	}
	if s := ids("/conversations?q=" + "x%27%3Bdrop%20table%20assistant_messages%3B--"); len(s) != 0 {
		t.Errorf("injection text is just text: %v", s)
	}
	for _, bad := range []string{"/conversations?escalated=false", "/conversations?escalated=1", "/conversations?q=" + strings.Repeat("a", 101)} {
		if code, _, _ := e.do("GET", bad, "salesa", nil); code != 422 {
			t.Errorf("%s: got %d, want 422", bad, code)
		}
	}

	code, m, _ := e.do("GET", "/conversations?pageSize=1&page=2", "owner", nil)
	meta, _ := m["meta"].(map[string]any)
	if code != 200 || len(list(m)) != 1 || meta["pageSize"].(float64) != 1 || meta["total"].(float64) < 3 {
		t.Errorf("pagination: %d %v", code, m)
	}
	_, m, _ = e.do("GET", "/conversations", "owner", nil)
	for _, r := range list(m) {
		row := r.(map[string]any)
		if row["id"] == cs["long"].id {
			if p := row["preview"].(string); len([]rune(p)) > 160 || !strings.HasPrefix(p, "long text") {
				t.Errorf("preview should be the first visitor message, at most 160 characters: %q", p)
			}
		}
	}
}

func TestViewingAConversationIsAudited(t *testing.T) {
	e, cs := withConversations(t)
	id := cs["alpha"].id
	code, m, raw := e.do("GET", "/conversations/"+id, "salesa", nil)
	if code != 200 {
		t.Fatalf("%d %v", code, m)
	}
	msgs := data(m)["messages"].([]any)
	if len(msgs) != 4 {
		t.Fatalf("want 4 messages, got %d", len(msgs))
	}
	first, last := msgs[0].(map[string]any), msgs[3].(map[string]any)
	if first["role"] != "visitor" || last["role"] != "assistant" || last["mode"] != "ai" || !strings.Contains(first["content"].(string), "<script>") {
		t.Errorf("messages must come back in order and unaltered (the page escapes them): %v / %v", first, last)
	}
	if !strings.Contains(string(raw), `"escalated":false`) {
		t.Errorf("conversation summary missing: %s", raw)
	}
	if n := auditCount(t, e, "assistant.conversation_viewed", id); n != 1 {
		t.Fatalf("viewing must write exactly one audit record, got %d", n)
	}
	var actor, detail string
	if err := e.db.QueryRow(`select actor_id::text, detail::text from audit_logs where action = 'assistant.conversation_viewed' and entity_id = $1`, id).Scan(&actor, &detail); err != nil {
		t.Fatal(err)
	}
	if actor != e.ids["salesa"] {
		t.Errorf("audit should name the viewer, got %s", actor)
	}
	if strings.Contains(detail, "portal") || strings.Contains(detail, "script") {
		t.Errorf("the audit record must not contain visitor text: %s", detail)
	}
	// Listing does not count as viewing.
	e.do("GET", "/conversations", "salesb", nil)
	if n := auditCount(t, e, "assistant.conversation_viewed", id); n != 1 {
		t.Errorf("listing must not write view records, got %d", n)
	}
}

func TestMissingOrExpiredConversationIsNotFound(t *testing.T) {
	e, cs := withConversations(t)
	for _, p := range []string{"/conversations/" + cs["expired"].id, "/conversations/00000000-0000-0000-0000-000000000000", "/conversations/not-a-uuid", "/conversations/..%2F..%2Fleads"} {
		if code, _, _ := e.do("GET", p, "owner", nil); code != 404 {
			t.Errorf("%s: got %d, want 404", p, code)
		}
	}
	if n := auditCount(t, e, "assistant.conversation_viewed", cs["expired"].id); n != 0 {
		t.Error("nothing was shown, so nothing should be audited")
	}
}

func TestEraseConversation(t *testing.T) {
	e, cs := withConversations(t)
	id := cs["beta"].id
	if code, _, _ := e.do("POST", "/conversations/"+id+"/erase", "admin", nil); code != 200 {
		t.Fatalf("erase: %d", code)
	}
	var n int
	_ = e.db.QueryRow(`select count(*) from assistant_conversations where id = $1`, id).Scan(&n)
	var msgs int
	_ = e.db.QueryRow(`select count(*) from assistant_messages where conversation_id = $1`, id).Scan(&msgs)
	if n != 0 || msgs != 0 {
		t.Errorf("conversation and messages must both be gone: %d %d", n, msgs)
	}
	if c := auditCount(t, e, "assistant.conversation_erased", id); c != 1 {
		t.Errorf("erasing must be audited once, got %d", c)
	}
	var detail string
	_ = e.db.QueryRow(`select detail::text from audit_logs where action = 'assistant.conversation_erased' and entity_id = $1`, id).Scan(&detail)
	if strings.Contains(detail, "cost") || !strings.Contains(detail, `"messages": 4`) && !strings.Contains(detail, `"messages":4`) {
		t.Errorf("audit should record only the count: %s", detail)
	}
	if code, _, _ := e.do("POST", "/conversations/"+id+"/erase", "owner", nil); code != 404 {
		t.Errorf("erasing twice: got %d, want 404", code)
	}
	if code, _, _ := e.do("GET", "/conversations/"+id, "owner", nil); code != 404 {
		t.Errorf("an erased conversation must be gone: %d", code)
	}
	if code, _, _ := e.do("POST", "/conversations/not-a-uuid/erase", "owner", nil); code != 404 {
		t.Errorf("bad id: %d", code)
	}
	// Other conversations are untouched.
	if code, _, _ := e.do("GET", "/conversations/"+cs["alpha"].id, "owner", nil); code != 200 {
		t.Errorf("another conversation was affected: %d", code)
	}
}

func TestConversationSummary(t *testing.T) {
	e, _ := withConversations(t)
	code, m, _ := e.do("GET", "/conversations/summary", "salesa", nil)
	d := data(m)
	if code != 200 || d["saving"] != false || d["retentionDays"].(float64) != 0 {
		t.Fatalf("saving is off in this test setup: %d %v", code, m)
	}
	var want int
	_ = e.db.QueryRow(`select count(*) from assistant_conversations where expires_at > now()`).Scan(&want)
	if got := int(d["total"].(float64)); got != want || got < 3 {
		t.Errorf("total = %d, want %d (expired excluded)", got, want)
	}
	_ = fmt.Sprint()
}

package admin

import (
	"fmt"
	"strings"
	"testing"

	"github.com/primus-solutions/api/internal/consult"
)

func seedConsultation(t *testing.T, e *env, n int, status, startExpr string) string {
	t.Helper()
	var id string
	err := e.db.QueryRow(fmt.Sprintf(`insert into consultation_requests (reference, full_name, email, timezone, preferred_start, status, topic)
		values ($1,$2,$3,'Europe/London',%s,$4,'A portal') returning id`, startExpr), fmt.Sprintf("ZZ-C%d", n), fmt.Sprintf("ZZ Cons %d", n), fmt.Sprintf("zz-cons%d@test.local", n), status).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestConsultationAccess(t *testing.T) {
	e := setup(t)
	id := seedConsultation(t, e, 1, "requested", "now() + interval '3 days'")
	for who, want := range map[string]int{"": 401, "client": 403, "editor": 403, "salesa": 200, "admin": 200, "owner": 200} {
		if c, _, _ := e.do("GET", "/consultations", who, nil); c != want {
			t.Errorf("%q list: want %d got %d", who, want, c)
		}
	}
	for who, want := range map[string]int{"": 401, "client": 403, "editor": 403, "salesa": 200} {
		if c, _, _ := e.do("PATCH", "/consultations/"+id, who, map[string]any{"status": "confirmed"}); c != want {
			t.Errorf("%q confirm: want %d got %d", who, want, c)
		}
	}
	for who, want := range map[string]int{"": 401, "client": 403, "editor": 403, "salesa": 403, "admin": 200, "owner": 200} {
		if c, _, _ := e.do("GET", "/consultations/availability", who, nil); c != want {
			t.Errorf("%q availability: want %d got %d", who, want, c)
		}
	}
	if c, _, _ := e.do("PUT", "/consultations/availability", "salesa", consult.DefaultConfig()); c != 403 {
		t.Errorf("sales must not open or close booking: %d", c)
	}
}

func TestConsultationListFilters(t *testing.T) {
	e := setup(t)
	seedConsultation(t, e, 1, "requested", "now() + interval '5 days'")
	seedConsultation(t, e, 2, "confirmed", "now() + interval '2 days'")
	seedConsultation(t, e, 3, "cancelled", "now() + interval '1 day'")
	seedConsultation(t, e, 4, "requested", "now() - interval '3 days'")
	names := func(q string) []string {
		_, m, _ := e.do("GET", "/consultations?"+q, "salesa", nil)
		var out []string
		for _, x := range list(m) {
			if n := x.(map[string]any)["fullName"].(string); strings.HasPrefix(n, "ZZ Cons ") {
				out = append(out, n[8:])
			}
		}
		return out
	}
	if got := strings.Join(names("upcoming=true&pageSize=100"), ","); got != "2,1" {
		t.Errorf("upcoming should list live consultations soonest first (no cancelled, no past): %s", got)
	}
	if got := strings.Join(names("status=cancelled&pageSize=100"), ","); got != "3" {
		t.Errorf("status filter: %s", got)
	}
	if got := strings.Join(names("pageSize=100"), ","); got != "1,2,3,4" && got != "1,2,3,4 " {
		// newest start first: 1 (+5d), 2 (+2d), 3 (+1d), 4 (-3d)
		t.Errorf("default order: %s", got)
	}
	if c, _, _ := e.do("GET", "/consultations?status=maybe", "salesa", nil); c != 422 {
		t.Errorf("bad status filter: %d", c)
	}
	_, m, _ := e.do("GET", "/consultations?upcoming=true", "salesa", nil)
	if list(m)[0].(map[string]any)["endsAt"] == nil || list(m)[0].(map[string]any)["visitorTimezone"] != "Europe/London" {
		t.Errorf("row shape: %v", list(m)[0])
	}
}

func TestConsultationTransitions(t *testing.T) {
	e := setup(t)
	id := seedConsultation(t, e, 1, "requested", "now() + interval '3 days'")
	patch := func(who string, body any) (int, map[string]any) {
		c, m, _ := e.do("PATCH", "/consultations/"+id, who, body)
		return c, m
	}
	for name, body := range map[string]any{
		"bad status": map[string]any{"status": "requested"}, "http link": map[string]any{"status": "confirmed", "meetingUrl": "http://meet.example.com/x"},
		"javascript link": map[string]any{"status": "confirmed", "meetingUrl": "javascript:alert(1)"}, "long note": map[string]any{"status": "confirmed", "note": strings.Repeat("x", 501)},
	} {
		if c, _ := patch("salesa", body); c != 422 {
			t.Errorf("%s: want 422 got %d", name, c)
		}
	}
	if c, _ := patch("salesa", map[string]any{"status": "confirmed", "extra": 1}); c != 400 {
		t.Errorf("unknown field: %d", c)
	}
	if c, _ := patch("salesa", map[string]any{"status": "completed"}); c != 409 {
		t.Errorf("requested -> completed: want 409 got %d", c)
	}
	c, m := patch("salesa", map[string]any{"status": "confirmed", "meetingUrl": "https://meet.example.com/abc", "note": "Prefers mornings"})
	d := data(m)
	if c != 200 || d["status"] != "confirmed" || d["meetingUrl"] != "https://meet.example.com/abc" || d["confirmedAt"] == nil {
		t.Fatalf("confirm: %d %v", c, m)
	}
	if c, _ := patch("admin", map[string]any{"status": "completed"}); c != 200 {
		t.Errorf("confirmed -> completed: %d", c)
	}
	if c, m := patch("admin", map[string]any{"status": "cancelled"}); c != 409 || m["error"].(map[string]any)["code"] != "bad_transition" {
		t.Errorf("completed is final: %d %v", c, m)
	}
	var n int
	e.db.QueryRow(`select count(*) from audit_logs where entity='consultation' and entity_id=$1 and action in ('consultation.confirmed','consultation.completed')`, id).Scan(&n)
	if n != 2 {
		t.Errorf("each change must be audited, got %d", n)
	}
	for _, p := range []string{"not-a-uuid", "00000000-0000-0000-0000-000000000000"} {
		if c, _, _ := e.do("PATCH", "/consultations/"+p, "salesa", map[string]any{"status": "confirmed"}); c != 404 {
			t.Errorf("%s: want 404 got %d", p, c)
		}
	}
}

func TestAvailabilitySettings(t *testing.T) {
	e := setup(t)
	_, m, _ := e.do("GET", "/consultations/availability", "owner", nil)
	cfg := data(m)["config"].(map[string]any)
	if cfg["enabled"] != false || cfg["timezone"] != "Africa/Nairobi" || data(m)["defaults"] == nil {
		t.Fatalf("a fresh system must have booking switched off: %v", cfg)
	}
	open := consult.DefaultConfig()
	open.Enabled, open.SlotMinutes, open.BlackoutDates = true, 45, []string{"2026-12-25"}
	if c, _, _ := e.do("PUT", "/consultations/availability", "admin", open); c != 200 {
		t.Fatalf("save: %d", c)
	}
	_, m, _ = e.do("GET", "/consultations/availability", "owner", nil)
	got := data(m)["config"].(map[string]any)
	if got["enabled"] != true || got["slotMinutes"].(float64) != 45 || got["blackoutDates"].([]any)[0] != "2026-12-25" {
		t.Errorf("saved settings: %v", got)
	}
	var n int
	e.db.QueryRow(`select count(*) from audit_logs where action='consultation.availability_changed' and actor_id=$1`, e.ids["admin"]).Scan(&n)
	if n != 1 {
		t.Errorf("opening booking must be audited, got %d", n)
	}
	bad := map[string]func(*consult.Config){
		"unknown zone": func(c *consult.Config) { c.Timezone = "Mars/Base" }, "overlapping": func(c *consult.Config) {
			c.Weekly["mon"] = []consult.Window{{Start: "09:00", End: "12:00"}, {Start: "11:00", End: "13:00"}}
		},
		"on with no hours": func(c *consult.Config) { c.Weekly = map[string][]consult.Window{} }, "bad slot": func(c *consult.Config) { c.SlotMinutes = 7 },
		"bad blackout": func(c *consult.Config) { c.BlackoutDates = []string{"tomorrow"} },
	}
	for name, mutate := range bad {
		c := consult.DefaultConfig()
		c.Enabled = true
		mutate(&c)
		if code, _, _ := e.do("PUT", "/consultations/availability", "owner", c); code != 422 {
			t.Errorf("%s: want 422 got %d", name, code)
		}
	}
	if code, _, _ := e.do("PUT", "/consultations/availability", "owner", map[string]any{"enabled": true, "surprise": 1}); code != 400 {
		t.Errorf("unknown field: %d", code)
	}
	_, m, _ = e.do("GET", "/consultations/availability", "owner", nil)
	if data(m)["config"].(map[string]any)["slotMinutes"].(float64) != 45 {
		t.Error("rejected settings must leave the saved ones untouched")
	}
}

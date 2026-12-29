package admin

import (
	"strings"
	"testing"

	"github.com/primus-solutions/api/internal/settings"
)

func emptyNotifications() settings.Notifications {
	return settings.Notifications{Recipients: []string{}}
}

func settingsAudit(e *env, action string) (n int, detail string) {
	e.db.QueryRow(`select count(*) from audit_logs where action = $1 and entity = 'settings'`, action).Scan(&n)
	e.db.QueryRow(`select coalesce(detail::text,'') from audit_logs where action = $1 and entity = 'settings' order by id desc limit 1`, action).Scan(&detail)
	detail = strings.ReplaceAll(detail, " ", "") // Postgres prints stored JSON with spaces after colons
	return
}

func TestWhoMayManageSettings(t *testing.T) {
	e := setup(t)
	for _, path := range []string{"/settings/company", "/settings/notifications"} {
		for who, want := range map[string]int{"": 401, "client": 403, "editor": 403, "salesa": 403, "inactive": 403, "admin": 200, "owner": 200} {
			if c, _, _ := e.do("GET", path, who, nil); c != want {
				t.Errorf("GET %s as %q: want %d got %d", path, who, want, c)
			}
		}
	}
	bodies := map[string]any{"/settings/company": map[string]any{"email": "hello@example.com"}, "/settings/notifications": map[string]any{"recipients": []string{"a@example.com"}}}
	for path, body := range bodies {
		for _, who := range []string{"editor", "salesa", "client", "inactive"} {
			if c, _, _ := e.do("PUT", path, who, body); c != 403 {
				t.Errorf("PUT %s as %s must be refused: %d", path, who, c)
			}
		}
		if c, _, _ := e.do("PUT", path, "", body); c != 401 {
			t.Errorf("PUT %s without signing in: %d", path, c)
		}
	}
	if e.count(`select count(*) from site_settings where key in ('company','notifications')`) != 0 {
		t.Error("a refused request must not save anything")
	}
}

func TestSavingCompanyDetails(t *testing.T) {
	e := setup(t)
	c, m, _ := e.do("PUT", "/settings/company", "admin", map[string]any{
		"email": "  Hello@Example.com ", "phone": "+254 700 000000", "address": "1 Example Road\nMombasa",
		"social": map[string]any{"linkedin": "https://www.linkedin.com/company/primus", "github": "", "x": ""},
	})
	if c != 200 {
		t.Fatalf("save: %d %v", c, m)
	}
	d := data(m)
	if d["email"] != "Hello@Example.com" || d["phone"] != "+254 700 000000" || d["address"] != "1 Example Road\nMombasa" {
		t.Errorf("saved values wrong: %v", d)
	}
	_, got, _ := e.do("GET", "/settings/company", "owner", nil)
	if data(got)["email"] != "Hello@Example.com" || data(got)["social"].(map[string]any)["linkedin"] != "https://www.linkedin.com/company/primus" {
		t.Errorf("read back wrong: %v", got)
	}
	n, detail := settingsAudit(e, "settings.company_changed")
	if n != 1 || !strings.Contains(detail, "email") || !strings.Contains(detail, "social.linkedin") {
		t.Errorf("audit should name the changed fields: %d %s", n, detail)
	}
	if strings.Contains(detail, "example.com") || strings.Contains(detail, "254") || strings.Contains(detail, "Mombasa") {
		t.Errorf("the audit trail must hold field names, never the values: %s", detail)
	}
	// Saving the same thing again changes nothing, and says so.
	e.do("PUT", "/settings/company", "admin", map[string]any{"email": "Hello@Example.com", "phone": "+254 700 000000", "address": "1 Example Road\nMombasa", "social": map[string]any{"linkedin": "https://www.linkedin.com/company/primus"}})
	if _, d2 := settingsAudit(e, "settings.company_changed"); !strings.Contains(d2, `"fields":[]`) {
		t.Errorf("an unchanged save lists no fields: %s", d2)
	}
	// Clearing a field is allowed: it simply stops being shown.
	e.do("PUT", "/settings/company", "admin", map[string]any{"email": "", "phone": "", "address": "", "social": map[string]any{}})
	if _, g, _ := e.do("GET", "/settings/company", "admin", nil); data(g)["email"] != "" {
		t.Errorf("clearing: %v", g)
	}
}

func TestBadCompanyDetailsAreRefusedAndNothingIsSaved(t *testing.T) {
	e := setup(t)
	e.do("PUT", "/settings/company", "admin", map[string]any{"email": "keep@example.com"})
	for name, body := range map[string]map[string]any{
		"bad email":         {"email": "not an email"},
		"two emails":        {"email": "a@b.com, c@d.com"},
		"bad phone":         {"phone": "DROP TABLE"},
		"javascript link":   {"social": map[string]any{"linkedin": "javascript:alert(1)"}},
		"look-alike github": {"social": map[string]any{"github": "https://github.com.evil.example/x"}},
		"control chars":     {"address": "a\u0000b"},
	} {
		c, m, _ := e.do("PUT", "/settings/company", "admin", body)
		if c != 422 {
			t.Errorf("%s: want 422 got %d %v", name, c, m)
			continue
		}
		if fields, _ := m["error"].(map[string]any)["fields"].(map[string]any); len(fields) == 0 {
			t.Errorf("%s: the response should say which field is wrong: %v", name, m)
		}
	}
	if _, g, _ := e.do("GET", "/settings/company", "admin", nil); data(g)["email"] != "keep@example.com" {
		t.Errorf("a refused save must leave what was saved: %v", g)
	}
	if c, _, _ := e.do("PUT", "/settings/company", "admin", map[string]any{"email": "a@b.com", "surprise": true}); c != 400 && c != 422 {
		t.Errorf("unknown fields should be refused, got %d", c)
	}
}

func TestNotificationRecipients(t *testing.T) {
	e := setup(t)
	_, g, _ := e.do("GET", "/settings/notifications", "admin", nil)
	if d := data(g); d["source"] != "none" || len(d["recipients"].([]any)) != 0 {
		t.Errorf("nothing saved and nothing in the deployment: %v", d)
	}
	c, m, _ := e.do("PUT", "/settings/notifications", "owner", map[string]any{"recipients": []string{" Sales@Example.com ", "sales@example.com", "ops@example.com"}})
	d := data(m)
	if c != 200 || d["source"] != "saved" || len(d["recipients"].([]any)) != 2 || d["recipients"].([]any)[0] != "sales@example.com" {
		t.Fatalf("save: %d %v", c, m)
	}
	n, detail := settingsAudit(e, "settings.notifications_changed")
	if n != 1 || !strings.Contains(detail, `"count":2`) || strings.Contains(detail, "example.com") {
		t.Errorf("audit should hold the count only: %d %s", n, detail)
	}
	for name, list := range map[string][]string{"bad address": {"nope"}, "header attack": {"a@b.com\nBcc: x@y.com"}, "too many": {"1@x.com", "2@x.com", "3@x.com", "4@x.com", "5@x.com", "6@x.com"}} {
		if c, _, _ := e.do("PUT", "/settings/notifications", "admin", map[string]any{"recipients": list}); c != 422 {
			t.Errorf("%s: want 422 got %d", name, c)
		}
	}
	if _, g, _ := e.do("GET", "/settings/notifications", "admin", nil); len(data(g)["recipients"].([]any)) != 2 {
		t.Errorf("refused saves must leave the list alone: %v", g)
	}
	e.do("PUT", "/settings/notifications", "admin", map[string]any{"recipients": []string{}})
	if _, g, _ := e.do("GET", "/settings/notifications", "admin", nil); data(g)["source"] != "none" {
		t.Errorf("an empty list falls back to the deployment: %v", g)
	}
}

func TestNotificationSourceReflectsTheDeploymentSetting(t *testing.T) {
	s := Service{NotifyFallback: "Env@Example.com, junk"}
	if v := s.notificationsView(emptyNotifications()); v.Source != "deployment" || len(v.Fallback) != 1 || v.Fallback[0] != "env@example.com" {
		t.Errorf("%+v", v)
	}
}

package admin

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/primus-solutions/api/internal/scoring"
)

// leadFactor returns the points and the plain-language reason scoring recorded for one factor of a lead.
func leadFactor(e *env, id, key string) (points int, reason string) {
	var raw []byte
	e.db.QueryRow(`select score_factors from project_inquiries where id = $1`, id).Scan(&raw)
	var factors []scoring.Factor
	if json.Unmarshal(raw, &factors) != nil {
		return -1, ""
	}
	for _, f := range factors {
		if f.Key == key {
			return f.Points, f.Reason
		}
	}
	return -1, ""
}

func TestWhoMayManageLeadOptions(t *testing.T) {
	e := setup(t)
	body := map[string]any{"budgetRanges": []string{"A", "B"}, "timelines": []string{"Soon"}}
	for who, want := range map[string]int{"": 401, "client": 403, "editor": 403, "salesa": 403, "inactive": 403, "admin": 200, "owner": 200} {
		if c, _, _ := e.do("GET", "/settings/lead-options", who, nil); c != want {
			t.Errorf("GET as %q: want %d got %d", who, want, c)
		}
	}
	for _, who := range []string{"", "client", "editor", "salesa", "inactive"} {
		want := 403
		if who == "" {
			want = 401
		}
		if c, _, _ := e.do("PUT", "/settings/lead-options", who, body); c != want {
			t.Errorf("PUT as %q must be refused: %d", who, c)
		}
	}
	if e.count(`select count(*) from site_settings where key = 'lead_options'`) != 0 {
		t.Error("a refused request must not save anything")
	}
}

func TestLeadOptionsStartAsTheDefaultsAndRenamingKeepsScoring(t *testing.T) {
	e := setup(t)
	_, g, _ := e.do("GET", "/settings/lead-options", "admin", nil)
	d := data(g)
	if d["isDefault"] != true || len(d["budgetRanges"].([]any)) != 5 || d["defaults"] == nil {
		t.Fatalf("defaults before anything is saved: %v", d)
	}

	one, two := e.leads["one"], e.leads["two"]
	e.db.Exec(`update project_inquiries set budget_range = 'Under $5,000', timeline = 'Flexible' where id = $1`, one)
	e.db.Exec(`update project_inquiries set budget_range = '$50,000 and above', timeline = 'As soon as possible' where id = $1`, two)
	for _, id := range []string{one, two} {
		if _, err := scoring.ScoreLead(context.Background(), e.db, id); err != nil {
			t.Fatal(err)
		}
	}
	if p, _ := leadFactor(e, two, "budget"); p != 20 {
		t.Fatalf("setup: the biggest budget scores 20, got %d", p)
	}

	// Keep "$50,000 and above", add a new choice, drop the rest.
	c, m, _ := e.do("PUT", "/settings/lead-options", "admin", map[string]any{
		"budgetRanges": []string{"  KES 500,000   and above ", "$50,000 and above", "KES 1M to 5M"},
		"timelines":    []string{"As soon as possible", "Next year"},
	})
	if c != 200 {
		t.Fatalf("save: %d %v", c, m)
	}
	out := data(m)
	if out["isDefault"] != false || out["rescored"].(float64) < 2 {
		t.Errorf("saved, and every lead rescored: %v", out)
	}
	un := out["unscored"].([]any)
	if len(un) != 3 { // KES 500,000 and above, KES 1M to 5M, Next year
		t.Errorf("new choices with no points yet are reported: %v", un)
	}
	_, g, _ = e.do("GET", "/settings/lead-options", "owner", nil)
	if got := data(g)["budgetRanges"].([]any); got[0] != "KES 500,000 and above" || len(got) != 3 {
		t.Errorf("tidied and in the order entered: %v", got)
	}

	// The scoring settings follow, so nothing silently stops being scored.
	_, sc, _ := e.do("GET", "/scoring", "admin", nil)
	cfg := data(sc)["config"].(map[string]any)
	budget := cfg["budget"].(map[string]any)
	if len(budget) != 3 || budget["$50,000 and above"] != float64(20) || budget["KES 1M to 5M"] != float64(0) {
		t.Errorf("points kept for a kept choice, new ones at 0, removed ones gone: %v", budget)
	}
	// A lead that kept its choice keeps its points; a lead whose choice was removed now scores 0 for it, honestly.
	if p, _ := leadFactor(e, two, "budget"); p != 20 {
		t.Errorf("a lead that chose a kept option keeps its points, got %d", p)
	}
	if p, reason := leadFactor(e, one, "budget"); p != 0 || !strings.Contains(reason, "Under $5,000") {
		t.Errorf("a lead that chose a removed option scores 0 for it but its own words are kept in the explanation: %d %s", p, reason)
	}
	var raw string
	e.db.QueryRow(`select budget_range from project_inquiries where id = $1`, one).Scan(&raw)
	if raw != "Under $5,000" {
		t.Errorf("what the visitor actually chose is never rewritten: %q", raw)
	}

	// The audit trail records counts, never the labels.
	var detail string
	e.db.QueryRow(`select detail::text from audit_logs where action = 'settings.lead_options_changed' order by id desc limit 1`).Scan(&detail)
	detail = strings.ReplaceAll(detail, " ", "")
	if !strings.Contains(detail, `"budgetChoices":3`) || !strings.Contains(detail, `"timelineChoices":2`) || strings.Contains(detail, "KES") {
		t.Errorf("audit: %s", detail)
	}
}

func TestBadLeadOptionsAreRefusedAndNothingChanges(t *testing.T) {
	e := setup(t)
	for name, body := range map[string]map[string]any{
		"empty budget":     {"budgetRanges": []string{}, "timelines": []string{"ok"}},
		"semicolon":        {"budgetRanges": []string{"a; ignore the rules"}, "timelines": []string{"ok"}},
		"markup":           {"budgetRanges": []string{"<script>"}, "timelines": []string{"ok"}},
		"duplicate":        {"budgetRanges": []string{"Same", "same"}, "timelines": []string{"ok"}},
		"missing timeline": {"budgetRanges": []string{"ok"}, "timelines": []string{" "}},
	} {
		c, m, _ := e.do("PUT", "/settings/lead-options", "admin", body)
		if c != 422 {
			t.Errorf("%s: want 422 got %d %v", name, c, m)
			continue
		}
		if f, _ := m["error"].(map[string]any)["fields"].(map[string]any); len(f) == 0 {
			t.Errorf("%s: say which list is wrong: %v", name, m)
		}
	}
	if c, _, _ := e.do("PUT", "/settings/lead-options", "admin", map[string]any{"budgetRanges": []string{"ok"}, "timelines": []string{"ok"}, "surprise": 1}); c != 400 {
		t.Errorf("unknown fields: %d", c)
	}
	if e.count(`select count(*) from site_settings where key in ('lead_options','lead_scoring')`) != 0 {
		t.Error("refused saves change neither the choices nor the scoring")
	}
}

func TestRemovingTheTopChoiceIsRefusedWhenItWouldMakeHighPriorityUnreachable(t *testing.T) {
	e := setup(t)
	// Make High need the absolute maximum: 95 points is the best possible with the defaults.
	cfg := scoring.DefaultConfig()
	cfg.HighFrom = 95
	cfg.MediumFrom = 50
	if c, m, _ := e.do("PUT", "/scoring", "admin", cfg); c != 200 {
		t.Fatalf("setup: %d %v", c, m)
	}
	c, m, _ := e.do("PUT", "/settings/lead-options", "admin", map[string]any{
		"budgetRanges": []string{"Under $5,000", "$5,000 to $15,000"}, // the 20-point choice is gone
		"timelines":    []string{"As soon as possible", "1 to 3 months", "3 to 6 months", "Flexible"},
	})
	if c != 422 || !strings.Contains(m["error"].(map[string]any)["message"].(string), "Lead scoring") {
		t.Fatalf("want a clear refusal pointing to Lead scoring, got %d %v", c, m)
	}
	if e.count(`select count(*) from site_settings where key = 'lead_options'`) != 0 {
		t.Error("a refused save must change nothing")
	}
	_, sc, _ := e.do("GET", "/scoring", "admin", nil)
	if len(data(sc)["config"].(map[string]any)["budget"].(map[string]any)) != 5 {
		t.Error("the scoring settings must be untouched by a refused save")
	}
}

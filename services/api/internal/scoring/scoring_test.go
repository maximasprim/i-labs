package scoring

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"

	_ "github.com/lib/pq"
)

func TestDefaultsAreValidAndMatchTheSharedOptions(t *testing.T) {
	cfg := DefaultConfig()
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("../../../../packages/shared/lead-options.json")
	if err != nil {
		t.Skip("shared options file not present in this checkout")
	}
	var shared struct{ BudgetRanges, Timelines []string }
	if err := json.Unmarshal(raw, &shared); err != nil {
		t.Fatal(err)
	}
	for _, b := range shared.BudgetRanges {
		if _, ok := cfg.Budget[b]; !ok {
			t.Errorf("budget %q from the website is missing from the scoring defaults", b)
		}
	}
	for _, tl := range shared.Timelines {
		if _, ok := cfg.Timeline[tl]; !ok {
			t.Errorf("timeline %q from the website is missing from the scoring defaults", tl)
		}
	}
	if len(cfg.Budget) != len(shared.BudgetRanges) || len(cfg.Timeline) != len(shared.Timelines) {
		t.Error("scoring defaults contain labels the website does not offer")
	}
}

// Fairness guard: scoring may only use these signals about the request. Adding a personal attribute
// (name, email, country, ...) to Inputs must be a deliberate decision that changes this test and the docs.
func TestScoringInputsContainNoPersonalAttributes(t *testing.T) {
	allowed := map[string]bool{"Consultation": true, "BudgetRange": true, "Timeline": true, "MessageChars": true, "HasBrief": true,
		"Features": true, "Platforms": true, "Integrations": true, "ServiceChosen": true, "Organization": true, "ContactMethod": true}
	typ := reflect.TypeOf(Inputs{})
	for i := 0; i < typ.NumField(); i++ {
		if !allowed[typ.Field(i).Name] {
			t.Errorf("Inputs.%s is not an approved scoring signal", typ.Field(i).Name)
		}
	}
	// Organization must stay a yes/no signal, never the name itself.
	if f, _ := typ.FieldByName("Organization"); f.Type.Kind() != reflect.Bool {
		t.Error("Organization must be a boolean")
	}
	for _, bad := range []string{"Name", "Email", "Country", "Phone", "Location", "Gender", "Age"} {
		if _, found := typ.FieldByName(bad); found {
			t.Errorf("Inputs must not contain %s", bad)
		}
	}
}

func TestComputeExplainsEveryPoint(t *testing.T) {
	cfg := DefaultConfig()
	r := Compute(cfg, Inputs{Consultation: true, BudgetRange: "$15,000 to $50,000", Timeline: "As soon as possible", MessageChars: 450, HasBrief: true, Features: 3, Platforms: 1, Integrations: 1, ServiceChosen: true, Organization: true, ContactMethod: "whatsapp"})
	if len(r.Factors) != 8 {
		t.Fatalf("every factor should be listed, got %d", len(r.Factors))
	}
	sum := 0
	for _, f := range r.Factors {
		sum += f.Points
		if f.Reason == "" || f.Label == "" || f.Points > f.Max {
			t.Errorf("incomplete factor: %+v", f)
		}
	}
	if sum != r.Score || r.Score != 20+14+15+10+15+5+5+5 || r.Band != "high" {
		t.Errorf("score %d (sum %d) band %s", r.Score, sum, r.Band)
	}
	if !strings.Contains(r.Factors[1].Reason, "$15,000 to $50,000") {
		t.Errorf("budget reason should quote the choice: %q", r.Factors[1].Reason)
	}
}

func TestComputeBandsAndEmptyLead(t *testing.T) {
	cfg := DefaultConfig()
	empty := Compute(cfg, Inputs{})
	if empty.Score != 0 || empty.Band != "low" || empty.Complexity != "" {
		t.Errorf("an empty inquiry: %+v", empty)
	}
	cases := []struct {
		in   Inputs
		band string
	}{
		{Inputs{BudgetRange: "$5,000 to $15,000", Timeline: "1 to 3 months", ServiceChosen: true, Organization: true}, "medium"}, // 8+10+5+5 = 28 -> low
		{Inputs{Consultation: true, BudgetRange: "$5,000 to $15,000", Timeline: "1 to 3 months"}, "medium"},                      // 20+8+10 = 38
		{Inputs{Consultation: true, BudgetRange: "$50,000 and above", Timeline: "As soon as possible", HasBrief: true}, "high"},  // 70
	}
	cases[0].band = "low"
	for i, c := range cases {
		if got := Compute(cfg, c.in).Band; got != c.band {
			t.Errorf("case %d: got %s want %s", i, got, c.band)
		}
	}
}

func TestUnknownLabelsScoreZeroAndScoreIsCapped(t *testing.T) {
	cfg := DefaultConfig()
	if r := Compute(cfg, Inputs{BudgetRange: "A label that does not exist", Timeline: "Next Tuesday"}); r.Score != 0 {
		t.Errorf("unknown labels must score 0, got %d", r.Score)
	}
	cfg.Consultation, cfg.HasBrief = 40, 40
	cfg.Budget = map[string]int{"x": 40}
	if r := Compute(cfg, Inputs{Consultation: true, HasBrief: true, BudgetRange: "x"}); r.Score != 100 {
		t.Errorf("score must be capped at 100, got %d", r.Score)
	}
}

func TestComplexityMatchesTheBuilderThresholds(t *testing.T) {
	cases := []struct {
		f, p, i int
		want    string
	}{{1, 1, 0, "small"}, {4, 1, 0, "small"}, {4, 2, 1, "medium"}, {5, 2, 2, "medium"}, {8, 2, 3, "large"}}
	for _, c := range cases {
		if got := Compute(DefaultConfig(), Inputs{HasBrief: true, Features: c.f, Platforms: c.p, Integrations: c.i}).Complexity; got != c.want {
			t.Errorf("%+v: got %q want %q", c, got, c.want)
		}
	}
	if Compute(DefaultConfig(), Inputs{Features: 9}).Complexity != "" {
		t.Error("no brief means no complexity estimate")
	}
}

func TestComputeIsDeterministic(t *testing.T) {
	in := Inputs{Consultation: true, BudgetRange: "Under $5,000", MessageChars: 301}
	a, _ := json.Marshal(Compute(DefaultConfig(), in))
	b, _ := json.Marshal(Compute(DefaultConfig(), in))
	if string(a) != string(b) {
		t.Error("same inputs must give the same result")
	}
}

func TestValidate(t *testing.T) {
	bad := map[string]func(*Config){
		"negative weight":    func(c *Config) { c.Consultation = -1 },
		"huge weight":        func(c *Config) { c.HasBrief = 41 },
		"huge budget points": func(c *Config) { c.Budget["Under $5,000"] = 99 },
		"empty label":        func(c *Config) { c.Timeline[""] = 3 },
		"long label":         func(c *Config) { c.Budget[strings.Repeat("x", 61)] = 1 },
		"medium above high":  func(c *Config) { c.MediumFrom, c.HighFrom = 70, 60 },
		"medium equals high": func(c *Config) { c.MediumFrom, c.HighFrom = 60, 60 },
		"high above 100":     func(c *Config) { c.HighFrom = 101 },
		"medium zero":        func(c *Config) { c.MediumFrom = 0 },
		"high unreachable": func(c *Config) {
			*c = Config{Consultation: 5, Budget: map[string]int{}, Timeline: map[string]int{}, HighFrom: 60, MediumFrom: 30}
		},
	}
	for name, mutate := range bad {
		cfg := DefaultConfig()
		mutate(&cfg)
		if err := cfg.Validate(); err == nil {
			t.Errorf("%s: should be rejected", name)
		}
	}
}

// ---- database ----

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
	clean := func() {
		db.Exec(`delete from project_inquiries where full_name like 'ZZ Score %'`)
		db.Exec(`delete from site_settings where key = 'lead_scoring'`)
	}
	clean()
	t.Cleanup(func() { clean(); db.Close() })
	return db
}

func insertLead(t *testing.T, db *sql.DB, name string, budget, timeline, service string, org string, contact string) string {
	t.Helper()
	var id string
	err := db.QueryRow(`insert into project_inquiries (reference, full_name, email, description, budget_range, timeline, service_slug, organization, contact_method, consent_at)
		values ($1,$2,$3,$4,nullif($5,''),nullif($6,''),nullif($7,''),nullif($8,''),nullif($9,''),now()) returning id`,
		"ZZ-"+name, "ZZ Score "+name, "zz-"+name+"@test.local", strings.Repeat("A detailed description. ", 20), budget, timeline, service, org, contact).Scan(&id)
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestScoreLeadStoresResultAndExplanation(t *testing.T) {
	db := testDB(t)
	id := insertLead(t, db, "plain", "$15,000 to $50,000", "As soon as possible", "ai-ml", "Acme Ltd", "whatsapp")
	res, err := ScoreLead(context.Background(), db, id)
	if err != nil {
		t.Fatal(err)
	}
	var score int
	var band string
	var factors []byte
	var complexity sql.NullString
	db.QueryRow(`select priority_score, priority_band, score_factors, complexity from project_inquiries where id=$1`, id).Scan(&score, &band, &factors, &complexity)
	// 14 budget + 15 timeline + 10 detail + 5 service + 5 org + 5 direct = 54
	if score != 54 || band != "medium" || res.Score != 54 || complexity.Valid {
		t.Errorf("stored score %d band %s complexity %v", score, band, complexity)
	}
	var fs []Factor
	if json.Unmarshal(factors, &fs) != nil || len(fs) != 8 {
		t.Errorf("explanation not stored: %s", factors)
	}
}

func TestScoreLeadFromABuilderBrief(t *testing.T) {
	db := testDB(t)
	id := insertLead(t, db, "brief", "$50,000 and above", "1 to 3 months", "", "", "email")
	answers, _ := json.Marshal(map[string]any{"features": []string{"a", "b", "c", "d", "e", "f"}, "platforms": []string{"Web", "iOS"}, "integrations": []string{"x", "y"}, "objectives": strings.Repeat("o", 250), "extra": strings.Repeat("e", 100)})
	if _, err := db.Exec(`insert into project_briefs (reference, inquiry_id, category, answers, requirements_md, request_consultation) values ($1,$2,'ai',$3,'# md',true)`, "ZZ-brief-b", id, answers); err != nil {
		t.Fatal(err)
	}
	res, err := ScoreLead(context.Background(), db, id)
	if err != nil {
		t.Fatal(err)
	}
	// consultation 20 + budget 20 + timeline 10 + detail (350 chars) 10 + brief 15 + service 5 = 80; complexity 6+2+3 = 11 -> large
	if res.Score != 80 || res.Band != "high" || res.Complexity != "large" {
		t.Errorf("brief lead: %+v", res)
	}
}

func TestRecomputeAllAfterAConfigChange(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	id := insertLead(t, db, "recompute", "Under $5,000", "", "", "", "")
	ScoreLead(ctx, db, id)
	var before int
	db.QueryRow(`select priority_score from project_inquiries where id=$1`, id).Scan(&before)

	cfg := DefaultConfig()
	cfg.Budget["Under $5,000"] = 30
	if err := SaveConfig(ctx, db, cfg); err != nil {
		t.Fatal(err)
	}
	n, err := RecomputeAll(ctx, db)
	if err != nil || n < 1 {
		t.Fatalf("recompute: %d %v", n, err)
	}
	var after int
	db.QueryRow(`select priority_score from project_inquiries where id=$1`, id).Scan(&after)
	if after != before+27 {
		t.Errorf("the new weight should apply: before %d after %d", before, after)
	}
}

func TestInvalidSavedSettingsFallBackToDefaults(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	db.Exec(`insert into site_settings (key, value) values ('lead_scoring', '{"consultation": 9999}')`)
	if cfg := LoadConfig(ctx, db); cfg.Consultation != DefaultConfig().Consultation {
		t.Error("invalid saved settings must never be used")
	}
	db.Exec(`update site_settings set value='not json' where key='lead_scoring'`)
	if cfg := LoadConfig(ctx, db); cfg.HighFrom != 60 {
		t.Error("unreadable settings must fall back to defaults")
	}
}

func TestScoreUnscoredOnlyTouchesUnscoredLeads(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	a := insertLead(t, db, "old", "", "", "", "", "")
	b := insertLead(t, db, "scored", "", "", "", "", "")
	ScoreLead(ctx, db, b)
	db.Exec(`update project_inquiries set priority_score = 77 where id=$1`, b) // a marker that must survive
	if _, err := ScoreUnscored(ctx, db); err != nil {
		t.Fatal(err)
	}
	var sa, sb sql.NullInt64
	db.QueryRow(`select priority_score from project_inquiries where id=$1`, a).Scan(&sa)
	db.QueryRow(`select priority_score from project_inquiries where id=$1`, b).Scan(&sb)
	if !sa.Valid || sb.Int64 != 77 {
		t.Errorf("unscored=%v scored=%v", sa, sb)
	}
}

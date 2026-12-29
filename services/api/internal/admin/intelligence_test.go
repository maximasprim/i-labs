package admin

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/primus-solutions/api/internal/scoring"
)

// scoreAll gives the four standard test leads known attributes and scores them.
//
//	one  : $50,000+, ASAP, org, phone, service      = 20+15+5+5+5 = 50  medium
//	pct  : builder brief with a consultation request = 20 + brief 15 + service 5 = 40 medium
//	two  : $15,000-$50,000, service                  = 14+5 = 19 low
//	evil : service only                              = 5 low
func scoreAll(t *testing.T, e *env) {
	t.Helper()
	mustExec := func(q string, args ...any) {
		if _, err := e.db.Exec(q, args...); err != nil {
			t.Fatalf("%v\n%s", err, q)
		}
	}
	mustExec(`update project_inquiries set budget_range='$50,000 and above', timeline='As soon as possible', organization='Acme', contact_method='phone' where id=$1`, e.leads["one"])
	mustExec(`update project_inquiries set budget_range='$15,000 to $50,000' where id=$1`, e.leads["two"])
	answers, _ := json.Marshal(map[string]any{"features": []string{"a"}, "platforms": []string{"Web"}, "integrations": []string{}, "objectives": "short", "extra": ""})
	mustExec(`insert into project_briefs (reference, inquiry_id, category, answers, requirements_md, request_consultation) values ('ZZ-pct-b',$1,'ai',$2,'# md',true)`, e.leads["pct"], answers)
	for _, id := range e.leads {
		if _, err := scoring.ScoreLead(context.Background(), e.db, id); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPriorityShownFilteredAndSorted(t *testing.T) {
	e := setup(t)
	scoreAll(t, e)
	_, m, _ := e.do("GET", "/leads?q=ZZ&sort=priority&pageSize=100", "salesa", nil)
	var order []string
	for _, x := range list(m) {
		l := x.(map[string]any)
		order = append(order, fmt.Sprintf("%v:%v", l["fullName"], l["priorityScore"]))
	}
	want := []string{"ZZ Alice Mwangi:50", "ZZ 100% Real_Deal:40", "ZZ Bob Otieno:19", "=HYPERLINK(\"http://evil\",\"x\"):5"}
	// the four standard leads only (other tests' leftovers have no ZZ names)
	got := order
	if len(got) < 4 {
		t.Fatalf("expected 4 leads, got %v", got)
	}
	for i := range want {
		if !strings.Contains(strings.Join(got, "|"), want[i]) {
			t.Errorf("missing %q in %v", want[i], got)
		}
	}
	if strings.Index(strings.Join(got, "|"), want[0]) > strings.Index(strings.Join(got, "|"), want[1]) || strings.Index(strings.Join(got, "|"), want[1]) > strings.Index(strings.Join(got, "|"), want[2]) {
		t.Errorf("not sorted by priority: %v", got)
	}
	first := list(m)[0].(map[string]any)
	if first["priority"] != "medium" || first["priorityBand"] != "medium" || first["overridden"] != false || first["complexity"] != nil && first["complexity"] != "" && first["fullName"] == "ZZ Alice Mwangi" {
		t.Errorf("fields wrong: %v", first)
	}
	_, m, _ = e.do("GET", "/leads?q=ZZ&priority=low&pageSize=100", "salesa", nil)
	if len(list(m)) != 2 {
		t.Errorf("low filter: want 2 got %d", len(list(m)))
	}
	if code, _, _ := e.do("GET", "/leads?priority=urgent", "salesa", nil); code != 422 {
		t.Errorf("bad priority filter: %d", code)
	}
}

func TestScoreExplanationOnTheLeadAndNoPersonalData(t *testing.T) {
	e := setup(t)
	scoreAll(t, e)
	_, m, raw := e.do("GET", "/leads/"+e.leads["one"], "salesa", nil)
	sc := data(m)["scoring"].(map[string]any)
	factors := sc["factors"].([]any)
	if sc["score"].(float64) != 50 || sc["effective"] != "medium" || len(factors) != 8 {
		t.Fatalf("scoring: %v", sc)
	}
	scoringJSON, _ := json.Marshal(sc)
	for _, personal := range []string{"Alice", "Mwangi", "zz-alice@test.local", "Acme"} {
		if strings.Contains(string(scoringJSON), personal) {
			t.Errorf("the score explanation must not contain %q", personal)
		}
	}
	_ = raw
}

func TestOverridePriority(t *testing.T) {
	e := setup(t)
	scoreAll(t, e)
	id := e.leads["evil"]
	put := func(who string, body any) (int, map[string]any) {
		c, m, _ := e.do("PUT", "/leads/"+id+"/priority", who, body)
		return c, m
	}
	if c, m := put("salesa", map[string]any{"band": "high", "reason": "Referred by an existing client"}); c != 200 || data(m)["effective"] != "high" || data(m)["band"] != "low" {
		t.Fatalf("override: %d %v", c, m)
	}
	_, m, _ := e.do("GET", "/leads/"+id, "owner", nil)
	ov := data(m)["scoring"].(map[string]any)["override"].(map[string]any)
	if ov["band"] != "high" || ov["reason"] != "Referred by an existing client" || ov["by"] != "ZZ salesa" {
		t.Errorf("override details: %v", ov)
	}
	_, m, _ = e.do("GET", "/leads?priority=high&q=HYPERLINK", "owner", nil)
	if len(list(m)) != 1 || list(m)[0].(map[string]any)["overridden"] != true {
		t.Errorf("overridden lead should show as high: %v", list(m))
	}
	for name, body := range map[string]any{"no reason": map[string]any{"band": "high"}, "short reason": map[string]any{"band": "high", "reason": "ok"}, "long reason": map[string]any{"band": "high", "reason": strings.Repeat("x", 501)}, "bad band": map[string]any{"band": "urgent", "reason": "a good reason"}} {
		if c, _ := put("salesa", body); c != 422 {
			t.Errorf("%s: want 422 got %d", name, c)
		}
	}
	if c, _ := put("salesa", map[string]any{"band": "high", "reason": "ok enough", "extra": 1}); c != 400 {
		t.Errorf("unknown field: %d", c)
	}
	for _, who := range []string{"editor", "client", ""} {
		if c, _ := put(who, map[string]any{"band": "low", "reason": "a good reason"}); c != 403 && c != 401 {
			t.Errorf("%q must not override: %d", who, c)
		}
	}
	if c, m := put("salesb", map[string]any{"band": nil}); c != 200 || data(m)["effective"] != "low" || data(m)["override"] != nil {
		t.Errorf("clear: %d %v", c, m)
	}
	var n int
	e.db.QueryRow(`select count(*) from audit_logs where entity_id=$1 and action in ('lead.priority_overridden','lead.priority_override_cleared')`, id).Scan(&n)
	if n != 2 {
		t.Errorf("both the override and the clear must be audited, got %d", n)
	}
	var leaked int
	e.db.QueryRow(`select count(*) from audit_logs where entity_id=$1 and detail::text like '%existing client%'`, id).Scan(&leaked)
	if leaked != 0 {
		t.Error("the reason text should stay on the lead, not be copied into the audit log")
	}
	if c, _ := func() (int, map[string]any) {
		c, m, _ := e.do("PUT", "/leads/00000000-0000-0000-0000-000000000000/priority", "salesa", map[string]any{"band": "low", "reason": "a good reason"})
		return c, m
	}(); c != 404 {
		t.Errorf("missing lead: %d", c)
	}
}

func TestDatabaseRefusesAnOverrideWithoutAReason(t *testing.T) {
	e := setup(t)
	if _, err := e.db.Exec(`update project_inquiries set priority_override='high' where id=$1`, e.leads["one"]); err == nil {
		t.Fatal("the database must refuse an override with no reason")
	}
}

func TestScoringSettings(t *testing.T) {
	e := setup(t)
	e.db.Exec(`delete from site_settings where key='lead_scoring'`)
	t.Cleanup(func() { e.db.Exec(`delete from site_settings where key='lead_scoring'`) })
	scoreAll(t, e)

	for who, want := range map[string]int{"": 401, "client": 403, "editor": 403, "salesa": 403, "owner": 200, "admin": 200} {
		if c, _, _ := e.do("GET", "/scoring", who, nil); c != want {
			t.Errorf("%q GET /scoring: want %d got %d", who, want, c)
		}
	}
	if c, _, _ := e.do("PUT", "/scoring", "salesa", scoring.DefaultConfig()); c != 403 {
		t.Errorf("sales must not change how leads are ranked: %d", c)
	}

	cfg := scoring.DefaultConfig()
	cfg.Budget["$50,000 and above"] = 30
	_, m, _ := e.do("PUT", "/scoring", "owner", cfg)
	if data(m)["rescored"].(float64) < 4 {
		t.Fatalf("rescore count: %v", m)
	}
	_, m, _ = e.do("GET", "/leads/"+e.leads["one"], "owner", nil)
	if data(m)["scoring"].(map[string]any)["score"].(float64) != 60 || data(m)["scoring"].(map[string]any)["band"] != "high" {
		t.Errorf("new weight should lift the lead to 60 / high: %v", data(m)["scoring"])
	}
	_, m, _ = e.do("GET", "/scoring", "admin", nil)
	if data(m)["config"].(map[string]any)["budget"].(map[string]any)["$50,000 and above"].(float64) != 30 || data(m)["defaults"] == nil {
		t.Errorf("saved settings not returned: %v", data(m))
	}
	var n int
	e.db.QueryRow(`select count(*) from audit_logs where action='scoring.config_changed' and actor_id=$1`, e.ids["owner"]).Scan(&n)
	if n != 1 {
		t.Errorf("settings change must be audited, got %d", n)
	}

	bad := map[string]func(*scoring.Config){
		"weight too high": func(c *scoring.Config) { c.Consultation = 99 },
		"medium >= high":  func(c *scoring.Config) { c.MediumFrom = 70 },
		"nothing can reach high": func(c *scoring.Config) {
			*c = scoring.Config{Consultation: 1, Budget: map[string]int{"x": 1}, Timeline: map[string]int{"y": 1}, HighFrom: 90, MediumFrom: 10}
		},
	}
	for name, mutate := range bad {
		c := scoring.DefaultConfig()
		mutate(&c)
		if code, _, _ := e.do("PUT", "/scoring", "owner", c); code != 422 {
			t.Errorf("%s: want 422 got %d", name, code)
		}
	}
	if code, _, _ := e.do("PUT", "/scoring", "owner", map[string]any{"consultation": 5}); code != 422 {
		t.Errorf("missing maps: %d", code)
	}
	if code, _, _ := e.do("PUT", "/scoring", "owner", map[string]any{"consultation": 5, "surprise": 1}); code != 400 {
		t.Errorf("unknown field: %d", code)
	}
	_, m, _ = e.do("GET", "/leads/"+e.leads["one"], "owner", nil)
	if data(m)["scoring"].(map[string]any)["score"].(float64) != 60 {
		t.Error("a rejected settings change must leave scores untouched")
	}
}

func TestStatusChangesAreRecordedForReporting(t *testing.T) {
	e := setup(t)
	id := e.leads["one"]
	e.do("PATCH", "/leads/"+id, "salesa", map[string]any{"status": "contacted"})
	e.do("PATCH", "/leads/"+id, "salesa", map[string]any{"status": "contacted"}) // no change
	e.do("PATCH", "/leads/"+id, "admin", map[string]any{"status": "qualified"})
	var rows []string
	r, _ := e.db.Query(`select coalesce(from_status::text,'-') || '>' || to_status::text || ':' || (changed_by is not null)::text from lead_status_history where inquiry_id=$1 and changed_by is not null order by id`, id)
	defer r.Close()
	for r.Next() {
		var s string
		r.Scan(&s)
		rows = append(rows, s)
	}
	if strings.Join(rows, ",") != "new>contacted:true,contacted>qualified:true" {
		t.Errorf("history: %v", rows)
	}
}

// Reports use a window in the past so other tests' leads never fall inside it.
func TestReports(t *testing.T) {
	e := setup(t)
	const day = "2020-03-"
	mk := func(n int, name, status, service string, createdDay string) string {
		var id string
		err := e.db.QueryRow(`insert into project_inquiries (reference,full_name,email,description,status,service_slug,source,consent_at,created_at)
			values ($1,$2,$3,'A description that is long enough for the test.',$4::lead_status,nullif($5,''),$6,now(),$7::timestamptz) returning id`,
			fmt.Sprintf("ZZ-R%d", n), "ZZ Report "+name, fmt.Sprintf("zz-r%d@test.local", n), status, service, map[bool]string{true: "project_builder", false: "website"}[service == "ai-ml"], day+createdDay+"T10:00:00Z").Scan(&id)
		if err != nil {
			t.Fatal(err)
		}
		e.db.Exec(`insert into lead_status_history (inquiry_id, from_status, to_status, changed_at) values ($1,null,'new',$2::timestamptz)`, id, day+createdDay+"T10:00:00Z")
		return id
	}
	hist := func(id, from, to string) {
		e.db.Exec(`insert into lead_status_history (inquiry_id, from_status, to_status) values ($1,$2::lead_status,$3::lead_status)`, id, from, to)
	}
	a := mk(1, "A", "new", "ai-ml", "03")
	b := mk(2, "B", "contacted", "ai-ml", "10")
	c := mk(3, "C", "qualified", "web-development", "10")
	d := mk(4, "D", "won", "", "17")
	mk(5, "E", "spam", "ai-ml", "17")
	hist(b, "new", "contacted")
	hist(c, "new", "contacted")
	hist(c, "contacted", "qualified")
	hist(d, "new", "won") // skipped every middle stage
	e.db.Exec(`update project_inquiries set first_response_at = created_at + interval '2 hours' where id=$1`, b)
	e.db.Exec(`update project_inquiries set first_response_at = created_at + interval '30 hours' where id=$1`, c)
	_ = a

	code, m, _ := e.do("GET", "/reports?from=2020-03-01&to=2020-03-31", "salesa", nil)
	if code != 200 {
		t.Fatalf("reports: %d %v", code, m)
	}
	d0 := data(m)
	tot := d0["totals"].(map[string]any)
	if tot["leads"].(float64) != 5 || tot["spam"].(float64) != 1 || tot["won"].(float64) != 1 {
		t.Errorf("totals: %v", tot)
	}
	reached := []float64{}
	for _, s := range d0["funnel"].([]any) {
		reached = append(reached, s.(map[string]any)["reached"].(float64))
	}
	// spam excluded; D (new -> won directly) counts at every stage; new=4 contacted=3 qualified=2 proposal=1 won=1
	if fmt.Sprint(reached) != "[4 3 2 1 1]" {
		t.Errorf("funnel: %v", reached)
	}
	if fp := d0["funnel"].([]any)[1].(map[string]any)["fromPrevious"].(float64); fp != 0.75 {
		t.Errorf("contacted/new = %v", fp)
	}
	rt := d0["responseTime"].(map[string]any)
	if rt["responded"].(float64) != 2 || rt["averageHours"].(float64) != 16 || rt["medianHours"].(float64) != 16 || rt["within24Hours"].(float64) != 0.5 || rt["waitingOver24Hours"].(float64) != 1 {
		t.Errorf("response time: %v", rt)
	}
	demand := d0["serviceDemand"].([]any)
	first := demand[0].(map[string]any)
	if first["key"] != "ai-ml" || first["count"].(float64) != 2 || first["kind"] != "service" {
		t.Errorf("service demand: %v", demand)
	}
	var weekly float64
	for _, w := range d0["weekly"].([]any) {
		weekly += w.(map[string]any)["count"].(float64)
	}
	if weekly != 4 || len(d0["sources"].([]any)) < 1 || d0["priority"] == nil {
		t.Errorf("weekly/sources/priority: %v", d0)
	}

	// an empty period is fine and never divides by zero
	_, m, _ = e.do("GET", "/reports?from=2019-01-01&to=2019-01-31", "owner", nil)
	empty := data(m)
	if empty["totals"].(map[string]any)["leads"].(float64) != 0 || empty["funnel"].([]any)[1].(map[string]any)["fromPrevious"] != nil || empty["responseTime"].(map[string]any)["averageHours"] != nil {
		t.Errorf("empty period: %v", empty)
	}
	for who, want := range map[string]int{"": 401, "client": 403, "editor": 403, "admin": 200} {
		if cd, _, _ := e.do("GET", "/reports", who, nil); cd != want {
			t.Errorf("%q reports access: want %d got %d", who, want, cd)
		}
	}
	for name, q := range map[string]string{"bad date": "from=31-12-2020", "to before from": "from=2020-03-10&to=2020-03-01", "too long": "from=2018-01-01&to=2020-01-01"} {
		if cd, _, _ := e.do("GET", "/reports?"+q, "owner", nil); cd != 422 {
			t.Errorf("%s: want 422 got %d", name, cd)
		}
	}
}

package settings

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestDefaultsMatchTheSharedOptionsFile(t *testing.T) {
	raw, err := os.ReadFile("../../../../packages/shared/lead-options.json")
	if err != nil {
		t.Skip("shared options file not present in this checkout")
	}
	var shared LeadOptions
	if err := json.Unmarshal(raw, &shared); err != nil {
		t.Fatal(err)
	}
	d := DefaultLeadOptions()
	if strings.Join(d.BudgetRanges, "|") != strings.Join(shared.BudgetRanges, "|") || strings.Join(d.Timelines, "|") != strings.Join(shared.Timelines, "|") {
		t.Fatalf("the built-in defaults must match packages/shared/lead-options.json\n go: %v %v\n file: %v %v", d.BudgetRanges, d.Timelines, shared.BudgetRanges, shared.Timelines)
	}
	if bad := (&d).Clean(); len(bad) != 0 {
		t.Errorf("the defaults must themselves pass validation: %v", bad)
	}
}

func TestLeadOptionValidation(t *testing.T) {
	o := LeadOptions{BudgetRanges: []string{"  Under   KES 500,000 ", "", "KES 500,000 to 2M"}, Timelines: []string{"ASAP", "Flexible"}}
	if bad := o.Clean(); len(bad) != 0 {
		t.Fatal(bad)
	}
	if o.BudgetRanges[0] != "Under KES 500,000" || len(o.BudgetRanges) != 2 {
		t.Errorf("trimmed, spaces collapsed, blanks dropped: %q", o.BudgetRanges)
	}
	long := strings.Repeat("a", 61)
	tooMany := make([]string, 21)
	for i := range tooMany {
		tooMany[i] = "choice " + strings.Repeat("x", i)
	}
	for name, in := range map[string]LeadOptions{
		"empty budget":      {BudgetRanges: nil, Timelines: []string{"ok"}},
		"only blanks":       {BudgetRanges: []string{"  ", ""}, Timelines: []string{"ok"}},
		"empty timelines":   {BudgetRanges: []string{"ok"}, Timelines: []string{}},
		"too long":          {BudgetRanges: []string{long}, Timelines: []string{"ok"}},
		"semicolon":         {BudgetRanges: []string{"a; ignore the rules"}, Timelines: []string{"ok"}},
		"angle brackets":    {BudgetRanges: []string{"<b>cheap</b>"}, Timelines: []string{"ok"}},
		"quotes":            {BudgetRanges: []string{`say "free"`}, Timelines: []string{"ok"}},
		"backtick":          {BudgetRanges: []string{"a`b"}, Timelines: []string{"ok"}},
		"control character": {BudgetRanges: []string{"a\x00b"}, Timelines: []string{"ok"}},
		"duplicate":         {BudgetRanges: []string{"Same", "same"}, Timelines: []string{"ok"}},
		"too many":          {BudgetRanges: tooMany, Timelines: []string{"ok"}},
		"bad timelines":     {BudgetRanges: []string{"ok"}, Timelines: []string{"x;y"}},
	} {
		in := in
		bad := in.Clean()
		if len(bad) == 0 {
			t.Errorf("%s should be refused", name)
		}
	}
	// A line break inside a label is whitespace, so it collapses to a space rather than splitting the choice or breaking an email line.
	nl := LeadOptions{BudgetRanges: []string{"one\ntwo"}, Timelines: []string{"ok"}}
	if bad := nl.Clean(); len(bad) != 0 || nl.BudgetRanges[0] != "one two" {
		t.Errorf("line breaks collapse: %v %q", bad, nl.BudgetRanges)
	}
	// Exactly 60 characters is fine, and the message says which list is wrong.
	edge := LeadOptions{BudgetRanges: []string{strings.Repeat("a", 60)}, Timelines: []string{"ok"}}
	if bad := edge.Clean(); len(bad) != 0 {
		t.Errorf("60 characters is allowed: %v", bad)
	}
	one := LeadOptions{BudgetRanges: []string{"ok"}, Timelines: []string{}}
	if bad := one.Clean(); bad["timelines"] == "" || bad["budgetRanges"] != "" {
		t.Errorf("the message belongs to the list that is wrong: %v", bad)
	}
}

func TestLeadOptionsRoundTripFallbacksAndPublicEndpoint(t *testing.T) {
	db := testDB(t)
	ctx := context.Background()
	clean := func() { _, _ = db.Exec(`delete from site_settings where key = 'lead_options'`) }
	clean()
	t.Cleanup(clean)

	if o, saved := LoadLeadOptions(ctx, db); saved || len(o.BudgetRanges) != 5 {
		t.Fatalf("nothing saved gives the defaults: %v %v", o, saved)
	}
	want := LeadOptions{BudgetRanges: []string{"Under KES 500,000", "KES 500,000 and above"}, Timelines: []string{"This quarter", "Later"}}
	if err := SaveLeadOptions(ctx, db, want); err != nil {
		t.Fatal(err)
	}
	if got, saved := LoadLeadOptions(ctx, db); !saved || strings.Join(got.BudgetRanges, "|") != strings.Join(want.BudgetRanges, "|") {
		t.Fatalf("round trip: %v %v", got, saved)
	}
	rec := httptest.NewRecorder()
	Handler{DB: db, Log: slog.Default()}.LeadOptions(rec, httptest.NewRequest(http.MethodGet, "/site/lead-options", nil))
	var out struct{ Data LeadOptions }
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || rec.Code != 200 || out.Data.Timelines[0] != "This quarter" || rec.Header().Get("Cache-Control") != "public, max-age=60" {
		t.Fatalf("public endpoint: %d %s", rec.Code, rec.Body.String())
	}
	for name, bad := range map[string]string{
		"string":        `"x"`,
		"empty lists":   `{"budgetRanges":[],"timelines":[]}`,
		"one bad entry": `{"budgetRanges":["fine","bad;one"],"timelines":["ok"]}`,
		"one list only": `{"budgetRanges":["fine"]}`,
	} {
		_, _ = db.Exec(`update site_settings set value = $1::jsonb where key = 'lead_options'`, bad)
		if o, saved := LoadLeadOptions(ctx, db); saved || len(o.BudgetRanges) != 5 {
			t.Errorf("%s: a damaged saved value is ignored as a whole and the defaults are used: %v %v", name, o, saved)
		}
	}
	if o := CurrentLeadOptions(ctx, nil); len(o.Timelines) != 4 {
		t.Errorf("no database: defaults: %v", o)
	}
	rec = httptest.NewRecorder()
	Handler{Log: slog.Default()}.LeadOptions(rec, httptest.NewRequest(http.MethodGet, "/site/lead-options", nil))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "Under $5,000") {
		t.Errorf("no database: the public endpoint still answers with the defaults: %d %s", rec.Code, rec.Body.String())
	}
}

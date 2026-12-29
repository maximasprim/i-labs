package settings

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"unicode"
	"unicode/utf8"
)

const leadOptionsKey = "lead_options"

// Limits on what staff can enter. They keep the website's drop-downs, the emails, the lead list and the AI prompt tidy and safe.
const (
	MaxOptions   = 20
	MaxLabelRune = 60
)

// LeadOptions are the budget ranges and timelines visitors choose from on the inquiry form and the Project Builder, in the order
// they are shown. They are guidance for the team, never a quote. The defaults match packages/shared/lead-options.json (a test
// keeps them identical) and are used until staff save their own.
type LeadOptions struct {
	BudgetRanges []string `json:"budgetRanges"`
	Timelines    []string `json:"timelines"`
}

func DefaultLeadOptions() LeadOptions {
	return LeadOptions{
		BudgetRanges: []string{"Under $5,000", "$5,000 to $15,000", "$15,000 to $50,000", "$50,000 and above", "Not sure yet"},
		Timelines:    []string{"As soon as possible", "1 to 3 months", "3 to 6 months", "Flexible"},
	}
}

// labelProblem explains why one label is not acceptable ("" when it is fine). Characters that could break a list, an email line
// or the AI prompt (semicolons, angle brackets, quotes, line breaks and other control characters) are not allowed.
func labelProblem(l string) string {
	if n := utf8.RuneCountInString(l); n < 1 || n > MaxLabelRune {
		return "Each choice must be 1 to 60 characters."
	}
	if strings.ContainsFunc(l, func(r rune) bool { return unicode.IsControl(r) || strings.ContainsRune(`;<>"`+"`", r) }) {
		return "Choices cannot contain semicolons, angle brackets, quotes or line breaks."
	}
	return ""
}

func cleanList(in []string, name string, bad map[string]string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, raw := range in {
		l := strings.Join(strings.Fields(raw), " ") // trims and collapses runs of spaces
		if l == "" {
			continue
		}
		if p := labelProblem(l); p != "" {
			bad[name] = p
			continue
		}
		if k := strings.ToLower(l); seen[k] {
			bad[name] = "\"" + l + "\" is listed twice."
		} else {
			seen[k] = true
			out = append(out, l)
		}
	}
	if len(out) == 0 && bad[name] == "" {
		bad[name] = "Keep at least one choice."
	}
	if len(out) > MaxOptions {
		bad[name] = "Use at most 20 choices."
	}
	return out
}

// Clean tidies both lists (spaces, blanks) and reports a message for each list that cannot be accepted.
func (o *LeadOptions) Clean() map[string]string {
	bad := map[string]string{}
	o.BudgetRanges = cleanList(o.BudgetRanges, "budgetRanges", bad)
	o.Timelines = cleanList(o.Timelines, "timelines", bad)
	return bad
}

// LoadLeadOptions returns what staff saved, or the defaults when nothing usable is saved. A damaged saved list is ignored as a
// whole rather than used in part, and a database problem also gives the defaults, so the forms always have choices to offer.
func LoadLeadOptions(ctx context.Context, q interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}) (LeadOptions, bool) {
	var raw []byte
	if err := q.QueryRowContext(ctx, `select value from site_settings where key = $1`, leadOptionsKey).Scan(&raw); err != nil {
		return DefaultLeadOptions(), false
	}
	var o LeadOptions
	if json.Unmarshal(raw, &o) != nil || len(o.Clean()) > 0 {
		return DefaultLeadOptions(), false
	}
	return o, true
}

// SaveLeadOptions stores the lists. It takes anything that can run a statement, so it can be part of a larger transaction.
func SaveLeadOptions(ctx context.Context, ex interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}, o LeadOptions) error {
	b, err := json.Marshal(o)
	if err != nil {
		return err
	}
	_, err = ex.ExecContext(ctx, `insert into site_settings (key, value, updated_at) values ($1, $2, now())
		on conflict (key) do update set value = excluded.value, updated_at = now()`, leadOptionsKey, b)
	return err
}

// Lists is a convenience for callers that only need the current choices (the AI brief request). It never fails.
func CurrentLeadOptions(ctx context.Context, db *sql.DB) LeadOptions {
	if db == nil {
		return DefaultLeadOptions()
	}
	o, _ := LoadLeadOptions(ctx, db)
	return o
}

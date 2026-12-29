// Package scoring ranks incoming leads so the team sees the most promising ones first.
//
// Design rules:
//   - Only signals about the REQUEST are used: whether a consultation was asked for, the budget and timeline the
//     visitor chose, how much detail they gave, and so on. Never the person's name, email address, country or
//     anything else about who they are.
//   - Every point is explained in plain language, and staff can override the result with a reason.
//   - The weights are settings, not code, so the business decides what matters.
package scoring

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

type Config struct {
	Consultation    int            `json:"consultation"`
	Budget          map[string]int `json:"budget"`   // points per budget range label
	Timeline        map[string]int `json:"timeline"` // points per timeline label
	DetailedMessage int            `json:"detailedMessage"`
	HasBrief        int            `json:"hasBrief"`
	ServiceChosen   int            `json:"serviceChosen"`
	Organization    int            `json:"organization"`
	DirectContact   int            `json:"directContact"`
	HighFrom        int            `json:"highFrom"`
	MediumFrom      int            `json:"mediumFrom"`
}

// DefaultConfig uses the budget and timeline labels from packages/shared/lead-options.json (a test keeps them identical).
func DefaultConfig() Config {
	return Config{
		Consultation:    20,
		Budget:          map[string]int{"$50,000 and above": 20, "$15,000 to $50,000": 14, "$5,000 to $15,000": 8, "Under $5,000": 3, "Not sure yet": 0},
		Timeline:        map[string]int{"As soon as possible": 15, "1 to 3 months": 10, "3 to 6 months": 4, "Flexible": 0},
		DetailedMessage: 10, HasBrief: 15, ServiceChosen: 5, Organization: 5, DirectContact: 5,
		HighFrom: 60, MediumFrom: 35,
	}
}

// Reconcile makes the point tables match the choices visitors are offered, so a renamed or added choice can never silently stop
// being scored. A choice that already has points keeps them (matched by exact label); a new one starts at 0 until the team gives
// it points under Lead scoring. Choices that are no longer offered are dropped, so leads that chose them score 0 for that factor.
// The second result lists the new choices that have no points yet, for the team to see.
func (c Config) Reconcile(budget, timelines []string) (Config, []string) {
	var unscored []string
	build := func(labels []string, old map[string]int) map[string]int {
		m := make(map[string]int, len(labels))
		for _, l := range labels {
			pts, had := old[l]
			if !had {
				unscored = append(unscored, l)
			}
			m[l] = pts
		}
		return m
	}
	c.Budget, c.Timeline = build(budget, c.Budget), build(timelines, c.Timeline)
	return c, unscored
}

const MinDetailedChars = 300

type Inputs struct {
	Consultation  bool
	BudgetRange   string
	Timeline      string
	MessageChars  int // what the visitor wrote (for a builder brief: their objectives and extra notes)
	HasBrief      bool
	Features      int
	Platforms     int
	Integrations  int
	ServiceChosen bool
	Organization  bool // whether an organization was named, not which one
	ContactMethod string
}

type Factor struct {
	Key    string `json:"key"`
	Label  string `json:"label"`
	Points int    `json:"points"`
	Max    int    `json:"max"`
	Reason string `json:"reason"`
}

type Result struct {
	Score      int      `json:"score"`
	Band       string   `json:"band"` // high | medium | low
	Factors    []Factor `json:"factors"`
	Complexity string   `json:"complexity"` // small | medium | large, or "" when there is no builder brief
}

func maxOf(m map[string]int) int {
	best := 0
	for _, v := range m {
		if v > best {
			best = v
		}
	}
	return best
}

func yesNo(cond bool, yes, no string) string {
	if cond {
		return yes
	}
	return no
}

// Compute scores one lead. It is pure: the same inputs and settings always give the same result.
func Compute(cfg Config, in Inputs) Result {
	pts := func(ok bool, n int) int {
		if ok {
			return n
		}
		return 0
	}
	budgetPts, timelinePts := cfg.Budget[in.BudgetRange], cfg.Timeline[in.Timeline]
	detailed := in.MessageChars >= MinDetailedChars
	direct := in.ContactMethod == "phone" || in.ContactMethod == "whatsapp"

	factors := []Factor{
		{"consultation", "Consultation requested", pts(in.Consultation, cfg.Consultation), cfg.Consultation, yesNo(in.Consultation, "Asked for a consultation", "No consultation requested")},
		{"budget", "Budget preference", budgetPts, maxOf(cfg.Budget), yesNo(in.BudgetRange != "", fmt.Sprintf("Chose \"%s\"", in.BudgetRange), "No budget preference given")},
		{"timeline", "Timeline preference", timelinePts, maxOf(cfg.Timeline), yesNo(in.Timeline != "", fmt.Sprintf("Chose \"%s\"", in.Timeline), "No timeline preference given")},
		{"detail", "Detailed description", pts(detailed, cfg.DetailedMessage), cfg.DetailedMessage, fmt.Sprintf("%s (%d characters, detailed from %d)", yesNo(detailed, "Described the project in detail", "Short description"), in.MessageChars, MinDetailedChars)},
		{"brief", "Completed the project builder", pts(in.HasBrief, cfg.HasBrief), cfg.HasBrief, yesNo(in.HasBrief, "Submitted a structured brief", "Sent a plain inquiry")},
		{"service", "Chose a service or project type", pts(in.ServiceChosen, cfg.ServiceChosen), cfg.ServiceChosen, yesNo(in.ServiceChosen, "Said what kind of project it is", "Did not choose a service")},
		{"organization", "Named an organization", pts(in.Organization, cfg.Organization), cfg.Organization, yesNo(in.Organization, "Gave an organization name", "No organization named")},
		{"contact", "Prefers a direct conversation", pts(direct, cfg.DirectContact), cfg.DirectContact, yesNo(direct, "Asked for a call or WhatsApp", "Prefers email")},
	}
	total := 0
	for _, f := range factors {
		total += f.Points
	}
	if total > 100 {
		total = 100
	}
	band := "low"
	switch {
	case total >= cfg.HighFrom:
		band = "high"
	case total >= cfg.MediumFrom:
		band = "medium"
	}
	return Result{Score: total, Band: band, Factors: factors, Complexity: complexity(in)}
}

// complexity mirrors the Project Builder's scope indicator: small up to 5 points, medium up to 10, otherwise large.
func complexity(in Inputs) string {
	if !in.HasBrief {
		return ""
	}
	points := float64(in.Features+in.Platforms) + float64(in.Integrations)*1.5
	switch {
	case points <= 5:
		return "small"
	case points <= 10:
		return "medium"
	}
	return "large"
}

// Validate rejects settings that are out of range or could never produce a "high" lead.
func (c Config) Validate() error {
	check := func(name string, v int) error {
		if v < 0 || v > 40 {
			return fmt.Errorf("%s must be between 0 and 40", name)
		}
		return nil
	}
	for name, v := range map[string]int{"consultation": c.Consultation, "detailedMessage": c.DetailedMessage, "hasBrief": c.HasBrief, "serviceChosen": c.ServiceChosen, "organization": c.Organization, "directContact": c.DirectContact} {
		if err := check(name, v); err != nil {
			return err
		}
	}
	for name, m := range map[string]map[string]int{"budget": c.Budget, "timeline": c.Timeline} {
		if len(m) > 20 {
			return fmt.Errorf("%s has too many options", name)
		}
		for label, v := range m {
			if n := utf8.RuneCountInString(strings.TrimSpace(label)); n < 1 || n > 60 {
				return fmt.Errorf("%s labels must be 1 to 60 characters", name)
			}
			if err := check(name+" \""+label+"\"", v); err != nil {
				return err
			}
		}
	}
	if c.MediumFrom < 1 || c.HighFrom > 100 || c.MediumFrom >= c.HighFrom {
		return errors.New("the Medium threshold must be at least 1 and lower than the High threshold, which can be at most 100")
	}
	if maxTotal := c.Consultation + maxOf(c.Budget) + maxOf(c.Timeline) + c.DetailedMessage + c.HasBrief + c.ServiceChosen + c.Organization + c.DirectContact; maxTotal < c.HighFrom {
		return fmt.Errorf("with these weights the best possible score is %d, so no lead could ever reach High (%d)", maxTotal, c.HighFrom)
	}
	return nil
}

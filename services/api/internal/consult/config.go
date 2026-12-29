// Package consult lets visitors book a consultation in slots the team has chosen.
//
// All time maths happens in one place and uses real time zones, so daylight saving changes cannot shift or
// double up slots. Visitors see times in their own time zone; the team's hours are set in the business time zone.
package consult

import (
	"fmt"
	"sort"
	"time"
)

type Window struct {
	Start string `json:"start"` // "09:00"
	End   string `json:"end"`   // "17:00"
}

type Config struct {
	Enabled        bool                `json:"enabled"`
	Timezone       string              `json:"timezone"` // IANA name, for example "Africa/Nairobi"
	Weekly         map[string][]Window `json:"weekly"`   // keys mon, tue, wed, thu, fri, sat, sun
	SlotMinutes    int                 `json:"slotMinutes"`
	MinNoticeHours int                 `json:"minNoticeHours"`
	MaxDaysAhead   int                 `json:"maxDaysAhead"`
	MaxPerDay      int                 `json:"maxPerDay"`
	BlackoutDates  []string            `json:"blackoutDates"` // "2026-12-25"
}

var dayKeys = []string{"sun", "mon", "tue", "wed", "thu", "fri", "sat"} // indexed by time.Weekday

// DefaultConfig is switched OFF: the team reviews the hours and turns booking on deliberately.
func DefaultConfig() Config {
	office := []Window{{Start: "09:00", End: "17:00"}}
	return Config{
		Enabled: false, Timezone: "Africa/Nairobi",
		Weekly:      map[string][]Window{"mon": office, "tue": office, "wed": office, "thu": office, "fri": office},
		SlotMinutes: 30, MinNoticeHours: 24, MaxDaysAhead: 30, MaxPerDay: 6, BlackoutDates: []string{},
	}
}

func parseClock(s string) (int, error) {
	t, err := time.Parse("15:04", s)
	if err != nil {
		return 0, fmt.Errorf("%q is not a time like 09:00", s)
	}
	return t.Hour()*60 + t.Minute(), nil
}

// Validate rejects settings that would produce confusing or impossible slots.
func (c Config) Validate() error {
	if len(c.Timezone) == 0 || len(c.Timezone) > 64 {
		return fmt.Errorf("choose a time zone such as Africa/Nairobi")
	}
	if _, err := time.LoadLocation(c.Timezone); err != nil {
		return fmt.Errorf("%q is not a known time zone", c.Timezone)
	}
	if c.SlotMinutes < 15 || c.SlotMinutes > 120 || c.SlotMinutes%5 != 0 {
		return fmt.Errorf("a consultation must be 15 to 120 minutes, in steps of 5")
	}
	if c.MinNoticeHours < 0 || c.MinNoticeHours > 168 {
		return fmt.Errorf("minimum notice must be between 0 and 168 hours")
	}
	if c.MaxDaysAhead < 1 || c.MaxDaysAhead > 90 {
		return fmt.Errorf("visitors can book between 1 and 90 days ahead")
	}
	if c.MaxPerDay < 1 || c.MaxPerDay > 48 {
		return fmt.Errorf("the daily limit must be between 1 and 48")
	}
	if len(c.BlackoutDates) > 60 {
		return fmt.Errorf("too many days off (maximum 60)")
	}
	for _, d := range c.BlackoutDates {
		if _, err := time.Parse("2006-01-02", d); err != nil {
			return fmt.Errorf("%q is not a date like 2026-12-25", d)
		}
	}
	valid := map[string]bool{}
	for _, k := range dayKeys {
		valid[k] = true
	}
	windows := 0
	for day, ws := range c.Weekly {
		if !valid[day] {
			return fmt.Errorf("%q is not a day (use mon, tue, wed, thu, fri, sat, sun)", day)
		}
		if len(ws) > 4 {
			return fmt.Errorf("at most 4 time ranges per day")
		}
		type span struct{ a, b int }
		var spans []span
		for _, w := range ws {
			a, err := parseClock(w.Start)
			if err != nil {
				return err
			}
			b, err := parseClock(w.End)
			if err != nil {
				return err
			}
			if b <= a {
				return fmt.Errorf("%s: %s must end after it starts", day, w.Start+" to "+w.End)
			}
			if b-a < c.SlotMinutes {
				return fmt.Errorf("%s: %s to %s is shorter than one consultation", day, w.Start, w.End)
			}
			spans = append(spans, span{a, b})
			windows++
		}
		sort.Slice(spans, func(i, j int) bool { return spans[i].a < spans[j].a })
		for i := 1; i < len(spans); i++ {
			if spans[i].a < spans[i-1].b {
				return fmt.Errorf("%s: time ranges overlap", day)
			}
		}
	}
	if c.Enabled && windows == 0 {
		return fmt.Errorf("add at least one time range before turning booking on")
	}
	return nil
}

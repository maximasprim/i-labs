package consult

import (
	"sort"
	"time"
)

// Booking is an existing consultation that blocks time.
type Booking struct {
	Start   time.Time
	Minutes int
}

// Slots lists the start times a visitor may book, in UTC, for starts in [from, to).
// It honours the weekly hours, days off, minimum notice, how far ahead people may book, the daily limit,
// and existing bookings (including partial overlaps if the slot length was changed later).
func Slots(cfg Config, from, to, now time.Time, booked []Booking) ([]time.Time, error) {
	loc, err := time.LoadLocation(cfg.Timezone)
	if err != nil {
		return nil, err
	}
	if !cfg.Enabled || !to.After(from) {
		return []time.Time{}, nil
	}
	earliest := now.Add(time.Duration(cfg.MinNoticeHours) * time.Hour)
	latest := now.AddDate(0, 0, cfg.MaxDaysAhead)
	dur := time.Duration(cfg.SlotMinutes) * time.Minute
	off := map[string]bool{}
	for _, d := range cfg.BlackoutDates {
		off[d] = true
	}
	perDay := map[string]int{}
	for _, b := range booked {
		perDay[b.Start.In(loc).Format("2006-01-02")]++
	}
	taken := func(start time.Time) bool {
		end := start.Add(dur)
		for _, b := range booked {
			if start.Before(b.Start.Add(time.Duration(b.Minutes)*time.Minute)) && b.Start.Before(end) {
				return true
			}
		}
		return false
	}

	var out []time.Time
	first, last := from.In(loc), to.In(loc)
	for d := time.Date(first.Year(), first.Month(), first.Day(), 0, 0, 0, 0, loc); !d.After(last); d = time.Date(d.Year(), d.Month(), d.Day()+1, 0, 0, 0, 0, loc) {
		key := d.Format("2006-01-02")
		if off[key] || perDay[key] >= cfg.MaxPerDay {
			continue
		}
		for _, w := range cfg.Weekly[dayKeys[d.Weekday()]] {
			a, _ := parseClock(w.Start)
			b, _ := parseClock(w.End)
			winStart := time.Date(d.Year(), d.Month(), d.Day(), a/60, a%60, 0, 0, loc)
			winEnd := time.Date(d.Year(), d.Month(), d.Day(), b/60, b%60, 0, 0, loc)
			for s := winStart; !s.Add(dur).After(winEnd); s = s.Add(dur) {
				if s.Before(from) || !s.Before(to) || s.Before(earliest) || s.After(latest) || taken(s) {
					continue
				}
				out = append(out, s.UTC())
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Before(out[j]) })
	// Daylight saving can make two ranges touch or repeat; never offer the same moment twice.
	uniq := out[:0]
	for i, t := range out {
		if i == 0 || !t.Equal(out[i-1]) {
			uniq = append(uniq, t)
		}
	}
	return uniq, nil
}

// IsAvailable reports whether start is exactly one of the offered slots.
func IsAvailable(cfg Config, start, now time.Time, booked []Booking) bool {
	slots, err := Slots(cfg, start.Add(-time.Minute), start.Add(time.Minute), now, booked)
	if err != nil {
		return false
	}
	for _, s := range slots {
		if s.Equal(start) {
			return true
		}
	}
	return false
}

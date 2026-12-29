package consult

import (
	"strings"
	"testing"
	"time"
)

func cfg() Config {
	c := DefaultConfig()
	c.Enabled = true
	c.MinNoticeHours = 0
	return c
}

func utc(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return t
}

func fmtAll(ts []time.Time) string {
	var s []string
	for _, t := range ts {
		s = append(s, t.Format("01-02T15:04"))
	}
	return strings.Join(s, " ")
}

func TestDefaultsAreValidAndOff(t *testing.T) {
	if err := DefaultConfig().Validate(); err != nil {
		t.Fatal(err)
	}
	if DefaultConfig().Enabled {
		t.Error("booking must start switched off until the team turns it on")
	}
	if got, _ := Slots(DefaultConfig(), utc("2026-10-19T00:00:00Z"), utc("2026-10-20T00:00:00Z"), utc("2026-10-01T00:00:00Z"), nil); len(got) != 0 {
		t.Error("a disabled calendar offers no slots")
	}
}

func TestSlotsInTheBusinessTimeZone(t *testing.T) {
	c := cfg()                                                                                                       // Africa/Nairobi is UTC+3, 09:00 to 17:00, 30 minute slots
	got, err := Slots(c, utc("2026-10-19T00:00:00Z"), utc("2026-10-20T00:00:00Z"), utc("2026-10-01T00:00:00Z"), nil) // a Monday
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 16 || got[0].Format(time.RFC3339) != "2026-10-19T06:00:00Z" || got[15].Format(time.RFC3339) != "2026-10-19T13:30:00Z" {
		t.Errorf("Monday: %d slots %s", len(got), fmtAll(got))
	}
	if got, _ := Slots(c, utc("2026-10-24T00:00:00Z"), utc("2026-10-26T00:00:00Z"), utc("2026-10-01T00:00:00Z"), nil); len(got) != 0 {
		t.Errorf("Saturday and Sunday have no hours: %s", fmtAll(got))
	}
}

func TestDaylightSavingShiftsTheUTCTimesNotTheLocalHours(t *testing.T) {
	c := cfg()
	c.Timezone = "Europe/London"
	c.SlotMinutes = 60
	c.MaxDaysAhead = 90
	week := func(now, from, to string) []time.Time {
		got, err := Slots(c, utc(from), utc(to), utc(now), nil)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) == 0 {
			t.Fatalf("no slots between %s and %s: the test would prove nothing", from, to)
		}
		return got
	}
	// UK clocks go forward on 29 March 2026: 09:00 local is 09:00Z before and 08:00Z after.
	before := week("2026-02-15T00:00:00Z", "2026-03-27T00:00:00Z", "2026-03-28T00:00:00Z") // Friday, GMT
	after := week("2026-02-15T00:00:00Z", "2026-03-30T00:00:00Z", "2026-03-31T00:00:00Z")  // Monday, BST
	if before[0].Format("15:04") != "09:00" || after[0].Format("15:04") != "08:00" || len(before) != 8 || len(after) != 8 {
		t.Errorf("before %s | after %s", fmtAll(before), fmtAll(after))
	}
	// Clocks go back on 25 October 2026: Friday 23 is still BST, Monday 26 is GMT.
	bst := week("2026-10-01T00:00:00Z", "2026-10-23T00:00:00Z", "2026-10-24T00:00:00Z")
	gmt := week("2026-10-01T00:00:00Z", "2026-10-26T00:00:00Z", "2026-10-27T00:00:00Z")
	if bst[0].Format("15:04") != "08:00" || gmt[0].Format("15:04") != "09:00" || len(bst) != 8 || len(gmt) != 8 {
		t.Errorf("bst %s | gmt %s", fmtAll(bst), fmtAll(gmt))
	}
}

func TestTheDayTheClocksChangeNeverProducesDuplicateOrOverlappingSlots(t *testing.T) {
	// Around the real 2026 transitions for four zones, with ranges that touch each other through the night.
	cases := []struct{ tz, now, from, to string }{
		{"Europe/London", "2026-03-01T00:00:00Z", "2026-03-20T00:00:00Z", "2026-04-05T00:00:00Z"},
		{"Europe/London", "2026-10-01T00:00:00Z", "2026-10-20T00:00:00Z", "2026-11-05T00:00:00Z"},
		{"America/New_York", "2026-03-01T00:00:00Z", "2026-03-01T00:00:00Z", "2026-03-20T00:00:00Z"},
		{"America/New_York", "2026-10-20T00:00:00Z", "2026-10-25T00:00:00Z", "2026-11-12T00:00:00Z"},
		{"Australia/Sydney", "2026-03-20T00:00:00Z", "2026-03-30T00:00:00Z", "2026-04-12T00:00:00Z"},
		{"Australia/Sydney", "2026-09-20T00:00:00Z", "2026-09-28T00:00:00Z", "2026-10-12T00:00:00Z"},
		{"Africa/Nairobi", "2026-03-01T00:00:00Z", "2026-03-01T00:00:00Z", "2026-04-01T00:00:00Z"}, // no daylight saving at all
	}
	for _, c := range cases {
		cf := cfg()
		cf.Timezone, cf.SlotMinutes, cf.MaxPerDay, cf.MaxDaysAhead = c.tz, 30, 48, 90
		cf.Weekly = map[string][]Window{}
		for _, d := range dayKeys {
			cf.Weekly[d] = []Window{{"00:00", "06:00"}, {"06:00", "12:00"}, {"12:00", "18:00"}, {"18:00", "23:30"}}
		}
		got, err := Slots(cf, utc(c.from), utc(c.to), utc(c.now), nil)
		if err != nil {
			t.Fatalf("%s: %v", c.tz, err)
		}
		if len(got) < 200 {
			t.Fatalf("%s %s: only %d slots, the check would prove nothing", c.tz, c.from, len(got))
		}
		for i := 1; i < len(got); i++ {
			if got[i].Sub(got[i-1]) < 30*time.Minute {
				t.Fatalf("%s: slots %s and %s overlap or repeat", c.tz, got[i-1], got[i])
			}
		}
	}
}

func TestNoticeHorizonDaysOffAndDailyLimit(t *testing.T) {
	c := cfg()
	now := utc("2026-10-19T06:00:00Z")
	c.MinNoticeHours = 3
	got, _ := Slots(c, utc("2026-10-19T00:00:00Z"), utc("2026-10-20T00:00:00Z"), now, nil)
	if got[0].Format(time.RFC3339) != "2026-10-19T09:00:00Z" {
		t.Errorf("3 hours of notice from 06:00Z: first slot %s", got[0])
	}
	c.MinNoticeHours, c.MaxDaysAhead = 0, 2
	if got, _ := Slots(c, utc("2026-10-19T00:00:00Z"), utc("2026-11-30T00:00:00Z"), now, nil); got[len(got)-1].After(now.AddDate(0, 0, 2)) {
		t.Errorf("must not offer beyond the horizon: last %s", got[len(got)-1])
	}
	c.MaxDaysAhead, c.BlackoutDates = 30, []string{"2026-10-20"}
	got, _ = Slots(c, utc("2026-10-19T00:00:00Z"), utc("2026-10-22T00:00:00Z"), utc("2026-10-01T00:00:00Z"), nil)
	for _, s := range got {
		if s.Format("2006-01-02") == "2026-10-20" {
			t.Errorf("a day off was offered: %s", s)
		}
	}
	c.BlackoutDates, c.MaxPerDay = nil, 2
	booked := []Booking{{utc("2026-10-19T06:00:00Z"), 30}, {utc("2026-10-19T06:30:00Z"), 30}}
	got, _ = Slots(c, utc("2026-10-19T00:00:00Z"), utc("2026-10-20T00:00:00Z"), utc("2026-10-01T00:00:00Z"), booked)
	if len(got) != 0 {
		t.Errorf("a day at its limit offers nothing: %s", fmtAll(got))
	}
}

func TestExistingBookingsBlockTimeIncludingPartialOverlaps(t *testing.T) {
	c := cfg()
	booked := []Booking{{utc("2026-10-19T07:00:00Z"), 30}}
	got, _ := Slots(c, utc("2026-10-19T00:00:00Z"), utc("2026-10-19T10:00:00Z"), utc("2026-10-01T00:00:00Z"), booked)
	if strings.Contains(fmtAll(got), "07:00") || !strings.Contains(fmtAll(got), "06:30") || !strings.Contains(fmtAll(got), "07:30") {
		t.Errorf("only the booked slot should disappear: %s", fmtAll(got))
	}
	// the team later switches to 60 minute slots: a 60 minute slot that would overlap the booking is not offered
	c.SlotMinutes = 60
	got, _ = Slots(c, utc("2026-10-19T00:00:00Z"), utc("2026-10-19T10:00:00Z"), utc("2026-10-01T00:00:00Z"), booked)
	if strings.Contains(fmtAll(got), "07:00") || !strings.Contains(fmtAll(got), "06:00") || !strings.Contains(fmtAll(got), "08:00") {
		t.Errorf("only the hour that overlaps the 07:00 booking is hidden; one ending exactly at 07:00 is fine: %s", fmtAll(got))
	}
	partial := []Booking{{utc("2026-10-19T06:30:00Z"), 30}}
	got, _ = Slots(c, utc("2026-10-19T00:00:00Z"), utc("2026-10-19T10:00:00Z"), utc("2026-10-01T00:00:00Z"), partial)
	if strings.Contains(fmtAll(got), "06:00") || !strings.Contains(fmtAll(got), "07:00") {
		t.Errorf("an hour that only partly overlaps a booking must be hidden: %s", fmtAll(got))
	}
}

func TestIsAvailableIsExact(t *testing.T) {
	c := cfg()
	now := utc("2026-10-01T00:00:00Z")
	if !IsAvailable(c, utc("2026-10-19T06:00:00Z"), now, nil) {
		t.Error("a real slot should be available")
	}
	for _, bad := range []string{"2026-10-19T06:15:00Z", "2026-10-19T05:30:00Z", "2026-10-24T06:00:00Z", "2026-10-19T14:00:00Z"} {
		if IsAvailable(c, utc(bad), now, nil) {
			t.Errorf("%s is not an offered slot", bad)
		}
	}
	if IsAvailable(c, utc("2026-10-19T06:00:00Z"), now, []Booking{{utc("2026-10-19T06:00:00Z"), 30}}) {
		t.Error("a booked slot is no longer available")
	}
}

func TestValidate(t *testing.T) {
	bad := map[string]func(*Config){
		"unknown zone":        func(c *Config) { c.Timezone = "Mars/Olympus" },
		"empty zone":          func(c *Config) { c.Timezone = "" },
		"slot too short":      func(c *Config) { c.SlotMinutes = 10 },
		"slot not step of 5":  func(c *Config) { c.SlotMinutes = 33 },
		"slot too long":       func(c *Config) { c.SlotMinutes = 180 },
		"negative notice":     func(c *Config) { c.MinNoticeHours = -1 },
		"horizon too far":     func(c *Config) { c.MaxDaysAhead = 400 },
		"daily limit zero":    func(c *Config) { c.MaxPerDay = 0 },
		"bad blackout date":   func(c *Config) { c.BlackoutDates = []string{"25/12/2026"} },
		"unknown day":         func(c *Config) { c.Weekly["funday"] = []Window{{"09:00", "10:00"}} },
		"bad time":            func(c *Config) { c.Weekly["mon"] = []Window{{"9am", "10:00"}} },
		"end before start":    func(c *Config) { c.Weekly["mon"] = []Window{{"17:00", "09:00"}} },
		"shorter than a slot": func(c *Config) { c.Weekly["mon"] = []Window{{"09:00", "09:20"}} },
		"overlapping ranges":  func(c *Config) { c.Weekly["mon"] = []Window{{"09:00", "12:00"}, {"11:00", "15:00"}} },
		"too many ranges": func(c *Config) {
			c.Weekly["mon"] = []Window{{"01:00", "02:00"}, {"02:00", "03:00"}, {"03:00", "04:00"}, {"04:00", "05:00"}, {"05:00", "06:00"}}
		},
		"on with no hours": func(c *Config) { c.Enabled, c.Weekly = true, map[string][]Window{} },
	}
	for name, mutate := range bad {
		c := DefaultConfig()
		mutate(&c)
		if err := c.Validate(); err == nil {
			t.Errorf("%s: should be rejected", name)
		}
	}
	ok := DefaultConfig()
	ok.Weekly["mon"] = []Window{{"09:00", "12:00"}, {"12:00", "15:00"}} // touching is fine
	if err := ok.Validate(); err != nil {
		t.Errorf("touching ranges are allowed: %v", err)
	}
}

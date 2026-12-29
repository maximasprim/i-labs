// Package calendar publishes bookings and course dates as a feed that Google, Outlook and Apple calendars can subscribe to.
package calendar

import (
	"crypto/subtle"
	"database/sql"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
)

var escape = strings.NewReplacer(`\`, `\\`, ";", `\;`, ",", `\,`, "\r", "", "\n", `\n`)

func stamp(t time.Time) string { return t.UTC().Format("20060102T150405Z") }

// Feed needs the secret token in the address. It is off unless CALENDAR_FEED_TOKEN is at least 24 characters.
func Feed(db *sql.DB, log *slog.Logger) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		want := os.Getenv("CALENDAR_FEED_TOKEN")
		if len(want) < 24 || subtle.ConstantTimeCompare([]byte(chi.URLParam(r, "token")), []byte(want)) != 1 {
			http.NotFound(w, r)
			return
		}
		// Names and references only: calendar services keep a copy, so no email addresses or notes.
		rows, err := db.QueryContext(r.Context(), `
			select id::text, preferred_start, duration_minutes, 'Consultation: ' || full_name || ' (' || reference || ', ' || status || ')', coalesce(meeting_url, '')
			from consultation_requests where status in ('requested','confirmed') and preferred_start > now() - interval '30 days'
			union all
			select s.id::text, s.starts_at, 60, 'Course: ' || c.title, s.location
			from course_sessions s join courses c on c.id = s.course_id where c.status = 'published' and s.starts_at > now() - interval '30 days'
			order by 2 limit 500`)
		if err != nil {
			log.Error("calendar feed failed", "err", err)
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		defer rows.Close()
		var b strings.Builder
		b.WriteString("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//PriMus Solutions//Bookings//EN\r\nX-WR-CALNAME:PriMus bookings\r\n")
		for rows.Next() {
			var id, title, place string
			var start time.Time
			var minutes int
			if err := rows.Scan(&id, &start, &minutes, &title, &place); err != nil {
				log.Error("calendar feed failed", "err", err)
				http.Error(w, "unavailable", http.StatusServiceUnavailable)
				return
			}
			b.WriteString("BEGIN:VEVENT\r\nUID:" + id + "@primus\r\nDTSTAMP:" + stamp(time.Now()) + "\r\nDTSTART:" + stamp(start) +
				"\r\nDTEND:" + stamp(start.Add(time.Duration(minutes)*time.Minute)) + "\r\nSUMMARY:" + escape.Replace(title) + "\r\nLOCATION:" + escape.Replace(place) + "\r\nEND:VEVENT\r\n")
		}
		if err := rows.Err(); err != nil {
			http.Error(w, "unavailable", http.StatusServiceUnavailable)
			return
		}
		b.WriteString("END:VCALENDAR\r\n")
		w.Header().Set("Content-Type", "text/calendar; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write([]byte(b.String()))
	}
}

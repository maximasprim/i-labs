package admin

import (
	"net/http"
	"time"

	"github.com/primus-solutions/api/internal/httpx"
)

type Stage struct {
	Stage          string   `json:"stage"`
	Reached        int      `json:"reached"`
	FromPrevious   *float64 `json:"fromPrevious"`   // share of the previous stage that got here, 0 to 1
	FromFirstStage *float64 `json:"fromFirstStage"` // share of all new leads that got here, 0 to 1
}

type CountRow struct {
	Key   string `json:"key"`
	Kind  string `json:"kind,omitempty"`
	Count int    `json:"count"`
}

type WeekRow struct {
	Week  string `json:"week"`
	Count int    `json:"count"`
}

func ratio(a, b int) *float64 {
	if b == 0 {
		return nil
	}
	v := float64(a) / float64(b)
	return &v
}

// reports summarises leads created in a period (default: the last 90 days).
//
// The funnel counts leads that EVER reached each stage, using the recorded status history, so a lead that was
// won straight from "new" still counts as having reached every earlier stage. Leads moved before history was
// kept are approximate (their history is flagged as such in the database).
func (s Service) reports(w http.ResponseWriter, r *http.Request) {
	now := time.Now().UTC()
	from, to := now.AddDate(0, 0, -90).Truncate(24*time.Hour), now.Truncate(24*time.Hour)
	parse := func(key string, dst *time.Time) error {
		if v := r.URL.Query().Get(key); v != "" {
			d, err := time.Parse("2006-01-02", v)
			if err != nil {
				return invalid("Dates must look like 2026-10-31.", map[string]string{key: "Invalid date."})
			}
			*dst = d
		}
		return nil
	}
	if err := parse("from", &from); err != nil {
		s.fail(w, err)
		return
	}
	if err := parse("to", &to); err != nil {
		s.fail(w, err)
		return
	}
	if to.Before(from) || to.Sub(from) > 366*24*time.Hour {
		s.fail(w, invalid("Choose a period of up to 366 days that ends after it starts.", map[string]string{"to": "Choose a period of up to 366 days."}))
		return
	}
	end := to.AddDate(0, 0, 1) // inclusive of the last day
	ctx := r.Context()
	out := map[string]any{"period": map[string]string{"from": from.Format("2006-01-02"), "to": to.Format("2006-01-02")}}

	var total, spam, won, lost int
	if err := s.DB.QueryRowContext(ctx, `select count(*), count(*) filter (where status='spam'), count(*) filter (where status='won'), count(*) filter (where status='lost')
		from project_inquiries where created_at >= $1 and created_at < $2`, from, end).Scan(&total, &spam, &won, &lost); err != nil {
		s.fail(w, err)
		return
	}
	out["totals"] = map[string]int{"leads": total, "spam": spam, "won": won, "lost": lost}

	// Funnel (spam excluded)
	var r1, r2, r3, r4, r5 int
	if err := s.DB.QueryRowContext(ctx, `
		with cohort as (select id from project_inquiries where created_at >= $1 and created_at < $2 and status <> 'spam'),
		ranks as (
		  select h.inquiry_id, max(case h.to_status::text when 'new' then 1 when 'contacted' then 2 when 'qualified' then 3 when 'proposal' then 4 when 'won' then 5 else 0 end) as r
		  from lead_status_history h join cohort c on c.id = h.inquiry_id group by h.inquiry_id)
		select count(*) filter (where r >= 1), count(*) filter (where r >= 2), count(*) filter (where r >= 3), count(*) filter (where r >= 4), count(*) filter (where r >= 5) from ranks`, from, end).
		Scan(&r1, &r2, &r3, &r4, &r5); err != nil {
		s.fail(w, err)
		return
	}
	counts := []int{r1, r2, r3, r4, r5}
	names := []string{"new", "contacted", "qualified", "proposal", "won"}
	funnel := make([]Stage, 0, 5)
	for i, n := range names {
		st := Stage{Stage: n, Reached: counts[i], FromFirstStage: ratio(counts[i], counts[0])}
		if i > 0 {
			st.FromPrevious = ratio(counts[i], counts[i-1])
		}
		funnel = append(funnel, st)
	}
	out["funnel"] = funnel

	// Response times
	var responded, within24h, waiting int
	var avgH, medianH *float64
	if err := s.DB.QueryRowContext(ctx, `select count(*) filter (where first_response_at is not null),
			(avg(extract(epoch from first_response_at - created_at)) / 3600.0)::float8,
			(percentile_cont(0.5) within group (order by extract(epoch from first_response_at - created_at)) / 3600.0)::float8,
			count(*) filter (where first_response_at is not null and first_response_at - created_at <= interval '24 hours'),
			count(*) filter (where first_response_at is null and status = 'new' and created_at < now() - interval '24 hours')
		from project_inquiries where created_at >= $1 and created_at < $2 and status <> 'spam'`, from, end).Scan(&responded, &avgH, &medianH, &within24h, &waiting); err != nil {
		s.fail(w, err)
		return
	}
	out["responseTime"] = map[string]any{"responded": responded, "averageHours": avgH, "medianHours": medianH, "within24Hours": ratio(within24h, responded), "waitingOver24Hours": waiting}

	rowsOf := func(query string, kind string) ([]CountRow, error) {
		rows, err := s.DB.QueryContext(ctx, query, from, end)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		res := []CountRow{}
		for rows.Next() {
			var c CountRow
			var k string
			if err := rows.Scan(&k, &c.Kind, &c.Count); err != nil {
				return nil, err
			}
			c.Key = k
			res = append(res, c)
		}
		return res, rows.Err()
	}
	var err error
	if out["serviceDemand"], err = rowsOf(`select coalesce(nullif(i.service_slug,''), b.category, 'not chosen'), case when nullif(i.service_slug,'') is not null then 'service' when b.category is not null then 'project type' else '' end, count(*)
		from project_inquiries i left join project_briefs b on b.inquiry_id = i.id
		where i.created_at >= $1 and i.created_at < $2 and i.status <> 'spam' group by 1, 2 order by 3 desc, 1 limit 10`, ""); err != nil {
		s.fail(w, err)
		return
	}
	if out["sources"], err = rowsOf(`select source, '', count(*) from project_inquiries where created_at >= $1 and created_at < $2 and status <> 'spam' group by 1 order by 3 desc, 1`, ""); err != nil {
		s.fail(w, err)
		return
	}
	if out["priority"], err = rowsOf(`select coalesce(priority_override, priority_band, 'unscored'), case when priority_override is not null then 'overridden' else '' end, count(*)
		from project_inquiries where created_at >= $1 and created_at < $2 and status <> 'spam' group by 1, 2 order by 1, 2`, ""); err != nil {
		s.fail(w, err)
		return
	}
	weeks := []WeekRow{}
	wr, err := s.DB.QueryContext(ctx, `select to_char(date_trunc('week', created_at), 'YYYY-MM-DD'), count(*) from project_inquiries where created_at >= $1 and created_at < $2 and status <> 'spam' group by 1 order by 1`, from, end)
	if err != nil {
		s.fail(w, err)
		return
	}
	defer wr.Close()
	for wr.Next() {
		var x WeekRow
		if err := wr.Scan(&x.Week, &x.Count); err != nil {
			s.fail(w, err)
			return
		}
		weeks = append(weeks, x)
	}
	out["weekly"] = weeks
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: out})
}

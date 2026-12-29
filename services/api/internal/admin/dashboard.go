package admin

import (
	"net/http"

	"github.com/primus-solutions/api/internal/auth"
	"github.com/primus-solutions/api/internal/httpx"
)

func (s Service) dashboard(w http.ResponseWriter, r *http.Request) {
	me, _ := auth.FromContext(r.Context())
	ctx := r.Context()
	out := map[string]any{}
	one := func(dst any, q string) error { return s.DB.QueryRowContext(ctx, q).Scan(dst) }

	published := map[string]int{}
	for k, q := range map[string]string{
		"articles": `select count(*) from articles a where (a.status = 'published' and (a.publish_at is null or a.publish_at <= now())) or (a.status = 'scheduled' and a.publish_at <= now())`,
		"projects": `select count(*) from projects where status = 'published'`,
		"products": `select count(*) from products where status = 'published'`,
	} {
		var n int
		if err := one(&n, q); err != nil {
			s.fail(w, err)
			return
		}
		published[k] = n
	}
	out["published"] = published

	if me.Role == "owner" || me.Role == "admin" || me.Role == "sales" {
		byStatus := map[string]int{}
		rows, err := s.DB.QueryContext(ctx, `select status::text, count(*) from project_inquiries group by 1`)
		if err != nil {
			s.fail(w, err)
			return
		}
		for rows.Next() {
			var st string
			var n int
			if err := rows.Scan(&st, &n); err != nil {
				rows.Close()
				s.fail(w, err)
				return
			}
			byStatus[st] = n
		}
		rows.Close()
		out["leadsByStatus"] = byStatus

		var newWeek, unassigned, overdue, consults int
		var avgHours *float64
		for dst, q := range map[any]string{
			&newWeek:    `select count(*) from project_inquiries where created_at > now() - interval '7 days' and status::text <> 'spam'`,
			&unassigned: `select count(*) from project_inquiries where status::text = 'new' and assigned_to is null`,
			&overdue:    `select count(*) from project_inquiries where follow_up_at < now() and status::text in ('new','contacted','qualified','proposal')`,
			&consults:   `select count(*) from consultation_requests where status in ('requested','confirmed') and preferred_start > now()`,
		} {
			if err := one(dst, q); err != nil {
				s.fail(w, err)
				return
			}
		}
		if err := one(&avgHours, `select (avg(extract(epoch from (first_response_at - created_at))) / 3600.0)::float8 from project_inquiries where first_response_at is not null and created_at > now() - interval '30 days'`); err != nil {
			s.fail(w, err)
			return
		}
		out["newLast7Days"], out["unassignedNew"], out["overdueFollowUps"], out["upcomingConsultations"], out["avgFirstResponseHours"] = newWeek, unassigned, overdue, consults, avgHours
	}
	// The activity feed can mention lead and team actions, so it is limited to owners and admins.
	if me.Role == "owner" || me.Role == "admin" {
		act, err := s.activity(ctx, ``)
		if err != nil {
			s.fail(w, err)
			return
		}
		if len(act) > 10 {
			act = act[:10]
		}
		out["recentActivity"] = act
	}
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: out})
}

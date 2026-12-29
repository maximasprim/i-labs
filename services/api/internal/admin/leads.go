package admin

import (
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/primus-solutions/api/internal/attachment"
	"github.com/primus-solutions/api/internal/auth"
	"github.com/primus-solutions/api/internal/httpx"
)

var leadStatuses = map[string]bool{"new": true, "contacted": true, "qualified": true, "proposal": true, "won": true, "lost": true, "spam": true}

type Lead struct {
	ID              string     `json:"id"`
	Reference       string     `json:"reference"`
	FullName        string     `json:"fullName"`
	Email           string     `json:"email"`
	Organization    string     `json:"organization"`
	Country         string     `json:"country"`
	ServiceSlug     string     `json:"serviceSlug"`
	Status          string     `json:"status"`
	Source          string     `json:"source"`
	AssignedTo      *string    `json:"assignedTo"`
	AssignedName    string     `json:"assignedName"`
	FollowUpAt      *time.Time `json:"followUpAt"`
	FirstResponseAt *time.Time `json:"firstResponseAt"`
	CreatedAt       time.Time  `json:"createdAt"`
	PriorityScore   *int       `json:"priorityScore"`
	PriorityBand    string     `json:"priorityBand"` // computed from the score settings
	Priority        string     `json:"priority"`     // what staff see: the override if there is one, else the computed band
	Overridden      bool       `json:"overridden"`
	Complexity      string     `json:"complexity"`
}

type Note struct {
	ID        string    `json:"id"`
	Author    string    `json:"author"`
	Body      string    `json:"body"`
	CreatedAt time.Time `json:"createdAt"`
}

type Activity struct {
	Actor     string          `json:"actor"`
	Action    string          `json:"action"`
	Entity    string          `json:"entity"`
	EntityID  string          `json:"entityId"`
	Detail    json.RawMessage `json:"detail"`
	CreatedAt time.Time       `json:"createdAt"`
}

type LeadDetail struct {
	Lead
	Description   string     `json:"description"` // untrusted visitor text: render as plain text only
	BudgetRange   string     `json:"budgetRange"`
	Timeline      string     `json:"timeline"`
	ContactMethod string     `json:"contactMethod"`
	Notes         []Note     `json:"notes"`
	Brief         *BriefView `json:"brief"`
	Activity      []Activity `json:"activity"`
	Scoring       *Scoring   `json:"scoring"`
	// Files the visitor attached. Names are cleaned; the files themselves are only reachable by signed-in staff.
	Attachments []attachment.Info `json:"attachments"`
}

type BriefView struct {
	Category            string          `json:"category"`
	RequirementsMD      string          `json:"requirementsMd"` // untrusted: plain text only
	RequestConsultation bool            `json:"requestConsultation"`
	Answers             json.RawMessage `json:"answers"`
}

const leadCols = `i.id, i.reference, i.full_name, i.email, coalesce(i.organization,''), coalesce(i.country,''), coalesce(i.service_slug,''),
	i.status::text, i.source, i.assigned_to, coalesce(p.full_name,''), i.follow_up_at, i.first_response_at, i.created_at,
	i.priority_score, coalesce(i.priority_band,''), coalesce(i.priority_override, i.priority_band, ''), i.priority_override is not null, coalesce(i.complexity,'')`
const leadFrom = ` from project_inquiries i left join profiles p on p.id = i.assigned_to `

func scanLead(sc interface{ Scan(...any) error }) (Lead, error) {
	var l Lead
	var assigned sql.NullString
	var score sql.NullInt64
	err := sc.Scan(&l.ID, &l.Reference, &l.FullName, &l.Email, &l.Organization, &l.Country, &l.ServiceSlug, &l.Status, &l.Source,
		&assigned, &l.AssignedName, &l.FollowUpAt, &l.FirstResponseAt, &l.CreatedAt, &score, &l.PriorityBand, &l.Priority, &l.Overridden, &l.Complexity)
	if score.Valid {
		v := int(score.Int64)
		l.PriorityScore = &v
	}
	if assigned.Valid {
		l.AssignedTo = &assigned.String
	}
	return l, err
}

// leadFilter builds the shared WHERE clause for the list and the export.
func leadFilter(r *http.Request, me auth.User) (*qb, map[string]string, error) {
	q := &qb{}
	applied := map[string]string{}
	v := r.URL.Query()
	if s := strings.TrimSpace(v.Get("q")); s != "" {
		if len(s) > 100 {
			s = s[:100]
		}
		pat := "%" + likeEscape(s) + "%"
		q.args = append(q.args, pat)
		n := len(q.args)
		q.where = append(q.where, fmt.Sprintf(`(i.full_name ilike $%d escape '\' or i.email ilike $%d escape '\' or coalesce(i.organization,'') ilike $%d escape '\' or i.reference ilike $%d escape '\')`, n, n, n, n))
		applied["q"] = "set"
	}
	if s := v.Get("status"); s != "" {
		if !leadStatuses[s] {
			return nil, nil, invalid("Unknown status filter.", map[string]string{"status": "Unknown status."})
		}
		q.add("i.status::text = ?", s)
		applied["status"] = s
	}
	if s := v.Get("service"); s != "" {
		if !slugRe.MatchString(s) {
			return nil, nil, invalid("Unknown service filter.", map[string]string{"service": "Invalid service."})
		}
		q.add("i.service_slug = ?", s)
		applied["service"] = s
	}
	switch a := v.Get("assigned"); {
	case a == "me":
		q.add("i.assigned_to = ?", me.ID)
		applied["assigned"] = "me"
	case a == "unassigned":
		q.where = append(q.where, "i.assigned_to is null")
		applied["assigned"] = "unassigned"
	case uuidRe.MatchString(a):
		q.add("i.assigned_to = ?", a)
		applied["assigned"] = "user"
	case a != "":
		return nil, nil, invalid("Unknown assignee filter.", map[string]string{"assigned": "Invalid assignee."})
	}
	for _, k := range []struct{ name, op string }{{"from", "i.created_at >= ?"}, {"to", "i.created_at < ?"}} {
		if s := v.Get(k.name); s != "" {
			d, err := time.Parse("2006-01-02", s)
			if err != nil {
				return nil, nil, invalid("Dates must look like 2026-10-31.", map[string]string{k.name: "Invalid date."})
			}
			if k.name == "to" {
				d = d.AddDate(0, 0, 1) // inclusive end of day
			}
			q.add(k.op, d)
			applied[k.name] = s
		}
	}
	if p := v.Get("priority"); p != "" {
		if p != "high" && p != "medium" && p != "low" {
			return nil, nil, invalid("Unknown priority filter.", map[string]string{"priority": "Unknown priority."})
		}
		q.add("coalesce(i.priority_override, i.priority_band) = ?", p)
		applied["priority"] = p
	}
	if v.Get("overdue") == "true" {
		q.where = append(q.where, "i.follow_up_at < now() and i.status::text in ('new','contacted','qualified','proposal')")
		applied["overdue"] = "true"
	}
	return q, applied, nil
}

// leadOrder sorts newest first, or most promising first when asked (ties go to the newest).
func leadOrder(r *http.Request) string {
	if r.URL.Query().Get("sort") == "priority" {
		return "case coalesce(i.priority_override, i.priority_band) when 'high' then 3 when 'medium' then 2 when 'low' then 1 else 0 end desc, i.priority_score desc nulls last, i.created_at desc, i.id"
	}
	return "i.created_at desc, i.id"
}

func (s Service) listLeads(w http.ResponseWriter, r *http.Request) {
	me, _ := auth.FromContext(r.Context())
	q, _, err := leadFilter(r, me)
	if err != nil {
		s.fail(w, err)
		return
	}
	page, size := paging(r)
	var total int
	if err := s.DB.QueryRowContext(r.Context(), "select count(*)"+leadFrom+"where "+q.clause(), q.args...).Scan(&total); err != nil {
		s.fail(w, err)
		return
	}
	rows, err := s.DB.QueryContext(r.Context(), fmt.Sprintf("select %s%swhere %s order by %s limit %d offset %d", leadCols, leadFrom, q.clause(), leadOrder(r), size, (page-1)*size), q.args...)
	if err != nil {
		s.fail(w, err)
		return
	}
	defer rows.Close()
	out := []Lead{}
	for rows.Next() {
		l, err := scanLead(rows)
		if err != nil {
			s.fail(w, err)
			return
		}
		out = append(out, l)
	}
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: out, Meta: pageMeta{page, size, total}})
}

func (s Service) getLead(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !uuidRe.MatchString(id) {
		s.fail(w, notFound())
		return
	}
	var d LeadDetail
	row := s.DB.QueryRowContext(r.Context(), "select "+leadCols+`, i.description, coalesce(i.budget_range,''), coalesce(i.timeline,''), coalesce(i.contact_method,'')`+leadFrom+"where i.id = $1", id)
	var assigned sql.NullString
	var score sql.NullInt64
	err := row.Scan(&d.ID, &d.Reference, &d.FullName, &d.Email, &d.Organization, &d.Country, &d.ServiceSlug, &d.Status, &d.Source,
		&assigned, &d.AssignedName, &d.FollowUpAt, &d.FirstResponseAt, &d.CreatedAt, &score, &d.PriorityBand, &d.Priority, &d.Overridden, &d.Complexity,
		&d.Description, &d.BudgetRange, &d.Timeline, &d.ContactMethod)
	if score.Valid {
		v := int(score.Int64)
		d.PriorityScore = &v
	}
	if errors.Is(err, sql.ErrNoRows) {
		s.fail(w, notFound())
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	if assigned.Valid {
		d.AssignedTo = &assigned.String
	}

	d.Notes = []Note{}
	nr, err := s.DB.QueryContext(r.Context(), `select n.id, coalesce(p.full_name,'Former staff'), n.body, n.created_at from lead_notes n left join profiles p on p.id = n.author_id where n.inquiry_id = $1 order by n.created_at desc`, id)
	if err != nil {
		s.fail(w, err)
		return
	}
	defer nr.Close()
	for nr.Next() {
		var n Note
		if err := nr.Scan(&n.ID, &n.Author, &n.Body, &n.CreatedAt); err != nil {
			s.fail(w, err)
			return
		}
		d.Notes = append(d.Notes, n)
	}

	var b BriefView
	var answers []byte
	err = s.DB.QueryRowContext(r.Context(), `select category, requirements_md, request_consultation, answers from project_briefs where inquiry_id = $1`, id).Scan(&b.Category, &b.RequirementsMD, &b.RequestConsultation, &answers)
	if err == nil {
		b.Answers = answers
		d.Brief = &b
	} else if !errors.Is(err, sql.ErrNoRows) {
		s.fail(w, err)
		return
	}

	d.Scoring, err = s.loadScoring(r.Context(), id)
	if err != nil {
		s.fail(w, err)
		return
	}
	d.Attachments, err = attachment.List(r.Context(), s.DB, id)
	if err != nil {
		s.fail(w, err)
		return
	}
	d.Activity, err = s.activity(r.Context(), `where a.entity = 'lead' and a.entity_id = $1`, id)
	if err != nil {
		s.fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: d})
}

func (s Service) activity(ctx context.Context, where string, args ...any) ([]Activity, error) {
	rows, err := s.DB.QueryContext(ctx, `select coalesce(p.full_name,'System'), a.action, a.entity, coalesce(a.entity_id,''), coalesce(a.detail,'null'::jsonb), a.created_at
		from audit_logs a left join profiles p on p.id = a.actor_id `+where+` order by a.created_at desc, a.id desc limit 50`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Activity{}
	for rows.Next() {
		var a Activity
		var detail []byte
		if err := rows.Scan(&a.Actor, &a.Action, &a.Entity, &a.EntityID, &detail, &a.CreatedAt); err != nil {
			return nil, err
		}
		a.Detail = detail
		out = append(out, a)
	}
	return out, rows.Err()
}

func (s Service) staff(w http.ResponseWriter, r *http.Request) {
	rows, err := s.DB.QueryContext(r.Context(), `select id, full_name, role::text from profiles where is_active and role::text in ('owner','admin','sales') order by full_name`)
	if err != nil {
		s.fail(w, err)
		return
	}
	defer rows.Close()
	type st struct{ ID, Name, Role string }
	out := []map[string]string{}
	for rows.Next() {
		var x st
		if err := rows.Scan(&x.ID, &x.Name, &x.Role); err != nil {
			s.fail(w, err)
			return
		}
		out = append(out, map[string]string{"id": x.ID, "name": x.Name, "role": x.Role})
	}
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: out})
}

// updateLead changes status, assignment and follow-up. Absent keys are untouched; null clears.
func (s Service) updateLead(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !uuidRe.MatchString(id) {
		s.fail(w, notFound())
		return
	}
	var body map[string]json.RawMessage
	if err := decode(r, w, &body); err != nil {
		s.fail(w, err)
		return
	}
	for k := range body {
		if k != "status" && k != "assignedTo" && k != "followUpAt" {
			s.fail(w, invalid("Unknown field.", map[string]string{k: "Not allowed."}))
			return
		}
	}
	me, _ := auth.FromContext(r.Context())
	ctx := r.Context()
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		s.fail(w, err)
		return
	}
	defer tx.Rollback() //nolint:errcheck

	var curStatus string
	var curAssigned sql.NullString
	var curFollow, firstResp sql.NullTime
	err = tx.QueryRowContext(ctx, `select status::text, assigned_to, follow_up_at, first_response_at from project_inquiries where id = $1 for update`, id).Scan(&curStatus, &curAssigned, &curFollow, &firstResp)
	if errors.Is(err, sql.ErrNoRows) {
		s.fail(w, notFound())
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}

	changes := map[string]any{}
	set := []string{}
	args := []any{}
	add := func(col string, v any) {
		args = append(args, v)
		set = append(set, fmt.Sprintf("%s = $%d", col, len(args)))
	}

	if raw, ok := body["status"]; ok {
		var st string
		if json.Unmarshal(raw, &st) != nil || !leadStatuses[st] {
			s.fail(w, invalid("Unknown status.", map[string]string{"status": "Choose a valid status."}))
			return
		}
		if st != curStatus {
			add("status", st)
			changes["status"] = map[string]string{"from": curStatus, "to": st}
			if _, err := tx.ExecContext(ctx, `insert into lead_status_history (inquiry_id, from_status, to_status, changed_by) values ($1, $2::lead_status, $3::lead_status, $4)`, id, curStatus, st, me.ID); err != nil {
				s.fail(w, err)
				return
			}
			if curStatus == "new" && !firstResp.Valid {
				add("first_response_at", time.Now().UTC())
			}
		}
	}
	if raw, ok := body["assignedTo"]; ok {
		var target *string
		if json.Unmarshal(raw, &target) != nil || (target != nil && !uuidRe.MatchString(*target)) {
			s.fail(w, invalid("Invalid assignee.", map[string]string{"assignedTo": "Choose a staff member."}))
			return
		}
		cur := ""
		if curAssigned.Valid {
			cur = curAssigned.String
		}
		want := ""
		if target != nil {
			want = *target
		}
		if want != cur {
			// Sales staff may take a lead for themselves or release their own, not reassign others' work.
			if me.Role == "sales" && !((want == me.ID) || (want == "" && cur == me.ID)) {
				s.fail(w, httpErr{status: http.StatusForbidden, code: "forbidden", msg: "Sales staff can only assign leads to themselves."})
				return
			}
			if want != "" {
				var ok bool
				if err := tx.QueryRowContext(ctx, `select exists(select 1 from profiles where id = $1 and is_active and role::text in ('owner','admin','sales'))`, want).Scan(&ok); err != nil {
					s.fail(w, err)
					return
				}
				if !ok {
					s.fail(w, invalid("That person cannot be assigned leads.", map[string]string{"assignedTo": "Choose an active sales, admin or owner account."}))
					return
				}
			}
			add("assigned_to", nullStr(want))
			changes["assignedTo"] = map[string]string{"from": cur, "to": want}
		}
	}
	if raw, ok := body["followUpAt"]; ok {
		var ts *time.Time
		if json.Unmarshal(raw, &ts) != nil {
			s.fail(w, invalid("Invalid follow-up date.", map[string]string{"followUpAt": "Use a date and time like 2026-11-02T09:00:00Z."}))
			return
		}
		var v any
		if ts != nil {
			v = ts.UTC()
		}
		add("follow_up_at", v)
		changes["followUpAt"] = "changed"
	}

	if len(set) > 0 {
		args = append(args, id)
		if _, err := tx.ExecContext(ctx, fmt.Sprintf("update project_inquiries set %s where id = $%d", strings.Join(set, ", "), len(args)), args...); err != nil {
			s.fail(w, err)
			return
		}
		if err := audit(ctx, tx, me.ID, "lead.updated", "lead", id, changes); err != nil {
			s.fail(w, err)
			return
		}
	}
	if err := tx.Commit(); err != nil {
		s.fail(w, err)
		return
	}
	l, err := scanLead(s.DB.QueryRowContext(ctx, "select "+leadCols+leadFrom+"where i.id = $1", id))
	if err != nil {
		s.fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: l})
}

func (s Service) addNote(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !uuidRe.MatchString(id) {
		s.fail(w, notFound())
		return
	}
	var in struct {
		Body string `json:"body"`
	}
	if err := decode(r, w, &in); err != nil {
		s.fail(w, err)
		return
	}
	body := strings.TrimSpace(in.Body)
	if n := len(body); n < 1 || n > 4000 {
		s.fail(w, invalid("Write a note of 1 to 4000 characters.", map[string]string{"body": "Write a note of 1 to 4000 characters."}))
		return
	}
	me, _ := auth.FromContext(r.Context())
	tx, err := s.DB.BeginTx(r.Context(), nil)
	if err != nil {
		s.fail(w, err)
		return
	}
	defer tx.Rollback() //nolint:errcheck
	var n Note
	err = tx.QueryRowContext(r.Context(), `insert into lead_notes (inquiry_id, author_id, body) select id, $2, $3 from project_inquiries where id = $1 returning id, created_at`, id, me.ID, body).Scan(&n.ID, &n.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		s.fail(w, notFound())
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	n.Author, n.Body = me.Name, body
	// Audit trail records that a note was added, not what it said.
	if err := audit(r.Context(), tx, me.ID, "lead.note_added", "lead", id, map[string]string{"noteId": n.ID}); err != nil {
		s.fail(w, err)
		return
	}
	if err := tx.Commit(); err != nil {
		s.fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusCreated, httpx.Envelope{Data: n})
}

// csvSafe neutralises spreadsheet formula injection: a cell that starts with = + - @ or a control char gets a leading quote.
func csvSafe(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

func (s Service) exportLeads(w http.ResponseWriter, r *http.Request) {
	me, _ := auth.FromContext(r.Context())
	q, applied, err := leadFilter(r, me)
	if err != nil {
		s.fail(w, err)
		return
	}
	rows, err := s.DB.QueryContext(r.Context(), `select i.reference, i.created_at, i.full_name, i.email, coalesce(i.organization,''), coalesce(i.country,''), coalesce(i.service_slug,''),
		i.status::text, i.source, coalesce(p.full_name,''), coalesce(to_char(i.follow_up_at at time zone 'UTC','YYYY-MM-DD"T"HH24:MI"Z"'),''), coalesce(i.budget_range,''), coalesce(i.timeline,''), coalesce(i.contact_method,''), coalesce(coalesce(i.priority_override, i.priority_band),''), coalesce(i.priority_score::text,'')`+
		leadFrom+"where "+q.clause()+" order by i.created_at desc, i.id limit 5000", q.args...)
	if err != nil {
		s.fail(w, err)
		return
	}
	defer rows.Close()

	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="leads.csv"`)
	w.Header().Set("Cache-Control", "no-store")
	cw := csv.NewWriter(w)
	_ = cw.Write([]string{"reference", "created_at", "name", "email", "organization", "country", "service", "status", "source", "assigned_to", "follow_up_at", "budget_range", "timeline", "contact_method", "priority", "score"})
	count := 0
	for rows.Next() {
		var ref, name, email, org, country, svc, status, source, assignee, follow, budget, timeline, method, prio, scoreText string
		var created time.Time
		if err := rows.Scan(&ref, &created, &name, &email, &org, &country, &svc, &status, &source, &assignee, &follow, &budget, &timeline, &method, &prio, &scoreText); err != nil {
			s.Log.Error("export scan failed", "err", err)
			break
		}
		_ = cw.Write([]string{csvSafe(ref), created.UTC().Format(time.RFC3339), csvSafe(name), csvSafe(email), csvSafe(org), csvSafe(country), csvSafe(svc), status, source, csvSafe(assignee), follow, csvSafe(budget), csvSafe(timeline), method, prio, scoreText})
		count++
	}
	cw.Flush()
	// Exports of personal data are always audited, with the filters used and the number of rows.
	if err := audit(r.Context(), s.DB, me.ID, "leads.exported", "lead", "", map[string]any{"rows": count, "filters": applied}); err != nil {
		s.Log.Error("export audit failed", "err", err)
	}
}

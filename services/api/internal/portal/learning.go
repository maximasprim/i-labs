package portal

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/primus-solutions/api/internal/httpx"
)

// A student is any signed-in account that staff have enrolled. Every query is limited to that account.

func (s Service) learning(w http.ResponseWriter, r *http.Request) {
	user := r.Context().Value(clientKey{}).(Client).ID
	// A paid single place enrols the account with the same confirmed email. Larger bookings are enrolled by staff.
	if _, err := s.DB.ExecContext(r.Context(), `with due as (
			update course_registrations g set enrolled_at = now() from auth.users u
			where u.id = $1 and u.email_confirmed_at is not null and lower(u.email) = lower(g.email)
			and g.enrolled_at is null and g.seats = 1 and g.course_id is not null and g.status <> 'cancelled'
			and exists (select 1 from payments p where p.registration_id = g.id and p.status = 'paid')
			returning g.course_id)
		insert into course_enrolments (course_id, user_id) select distinct course_id, $1::uuid from due on conflict do nothing`, user); err != nil {
		s.Log.Error("automatic enrolment failed", "err", err) // the list below still works
	}
	var out json.RawMessage
	err := s.DB.QueryRowContext(r.Context(), `select coalesce(json_agg(json_build_object('title', c.title,
		'certificate', (select x.number from certificates x where x.enrolment_id = e.id and x.revoked_at is null),
		'lessons', coalesce((select json_agg(json_build_object('id', l.id, 'title', l.title, 'body', l.body, 'module', l.module, 'resourceUrl', l.resource_url,
			'questions', coalesce((select json_agg(json_build_object('id', q.id, 'prompt', q.prompt, 'options', q.options) order by q.created_at) from lesson_questions q where q.lesson_id = l.id), '[]'::json),
			'completed', exists(select 1 from lesson_completions d where d.enrolment_id = e.id and d.lesson_id = l.id)) order by l.created_at)
			from course_lessons l where l.course_id = c.id), '[]'::json)) order by c.title), '[]'::json)
		from course_enrolments e join courses c on c.id = e.course_id where e.user_id = $1 and c.status <> 'draft'`, user).Scan(&out)
	if err != nil {
		s.Log.Error("learning list failed", "err", err)
		httpx.Error(w, http.StatusInternalServerError, "internal_error", "Something went wrong.", nil)
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: out})
}

func (s Service) completeLesson(w http.ResponseWriter, r *http.Request) {
	user := r.Context().Value(clientKey{}).(Client).ID
	var in struct {
		Answers map[string]int `json:"answers"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&in); err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid_json", "The request could not be read.", nil)
		return
	}
	answers, _ := json.Marshal(in.Answers)
	// Grade only for someone enrolled, so the answers cannot be probed by anyone else. The right answers are never sent.
	var wrong int
	err := s.DB.QueryRowContext(r.Context(), `select count(*) from lesson_questions q join course_lessons l on l.id = q.lesson_id
		join course_enrolments e on e.course_id = l.course_id join courses c on c.id = l.course_id
		where l.id::text = $1 and e.user_id = $2 and c.status <> 'draft' and (($3::jsonb)->>(q.id::text))::int is distinct from q.correct`,
		chi.URLParam(r, "id"), user, string(answers)).Scan(&wrong)
	if err != nil {
		s.Log.Error("quiz grading failed", "err", err)
		httpx.Error(w, http.StatusInternalServerError, "internal_error", "Something went wrong.", nil)
		return
	}
	if wrong > 0 {
		msg := fmt.Sprintf("Not yet: %d to correct. Try again.", wrong)
		httpx.Error(w, http.StatusUnprocessableEntity, "validation_failed", msg, map[string]string{"answers": msg})
		return
	}
	// The join is the permission check: no enrolment on the lesson's course, no row.
	res, err := s.DB.ExecContext(r.Context(), `insert into lesson_completions (enrolment_id, lesson_id)
		select e.id, l.id from course_lessons l join course_enrolments e on e.course_id = l.course_id join courses c on c.id = l.course_id
		where l.id::text = $1 and e.user_id = $2 and c.status <> 'draft'
		on conflict (enrolment_id, lesson_id) do update set completed_at = lesson_completions.completed_at`, chi.URLParam(r, "id"), user)
	if err != nil {
		s.Log.Error("lesson completion failed", "err", err)
		httpx.Error(w, http.StatusInternalServerError, "internal_error", "Something went wrong.", nil)
		return
	}
	if n, _ := res.RowsAffected(); n == 0 {
		httpx.Error(w, http.StatusNotFound, "not_found", "That lesson was not found.", nil)
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: map[string]bool{"completed": true}})
}

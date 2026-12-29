package admin

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/primus-solutions/api/internal/auth"
	"github.com/primus-solutions/api/internal/httpx"
)

var courseSlugRe = regexp.MustCompile(`^[a-z0-9-]{1,100}$`)

func (s Service) academyRoutes(r chi.Router) {
	r.Group(func(r chi.Router) {
		r.Use(auth.RequireRole("owner", "admin", "editor"))
		r.Get("/academy/courses", s.listCourses)
		r.Post("/academy/courses", s.saveCourse)
		r.Patch("/academy/courses/{id}", s.saveCourse)
		r.Post("/academy/courses/{id}/sessions", s.addSession)
		r.Post("/academy/courses/{id}/lessons", s.addLesson)
		r.Delete("/academy/lessons/{id}", s.academyExec("academy.lesson_deleted", `delete from course_lessons where id = $1`))
		r.Post("/academy/lessons/{id}/questions", s.addQuestion)
		r.Delete("/academy/questions/{id}", s.academyExec("academy.question_deleted", `delete from lesson_questions where id = $1`))
		r.Delete("/academy/sessions/{id}", s.academyExec("academy.session_deleted", `delete from course_sessions where id = $1`))
	})
	// Registrations hold personal details, so editors do not see them.
	r.Group(func(r chi.Router) {
		r.Use(auth.RequireRole("owner", "admin", "sales"))
		r.Post("/academy/courses/{id}/students", s.enrol)
		r.Delete("/academy/enrolments/{id}", s.academyExec("academy.unenrolled", `delete from course_enrolments where id = $1`))
		r.Patch("/academy/enrolments/{id}/attendance", s.setAttendance)
		r.With(auth.RequireRole("owner")).Post("/academy/enrolments/{id}/certificate", s.issueCertificate)
		r.With(auth.RequireRole("owner")).Post("/academy/certificates/{id}/revoke", s.revokeCertificate)
		r.Get("/academy/students", s.listStudents)
		r.Get("/academy/registrations", s.listRegistrations)
		r.Patch("/academy/registrations/{id}", s.setRegistration)
		r.Delete("/academy/registrations/{id}", s.academyExec("academy.registration_erased", `delete from course_registrations where id = $1`))
	})
}

func (s Service) jsonList(w http.ResponseWriter, r *http.Request, query string) {
	var out json.RawMessage
	if err := s.DB.QueryRowContext(r.Context(), query).Scan(&out); err != nil {
		s.fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: out})
}

func (s Service) listStudents(w http.ResponseWriter, r *http.Request) {
	s.jsonList(w, r, `select coalesce(json_agg(json_build_object('id', e.id, 'courseId', c.id, 'course', c.title, 'email', u.email, 'attended', e.attended, 'held', e.held,
		'certificate', (select json_build_object('id', x.id, 'number', x.number) from certificates x where x.enrolment_id = e.id and x.revoked_at is null),
		'done', (select count(*) from lesson_completions d where d.enrolment_id = e.id),
		'total', (select count(*) from course_lessons l where l.course_id = c.id)) order by c.title, u.email), '[]'::json)
		from course_enrolments e join courses c on c.id = e.course_id join auth.users u on u.id = e.user_id`)
}

func (s Service) listCourses(w http.ResponseWriter, r *http.Request) {
	s.jsonList(w, r, `select coalesce(json_agg(json_build_object('id', c.id, 'slug', c.slug, 'title', c.title, 'summary', c.summary,
		'description', c.description, 'objectives', c.objectives, 'format', c.format, 'priceLabel', c.price_label,
		'instructorName', c.instructor_name, 'instructorBio', c.instructor_bio, 'status', c.status, 'priceKes', c.price_kes,
		'lessons', coalesce((select json_agg(json_build_object('id', l.id, 'title', l.title, 'questions', coalesce((select json_agg(json_build_object('id', q.id, 'prompt', q.prompt) order by q.created_at) from lesson_questions q where q.lesson_id = l.id), '[]'::json)) order by l.created_at) from course_lessons l where l.course_id = c.id), '[]'::json),
		'sessions', coalesce((select json_agg(json_build_object('id', x.id, 'startsAt', x.starts_at, 'location', x.location) order by x.starts_at)
			from course_sessions x where x.course_id = c.id), '[]'::json)) order by c.title), '[]'::json) from courses c`)
}

// The newest 500; older ones stay in the database.
func (s Service) listRegistrations(w http.ResponseWriter, r *http.Request) {
	s.jsonList(w, r, `select coalesce(json_agg(t order by t."createdAt" desc), '[]'::json) from (
		select g.id, g.reference, coalesce(c.title, 'Corporate or custom training') as course, x.starts_at as "startsAt", g.full_name as "fullName",
		g.email, g.organisation, g.seats, g.message, g.status, g.created_at as "createdAt",
		exists(select 1 from payments p where p.registration_id = g.id and p.status = 'paid') as paid
		from course_registrations g left join courses c on c.id = g.course_id left join course_sessions x on x.id = g.session_id
		order by g.created_at desc limit 500) t`)
}

type courseInput struct {
	Slug           string   `json:"slug"`
	Title          string   `json:"title"`
	Summary        string   `json:"summary"`
	Description    string   `json:"description"`
	Objectives     []string `json:"objectives"`
	Format         string   `json:"format"`
	PriceLabel     string   `json:"priceLabel"`
	InstructorName string   `json:"instructorName"`
	InstructorBio  string   `json:"instructorBio"`
	Status         string   `json:"status"`
	PriceKES       int      `json:"priceKes"`
}

// saveCourse creates a course, or replaces one when the path has an id.
func (s Service) saveCourse(w http.ResponseWriter, r *http.Request) {
	var in courseInput
	if err := decode(r, w, &in); err != nil {
		s.fail(w, err)
		return
	}
	f := map[string]string{}
	if !courseSlugRe.MatchString(in.Slug) {
		f["slug"] = "Use lowercase letters, numbers and hyphens."
	}
	if strings.TrimSpace(in.Title) == "" || len(in.Title) > 160 {
		f["title"] = "Enter a title of up to 160 characters."
	}
	if strings.TrimSpace(in.Summary) == "" || len(in.Summary) > 400 {
		f["summary"] = "Enter a summary of up to 400 characters."
	}
	if !slices.Contains([]string{"corporate", "online", "in_person", "workshop"}, in.Format) {
		f["format"] = "Choose a format."
	}
	if !slices.Contains([]string{"draft", "published", "archived"}, in.Status) {
		f["status"] = "Choose a status."
	}
	if in.PriceKES < 0 || in.PriceKES > 10_000_000 {
		f["priceKes"] = "Enter a price in shillings, or 0."
	}
	if len(f) > 0 {
		s.fail(w, invalid("Some fields need attention.", f))
		return
	}
	if in.Objectives == nil {
		in.Objectives = []string{}
	}
	objectives, _ := json.Marshal(in.Objectives)
	args := []any{in.Slug, in.Title, in.Summary, in.Description, string(objectives), in.Format, in.PriceLabel, in.InstructorName, in.InstructorBio, in.Status}
	q := `insert into courses (slug,title,summary,description,objectives,format,price_label,instructor_name,instructor_bio,status)
		values ($1,$2,$3,$4,array(select json_array_elements_text($5::json)),$6,$7,$8,$9,$10) returning id`
	insert := true
	if id := chi.URLParam(r, "id"); id != "" {
		if !uuidRe.MatchString(id) {
			s.fail(w, notFound())
			return
		}
		q = `update courses set slug=$1,title=$2,summary=$3,description=$4,objectives=array(select json_array_elements_text($5::json)),
			format=$6,price_label=$7,instructor_name=$8,instructor_bio=$9,status=$10,updated_at=now(),price_kes=$12 where id=$11 returning id`
		args = append(args, id, in.PriceKES)
		insert = false
	}
	if insert {
		q = strings.Replace(q, "instructor_bio,status)", "instructor_bio,status,price_kes)", 1)
		q = strings.Replace(q, "$9,$10)", "$9,$10,$11)", 1)
		args = append(args, in.PriceKES)
	}
	var id string
	err := s.DB.QueryRowContext(r.Context(), q, args...).Scan(&id)
	switch {
	case err == sql.ErrNoRows:
		s.fail(w, notFound())
	case err != nil && strings.Contains(err.Error(), "courses_slug_key"):
		s.fail(w, invalid("Some fields need attention.", map[string]string{"slug": "Another course uses this address."}))
	case err != nil:
		s.fail(w, err)
	default:
		s.academyDone(w, r, "academy.course_saved", id)
	}
}

func (s Service) addSession(w http.ResponseWriter, r *http.Request) {
	var in struct {
		StartsAt string `json:"startsAt"`
		Location string `json:"location"`
	}
	if err := decode(r, w, &in); err != nil {
		s.fail(w, err)
		return
	}
	at, err := time.Parse(time.RFC3339, in.StartsAt)
	if err != nil || len(in.Location) > 200 {
		s.fail(w, invalid("Enter a date and time.", map[string]string{"startsAt": "Enter a date and time."}))
		return
	}
	var id string
	course := chi.URLParam(r, "id")
	err = s.DB.QueryRowContext(r.Context(), `insert into course_sessions (course_id, starts_at, location)
		select id, $2, $3 from courses where id::text = $1 returning id`, course, at, in.Location).Scan(&id)
	if err == sql.ErrNoRows {
		s.fail(w, notFound())
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	s.academyDone(w, r, "academy.session_added", id)
}

func (s Service) setRegistration(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Status string `json:"status"`
	}
	if err := decode(r, w, &in); err != nil {
		s.fail(w, err)
		return
	}
	if !slices.Contains([]string{"new", "confirmed", "waitlisted", "cancelled"}, in.Status) {
		s.fail(w, invalid("Choose a status.", map[string]string{"status": "Choose a status."}))
		return
	}
	s.academyExec("academy.registration_"+in.Status, `update course_registrations set status = $2 where id = $1`, in.Status)(w, r)
}

// academyExec changes one row named by the path, and records who did it.
func (s Service) academyExec(action, query string, extra ...any) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id := chi.URLParam(r, "id")
		if !uuidRe.MatchString(id) {
			s.fail(w, notFound())
			return
		}
		res, err := s.DB.ExecContext(r.Context(), query, append([]any{id}, extra...)...)
		if err != nil {
			s.fail(w, err)
			return
		}
		if n, _ := res.RowsAffected(); n == 0 {
			s.fail(w, notFound())
			return
		}
		s.academyDone(w, r, action, id)
	}
}

func (s Service) academyDone(w http.ResponseWriter, r *http.Request, action, id string) {
	if err := audit(r.Context(), s.DB, me(r).ID, action, "academy", id, map[string]any{}); err != nil {
		s.Log.Error("audit failed", "action", action, "err", err)
	}
	httpx.JSON(w, http.StatusOK, httpx.Envelope{Data: map[string]string{"id": id}})
}

func (s Service) addLesson(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Module string `json:"module"`
		Title  string `json:"title"`
		Body   string `json:"body"`
		URL    string `json:"resourceUrl"`
	}
	if err := decode(r, w, &in); err != nil {
		s.fail(w, err)
		return
	}
	if strings.TrimSpace(in.Title) == "" || strings.TrimSpace(in.Body) == "" || len(in.Title) > 200 || len(in.Module) > 120 {
		s.fail(w, invalid("A lesson needs a title and some text.", nil))
		return
	}
	if in.URL != "" && (!strings.HasPrefix(in.URL, "https://") || len(in.URL) > 500) {
		s.fail(w, invalid("The download link must start with https://", map[string]string{"resourceUrl": "The download link must start with https://"}))
		return
	}
	s.addToCourse(w, r, "academy.lesson_added", `insert into course_lessons (course_id, title, body, module, resource_url) select id, $2, $3, $4, $5 from courses where id::text = $1 returning id`, in.Title, in.Body, strings.TrimSpace(in.Module), in.URL)
}

// enrol gives an existing account access to a course's lessons.
func (s Service) enrol(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email string `json:"email"`
	}
	if err := decode(r, w, &in); err != nil {
		s.fail(w, err)
		return
	}
	var user string
	err := s.DB.QueryRowContext(r.Context(), `select id from auth.users where lower(email) = lower($1) and email_confirmed_at is not null`, strings.TrimSpace(in.Email)).Scan(&user)
	if err == sql.ErrNoRows {
		s.fail(w, invalid("No confirmed account uses that email yet.", map[string]string{"email": "No confirmed account uses that email yet."}))
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	s.addToCourse(w, r, "academy.enrolled", `insert into course_enrolments (course_id, user_id) select id, $2 from courses where id::text = $1
		on conflict (course_id, user_id) do update set user_id = excluded.user_id returning id`, user)
}

func (s Service) addToCourse(w http.ResponseWriter, r *http.Request, action, query string, args ...any) {
	var id string
	err := s.DB.QueryRowContext(r.Context(), query, append([]any{chi.URLParam(r, "id")}, args...)...).Scan(&id)
	switch {
	case err == sql.ErrNoRows:
		s.fail(w, notFound())
	case err != nil:
		s.fail(w, err)
	default:
		s.academyDone(w, r, action, id)
	}
}

func (s Service) addQuestion(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Prompt  string   `json:"prompt"`
		Options []string `json:"options"`
		Correct int      `json:"correct"`
	}
	if err := decode(r, w, &in); err != nil {
		s.fail(w, err)
		return
	}
	if strings.TrimSpace(in.Prompt) == "" || len(in.Options) < 2 || len(in.Options) > 6 || in.Correct < 0 || in.Correct >= len(in.Options) {
		msg := "Enter a question, 2 to 6 answers, and which one is right."
		s.fail(w, invalid(msg, map[string]string{"options": msg}))
		return
	}
	options, _ := json.Marshal(in.Options)
	s.addToCourse(w, r, "academy.question_added", `insert into lesson_questions (lesson_id, prompt, options, correct)
		select id, $2, array(select json_array_elements_text($3::json)), $4 from course_lessons where id::text = $1 returning id`, in.Prompt, string(options), in.Correct)
}

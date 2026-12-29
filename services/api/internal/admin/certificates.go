package admin

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"net/http"
	"os"
	"strings"

	"github.com/go-chi/chi/v5"
)

// Only the named approver may issue or revoke. With CERTIFICATE_APPROVER_EMAIL unset, nobody can.
func (s Service) isApprover(w http.ResponseWriter, r *http.Request) bool {
	var email string
	err := s.DB.QueryRowContext(r.Context(), `select email from auth.users where id = $1`, me(r).ID).Scan(&email)
	want := strings.TrimSpace(os.Getenv("CERTIFICATE_APPROVER_EMAIL"))
	if err != nil || want == "" || !strings.EqualFold(email, want) {
		s.fail(w, httpErr{status: http.StatusForbidden, code: "forbidden", msg: "Only the certificate approver can do this."})
		return false
	}
	return true
}

func (s Service) setAttendance(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Attended int `json:"attended"`
		Held     int `json:"held"`
	}
	if err := decode(r, w, &in); err != nil {
		s.fail(w, err)
		return
	}
	if in.Held < 0 || in.Held > 500 || in.Attended < 0 || in.Attended > in.Held {
		msg := "Attended cannot be more than classes held."
		s.fail(w, invalid(msg, map[string]string{"attended": msg}))
		return
	}
	s.academyExec("academy.attendance_set", `update course_enrolments set attended = $2, held = $3 where id = $1`, in.Attended, in.Held)(w, r)
}

// issueCertificate checks the rules in the same statement that creates the certificate:
// at least 75% attendance, and every lesson (with its quiz) completed.
func (s Service) issueCertificate(w http.ResponseWriter, r *http.Request) {
	if !s.isApprover(w, r) {
		return
	}
	var in struct {
		FullName string `json:"fullName"`
	}
	if err := decode(r, w, &in); err != nil {
		s.fail(w, err)
		return
	}
	name := strings.TrimSpace(in.FullName)
	if len(name) < 2 || len(name) > 120 {
		s.fail(w, invalid("Enter the student's full name.", map[string]string{"fullName": "Enter the student's full name."}))
		return
	}
	id := chi.URLParam(r, "id")
	if !uuidRe.MatchString(id) {
		s.fail(w, notFound())
		return
	}
	raw := make([]byte, 8)
	_, _ = rand.Read(raw)
	approver := os.Getenv("CERTIFICATE_APPROVER_NAME")
	if approver == "" {
		approver = "Michael Maxwell"
	}
	var certID string
	err := s.DB.QueryRowContext(r.Context(), `insert into certificates (number, enrolment_id, full_name, course_title, approver_name, approved_by)
		select $2, e.id, $3, c.title, $4, $5 from course_enrolments e join courses c on c.id = e.course_id
		where e.id = $1 and e.held > 0 and e.attended * 4 >= e.held * 3
		and exists (select 1 from course_lessons l where l.course_id = c.id)
		and not exists (select 1 from course_lessons l where l.course_id = c.id and not exists
			(select 1 from lesson_completions d where d.lesson_id = l.id and d.enrolment_id = e.id))
		and not exists (select 1 from certificates x where x.enrolment_id = e.id and x.revoked_at is null)
		returning id`, id, "PM-CERT-"+strings.ToUpper(hex.EncodeToString(raw)), name, approver, me(r).ID).Scan(&certID)
	if err == sql.ErrNoRows {
		msg := "Not eligible: needs 75% attendance and every lesson complete, and no current certificate."
		s.fail(w, invalid(msg, map[string]string{"enrolment": msg}))
		return
	}
	if err != nil {
		s.fail(w, err)
		return
	}
	s.academyDone(w, r, "academy.certificate_issued", certID)
}

func (s Service) revokeCertificate(w http.ResponseWriter, r *http.Request) {
	if s.isApprover(w, r) {
		s.academyExec("academy.certificate_revoked", `update certificates set revoked_at = now() where id = $1 and revoked_at is null`)(w, r)
	}
}

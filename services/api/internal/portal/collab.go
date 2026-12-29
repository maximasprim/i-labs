package portal

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

// ---------- shapes ----------

type Document struct {
	ID               string     `json:"id"`
	Title            string     `json:"title"`
	Description      string     `json:"description"`
	FileName         string     `json:"fileName"`
	Kind             string     `json:"kind"`
	Size             int        `json:"size"`
	Shared           bool       `json:"shared"` // staff view: visible to the client; client view: always true
	RequiresApproval bool       `json:"requiresApproval"`
	ApprovedAt       *time.Time `json:"approvedAt"`
	ApprovedBy       *string    `json:"approvedBy"`
	ApprovalComment  *string    `json:"approvalComment"`
	CreatedAt        time.Time  `json:"createdAt"`
	// CanApprove is only set in the client view: this person may approve it right now.
	CanApprove *bool `json:"canApprove,omitempty"`
}

type Message struct {
	ID         string    `json:"id"`
	AuthorName string    `json:"authorName"`
	FromStaff  bool      `json:"fromStaff"`
	Body       string    `json:"body"`
	CreatedAt  time.Time `json:"createdAt"`
}

type ChangeRequest struct {
	ID            string     `json:"id"`
	Title         string     `json:"title"`
	Description   string     `json:"description"`
	Status        string     `json:"status"`
	RequestedBy   string     `json:"requestedBy"`
	StaffResponse *string    `json:"staffResponse"`
	DecidedAt     *time.Time `json:"decidedAt"`
	CreatedAt     time.Time  `json:"createdAt"`
	// CanWithdraw is only set in the client view.
	CanWithdraw *bool `json:"canWithdraw,omitempty"`
}

// Stored is a document's file, ready to stream. Never sent to a client as data: only its contents are, after a check.
type Stored struct {
	Key         string
	FileName    string
	ContentType string
	Size        int
}

const docCols = `d.id, d.title, d.description, d.display_name, d.kind, d.size_bytes, d.shared_at is not null, d.requires_approval, d.approved_at,
	(select full_name from client_accounts where id = d.approved_by), d.approval_comment, d.created_at`

func scanDocument(sc interface{ Scan(...any) error }) (Document, error) {
	var d Document
	var at sql.NullTime
	var by, comment sql.NullString
	if err := sc.Scan(&d.ID, &d.Title, &d.Description, &d.FileName, &d.Kind, &d.Size, &d.Shared, &d.RequiresApproval, &at, &by, &comment, &d.CreatedAt); err != nil {
		return d, err
	}
	d.ApprovedBy, d.ApprovalComment = ns(by), ns(comment)
	if at.Valid {
		d.ApprovedAt = &at.Time
	}
	return d, nil
}

func documents(ctx context.Context, q queryer, projectID string, clientView, canApprove bool) ([]Document, error) {
	where := ""
	if clientView {
		where = ` and d.shared_at is not null and d.shared_at <= now()`
	}
	rows, err := q.QueryContext(ctx, `select `+docCols+` from project_documents d where d.project_id = $1`+where+` order by d.created_at desc, d.id`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Document{}
	for rows.Next() {
		d, err := scanDocument(rows)
		if err != nil {
			return nil, err
		}
		if clientView {
			can := canApprove && d.RequiresApproval && d.ApprovedAt == nil
			d.CanApprove = &can
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func messages(ctx context.Context, q queryer, projectID string) ([]Message, error) {
	rows, err := q.QueryContext(ctx, `select id, author_name, from_staff, body, created_at from (
		select id, author_name, from_staff, body, created_at from project_messages where project_id = $1 order by created_at desc, id desc limit 200) x
		order by created_at, id`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Message{}
	for rows.Next() {
		var m Message
		if err := rows.Scan(&m.ID, &m.AuthorName, &m.FromStaff, &m.Body, &m.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func changeRequests(ctx context.Context, q queryer, projectID string, clientView bool) ([]ChangeRequest, error) {
	rows, err := q.QueryContext(ctx, `select id, title, description, status::text, requested_by_name, staff_response, decided_at, created_at from change_requests
		where project_id = $1 order by created_at desc, id`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ChangeRequest{}
	for rows.Next() {
		var c ChangeRequest
		var resp sql.NullString
		var at sql.NullTime
		if err := rows.Scan(&c.ID, &c.Title, &c.Description, &c.Status, &c.RequestedBy, &resp, &at, &c.CreatedAt); err != nil {
			return nil, err
		}
		c.StaffResponse = ns(resp)
		if at.Valid {
			c.DecidedAt = &at.Time
		}
		if clientView {
			w := c.Status == "submitted" || c.Status == "under_review"
			c.CanWithdraw = &w
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ---------- staff: documents ----------

type DocumentInput struct {
	Title            string
	Description      string
	RequiresApproval bool
	Share            bool
}

// File is what the upload inspection decided about a stored file.
type File struct {
	Key, Name, Kind, ContentType, SHA256 string
	Size                                 int
}

// AddDocument records an uploaded document. The row is created HIDDEN (not shared), the caller then stores the file, and only
// ShareDocument makes it visible, so a client can never see a document whose file is not yet stored.
func (s Staff) AddDocument(ctx context.Context, a Actor, projectID string, in DocumentInput, f File) (string, error) {
	bad := map[string]string{}
	title, ok := cleanText(in.Title, 1, 160, false)
	if !ok {
		bad["title"] = "Enter a title up to 160 characters."
	}
	desc, ok := cleanText(in.Description, 0, 1000, true)
	if !ok {
		bad["description"] = "Up to 1000 characters, no special characters."
	}
	if len(bad) > 0 {
		return "", invalid("Some details need fixing.", bad)
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback() //nolint:errcheck
	var id string
	err = tx.QueryRowContext(ctx, `insert into project_documents (project_id, title, description, storage_key, display_name, kind, content_type, size_bytes, sha256, uploaded_by, requires_approval)
		select $1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11 where exists (select 1 from client_projects where id = $1) returning id`,
		projectID, title, desc, f.Key, f.Name, f.Kind, f.ContentType, f.Size, f.SHA256, nullable(a.StaffID), in.RequiresApproval).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", notFound()
	}
	if err != nil {
		return "", err
	}
	if err := audit(ctx, tx, a, "portal.document_added", "client_project", projectID, map[string]any{"documentId": id, "kind": f.Kind}); err != nil {
		return "", err
	}
	return id, tx.Commit()
}

// GetDocument is the staff view of one document.
func (s Staff) GetDocument(ctx context.Context, id string) (Document, string, error) {
	var project string
	d, err := scanDocument(s.DB.QueryRowContext(ctx, `select `+docCols+` from project_documents d where d.id = $1`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return d, "", notFound()
	}
	if err != nil {
		return d, "", err
	}
	err = s.DB.QueryRowContext(ctx, `select project_id from project_documents where id = $1`, id).Scan(&project)
	return d, project, err
}

// ShareDocument makes a stored document visible to the client (idempotent).
func (s Staff) ShareDocument(ctx context.Context, a Actor, id string) (bool, string, error) {
	var project string
	var requires bool
	err := s.DB.QueryRowContext(ctx, `update project_documents set shared_at = coalesce(shared_at, now()) where id = $1 returning project_id, requires_approval`, id).Scan(&project, &requires)
	if errors.Is(err, sql.ErrNoRows) {
		return false, "", notFound()
	}
	if err != nil {
		return false, "", err
	}
	return requires, project, audit(ctx, s.DB, a, "portal.document_shared", "client_project", project, map[string]any{"documentId": id})
}

type DocumentPatch struct {
	Title            *string `json:"title"`
	Description      *string `json:"description"`
	RequiresApproval *bool   `json:"requiresApproval"`
	Shared           *bool   `json:"shared"`
}

// UpdateDocument edits a document's details or shares or hides it. A document the client has approved is a record and is locked.
// It reports whether the document became newly visible to the client (so the caller can notify).
func (s Staff) UpdateDocument(ctx context.Context, a Actor, id string, p DocumentPatch) (d Document, project string, newlyShared bool, err error) {
	bad := map[string]string{}
	var title, desc any
	if p.Title != nil {
		t, ok := cleanText(*p.Title, 1, 160, false)
		if !ok {
			bad["title"] = "Enter a title up to 160 characters."
		}
		title = t
	}
	if p.Description != nil {
		v, ok := cleanText(*p.Description, 0, 1000, true)
		if !ok {
			bad["description"] = "Up to 1000 characters, no special characters."
		}
		desc = v
	}
	if p.Title == nil && p.Description == nil && p.RequiresApproval == nil && p.Shared == nil {
		bad["title"] = "Nothing to change."
	}
	if len(bad) > 0 {
		return d, "", false, invalid("Some details need fixing.", bad)
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return d, "", false, err
	}
	defer tx.Rollback() //nolint:errcheck
	var approved, wasShared bool
	err = tx.QueryRowContext(ctx, `select project_id, approved_at is not null, shared_at is not null from project_documents where id = $1 for update`, id).Scan(&project, &approved, &wasShared)
	if errors.Is(err, sql.ErrNoRows) {
		return d, "", false, notFound()
	}
	if err != nil {
		return d, "", false, err
	}
	if approved {
		return d, "", false, conflict("This document has been approved by the client and can no longer be changed.")
	}
	setShare := p.Shared != nil
	share := p.Shared != nil && *p.Shared
	d, err = scanDocument(tx.QueryRowContext(ctx, `update project_documents d set title = coalesce($2, title), description = coalesce($3, description),
		requires_approval = coalesce($4, requires_approval),
		shared_at = case when not $5 then shared_at when $6 then coalesce(shared_at, now()) else null end where id = $1 returning `+docCols, id, title, desc, p.RequiresApproval, setShare, share))
	if err != nil {
		return d, "", false, err
	}
	if err := audit(ctx, tx, a, "portal.document_updated", "client_project", project, map[string]any{"documentId": id, "shared": d.Shared}); err != nil {
		return d, "", false, err
	}
	return d, project, !wasShared && d.Shared, tx.Commit()
}

func (s Staff) DeleteDocument(ctx context.Context, a Actor, id string) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck
	var project string
	var approved bool
	err = tx.QueryRowContext(ctx, `select project_id, approved_at is not null from project_documents where id = $1 for update`, id).Scan(&project, &approved)
	if errors.Is(err, sql.ErrNoRows) {
		return notFound()
	}
	if err != nil {
		return err
	}
	if approved {
		return conflict("This document has been approved by the client, so it is kept as a record and cannot be deleted.")
	}
	if _, err := tx.ExecContext(ctx, `delete from project_documents where id = $1`, id); err != nil { // a trigger queues the stored file for removal
		return err
	}
	if err := audit(ctx, tx, a, "portal.document_deleted", "client_project", project, map[string]any{"documentId": id}); err != nil {
		return err
	}
	return tx.Commit()
}

// StaffDocument finds a document's file for a staff download.
func (s Staff) StaffDocument(ctx context.Context, id string) (Stored, error) {
	var st Stored
	err := s.DB.QueryRowContext(ctx, `select storage_key, display_name, content_type, size_bytes from project_documents where id = $1`, id).Scan(&st.Key, &st.FileName, &st.ContentType, &st.Size)
	if errors.Is(err, sql.ErrNoRows) {
		return st, notFound()
	}
	return st, err
}

// ---------- staff: discussion and change requests ----------

func (s Staff) PostMessage(ctx context.Context, a Actor, authorName, projectID, body string) (Message, error) {
	body, ok := cleanText(body, 1, 3000, true)
	if !ok {
		return Message{}, invalid("Write a message of up to 3000 characters.", map[string]string{"body": "Write a message of up to 3000 characters."})
	}
	var m Message
	err := s.DB.QueryRowContext(ctx, `insert into project_messages (project_id, author_staff_id, author_name, from_staff, body)
		select $1, $2, $3, true, $4 where exists (select 1 from client_projects where id = $1) returning id, author_name, from_staff, body, created_at`,
		projectID, nullable(a.StaffID), authorName, body).Scan(&m.ID, &m.AuthorName, &m.FromStaff, &m.Body, &m.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return m, notFound()
	}
	return m, err
}

type ChangeDecision struct {
	Status   string `json:"status"`
	Response string `json:"response"`
}

// DecideChangeRequest moves a client's change request forward. Accepted and declined are final; a withdrawn request cannot be decided.
func (s Staff) DecideChangeRequest(ctx context.Context, a Actor, id string, in ChangeDecision) (ChangeRequest, string, error) {
	bad := map[string]string{}
	if in.Status != "under_review" && in.Status != "accepted" && in.Status != "declined" {
		bad["status"] = "Use under_review, accepted or declined."
	}
	resp, ok := cleanText(in.Response, 0, 2000, true)
	if !ok {
		bad["response"] = "Up to 2000 characters, no special characters."
	}
	if in.Status == "declined" && resp == "" {
		bad["response"] = "Say briefly why it was declined, so the client understands."
	}
	if len(bad) > 0 {
		return ChangeRequest{}, "", invalid("Some details need fixing.", bad)
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return ChangeRequest{}, "", err
	}
	defer tx.Rollback() //nolint:errcheck
	var project, cur string
	err = tx.QueryRowContext(ctx, `select project_id, status::text from change_requests where id = $1 for update`, id).Scan(&project, &cur)
	if errors.Is(err, sql.ErrNoRows) {
		return ChangeRequest{}, "", notFound()
	}
	if err != nil {
		return ChangeRequest{}, "", err
	}
	if cur == "accepted" || cur == "declined" || cur == "withdrawn" {
		return ChangeRequest{}, "", conflict("This change request has already been " + map[string]string{"accepted": "accepted", "declined": "declined", "withdrawn": "withdrawn by the client"}[cur] + ", so its outcome cannot be changed.")
	}
	var c ChangeRequest
	var r sql.NullString
	var at sql.NullTime
	err = tx.QueryRowContext(ctx, `update change_requests set status = $2::change_request_status, staff_response = nullif($3,''), decided_by = $4,
		decided_at = case when $2 in ('accepted','declined') then now() else null end where id = $1
		returning id, title, description, status::text, requested_by_name, staff_response, decided_at, created_at`, id, in.Status, resp, nullable(a.StaffID)).Scan(&c.ID, &c.Title, &c.Description, &c.Status, &c.RequestedBy, &r, &at, &c.CreatedAt)
	if err != nil {
		return c, "", err
	}
	c.StaffResponse = ns(r)
	if at.Valid {
		c.DecidedAt = &at.Time
	}
	if err := audit(ctx, tx, a, "portal.change_request_decided", "client_project", project, map[string]any{"changeRequestId": id, "status": in.Status}); err != nil {
		return c, "", err
	}
	return c, project, tx.Commit()
}

// ---------- client side ----------

// DocumentFile finds a document a client may download: shared, due, in an organization they actively belong to. Anything else is
// "not found", exactly like a document that does not exist.
func (s Service) DocumentFile(ctx context.Context, userID, docID string) (Stored, error) {
	var st Stored
	if !uuidOK(docID) {
		return st, notFound()
	}
	err := s.DB.QueryRowContext(ctx, `select d.storage_key, d.display_name, d.content_type, d.size_bytes from project_documents d join client_projects p on p.id = d.project_id
		where d.id = $2 and d.shared_at is not null and d.shared_at <= now() and `+memberOf, userID, docID).Scan(&st.Key, &st.FileName, &st.ContentType, &st.Size)
	if errors.Is(err, sql.ErrNoRows) {
		return st, notFound()
	}
	return st, err
}

// ApproveDocument records a client approver's approval of a shared document that asks for it. One statement checks everything.
func (s Service) ApproveDocument(ctx context.Context, userID, docID, comment string) (Document, string, error) {
	var d Document
	if !uuidOK(docID) {
		return d, "", notFound()
	}
	comment, ok := cleanText(comment, 0, 1000, true)
	if !ok {
		return d, "", invalid("Keep the comment to 1000 characters.", map[string]string{"comment": "Keep the comment to 1000 characters."})
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return d, "", err
	}
	defer tx.Rollback() //nolint:errcheck
	var project string
	err = tx.QueryRowContext(ctx, `update project_documents d set approved_by = $1, approved_at = now(), approval_comment = nullif($3, '')
		from client_projects p where d.id = $2 and p.id = d.project_id and d.requires_approval and d.approved_at is null and d.shared_at is not null and d.shared_at <= now()
		  and exists (select 1 from organization_members m join client_accounts a on a.id = m.user_id join organizations o on o.id = m.org_id
		              where m.user_id = $1 and m.org_id = p.org_id and m.role = 'approver' and m.is_active and a.is_active and o.status = 'active')
		returning d.project_id`, userID, docID, comment).Scan(&project)
	if errors.Is(err, sql.ErrNoRows) {
		return d, "", s.whyNotApprovedDoc(ctx, userID, docID)
	}
	if err != nil {
		return d, "", err
	}
	if err := audit(ctx, tx, Actor{ClientID: userID}, "portal.document_approved", "client_project", project, map[string]any{"documentId": docID}); err != nil {
		return d, "", err
	}
	d, err = scanDocument(tx.QueryRowContext(ctx, `select `+docCols+` from project_documents d where d.id = $1`, docID))
	if err != nil {
		return d, "", err
	}
	return d, project, tx.Commit()
}

func (s Service) whyNotApprovedDoc(ctx context.Context, userID, docID string) error {
	var role string
	var requires, approved bool
	err := s.DB.QueryRowContext(ctx, `select m.role::text, d.requires_approval, d.approved_at is not null
		from project_documents d join client_projects p on p.id = d.project_id join organization_members m on m.org_id = p.org_id
		join client_accounts a on a.id = m.user_id join organizations o on o.id = p.org_id
		where d.id = $2 and d.shared_at is not null and d.shared_at <= now() and m.user_id = $1 and m.is_active and a.is_active and o.status = 'active'`, userID, docID).Scan(&role, &requires, &approved)
	if errors.Is(err, sql.ErrNoRows) {
		return notFound()
	}
	if err != nil {
		return err
	}
	switch {
	case role != "approver":
		return forbidden("Only an approver in your organization can approve documents.")
	case !requires:
		return conflict("This document does not need approval.")
	case approved:
		return conflict("This document has already been approved.")
	default:
		return conflict("This document cannot be approved right now.")
	}
}

// memberName returns the signed-in person's name if they actively belong to the project's organization, else "" (not found).
func (s Service) memberName(ctx context.Context, userID, projectID string) (string, error) {
	var name string
	err := s.DB.QueryRowContext(ctx, `select a.full_name from client_projects p join client_accounts a on a.id = $1 where p.id = $2 and `+memberOf, userID, projectID).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", notFound()
	}
	return name, err
}

func (s Service) PostMessage(ctx context.Context, userID, projectID, body string) (Message, error) {
	var m Message
	if !uuidOK(projectID) {
		return m, notFound()
	}
	body, ok := cleanText(body, 1, 3000, true)
	if !ok {
		return m, invalid("Write a message of up to 3000 characters.", map[string]string{"body": "Write a message of up to 3000 characters."})
	}
	name, err := s.memberName(ctx, userID, projectID)
	if err != nil {
		return m, err
	}
	err = s.DB.QueryRowContext(ctx, `insert into project_messages (project_id, author_client_id, author_name, from_staff, body) values ($1,$2,$3,false,$4)
		returning id, author_name, from_staff, body, created_at`, projectID, userID, name, body).Scan(&m.ID, &m.AuthorName, &m.FromStaff, &m.Body, &m.CreatedAt)
	return m, err
}

func (s Service) SubmitChangeRequest(ctx context.Context, userID, projectID, title, description string) (ChangeRequest, error) {
	var c ChangeRequest
	if !uuidOK(projectID) {
		return c, notFound()
	}
	bad := map[string]string{}
	t, ok := cleanText(title, 1, 160, false)
	if !ok {
		bad["title"] = "Enter a short title (up to 160 characters)."
	}
	d, ok := cleanText(description, 1, 3000, true)
	if !ok {
		bad["description"] = "Describe the change you would like (up to 3000 characters)."
	}
	if len(bad) > 0 {
		return c, invalid("Some details need fixing.", bad)
	}
	name, err := s.memberName(ctx, userID, projectID)
	if err != nil {
		return c, err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return c, err
	}
	defer tx.Rollback() //nolint:errcheck
	err = tx.QueryRowContext(ctx, `insert into change_requests (project_id, title, description, requested_by, requested_by_name) values ($1,$2,$3,$4,$5)
		returning id, title, description, status::text, requested_by_name, created_at`, projectID, t, d, userID, name).Scan(&c.ID, &c.Title, &c.Description, &c.Status, &c.RequestedBy, &c.CreatedAt)
	if err != nil {
		return c, err
	}
	if err := audit(ctx, tx, Actor{ClientID: userID}, "portal.change_request_submitted", "client_project", projectID, map[string]any{"changeRequestId": c.ID}); err != nil {
		return c, err
	}
	w := true
	c.CanWithdraw = &w
	return c, tx.Commit()
}

// WithdrawChangeRequest lets a member of the organization withdraw a request that has not been decided.
func (s Service) WithdrawChangeRequest(ctx context.Context, userID, id string) (ChangeRequest, string, error) {
	var c ChangeRequest
	if !uuidOK(id) {
		return c, "", notFound()
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return c, "", err
	}
	defer tx.Rollback() //nolint:errcheck
	var project, status string
	err = tx.QueryRowContext(ctx, `select c.project_id, c.status::text from change_requests c join client_projects p on p.id = c.project_id where c.id = $2 and `+memberOf+` for update of c`, userID, id).Scan(&project, &status)
	if errors.Is(err, sql.ErrNoRows) {
		return c, "", notFound()
	}
	if err != nil {
		return c, "", err
	}
	if status != "submitted" && status != "under_review" {
		return c, "", conflict("This change request has already been answered or withdrawn.")
	}
	var r sql.NullString
	if err := tx.QueryRowContext(ctx, `update change_requests set status = 'withdrawn' where id = $1 returning id, title, description, status::text, requested_by_name, staff_response, created_at`, id).Scan(&c.ID, &c.Title, &c.Description, &c.Status, &c.RequestedBy, &r, &c.CreatedAt); err != nil {
		return c, "", err
	}
	c.StaffResponse = ns(r)
	if err := audit(ctx, tx, Actor{ClientID: userID}, "portal.change_request_withdrawn", "client_project", project, map[string]any{"changeRequestId": id}); err != nil {
		return c, "", err
	}
	w := false
	c.CanWithdraw = &w
	return c, project, tx.Commit()
}

// Package portal is the client project portal: organizations, their members, projects, milestones and updates.
//
// The one rule everything here exists to keep: a client sees and changes only what belongs to an organization they are an
// ACTIVE member of. Every client query goes through membership (see memberOf), and anything that is not theirs is reported as
// "not found", exactly like something that does not exist, so ids cannot be probed. Staff (owner, admin, project manager) use
// the Staff functions through the admin API. Every change writes its audit entry in the same transaction as the change.
package portal

import (
	"errors"
	"net/http"
	"time"
)

// Problem is an error the API reports to the caller as is.
type Problem struct {
	Status int
	Code   string
	Msg    string
	Fields map[string]string
}

func (p *Problem) Error() string { return p.Msg }

func notFound() *Problem {
	return &Problem{Status: http.StatusNotFound, Code: "not_found", Msg: "That item was not found."}
}
func conflict(msg string) *Problem {
	return &Problem{Status: http.StatusConflict, Code: "conflict", Msg: msg}
}
func invalid(msg string, fields map[string]string) *Problem {
	return &Problem{Status: http.StatusUnprocessableEntity, Code: "validation_failed", Msg: msg, Fields: fields}
}
func forbidden(msg string) *Problem {
	return &Problem{Status: http.StatusForbidden, Code: "forbidden", Msg: msg}
}

// AsProblem reports whether err is a Problem the caller should see.
func AsProblem(err error) (*Problem, bool) {
	var p *Problem
	if errors.As(err, &p) {
		return p, true
	}
	return nil, false
}

// Actor says who made a change, for the audit trail: a staff member or a client, never both.
type Actor struct {
	StaffID  string
	ClientID string
}

type Org struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Slug         string    `json:"slug"`
	Status       string    `json:"status"`
	MemberCount  int       `json:"memberCount"`
	ProjectCount int       `json:"projectCount"`
	CreatedAt    time.Time `json:"createdAt"`
}

type Member struct {
	ID        string    `json:"id"`
	UserID    string    `json:"userId"`
	FullName  string    `json:"fullName"`
	Email     string    `json:"email"`
	Role      string    `json:"role"`
	IsActive  bool      `json:"isActive"`
	CreatedAt time.Time `json:"createdAt"`
}

type Invitation struct {
	ID        string    `json:"id"`
	Email     string    `json:"email"`
	Role      string    `json:"role"`
	ExpiresAt time.Time `json:"expiresAt"`
	CreatedAt time.Time `json:"createdAt"`
	Expired   bool      `json:"expired"`
}

type OrgDetail struct {
	Org
	Members     []Member     `json:"members"`
	Invitations []Invitation `json:"invitations"`
}

type Project struct {
	ID              string    `json:"id"`
	OrgID           string    `json:"organizationId"`
	OrgName         string    `json:"organizationName"`
	Name            string    `json:"name"`
	Summary         string    `json:"summary"`
	Status          string    `json:"status"`
	StartsOn        *string   `json:"startsOn"`
	TargetDate      *string   `json:"targetDate"`
	ManagerID       *string   `json:"managerId,omitempty"` // staff view only
	ManagerName     *string   `json:"managerName"`
	MilestonesTotal int       `json:"milestonesTotal"`
	MilestonesDone  int       `json:"milestonesDone"`
	CreatedAt       time.Time `json:"createdAt"`
	UpdatedAt       time.Time `json:"updatedAt"`
}

type Milestone struct {
	ID               string     `json:"id"`
	Title            string     `json:"title"`
	Description      string     `json:"description"`
	DueOn            *string    `json:"dueOn"`
	Status           string     `json:"status"`
	SortOrder        int        `json:"sortOrder"`
	RequiresApproval bool       `json:"requiresApproval"`
	ApprovedAt       *time.Time `json:"approvedAt"`
	ApprovedBy       *string    `json:"approvedBy"`
	ApprovalComment  *string    `json:"approvalComment"`
	// CanApprove is only set in the client view: this person may approve it right now.
	CanApprove *bool `json:"canApprove,omitempty"`
}

type Update struct {
	ID          string     `json:"id"`
	Title       string     `json:"title"`
	Body        string     `json:"body"`
	PublishedAt *time.Time `json:"publishedAt"`
	CreatedAt   time.Time  `json:"createdAt"`
}

type ProjectDetail struct {
	Project
	Milestones     []Milestone     `json:"milestones"`
	Updates        []Update        `json:"updates"`
	Documents      []Document      `json:"documents"`
	Messages       []Message       `json:"messages"`
	ChangeRequests []ChangeRequest `json:"changeRequests"`
	// YourRole is only set in the client view.
	YourRole *string `json:"yourRole,omitempty"`
}

const (
	dateLayout = "2006-01-02"
)

var (
	projectStatuses   = map[string]bool{"planning": true, "active": true, "on_hold": true, "completed": true, "cancelled": true}
	milestoneStatuses = map[string]bool{"upcoming": true, "in_progress": true, "awaiting_approval": true, "done": true} // "approved" is only ever set by a client approving
	clientRoles       = map[string]bool{"member": true, "approver": true}
)

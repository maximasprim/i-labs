package inquiry

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"time"

	_ "github.com/lib/pq" // Postgres driver

	"github.com/primus-solutions/api/internal/attachment"
	"github.com/primus-solutions/api/internal/scoring"
)

// PolicyVersion is recorded with each consent so wording changes stay traceable.
const PolicyVersion = "2026-10"

type PGStore struct{ DB *sql.DB }

func NewPGStore(ctx context.Context, url string) (*PGStore, error) {
	db, err := sql.Open("postgres", url)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(10)
	db.SetConnMaxLifetime(30 * time.Minute)
	if err := db.PingContext(ctx); err != nil {
		return nil, err
	}
	return &PGStore{DB: db}, nil
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// Save writes the inquiry and its consent record in one transaction.
// The connection role is server-side only; RLS exposes no public access to these tables.
func (s *PGStore) Save(rec Record) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck

	id, err := InsertLead(ctx, tx, rec)
	if err != nil {
		return err
	}
	// Attach the uploaded files in the same transaction: the inquiry is saved with all of them, or not at all.
	if err := attachment.Claim(ctx, tx, id, rec.Input.AttachmentIDs); errors.Is(err, attachment.ErrInvalid) {
		return ErrAttachments
	} else if err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	ScoreAfterSave(s.DB, id)
	return nil
}

// ScoreAfterSave ranks a lead that has just been saved. It runs after the lead is safely stored and can never
// make saving fail: a lead without a score is better than a lost lead.
func ScoreAfterSave(db *sql.DB, id string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := scoring.ScoreLead(ctx, db, id); err != nil {
		slog.Error("scoring a new lead failed", "err", err)
	}
}

// InsertLead writes the inquiry row and its consent record inside the caller's transaction.
// It returns the new inquiry id so related records (such as briefs) can link to it.
func InsertLead(ctx context.Context, tx *sql.Tx, rec Record) (string, error) {
	in := rec.Input
	source := rec.Source
	if source == "" {
		source = "website"
	}
	var id string
	err := tx.QueryRowContext(ctx, `
		insert into project_inquiries
		  (reference, full_name, email, organization, country, service_slug, description,
		   budget_range, timeline, contact_method, source, consent_at)
		values ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12)
		returning id`,
		rec.Reference, in.FullName, in.Email, nullable(in.Organization), nullable(in.Country),
		nullable(in.ServiceSlug), in.Description, nullable(in.BudgetRange), nullable(in.Timeline),
		nullable(in.ContactMethod), source, rec.CreatedAt).Scan(&id)
	if err != nil {
		return "", err
	}
	if _, err = tx.ExecContext(ctx,
		`insert into consent_records (inquiry_id, purpose, policy_version) values ($1,'project_inquiry',$2)`,
		id, PolicyVersion); err != nil {
		return "", err
	}
	_, err = tx.ExecContext(ctx, `insert into lead_status_history (inquiry_id, from_status, to_status) values ($1, null, 'new')`, id)
	return id, err
}

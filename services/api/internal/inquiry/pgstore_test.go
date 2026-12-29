package inquiry

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"
)

func TestPGStoreSave(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	s, err := NewPGStore(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	rec := Record{Reference: NewReference(), CreatedAt: time.Now().UTC(), Input: Input{
		FullName: "Test User", Email: "t@example.com", Description: "Integration test inquiry text.", Consent: true}}
	if err := s.Save(rec); err != nil {
		t.Fatal(err)
	}
	var history int
	var score sql.NullInt64
	var band sql.NullString
	s.DB.QueryRow(`select (select count(*) from lead_status_history h where h.inquiry_id = i.id and h.to_status = 'new' and h.from_status is null), i.priority_score, i.priority_band
		from project_inquiries i where i.reference = $1`, rec.Reference).Scan(&history, &score, &band)
	if history != 1 || !score.Valid || !band.Valid {
		t.Errorf("a saved lead must start its status history and be scored: history=%d score=%v band=%v", history, score, band)
	}
	s.DB.Exec(`delete from project_inquiries where reference = $1`, rec.Reference)
}

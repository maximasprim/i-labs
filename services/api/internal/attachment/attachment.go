// Package attachment handles the optional files a visitor attaches to a project inquiry.
//
// The flow has two steps. The browser first uploads each file (Handler.Upload). The file is inspected by its content,
// recorded as PENDING and stored privately. When the inquiry form is sent, Claim links the pending files to the new
// inquiry in the same database transaction. Pending files that nobody claims are deleted when they expire.
//
// Every way a file's record can disappear (staff erase, expiry, an inquiry being deleted) queues the file for removal
// from storage, so storage and database cannot drift apart. The record is written before the file, so a crash can never
// leave a file in storage that the database does not know about.
package attachment

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"time"

	"github.com/lib/pq"
	"github.com/primus-solutions/api/internal/storage"
)

// ErrInvalid means one or more of the listed attachments cannot be used: unknown, expired or already attached elsewhere.
var ErrInvalid = errors.New("one or more attachments are not available")

// ErrNotFound means the attachment, or its file, does not exist.
var ErrNotFound = errors.New("attachment not found")

// Settings are the operator's limits. See docs/deployment.md.
type Settings struct {
	MaxBytes   int           // the largest single file
	MaxFiles   int           // files per inquiry
	PendingTTL time.Duration // how long an uploaded file may wait to be sent with an inquiry
	MaxPending int           // most files waiting at once, across all visitors
}

type Service struct {
	DB    *sql.DB
	Store storage.Store
	Set   Settings
	Log   *slog.Logger
}

// Info is what staff see about a file. The file name is the cleaned one, never the raw one the visitor's browser sent.
type Info struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Kind      string    `json:"kind"`
	Size      int       `json:"size"`
	CreatedAt time.Time `json:"createdAt"`
}

// File is an attachment opened for download. The caller must close Body.
type File struct {
	Info
	ContentType string
	InquiryID   string
	Body        io.ReadCloser
}

// NewKey makes a storage key: a random identifier and an extension chosen by the API, never anything a visitor typed.
func NewKey(ext string) string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x.%s", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16], ext)
}

// Claim links pending attachments to an inquiry, inside the caller's transaction. Either every listed file is claimed or
// none is (the caller rolls back on error), so an inquiry never ends up with only some of what the visitor attached.
// A file can be claimed once, only while it has not expired.
func Claim(ctx context.Context, tx *sql.Tx, inquiryID string, ids []string) error {
	if len(ids) == 0 {
		return nil
	}
	res, err := tx.ExecContext(ctx, `update inquiry_attachments set inquiry_id = $1, claimed_at = now()
		where id = any($2::uuid[]) and inquiry_id is null and expires_at > now()`, inquiryID, pq.Array(ids))
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if int(n) != len(ids) {
		return ErrInvalid
	}
	return nil
}

type querier interface {
	QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error)
}

// List returns the files attached to an inquiry, oldest first.
func List(ctx context.Context, db querier, inquiryID string) ([]Info, error) {
	rows, err := db.QueryContext(ctx, `select id, display_name, kind, size_bytes, created_at from inquiry_attachments
		where inquiry_id = $1 order by created_at, id`, inquiryID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Info{}
	for rows.Next() {
		var i Info
		if err := rows.Scan(&i.ID, &i.Name, &i.Kind, &i.Size, &i.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, i)
	}
	return out, rows.Err()
}

// Open finds an attached file and opens it from storage. Files still waiting to be claimed are not reachable this way: only
// a file that belongs to an inquiry can be downloaded.
func (s *Service) Open(ctx context.Context, id string) (*File, error) {
	var f File
	var key string
	err := s.DB.QueryRowContext(ctx, `select id, display_name, kind, size_bytes, created_at, content_type, storage_key, inquiry_id
		from inquiry_attachments where id = $1 and inquiry_id is not null`, id).
		Scan(&f.ID, &f.Name, &f.Kind, &f.Size, &f.CreatedAt, &f.ContentType, &key, &f.InquiryID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	body, err := s.Store.Get(ctx, key)
	if errors.Is(err, storage.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	f.Body = body
	return &f, nil
}

// Purge deletes pending files that expired, then removes from storage every file whose record is gone. It is safe to run
// at any time and from several processes: a file whose removal fails stays queued and is retried on the next run.
func (s *Service) Purge(ctx context.Context) (expired int, removed int, err error) {
	res, err := s.DB.ExecContext(ctx, `delete from inquiry_attachments where inquiry_id is null and expires_at <= now()`)
	if err != nil {
		return 0, 0, err
	}
	n, _ := res.RowsAffected()
	expired = int(n)
	removed, err = s.DrainOrphans(ctx)
	return expired, removed, err
}

// DrainOrphans removes queued files from storage. It returns how many were removed.
func (s *Service) DrainOrphans(ctx context.Context) (int, error) {
	removed := 0
	for round := 0; round < 20; round++ {
		rows, err := s.DB.QueryContext(ctx, `select storage_key from storage_orphans order by queued_at, storage_key limit 100`)
		if err != nil {
			return removed, err
		}
		var keys []string
		for rows.Next() {
			var k string
			if err := rows.Scan(&k); err != nil {
				rows.Close()
				return removed, err
			}
			keys = append(keys, k)
		}
		rows.Close()
		if len(keys) == 0 {
			return removed, nil
		}
		progress := false
		for _, k := range keys {
			if err := s.Store.Delete(ctx, k); err != nil {
				var attempts int
				_ = s.DB.QueryRowContext(ctx, `update storage_orphans set attempts = attempts + 1 where storage_key = $1 returning attempts`, k).Scan(&attempts)
				if attempts == 5 { // say so once, without the key's contents or anything about the visitor
					s.Log.Error("a stored file could not be removed after 5 attempts; it stays queued and will be retried", "err", err)
				}
				continue
			}
			if _, err := s.DB.ExecContext(ctx, `delete from storage_orphans where storage_key = $1`, k); err != nil {
				return removed, err
			}
			removed++
			progress = true
		}
		if !progress || len(keys) < 100 {
			return removed, nil
		}
	}
	return removed, nil
}

// RunPurge runs Purge now and then every interval until ctx ends.
func (s *Service) RunPurge(ctx context.Context, every time.Duration) {
	run := func() {
		c, cancel := context.WithTimeout(ctx, 2*time.Minute)
		defer cancel()
		expired, removed, err := s.Purge(c)
		if err != nil {
			s.Log.Error("attachment purge failed", "err", err)
		} else if expired+removed > 0 {
			s.Log.Info("attachment purge", "expired_uploads", expired, "files_removed", removed)
		}
	}
	run()
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			run()
		}
	}
}

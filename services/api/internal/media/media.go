// Package media is the library of pictures that staff publish on the website: article pictures, portfolio and product images, logos
// and author photos.
//
// A picture is checked by its content, has the data a phone adds (where it was taken, the camera, a name) removed, is described by
// alt text that staff must write, and is stored in the same private storage as inquiry attachments. The public sees it only through
// Serve, which looks the picture up first, so nothing else in storage can ever be reached from the web.
package media

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/primus-solutions/api/internal/attachment"
	"github.com/primus-solutions/api/internal/storage"
	"github.com/primus-solutions/api/internal/upload"
)

var (
	ErrNotFound = errors.New("picture not found")
	ErrNotImage = errors.New("only PNG and JPEG pictures can be added")
)

// Service is nil in the application when file storage is not configured.
type Service struct {
	DB       *sql.DB
	Store    storage.Store
	MaxBytes int
	Log      *slog.Logger
}

// Item is what staff see. URL is the address to use in pages: it is on the website's own domain.
type Item struct {
	ID         string    `json:"id"`
	Name       string    `json:"name"`
	Alt        string    `json:"alt"`
	Kind       string    `json:"kind"`
	Size       int       `json:"size"`
	Width      int       `json:"width"`
	Height     int       `json:"height"`
	URL        string    `json:"url"`
	UploadedBy string    `json:"uploadedBy"`
	CreatedAt  time.Time `json:"createdAt"`
}

// Use is a place a picture appears.
type Use struct {
	Kind  string `json:"kind"`
	Title string `json:"title"`
}

// PathFor is the public address of a picture.
func PathFor(id string) string { return "/media/" + id }

const itemCols = `m.id, m.display_name, m.alt_text, m.kind, m.size_bytes, m.width, m.height, m.created_at, coalesce(p.full_name, '')`
const itemFrom = ` from media m left join profiles p on p.id = m.uploaded_by `

func scanItem(sc interface{ Scan(...any) error }) (Item, error) {
	var i Item
	err := sc.Scan(&i.ID, &i.Name, &i.Alt, &i.Kind, &i.Size, &i.Width, &i.Height, &i.CreatedAt, &i.UploadedBy)
	i.URL = PathFor(i.ID)
	return i, err
}

// Create checks a picture, cleans it, stores it and records it. The record is written before the file, so a crash can never leave a
// stored file the database does not know about, and a failed store leaves no record.
func (s *Service) Create(ctx context.Context, fileName, alt string, data []byte, uploader string) (*Item, error) {
	res, rej := upload.Inspect(fileName, data, s.MaxBytes)
	if rej != nil {
		return nil, rej
	}
	if res.Kind != "png" && res.Kind != "jpeg" {
		return nil, ErrNotImage
	}
	clean, err := upload.StripImageMetadata(res.Kind, data)
	if err != nil {
		return nil, &upload.Rejection{Code: "damaged", Message: "That picture looks damaged. Please try exporting it again."}
	}
	// What is stored is what was checked: inspect the cleaned bytes again and measure them.
	final, rej := upload.Inspect(res.Name, clean, s.MaxBytes)
	if rej != nil || final.Kind != res.Kind {
		return nil, &upload.Rejection{Code: "damaged", Message: "That picture looks damaged. Please try exporting it again."}
	}
	w, h, err := upload.ImageSize(final.Kind, clean)
	if err != nil {
		return nil, &upload.Rejection{Code: "damaged", Message: "That picture looks damaged. Please try exporting it again."}
	}
	key := attachment.NewKey(final.Ext)
	var id string
	err = s.DB.QueryRowContext(ctx, `insert into media (storage_path, display_name, alt_text, kind, mime_type, size_bytes, sha256, width, height, uploaded_by)
		values ($1,$2,$3,$4,$5,$6,$7,$8,$9, nullif($10,'')::uuid) returning id`,
		key, final.Name, alt, final.Kind, final.ContentType, final.Size, final.SHA256, w, h, uploader).Scan(&id)
	if err != nil {
		return nil, err
	}
	if err := s.Store.Put(ctx, key, clean, final.ContentType); err != nil {
		c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = s.DB.ExecContext(c, `delete from media where id = $1`, id)
		return nil, err
	}
	return s.Get(ctx, id)
}

func (s *Service) Get(ctx context.Context, id string) (*Item, error) {
	i, err := scanItem(s.DB.QueryRowContext(ctx, `select `+itemCols+itemFrom+`where m.id = $1`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &i, nil
}

// List returns pictures newest first, optionally filtered by words in the name or description.
func (s *Service) List(ctx context.Context, q string, limit, offset int) ([]Item, int, error) {
	where, args := "true", []any{}
	if q = strings.TrimSpace(q); q != "" {
		where = `(m.display_name ilike $1 escape '\' or m.alt_text ilike $1 escape '\')`
		args = append(args, "%"+likeEscape(q)+"%")
	}
	var total int
	if err := s.DB.QueryRowContext(ctx, `select count(*) from media m where `+where, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := s.DB.QueryContext(ctx, fmt.Sprintf(`select %s%swhere %s order by m.created_at desc, m.id limit %d offset %d`, itemCols, itemFrom, where, limit, offset), args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []Item{}
	for rows.Next() {
		i, err := scanItem(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, i)
	}
	return out, total, rows.Err()
}

func likeEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// UsedBy lists the places a picture appears, so it is never deleted from under a page. A picture is "used" when its address appears
// in an article's text, a portfolio or product image list, a product logo or an author photo.
func UsedBy(ctx context.Context, db interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}, id string) ([]Use, error) {
	rows, err := db.QueryContext(ctx, `
		select 'article', title from articles where position($1 in body_md) > 0
		union all select 'project', name from projects where position($1 in images::text) > 0 or cover_media_id = $2::uuid
		union all select 'product', name from products where position($1 in images::text) > 0 or position($1 in coalesce(logo_url, '')) > 0
		union all select 'author', name from authors where position($1 in coalesce(avatar_url, '')) > 0
		order by 1, 2`, PathFor(id), id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Use{}
	for rows.Next() {
		var u Use
		if err := rows.Scan(&u.Kind, &u.Title); err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// Handler serves pictures to the public. Svc is nil when storage is off.
type Handler struct{ Svc *Service }

// Serve sends one picture. Only rows in the media table can be reached, never anything else in storage. A picture never changes, so
// it is cached for a year; a repeat visit with the same ETag is answered without touching storage.
func (h Handler) Serve(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if h.Svc == nil || !isUUID(id) {
		http.NotFound(w, r)
		return
	}
	var key, ctype, sha string
	var size int
	err := h.Svc.DB.QueryRowContext(r.Context(), `select storage_path, mime_type, sha256, size_bytes from media where id = $1`, id).Scan(&key, &ctype, &sha, &size)
	if errors.Is(err, sql.ErrNoRows) {
		http.NotFound(w, r)
		return
	}
	if err != nil {
		h.Svc.Log.Error("serving a picture failed", "step", "lookup", "err", err)
		http.Error(w, "unavailable", http.StatusInternalServerError)
		return
	}
	etag := `"` + sha + `"`
	hd := w.Header()
	hd.Set("ETag", etag)
	hd.Set("Cache-Control", "public, max-age=31536000, immutable")
	hd.Set("X-Content-Type-Options", "nosniff")
	hd.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	if r.Header.Get("If-None-Match") == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	body, err := h.Svc.Store.Get(r.Context(), key)
	if err != nil {
		if !errors.Is(err, storage.ErrNotFound) {
			h.Svc.Log.Error("serving a picture failed", "step", "storage", "err", err)
		}
		hd.Del("ETag")
		hd.Set("Cache-Control", "no-store")
		http.NotFound(w, r)
		return
	}
	defer body.Close()
	hd.Set("Content-Type", ctype)
	hd.Set("Content-Length", strconv.Itoa(size))
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(30 * time.Second))
	w.WriteHeader(http.StatusOK)
	if r.Method != http.MethodHead {
		_, _ = copyAll(w, body)
	}
}

func isUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i, c := range s {
		switch {
		case i == 8 || i == 13 || i == 18 || i == 23:
			if c != '-' {
				return false
			}
		case !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f'):
			return false
		}
	}
	return true
}

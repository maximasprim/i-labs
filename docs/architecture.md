# Architecture

Browser -> Next.js (Vercel) -> Go API (/api/v1) -> Supabase Postgres
Go API -> FastAPI AI service (optional, short timeout, deterministic fallback)

- The browser talks only to Next.js; route handlers call the Go API server-side.
- Go owns business logic. Python owns AI only.
- RLS on every table; public roles read only published rows; inquiries are written via the Go API.
- Service-role keys stay server-side.
- Contact details, socials, budget ranges and timelines are managed by staff in the admin area (with deployment settings or built-in defaults as the fallback); trust elements are configuration. None is ever invented.

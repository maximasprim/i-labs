# Deployment

## How the pieces fit

```
visitor's browser
      |
      v
  Website (Next.js)  ---->  API (Go)  ---->  Database (Supabase Postgres)
   port 3000                 port 8080  \--->  Email (Resend)
                                         \--->  AI service (Python)  ---->  AI provider (Gemini, OpenAI or Anthropic)
                                                 port 8000
```

- The browser talks only to the website. The website's own `/api` routes pass requests to the Go API, so **only the website needs to be public**. Keep the API private if your host allows it. The AI service should never be public: when `AI_INTERNAL_TOKEN` is set (production requires it) it refuses any call that does not carry that token.
- Staff sign in through Supabase. The API checks every request against the `profiles` table.
- `SUPABASE_SERVICE_ROLE_KEY` is needed only when `STORAGE_BACKEND=supabase`. Give it to the API alone, never to the website or AI service.

## What you need before starting

1. A Supabase project (Postgres and Auth). Note its **direct** database connection string, which is the one that allows creating tables, and its URL, anon key and JWT settings.
2. A Resend account with your sending domain verified, if you want email (without it, emails are written to the API log and not sent).
3. At least one AI provider key (Gemini, OpenAI or Anthropic), if you want the assistant to use a language model. Without one the assistant still works from its built-in answers.
4. A domain name, and somewhere to run three containers (or Vercel for the website plus a container host for the API and AI service).

## 1. Prepare the database

Run from the repository root with the direct connection string:

```
DATABASE_URL='postgres://...' database/scripts/migrate.sh --status     # shows what is waiting
DATABASE_URL='postgres://...' database/scripts/migrate.sh              # applies it
```

The script applies the files in `database/migrations` in order and records each one in a table called `schema_migrations`, so running it again is safe. If this database was set up by hand before the script existed, tell it which migrations are already there: `migrate.sh --baseline 0007` marks everything up to 0007 as applied without running it. Check the database really has them first.

Migration `0009` also loads the starting content for services, industries, questions and the technology catalogue. Run it once; after that staff edit the content in the admin area, and running the file again never overwrites their edits.

Migrations only move forward. There are no "undo" files. To go back, restore a backup (see `docs/backup-recovery.md`), so **take a backup before every migration run**.

Then confirm no table in the public schema is open to the public. This should return no rows:

```sql
select tablename from pg_tables where schemaname = 'public' and not rowsecurity;
```

Then create the first owner account (see `docs/admin.md`).

## 2. Settings

Copy `.env.example` to `.env` and fill it in. Every setting is described there. For production these matter most:

| Setting | Why |
|---|---|
| `API_ENV=production`, `AI_ENV=production` | Turns on the stricter startup checks. Never leave `ADMIN_DEV_LOGIN` set: the API refuses to start with it outside development |
| `DATABASE_URL` | The API's database connection (API only) |
| `SUPABASE_JWKS_URL` or `SUPABASE_JWT_SECRET` (32+ characters), `SUPABASE_JWT_ISSUER` | Without one of them the admin API refuses every request and the API logs a warning saying so |
| `SUPABASE_URL`, `SUPABASE_ANON_KEY` | Staff sign-in on the website |
| `AI_INTERNAL_TOKEN` (16+ characters, the same value for the API and the AI service) | Required in production when the assistant is on. Make it long and random |
| `PUBLIC_SITE_URL` | The public address of the website, used in links inside emails (client portal invitations). Defaults to the first `API_ALLOWED_ORIGINS` entry |
| `RESEND_API_KEY`, `EMAIL_FROM`, `INQUIRY_NOTIFY_TO` | Email confirmations and the internal notification. `INQUIRY_NOTIFY_TO` is the fallback: an owner or admin can set up to 5 recipients under Settings, and a saved list replaces it |
| `API_ALLOWED_ORIGINS` | Your public website address, for example `https://www.example.com` |
| `API_TRUSTED_PROXY_HOPS` | The number of proxies in front of the **website** that each add the visitor's address (Cloudflare counts as one, a load balancer as another). The website passes that address on to the API unchanged, and the API uses the entry this many places from the right. **If it stays 0, the API ignores the address and sees only the website server, so every visitor shares one rate limit** (10 inquiries a minute for the whole world). Too high a number is also wrong, because it would pick an address a visitor can forge. Count exactly |
| `NEXT_PUBLIC_SITE_URL` and the other `NEXT_PUBLIC_*` | Your real address, name, contact details and social links. **They are fixed when the website is built** (see below) |
| `ASSISTANT_RETENTION_DAYS` | Leave empty to save no chats. See `docs/ai.md` and have the Privacy Policy reviewed before turning it on |
| `CSP_MODE` | `enforce` (default), `report-only` or `off`. Also fixed at build time. It does not affect downloaded files, which always get a strict policy |
| `STORAGE_BACKEND` | Leave empty to keep file attachments and the picture library off. See "File attachments and the picture library" below |

Providers: AI provider keys (`GEMINI_API_KEY` and so on) belong to the AI service only. In production the AI service also requires the provider addresses to use https.

### File attachments and the picture library (optional)

Two features share one private file store, and both are **off until you choose where files live** (`STORAGE_BACKEND`): optional attachments on the Start a Project form, and the **picture library** that staff use for article pictures, portfolio and product images, and logos. A file's record is in the database; the file itself is in private storage that only the API can reach.

| Setting | Meaning |
|---|---|
| `STORAGE_BACKEND` | `local` (a folder on the API's own disk) or `supabase` (a private Supabase Storage bucket). Empty = off. A typo is refused at startup. Attachments also need `DATABASE_URL` |
| `STORAGE_LOCAL_DIR` | For `local`: the folder. In Docker this is `/data/uploads`, a named volume, so files survive restarts |
| `STORAGE_BUCKET`, `SUPABASE_URL`, `SUPABASE_SERVICE_ROLE_KEY` | For `supabase`. The bucket (default name `primus-files`) holds both visitor attachments and library pictures. Create it yourself and **make it private** (never public): published pictures are served by the API, not by the bucket. The service role key is held by the API alone: the compose check refuses to pass it to any other service |
| `UPLOAD_MAX_MB` | Largest single file, 1 to 15, default **4**. **Vercel refuses request bodies above 4.5 MB**, so keep 4 when the website is on Vercel. Raise it only when the website runs elsewhere |
| `UPLOAD_MAX_FILES` | Files per inquiry, 1 to 10, default 3 |
| `UPLOAD_PENDING_HOURS` | How long an uploaded file waits to be sent with an inquiry before it is deleted, default 24 |
| `UPLOAD_MAX_PENDING` | Most waiting files across all visitors, default 200. A cap on what anyone can fill your storage with |
| `UPLOAD_RATE_LIMIT_PER_MIN` | Uploads per visitor per minute, default 6 (the same address rules as `API_TRUSTED_PROXY_HOPS` apply) |

Choosing a backend. `local` is simplest, but the folder must be on a **persistent disk that you back up** (see `docs/backup-recovery.md`); a container host with no persistent disk would lose every file at each deploy. `supabase` suits hosts with no persistent disk. The Supabase backend has been tested against a stand-in server only, so try it against a staging project first.

What the API does with a file. The **content** decides what it is, never its name or the type the browser claims (`services/api/internal/upload`): only PDF, PNG, JPEG, plain text, Word (.docx) and Excel (.xlsx) are accepted, and files with scripts, macros or embedded programs are refused. This is **not a virus scanner**. Files are stored under a random name, kept private, and downloaded only by signed-in staff (owner, admin, sales), always as a download that cannot run, with each download written to the lead's activity list. Owners and admins can erase a file; its record goes at once and the stored copy is removed straight away, or as soon as storage is reachable again. A background job runs when the API starts and every ten minutes to delete waiting files that expired and to finish any removal that failed. Look for `attachment purge` in the API log.

**The picture library.** Staff with the owner, admin or editor role add PNG or JPEG pictures at *Pictures* in the admin area (up to `UPLOAD_MAX_MB`; every picture needs a description of 3 to 200 characters). Before a picture is stored, hidden data is removed: text notes, timestamps, the place a photo was taken, the camera and editing-software data (a colour profile and transparency are kept, and a photo that relied on a rotation note is turned upright). The published address is `/media/{id}` on **your website's own domain**; the website passes it to the API, which looks the picture up before serving it, so nothing else in storage can ever be reached from the web. Pictures never change (to replace one, add a new one), so they are sent with a one-year cache and an `ETag`, at the edge as well as in browsers. A picture that an article, project, product, logo or author photo still shows cannot be erased: staff are told which page uses it. Downloaded files and pictures always carry a strict policy (`default-src 'none'; sandbox`) that `CSP_MODE` cannot switch off. Keep the website's CDN in front of `/media/*` (Cloudflare or Vercel's edge do this without setup).

Turn it all off again by emptying `STORAGE_BACKEND`. Existing records stay, but their files cannot be downloaded or erased and published pictures stop being served until storage is configured again. Existing records stay, but their files cannot be downloaded or erased until storage is configured again (staff get "File storage is not configured").

### Settings that are fixed at build time

Next.js writes the `NEXT_PUBLIC_*` values and `CSP_MODE` into the website when it is built. Changing them on a running container does nothing. A site built without `NEXT_PUBLIC_SITE_URL` publishes `http://localhost:3000` in its sitemap and canonical links (this was tested). To change one of these, rebuild the website image with the new value. The compose file and the web Dockerfile pass them as build arguments for exactly this reason.

## 3. Build and run

On one server with Docker, from the repository root:

```
docker compose --env-file .env -f infra/docker-compose.yml up --build -d
```

Each service receives only the settings it uses (the AI keys go to the AI service, the database address goes to the API). `python3 infra/check_compose.py` checks this against the code, and also fails if a setting the code reads is missing from the compose file.

Put a reverse proxy or your host's load balancer with HTTPS in front of port 3000. The site sends HSTS, so serve it over HTTPS only. Cloudflare in front for DNS, caching and protection fits this setup (the brief asks for it). Count it, and any load balancer, when you set `API_TRUSTED_PROXY_HOPS`.

Vercel for the website (as the brief intends): set the project root to `apps/web`, add the settings in the project's environment variables, and point `API_BASE_URL` at your API. The API and AI service still run as containers on a host of your choice.

## 4. Check it worked

- `GET /health` on the API returns ok. `GET /health` on the AI service returns ok and says whether a language model is configured (`fallback_only` means it is using built-in answers only).
- Open the website. View `/sitemap.xml` and a page's source: the addresses must be your real domain, not localhost.
- `curl -I https://your-domain/` shows a `Content-Security-Policy` header.
- Send a test inquiry: you get a reference number, the confirmation email arrives, and the lead appears in the admin area.
- Sign in as the owner. Open the assistant and ask a question.
- Look at the API log for warnings. "emails are logged, not sent" or "admin API will refuse all requests" mean a setting is missing.

## 5. Updating

1. Take a backup (`database/scripts/backup.sh`).
2. Run the migrations (`migrate.sh`) before starting code that needs them.
3. Rebuild and restart. Rebuild the website image if any `NEXT_PUBLIC_*` or `CSP_MODE` value changed.
4. Run the checks in section 4 again.

If the Content Security Policy ever blocks something it should not, set `CSP_MODE=report-only` and rebuild the website: the browser then only reports problems in its console and blocks nothing. Fix the cause in `apps/web/csp.mjs`, then go back to `enforce`.

## What has and has not been verified

Verified in the development sandbox: the migration script on PostgreSQL 16, the backup and restore scripts on PostgreSQL 16, the compose file's contents against the code, the production build of the website, and the whole platform running together under a real browser (`docs/testing.md`). File attachments were verified end to end with the local backend over the real stack (website, API, PostgreSQL and disk) by `e2e/scripts/attachments-chain.py`, including the start-up purge.

**Not verified:** building the Docker images (Docker was not available), a deployment on Vercel or any container host, a real Supabase project (sign-in, connection strings, hosted restore behaviour), real email delivery through Resend, the Supabase Storage backend against a real project, the Docker volume for local file storage, and real calls to Gemini, OpenAI or Anthropic. Do a first deployment to a staging environment and work through section 4 before pointing the real domain at it.

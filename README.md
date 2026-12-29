# PriMus Solutions Platform

Monorepo for the PriMus Solutions website and digital ecosystem.

| Path | What it is |
|---|---|
| `apps/web` | Next.js (App Router, TypeScript strict, Tailwind) public site |
| `services/api` | Go + Chi REST API under `/api/v1` |
| `services/ai` | Python FastAPI service for AI orchestration (optional) |
| `database/migrations` | Versioned Postgres/Supabase SQL with RLS |
| `docs` | Architecture, phases, API and deployment notes |
| `infra` | Docker Compose and deployment config |

## Status

Phase 1 is complete (public site, lead generation, content, admin, including staff-managed services, industries, questions and technology, optional file attachments on the inquiry form, and a picture library for staff) and Phase 2 is built (an AI assistant running on Gemini, OpenAI or Anthropic that can point to published articles and, if switched on, save chats for staff review; chat-to-brief; lead intelligence; consultation booking; team management). Round 8b added a home page capabilities strip and an optional Careers page (off until `NEXT_PUBLIC_CAREERS_ENABLED=true`). Round 8c added consent-first analytics (off until `NEXT_PUBLIC_ANALYTICS_PROVIDER` is set). Round 8d added light and dark themes, Services and Industries menus, and work and insights previews on the home page. Round 8e added staff-managed company details and notification recipients (Settings in the admin area). Round 8f added staff-managed budget ranges and timelines, completing the Phase 1 feature list. Round 9a started Phase 3 with the client portal foundation: a project-manager role, organizations, invitations, projects, milestones, updates and approvals, with strict tenant isolation Round 9b added the portal screens for clients and for staff (see `docs/portal.md`). Remaining in Phase 3: documents, discussions and change requests, and the Technology Academy. Phases 3 and 4 are not started. See `docs/phases.md` for exact status, `docs/testing.md` for how to run every kind of test (including real-browser tests), `docs/api.md` and `docs/openapi.yaml` for the API, `docs/deployment.md`, `docs/backup-recovery.md` and `docs/troubleshooting.md` for running it for real, `docs/admin.md` for staff setup, `docs/ai.md` for the assistant `docs/lead-intelligence.md` for scoring and reports, and `docs/consultations.md` for booking.

## Run everything locally

`./start.sh` (needs Docker; on Windows run `docker compose -f infra/docker-compose.local.yml up --build`). Site: http://localhost:3000. Staff sign-in: http://localhost:3000/admin/login as `owner@local.test`. Local use only.

## Quick start without a database

```bash
cp .env.example .env
docker compose --env-file .env -f infra/docker-compose.yml up --build
# web:  http://localhost:3000
# api:  http://localhost:8080/api/v1/health
# The AI service is not published to your machine (only the other services can reach it).
```

`--env-file .env` is required: the compose file fills each service's settings from it. See `docs/deployment.md`.

Without Supabase or email credentials the API runs in development mode. Without an LLM key the AI service answers from approved content only. See `docs/ai.md` to choose Gemini (default), OpenAI or Anthropic.

Run each part on its own:

```bash
cd apps/web && npm install && npm run dev
cd services/api && go run ./cmd/api
cd services/ai && pip install -r requirements.txt && uvicorn app.main:app --reload
```

## Tests

```bash
cd apps/web && npm test
cd services/api && go test ./...
cd services/ai && pytest
```

## Database

```bash
# Local Postgres only: create the Supabase stand-in first
psql "$DATABASE_URL" -f database/tests/supabase_stub.sql
for f in database/migrations/*.sql; do psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -f "$f"; done
psql "$DATABASE_URL" -f database/tests/rls_check.sql
```

On a real Supabase project, skip the stub and run the migration through the Supabase CLI or SQL editor. Use the server-side connection string for the Go API's `DATABASE_URL`, never in the browser.

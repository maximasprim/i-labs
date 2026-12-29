# Testing

Four layers, from fast to realistic. Each one catches things the others cannot.

| Layer | Where | Run with | Needs |
|---|---|---|---|
| Go API | `services/api` | `cd services/api && go test ./...` | Go. Set `TEST_DATABASE_URL` to also run the database tests (otherwise they are skipped) |
| AI service | `services/ai` | `cd services/ai && python -m pytest` | Python and `requirements.txt` |
| Website units | `apps/web` | `cd apps/web && npx vitest run` and `npx tsc --noEmit` | Node |
| Browser end to end | `e2e` | `e2e/scripts/run-local.sh` | everything above, plus Postgres and a browser |

Database rules are checked by `database/tests/rls_check.sql` (run after the migrations; it fails if the public can read private tables).

The upload building blocks have their own tests: `cd services/api && go test ./internal/storage ./internal/upload` (they need no database). The attachment feature itself (`internal/attachment`, the inquiry and admin parts) needs a database: set `TEST_DATABASE_URL` as for the other database tests. `database/tests/rls_check.sql` also proves that the public sees no attachment and that sales can read but not delete them. The picture library has database tests too (`internal/media`, `internal/admin`, and the image cleaning in `internal/upload`, which also runs a few thousand damaged files through it to prove it never crashes). To check the whole chain on a running stack without a browser, start it with `e2e/scripts/start-stack.sh` and run `python3 e2e/scripts/attachments-chain.py` (upload through the website, send an inquiry, sign in as staff, download, erase, and the headers and files that result). The file inspector is tested against deliberately hostile files: disguised programs, scripted PDFs, macro Office files, zip bombs, files that lie about their size, bad checksums and dangerous names.

Two more checks need no browser:

- `bash database/tests/migrate_test.sh` and `bash database/tests/backup_test.sh` test the migration, backup and restore-drill scripts against a throwaway local Postgres (a superuser connection; they create and delete their own databases). Each safeguard in those scripts was broken on purpose to confirm the tests notice.
- `python3 infra/check_compose.py` checks `infra/docker-compose.yml` against the code: every setting the code reads is passed, no service receives a secret it does not use, nothing gets the whole `.env`, and the AI service is not published to the host. Docker itself is not needed.

- `e2e/scripts/run-contract.sh` runs the API contract test: it checks `docs/openapi.yaml` against the running API, operation by operation, including who is allowed to do what. See `docs/api.md`. It needs `pip install pyyaml jsonschema openapi-spec-validator`.

The CI workflow runs the Go, AI, website, compose, database-script and API contract checks. The compose, database-script and contract jobs were added after the others and have not yet run on GitHub. The browser tests are not part of CI yet.

## Browser tests (`e2e`)

These drive a real Chromium against the real stack: a throwaway Postgres database, the Go API, the AI service (with no LLM key, so it answers from its built-in fallback) and the production build of the website. Nothing is mocked on our side.

What they cover:

- **Public site:** home page and main call to action; every internal link found on the main pages; the solutions explorer; all 12 service and 12 industry pages; Insights (published articles show, drafts never do); the 404 page; sitemap and robots; titles, descriptions, canonical addresses and structured data; basic security headers.
- **Forms:** validation errors, `aria-invalid` and focus on the first error; a valid inquiry gets a reference and really appears in the lead system; the hidden anti-spam field (browser path and direct-to-API path); keyboard-only completion.
- **Assistant:** opens, says it is AI, answers, Escape closes it and returns focus; pricing questions go to a human; related published articles are suggested and drafts never are; saved chats keep no contact details and staff see them as plain text; the notice about saving.
- **Admin:** signed-out and forged sessions are refused; sales, editor and owner see only what their role allows; the proxy refuses a state-changing call without the anti-forgery header; erasing a conversation.
- **Accessibility:** automated WCAG 2.2 AA checks (axe) on 19 pages, on the open chat window and on the form showing errors, in both desktop and phone sizes. Serious and critical findings fail the run, lesser ones are listed in the output. Reduced-motion is also checked.
- **Staff-managed content:** every service page has its problem, solution, deliverables, process, technology and questions; an editor changes a service and the public pages follow at once; a new service stays hidden as a draft, is refused until complete, then published, listed, in the sitemap and archived again; questions, technologies and industry links; sales staff cannot reach the editors; the new admin screens pass the accessibility and Content Security Policy checks.
- **Phones:** no sideways scrolling, the menu works with touch and keyboard, buttons and fields are at least 24 by 24 pixels, the chat window fits the screen.

Automated accessibility checks find roughly a third of real problems. They do not replace a human review with a screen reader and keyboard, which is still to be done.

### Running them

1. One time: `cd apps/web && npm ci`, `cd services/ai && pip install -r requirements.txt`, and `cd e2e && npm ci && npx playwright install chromium`.
2. Have Postgres running locally. The scripts use `PGUSER` (default `postgres`), `PGPASSWORD` (default `pw`) and `PGHOST` (default `localhost`), and create a database called `primus_e2e`. **They drop and recreate that database every run, so never point them at one you care about.**
3. `e2e/scripts/run-local.sh` starts everything, runs the tests and stops everything. Add Playwright arguments after it, for example `e2e/scripts/run-local.sh --project=desktop tests/forms.spec.ts`. Set `SKIP_BUILD=1` to reuse the last build of the website. **Only do that if the previous run did not edit content:** the website regenerates pages as staff change content, so a reused build still holds the last run's test data and the first tests will see it. After any run that edits content (the staff-managed content tests do), rebuild.
4. The script refuses to start if port 3000, 8080 or 8000 is already in use, because testing a stale server proves nothing. Logs are in `/tmp/primus-e2e`.
5. A report with screenshots and traces of any failure is written to `e2e/playwright-report` (`npx playwright show-report`).

Where Playwright cannot download its own browser, set `E2E_CHROMIUM_PATH` to a Chromium binary (and optionally `E2E_CHROMIUM_ARGS` as a JSON list).

Staff sign-in in these tests uses the API's development login against the stand-in `auth` schema in `database/tests/supabase_stub.sql`. It never touches a real Supabase project, and it only works when `API_ENV=development`.

### Content Security Policy

The site sends a Content Security Policy (`apps/web/csp.mjs`). The browser tests check that the header is on public, admin and error pages, that the browser really blocks a script from another website, and that no page, the open chat window or any admin page breaks the policy. The policy allows the site's own inline scripts because Next.js needs them for static pages; a stricter per-request version would turn off static generation. It can be switched to report-only or off with `CSP_MODE` (see `docs/deployment.md`).

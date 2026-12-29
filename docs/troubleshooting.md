# Troubleshooting

Find the symptom, check the cause, apply the fix. Where a message is quoted, it is the exact text the software logs.

## The website

**Links, the sitemap or social previews show `localhost`.**
The website was built without `NEXT_PUBLIC_SITE_URL`. These values are fixed when the site is built. Set it and rebuild the website image (`docker compose --env-file .env -f infra/docker-compose.yml build --no-cache web`). Changing it on a running container does nothing.

**Insights, Our Work or the Innovation Lab are empty, or the Privacy Policy uses the general wording about chats.**
The website could not reach the API. Check `API_BASE_URL` (in Docker it is `http://api:8080`) and that the API is running. Pages that read from the API refresh on their own about a minute after the API is reachable again.

**A page looks broken, or something is missing, after a deployment. The browser console says "Refused to ..." or mentions Content Security Policy.**
The Content Security Policy blocked something. Set `CSP_MODE=report-only`, rebuild the website, and open the page: the console now lists what would be blocked without blocking it. Allow it in `apps/web/csp.mjs`, rebuild, and go back to `CSP_MODE=enforce`. All pages and the admin area are tested to produce no violations, so a new one usually comes from something added since (an analytics script, an embedded video, an outside font).

**I changed a service, industry, question or technology and the website still shows the old text.**
Saving through the admin screens refreshes the public site at once. If you changed the database directly, the website refreshes within about a minute. If it never changes, check that the website can reach the API (`API_BASE_URL`): when it cannot, it shows the built-in defaults, not your edits.

**Services I archived came back.**
The website shows the built-in defaults when the API answers with an empty list. If every service is archived (or the content migration `0009` has not been run), the list is empty and the defaults appear. Keep at least one service published, or run `migrate.sh`.

**The home page "What do you need?" section says to browse all services.**
The services it usually suggests are archived or renamed. The services page and the other sections are unaffected.

**Every visitor gets "too many requests" after a few submissions.**
Rate limits are per visitor address. If `API_TRUSTED_PROXY_HOPS` is 0 behind a proxy, the whole world shares one address. Set it to the number of proxies in front of the website (see `docs/deployment.md`).

## Staff sign-in and the admin area

**Everything in the admin area says it is unavailable, and the API logged "no SUPABASE_JWT_SECRET or SUPABASE_JWKS_URL: admin API will refuse all requests".**
Set `SUPABASE_JWKS_URL` (or `SUPABASE_JWT_SECRET`, 32+ characters) and `SUPABASE_JWT_ISSUER` on the API and restart it.

**Someone can sign in but sees "no access".**
A valid login with no active row in `profiles` can do nothing, by design. Add or reactivate the person in the team page, or see `docs/admin.md` for creating the first owner.

**A staff member can open leads but not the team page, or not erase a conversation.**
Roles decide this. See the table in `docs/admin.md`.

**The API refuses to start.** The message says why. The ones you can meet: "ADMIN_DEV_LOGIN=true is only allowed when API_ENV=development" (remove `ADMIN_DEV_LOGIN`), "AI_INTERNAL_TOKEN (16+ characters) is required when AI_SERVICE_URL is set in production", "SUPABASE_JWT_SECRET must be at least 32 characters".

## Email

**No emails arrive, and the API logged "RESEND_API_KEY or EMAIL_FROM not set: emails are logged, not sent".**
Set `RESEND_API_KEY` and `EMAIL_FROM` (an address on a domain you have verified in Resend) and restart the API. Set `INQUIRY_NOTIFY_TO` (or, as an owner or admin, add recipients under Settings in the admin area) for the internal notification.

## The assistant

**It only gives short, built-in answers.**
Check `GET /health` on the AI service. `fallback_only` means no language model is available: no provider key is set, or the provider is unreachable. Set a key (`GEMINI_API_KEY`, `OPENAI_API_KEY` or `ANTHROPIC_API_KEY`) on the **AI service**. This is by design and the assistant never invents answers while in this mode.

**It says it is unavailable.**
The API cannot reach the AI service. Check `AI_SERVICE_URL`, that the AI service is running, and that `AI_INTERNAL_TOKEN` is the same value on both.

**The AI service refuses to start in production.**
"AI_INTERNAL_TOKEN (at least 16 characters) is required when AI_ENV=production", or a provider address that does not use https.

**Saved conversations do not appear in the admin area.**
Check that `ASSISTANT_RETENTION_DAYS` is a number from 1 to 365 on the **API** (empty, 0 or anything else means nothing is saved), that migration `0008` has been applied (`migrate.sh --status`), and that the conversation has not already passed its deletion date. The API logs "saving assistant conversations" at startup when it is on.

## Database and migrations

**`migrate.sh` fails with a permission error.**
Use the direct connection string with the database owner role (on Supabase, the `postgres` role), not a pooled connection or the anon key.

**`migrate.sh` says migrations are pending that are already in the database.**
The database was set up by hand. Check it truly has them, then `migrate.sh --baseline NNNN` for the last one that is there.

**A migration failed half way.**
Each file runs in its own transaction, so a failed one leaves nothing half done and is not recorded. Read the error, fix the cause, run the script again. If in doubt, restore the backup you took before starting.

## Running the platform on your own machine

**`e2e/scripts/start-stack.sh` says a port is already in use.**
Something else is listening on 3000, 8080 or 8000, often an old server you started earlier. Stop it. The script refuses to continue because tests against an old server prove nothing.

**Playwright cannot find or download a browser.**
Run `npx playwright install chromium` in `e2e`, or set `E2E_CHROMIUM_PATH` to a Chromium you already have.

**Tests that use the database are skipped.**
Set `TEST_DATABASE_URL` to a scratch database with the migrations applied (never a real one). `docs/testing.md` explains each test layer.

**The end-to-end script cannot connect to Postgres.**
It needs a local server and uses `PGUSER` (default `postgres`), `PGPASSWORD` (default `pw`) and `PGHOST` (default `localhost`). It drops and recreates the database `primus_e2e` every time.

## Still stuck

Collect the log lines around the problem (the API logs one JSON line per event and never includes visitor message text), the output of `GET /health` on the API and the AI service, and what you changed last. With those, the cause is almost always one of the above.

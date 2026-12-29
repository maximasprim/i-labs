# Delivery phases

## Phase 1: Public website and lead generation
| Item | Status |
|---|---|
| Information architecture, design tokens, wordmark | done |
| Core database schema and RLS (`0001_core.sql`) | done, applied and RLS-tested on local Postgres 16 with an auth stand-in |
| Responsive homepage with interactive capability map hero | done |
| 12 service pages (static, SEO metadata, sitemap, robots) | done |
| Solutions explorer (interactive) | done |
| Industries, process, technology sections | done |
| Project inquiry: Zod + Go validation, honeypot, rate limit, reference number | done |
| 1a: Postgres storage with consent record, Resend email (confirmation + internal), dev fallbacks | done |
| 1b: About, Contact, 12 industry pages, Privacy, Terms, Cookie pages (legal pages are clearly marked drafts for lawyer review) | done |
| Careers page: `/careers`, switched on by `NEXT_PUBLIC_CAREERS_ENABLED=true`; roles come only from the `NEXT_PUBLIC_CAREERS_ROLES` setting (round 8b) | done |
| Book a Consultation | Phase 2 (consultation workflow) |
| 1c: Smart Project Builder: 6-step wizard, preliminary requirements brief, submit or request consultation, saved to `project_briefs` and linked to a lead (`0002_project_briefs.sql`) | done |
| 1d: Portfolio (`/work`), Innovation Lab, Insights: DB-backed read API, filters, search, pagination, scheduled publishing, safe markdown, JSON-LD, empty and outage states, instant revalidation endpoint (`0003_content_publishing.sql`) | done |
| 1e: Admin: staff sign-in, role-based access, dashboard, lead management (filters, assign, status, notes, follow-ups, audited CSV export), content editing for articles, projects and products with instant publishing (`0004_admin.sql`, `docs/admin.md`) | done |
| 1g: Picture library: staff add PNG and JPEG pictures with descriptions, metadata removed, served from the site's own address, pickers in the article, project and product editors, erase refused while a page uses a picture (`0011_media_library.sql`, see "The picture library" below) | done |
| 1f: Inquiry attachments: optional files on the Start a Project form, stored privately, staff download and erase, audited (`0010_inquiry_attachments.sql`, see "File attachments" below) | done |

**Phase 1 is complete.**

## Phase 2: AI and business operations
| Item | Status |
|---|---|
| FastAPI service: approved knowledge, recommendations, pricing escalation, disclosure | done |
| 2a: LLM providers (Gemini default, OpenAI, Anthropic), failover, guardrails | done |
| 2b: Chat widget, Go proxy, per-visitor rate limit, live provider switch in Admin > Assistant | done |
| 2c: Chat to project brief | done |
| 2d: Lead intelligence (scoring, overrides, reports, AI drafts without personal data) | done |
| 2e: Consultation booking | done |
| 2f: Team management | done |
| 2g: Retrieval over published articles (Postgres full-text search, `0007_article_search.sql`) | done |
| 2h: Saved conversations with retention (off by default; `0008_assistant_conversations.sql`, `/admin/conversations`) | done |
| Semantic (pgvector) search | not needed yet; full-text search covers the current content |

## Hardening pass (in progress)

Real-browser testing is in place (see `docs/testing.md`): 48 desktop and 37 phone tests against the real stack, including automated accessibility checks on 19 pages. Running them found problems that unit tests could not, all now fixed:

- There was no `/services` overview page (the brief requires one). Added, with its own title, description and canonical address, in the sitemap and linked from the home page and service pages.
- The home page and the Start a Project page had no canonical address, and `/contact` had a very short description.
- After sending a chat message the keyboard focus was lost, so Escape could not close the chat. Focus now returns to the message box, and Escape works from the bare page without closing it when the person is typing elsewhere.
- The hero graphic put focusable nodes inside an element marked as a plain image (accessibility rule violation).
- Not-yet-reached steps in the Project Builder had too little text contrast.
- If a browser ever auto-filled the hidden anti-spam field, the form did nothing and said nothing. It now says something went wrong.
- Two inline links added during this pass were first flagged for relying on colour alone, then underlined.

- No Content Security Policy was sent (the brief requires one). Added, enforced by default, with a `CSP_MODE` setting to switch it to report-only or off. The browser tests show it blocks outside scripts and that none of the site's own pages break it.
- There was no migration runner (nothing recorded which migrations had run) and no backup tooling. Added `database/scripts/migrate.sh`, `backup.sh` and `verify-restore.sh`, all tested on a real PostgreSQL 16 with each safeguard broken on purpose.
- The compose file gave every service the whole `.env`, including database and AI keys the service never uses. Each service now gets only what it reads, enforced by `infra/check_compose.py`. The AI service is no longer published to the host.
- The web Dockerfile ignored the `NEXT_PUBLIC_*` settings, which Next.js fixes at build time, so a Docker deployment would publish `localhost` links and sitemap addresses (tested). They are now build arguments.
- Added the missing guides: `docs/deployment.md`, `docs/backup-recovery.md`, `docs/troubleshooting.md`.
- Added OpenAPI documentation (`docs/openapi.yaml`, OpenAPI 3.1, 56 operations) and `docs/api.md`. A contract test (`e2e/scripts/run-contract.sh`) keeps it honest: it compares the routes the API really serves with the spec, calls every operation with real data and checks every response against the schemas, and checks every admin operation against its documented roles for every kind of caller (about 300 checks, all agree with the documented permissions). The first run reported 42 mismatches, where the spec (written from reading the code) was wrong (for example save endpoints return only the new id, the dashboard shows different things to different roles, booking while closed is a 503); all were corrected in the spec, and the API itself needed no change. Run against ten deliberately wrong copies of the spec it caught all ten. The API gained an `-routes` option that prints its route list.

Still to do from the hardening pass (updated in round 8f; company information, themes, the Next.js upgrade, vulnerability scanning in CI and browser tests in CI are all done): a dry run against a real Supabase project and a real Resend account, building and running the Docker images (Docker was not available in the authoring sandbox), a first real run of the CI workflow on GitHub, and a human accessibility review with a screen reader (automated axe checks pass in both themes, but they do not replace one).

## Staff-managed content (services, industries, questions, technology)

Your brief requires administrators to manage service descriptions, categories, featured services, publication status, industries, FAQs and the technology catalogue, and says each service page must explain the problem, the solution, the deliverables, the process, the technologies, the questions and a call to action. Both are now built.

- **Richer service pages.** Each of the 12 services has a problem, a solution, a category and three questions (plus six general questions on the contact page), written with no prices, timelines, certifications, past clients or results. Pages show the seven-step process and carry FAQ and breadcrumb structured data that matches what is on the page.
- **Staff editors** for services, industries, questions and technology in the admin area (owner, admin and editor), with publish rules (a service needs its problem, solution and a deliverable to go live), archive instead of delete, an audit entry for every change, and a rename that carries through to the industries that link to the service.
- **Database.** The original schema already had empty, unused tables for this, so migration `0009` extends them (rather than duplicating) and loads the starting content. It also fixed two gaps: a question belonging to a draft service was publicly visible, and technologies and categories had no staff write policy.
- **API.** 6 public and 16 admin operations; the OpenAPI spec now covers 78 operations and the contract test calls all of them (432 permission checks).
- **Fallback.** If the API is down, or answers with an empty list, the website shows the built-in defaults, so it never goes blank.
- **Assistant.** It never recommends a service that is not published right now. Its approved knowledge stays separate on purpose (see `docs/ai.md`).

Problems found along the way, all fixed: the home page explorer crashed if staff archived the services it suggests; the admin save route did not refresh the public site for the new content types (edits would have taken up to a minute to appear); the sitemap was built once and never updated; low-contrast text in the admin forms; the assistant's knowledge sync could not read the new service data (it now reads it as data, with tests); and my own migration first tried to create tables that already existed.

Verified (this round, final code): Go 15 packages (with a real PostgreSQL, and the race detector on the concurrent code), AI service 236, website 545, 82 desktop and 38 phone browser tests (120, including the whole edit, publish, archive flow, the file attachment and picture library journeys and accessibility checks on the new screens, all run in a real Chromium), the contract test (87 of 87 operations, 178 operation and status pairs), the row level security check (now covering attachments and pictures, staff roles included), the migration, backup and compose checks, and the 28-step attachment chain over the real stack (`e2e/scripts/attachments-chain.py`). Most safeguards were broken on purpose to confirm a test notices; where one was not caught, a test was added or a flaw fixed.

## File attachments and the picture library (both built)

Your brief asks for optional attachments on the inquiry form, secure upload handling, private storage, and an admin media library. **Both are now built and switched on by one setting** (`STORAGE_BACKEND`, see `docs/deployment.md`); without it the form has no file picker and the library is off.

How an attachment travels. The visitor's browser uploads each file as soon as it is chosen (`POST /api/v1/uploads`). The API checks the file by its content, stores it privately under a random name and records it as *waiting*. When the form is sent, the inquiry and its files are saved in one transaction: either the inquiry is saved with every file, or it is not saved and the visitor is told which attachment to redo. Files nobody sends are deleted after `UPLOAD_PENDING_HOURS`. Staff with a lead role download a file from the lead (always as a download that cannot run, and recorded in the lead's activity); owners and admins can erase one.

What was built:

- `services/api/internal/storage`, `internal/upload`: where files live and whether a file is acceptable (earlier rounds). **The content decides what a file is, never its name or the type the browser claims.** Accepted: PDF, PNG, JPEG, plain text, Word (.docx) and Excel (.xlsx); scripts, macros, embedded programs, disguised files and zip bombs are refused. Names are cleaned. This is not a virus scanner. The Supabase store was written from the documented REST API and tested against a stand-in server only.
- `services/api/internal/attachment` (new): the public upload and settings endpoints, the all-or-nothing claim, the purge, and opening a file for download. Every way a record can disappear (erase, expiry, an inquiry being deleted) queues the stored file for removal in the database, and the API retries until the file is gone. The record is written before the file, so a crash can never leave a file the database does not know about.
- Limits: 4 MB per file by default (Vercel refuses bodies above 4.5 MB), 3 files per inquiry, 6 uploads a minute per visitor, and a cap on how many files may wait at once, so nobody can fill the storage.
- Database: `0010_inquiry_attachments.sql` (two tables, row level security with no public access, a trigger that queues file removal and runs with its owner's rights so it also works when an admin deletes through a client API; found and fixed while testing).
- Website: the file picker (labelled, announced to screen readers, one file at a time, client-side checks before sending, waits for uploads before the form can be sent), the team email mentions how many files came (never names or links), the lead page lists files with download and erase, the Privacy Policy gains a paragraph only when attachments are on.
- Website security fix found in end-to-end testing: the site-wide Content Security Policy was replacing the strict policy on downloads. Downloads now have their own rule (`default-src 'none'; sandbox`) that `CSP_MODE` cannot turn off.
- OpenAPI: 82 operations; the contract test calls all of them, including real multipart uploads.

### The picture library (round 7)

What staff get: *Pictures* in the admin area (owner, admin and editor). They add a PNG or JPEG with a description (required, 3 to 200 characters), change a description later, copy what to paste into a page, and erase a picture that nothing shows. The editors have an *Add from the picture library* button on a project's and a product's Images, a product's Logo, and an article's text (the picture goes where the cursor is, as its own paragraph).

How it works:

- `services/api/internal/upload/strip.go`: before a picture is stored, hidden data is removed. For JPEG: EXIF (including where the photo was taken, the camera and the time), XMP, IPTC, comments and other application data; the colour profile and Adobe colour segment are kept. A photo that relied on an EXIF rotation note is turned upright, because the note is gone. For PNG: text, compressed text, timestamps and EXIF chunks and anything after the end of the picture; colour, gamma, transparency and animation chunks are kept. Damaged files (wrong checksums, cut off, lying lengths) are refused, not guessed at. The stripper is run against thousands of randomly damaged files to prove it never crashes or loops.
- `services/api/internal/media` (new): creating a picture (inspect, clean, inspect again, measure, record, store; the record is written first so a crash cannot leave an unknown file, and a failed store leaves no record), the listing and search (`%` and `_` are searched for literally), finding every place a picture is used (article text, project and product image lists, covers, logos, author photos) and serving it publicly. Only rows in the `media` table can be reached from the web, never anything else in storage (tested with a visitor attachment whose id is known). A picture is sent with an `ETag` and a one-year cache; a matching `If-None-Match` is answered `304` without reading storage.
- Admin API (`/admin/media`): list, add, change description, erase. Erase is refused with `409` naming the page while a picture is in use. Everything is audited without names or descriptions.
- Image fields now accept `/media/{id}` as well as `https://` links (API validation and the OpenAPI document).
- Database: `0011_media_library.sql` (the unused `media` table gets the columns and rules it needs; the rules apply to every new row, and a picture's stored file is queued for removal when its row goes, like attachments).
- Website: a favicon (the header's logo mark; the site had none, so every page made browsers request a missing `/favicon.ico`, found by the browser tests); `/media/{id}` is served on the site's own domain and cached at the edge; the admin screen and the picker (a native modal dialog, so focus stays inside it and Escape closes it); the Markdown renderer already showed `/media/...` pictures.
- A security detail found while writing this: a description such as `a](https://evil.example)` cannot escape the Markdown the library produces, because the characters that would end it early are escaped (tested end to end through the real renderer).

Still open for files: a virus-scanning hook if you want one, and a real-project trial of the Supabase backend. Pictures from elsewhere on the internet keep working as full `https://` links.

Browser tests: `e2e/tests/attachments.spec.ts` (the picker on the form and staff handling of files) and `e2e/tests/media.spec.ts` (the library and the editors' picker). Both ran in a real Chromium in the sandbox where this was built. The same journeys were also run over HTTP through the real website, API, database and disk by `e2e/scripts/attachments-chain.py`, which is what found the CSP problem above.

## Round 8a: dependency security and CI

The first piece of the remaining Phase 1 work, done on its own because it is the most valuable and the least visible. **The rest of round 8 (company details and a Careers page, light and dark themes) was built once and then lost when the development sandbox was reset before it was packaged; it is being rebuilt as 8b, 8c and 8d (8b and 8c are done; 8d is the themes), each delivered as its own zip.**

What changed: Next.js 15.5.29 and React 19, zod 4, postcss, the AI service's FastAPI stack, the JWT library, the Go release in Docker and CI, and Playwright. `npm audit --omit=dev` reports 0 vulnerabilities and `pip-audit` reports none. New CI jobs run the browser tests, the vulnerability checks and a container scan, and Dependabot proposes updates weekly. Details, and what is accepted and why, are in `docs/security.md`.

One real problem this surfaced and fixed: zod 4 tests whether the browser allows `new Function`, and the site's strict policy forbids it, so every page with a form would log a policy violation. zod's optimisation is switched off project-wide, with a test that proves it.

Verified on the final code: the website's 547 unit tests and a production build, 15 Go packages against a real PostgreSQL, the AI service's 236 tests, the contract test (87 of 87 operations), the compose check, the row level security check, 120 browser tests in a real Chromium (82 desktop and 38 phone), and the 28-step attachment chain over the real stack.

Not run here: the three new CI jobs on GitHub, `govulncheck` and Trivy (their vulnerability databases are not reachable from the sandbox), and the Docker builds.

## Round 8b: capabilities strip and Careers

- **Capabilities strip** on the home page: the six areas of expertise from the brief (software engineering, AI, cloud and infrastructure, cybersecurity, digital transformation, training). Each links to its service page only while that service is published, otherwise to the services list. It shows credentials only if `site.trustElements` is filled in; it is empty, so none appear and nothing is invented.
- **Careers page.** Off by default: while off, `/careers` is a real 404, and the footer link and sitemap entry are absent. When on, it lists roles from `NEXT_PUBLIC_CAREERS_ROLES` (a JSON list; malformed entries are ignored, apply links must be https, lengths and count are capped). A role without an apply link uses `NEXT_PUBLIC_CAREERS_EMAIL`, or the contact email. With no roles it says so. Like the other `NEXT_PUBLIC_*` settings these are read when the site is BUILT (Dockerfile build args and compose are updated, and `infra/check_compose.py` passes).
- **Not changed on purpose: budget ranges and timelines.** They are a contract shared by the website, the Go validation and scoring, and the AI service, with tests that fail if they drift. Making them staff-configurable needs a coordinated change in all three (and the database) and belongs with the staff-managed company settings below.
- Verified: `tsc`, 561 website tests (14 new), production build with Careers off (404, no link) and on (200, footer link, sitemap entry, CSP header, a `javascript:` apply link dropped). Two protections (https-only links, page hidden when off) were broken on purpose and caught. Not run this round: the Go, browser and database suites (Go is not installed in this sandbox).
- Phase 1 feature list: complete (see round 8f). Still open from the admin section of the brief, planned for Phase 2: editing home page sections and calls to action in the admin area, and a Careers roles editor.

## Round 8c: analytics with cookie consent

Spec section 15 (privacy-conscious analytics, events, consent). **Off by default**: with nothing configured the site sends the same security policy as before, loads no analytics code and shows no banner.

- **Switching it on** (read when the site is BUILT): `NEXT_PUBLIC_ANALYTICS_PROVIDER=plausible`, `NEXT_PUBLIC_ANALYTICS_DOMAIN=<your hostname>`, and optionally `NEXT_PUBLIC_ANALYTICS_SRC` for a self-hosted Plausible-compatible service. A bad value (unknown provider, odd domain, a script address that is not plain https or that carries credentials) turns analytics OFF rather than on. Dockerfile build args, compose and `.env.example` are updated; `infra/check_compose.py` passes.
- **Content Security Policy**: widened by exactly one origin (the analytics service), in `script-src` and `connect-src` only, and only when analytics is on. Tests check that no other directive changes.
- **Consent**: a banner asks on the first visit, with Decline as prominent as Accept. The script is added to the page only after Accept, so it is not in the server HTML. The choice is kept in the browser's localStorage (not a cookie, not sent to us). Declining later switches the script off through its own ignore flag. "Cookie preferences" in the footer reopens the choice (shown only when analytics is on). A browser Global Privacy Control or Do Not Track signal counts as a refusal: no banner, no script, even if the visitor said yes before.
- **Events** (spec list): CTA clicks (`data-track` on the nav, hero and final-CTA buttons), service page views, article views, project form start and completion, consultation requests, assistant opened. **Allowlisted**: only those event names, and only `location` and `slug` properties, short slug-like values with no "@". Form contents, names, emails and reference numbers cannot be sent; a test types real-looking values into the form and checks none appear in any event.
- **Policies**: the Cookie Policy and Privacy Policy now describe whichever configuration is built (no analytics, or analytics with consent, what it records and the provider hostname). They remain drafts for legal review, and say the provider's own policy must be checked.
- **Verified**: `tsc`, 589 website tests (28 new this round), production builds with analytics off (CSP unchanged, no analytics reference in HTML, no footer button) and on (CSP gains only the one origin, script absent from server HTML until consent, footer button and policy text present). Three protections were broken on purpose (script loading before consent, an email passing the property filter, the origin leaking into `default-src`) and the tests caught each. **Not run**: a real browser (Playwright), a real Plausible account, and the Go and database suites.
- **Known limits**: this was only checked in a simulated browser, so the banner's look and its position relative to the assistant launcher on real phones needs a human look. The legal basis for analytics varies by country, so counsel should confirm that consent-first is the right setting for the markets you target. Consent is per browser, not per person, and there is no server-side record of consent (deliberately, to keep it private).

## Round 8d: themes, menus and home page previews

- **Light and dark themes.** The colour palette is now CSS variables (`globals.css`), mapped into Tailwind, so opacity classes such as `text-mist/70` still work. Dark is the default. With no choice made the site follows the visitor's system setting (pure CSS, so it works without JavaScript). A toggle in the header switches it, the choice is kept in the browser's localStorage, and a small script in the page head applies it before first paint so there is no flash. The admin area uses the same tokens, so it is themed too, but the toggle only appears on the public site.
- **Colour roles, not shades.** Token names describe the role (`ink` page, `navy` raised surface, `mist` text, `edge` borders, `signal` accent, `white` emphasis). Three new status tokens (`danger`, `success`, `warn`) replace 70 fixed red, green and amber shades that only suited a dark page. The brand mark in the header stays a fixed dark tile with a cyan P in both themes on purpose.
- **Text contrast.** All text opacities of 60% or more pass WCAG AA (4.5:1) on both surfaces in both themes; `theme.test.ts` computes this from the real CSS. The faintest text used before was 50%, which failed in the light theme, so 37 uses were raised to 60%, and a test fails the build if anything fainter is added. A second test fails on fixed red, green or amber shades, or any hardcoded colour in a component.
- **Services and Industries menus (desktop).** Real buttons that report whether they are open, listing every published service or industry (the same data as the rest of the site) plus an "All ..." link. Keyboard, screen reader and touch operable; Escape, clicking elsewhere, tabbing away or choosing a link closes them; one open at a time. The links are in the page HTML even while closed, so search engines see them. The mobile menu is unchanged apart from "Services" now pointing at `/services`.
- **Home page previews.** "Selected work" and "Latest insights" show up to three real published items each, labelled by type (client project, internal product, demonstration). If nothing is published, or the API is unreachable, the section is left out: no placeholders, no invented content.
- **Also fixed:** the capability labels in the hero graph spilled out of their circles (visible in the light theme); the circles are larger.
- **Verified.** `tsc`, 652 website unit tests (63 new), production build, and a **real Chromium**: axe-core (WCAG 2 A/AA, incl. colour contrast) found zero violations on the home page, a service page, both forms, contact and the open menu in both themes; no console errors or CSP violations; the toggle persists across reloads and is applied before paint; no horizontal overflow at 390px. Screenshots were inspected by eye. The new `e2e/tests/theme-nav.spec.ts` (10 tests) passes with the project's own Playwright setup against the built site. Five protections were broken on purpose (a pale light accent, drifting theme blocks, a menu ignoring Escape, faint text, an empty section rendered) and each was caught.
- **Not run:** the existing Playwright specs that need the Go API and database (some look up links by name, for example `site-content.spec.ts`, so run the full e2e suite once with the stack up); the Go and database suites. Checked against a small mock API, not the real one.
- **Known limits.** Status chips in the admin dark theme use violet on the raised surface at 4.19:1 (below 4.5 for small text; axe did not flag the pages it checked, but the admin lead list was not among them). Form-field borders are subtle in both themes, as before. The light theme was checked on the public pages and the login page, not on every admin screen.

## Round 8e: staff-managed company details and notification recipients

- **Company details.** Owners and admins set the contact email, phone, optional office address and LinkedIn, GitHub and X links under **Settings** in the admin area. They appear in the footer, on the contact page, in the Privacy Policy and Terms (email), and in the site's structured data (`Organization`: email, telephone, address, `sameAs`). Anything left empty is not shown, and for each empty field the website falls back to the old deployment settings (`NEXT_PUBLIC_CONTACT_EMAIL` and so on), so existing deployments change nothing until staff fill something in. The Privacy Policy's *registered* company address stays a to-do for your lawyer: a contact address is not the same thing.
- **Notification recipients.** A list of up to 5 addresses replaces `INQUIRY_NOTIFY_TO` for the internal "new inquiry", "new project brief" and "new consultation request" emails. Each recipient gets their own copy (nobody sees who else is on the list). An empty list means the deployment setting is used again, and a database problem also falls back to it, so a notification is never lost because settings could not be read. The admin screen says which source is in use, and warns when there is none.
- **Where it lives.** The existing admin-only `site_settings` table (two new keys, `company` and `notifications`), so there is **no new migration**. Public access is a single endpoint, `GET /api/v1/site/company`, which returns only the company details, re-checks every value on the way out (so a value edited straight in the database cannot publish a `javascript:` link or a broken address) and never includes recipients. New operations: 1 public, 4 admin (owner and admin only). The spec is now 92 operations.
- **Safety rules enforced on the server:** one plain email address per field (no display names, no lists, no line breaks, so no mail-header tricks); phone digits and punctuation only; address up to 4 lines with no control characters; social links must be `https`, on the right network (a LinkedIn field only accepts linkedin.com and so on), with no credentials or port, so a wrong paste or a look-alike domain is refused. Changes are audit-logged by field **name** and recipient **count**, never by value.
- **Freshness.** Saving through the admin screen refreshes the public site at once (the same mechanism as publishing an article). A change made by calling the API directly shows within a minute.
- **Row level security.** `rls_check.sql` now proves the public, sales and editor roles cannot read or change `site_settings`. It also records a finding: no client role has *any* grant on this table, so even admins can only reach it through the Go API. The check grants access temporarily (inside a rolled-back transaction) to keep the policy itself tested.
- **Not done on purpose: budget ranges and timelines.** They are still the shared list in `packages/shared/lead-options.json`, checked by the website, the Go API, lead scoring and the AI service, and a test fails if they drift. Making them staff-editable means changing all four plus scoring weights together; it is the one remaining Phase 1 gap and deserves its own round.
- **Verified in this round, for the first time with Go and Postgres actually running** (see "How this was checked" below): `go vet`, gofmt, the whole Go suite against Postgres 16, all 11 migrations on a fresh database, the RLS and migration and backup drills, the API contract test (92 of 92 operations, 512 role checks), 679 website unit tests, and 139 browser tests across desktop and mobile on the real stack (Go API, AI service, Postgres, production website). New this round: 27 Go tests, 27 website tests, 9 browser tests (including accessibility scans of the new admin screen in both themes). Mutation checks (RLS switched off, link safety removed, refresh after a settings change removed, contact page ignoring saved details) were each caught.
- **How this was checked.** Earlier rounds could only run the website and AI service here. This round Go 1.22.12 and PostgreSQL 16 were installed in the sandbox (from conda-forge; Go modules fetched straight from GitHub), so the previously "not run" suites were run: **everything that was listed as unverified in rounds 8b to 8d now has a passing run behind it**, including the older browser specs that need the Go API. What is still not exercised anywhere: a real Supabase project, real Resend email delivery (the dev sender logs only the subject line, so who *receives* an email is proven by Go tests with a capturing sender, not by an inbox), a real LLM vendor, Docker image builds, and a CI run on GitHub.

## Round 8f: staff-managed budget ranges and timelines (closes Phase 1)

- **What changed.** Owners and admins edit the budget ranges and timelines under **Settings**, one choice per line (commas are part of a choice, so "$5,000 to $15,000" is one line). The inquiry form, the Project Builder and the assistant's project brief all use them. Until staff save their own, and whenever the API is unreachable, the original choices are used (`packages/shared/lead-options.json`, still checked against copies in the website, the Go API and the AI service). New: `GET /api/v1/site/lead-options` (public) and `GET`/`PUT /api/v1/admin/settings/lead-options` (owner and admin). The spec is now 95 operations. No new migration (one more key in `site_settings`).
- **The risk this round had to handle: scoring.** Lead scoring awards points by choice label, so renaming a range would silently stop it scoring. Saving therefore does four things in **one transaction** under a lock: validates, brings the scoring points in line (a kept choice keeps its points, a new one starts at 0 and is listed back to the user, removed ones are dropped), saves, and rescores every lead. It is refused with nothing changed if the result would make High priority unreachable (the message points to Lead scoring). What a visitor actually chose is never rewritten and still shows on their lead; it just scores 0 for a choice that no longer exists.
- **Safety.** Labels are 1 to 60 characters, up to 20 per list, unique ignoring case, with no semicolons, angle brackets, quotes, backticks or control characters, because they reach drop-downs, emails and the AI prompt. Enforced by the API, and repeated by the website and the AI service, each of which ignores an unusable list (falling back list by list) instead of trusting it. The AI service only accepts a brief value that is one of the choices it was sent, so an old label can never reach a form that no longer offers it. Audit entries record counts, never labels.
- **Not enforced on purpose:** the API does not reject an inquiry whose budget is not on the current list, so a visitor who had the form open while staff changed it is not turned away. It stores what they chose.
- **Correction to round 8e.** Round 8e called this the last Phase 1 gap. That was right for the Phase 1 *feature list*. Two things from the admin section of the original brief are not built and belong to Phase 2's "expanded content management": editing the home page's sections and calls to action from the admin area, and a "Careers" roles editor (roles still come from a deployment setting).
- **Verified, all on the real stack:** `go vet`, gofmt, the whole Go suite against Postgres 16, the API contract test (95 of 95 operations, 528 role checks), the AI service suite (254 tests), the website suite, and the browser suite. New this round: Go tests for validation, defaults-drift, reconciliation, the rescoring transaction, who may call what, the unreachable-High refusal, and the exact request the AI service receives; AI tests including prompt-injection-style labels; website tests for validation, the forms, the builder, the assistant's prefill, the admin screen and the pages; and browser tests that change the choices, submit a real inquiry with a new choice and confirm the lead and the scoring settings. Mutation checks (unsafe labels allowed, a form ignoring the options, prefill ignoring live options, the AI ignoring supplied choices, unsafe labels reaching the prompt) were each caught.
- **Not exercised anywhere:** a real Supabase project, real Resend email, a real LLM vendor (the AI path is tested with a scripted model, so "does a real model actually pick the new labels well" is unproven), Docker image builds, and a GitHub CI run.

## Round 9a: client portal foundation (Phase 3, first slice)

Phase 3 is staged. The spec says to design the data model and access model before screens, and the portal's main risk is one client
seeing another's data, so this round is the **foundation: schema, tenant isolation, API and tests**. Full description: `docs/portal.md`.

- **Built:** a new staff role, **project manager** (client work only: no leads, no website content). Migrations `0012` and `0013`:
  client accounts, organizations, memberships, one-time invitations, client projects, milestones and progress updates, with row level
  security. 21 new API operations (16 staff, 5 client): organizations, invitations, members, projects, milestones, updates; client
  `me`, projects, project detail, milestone approval, invitation acceptance. The spec is now 116 operations.
- **The access rule:** a client reaches only items of an organization they are an **active** member of (active account, active
  organization). Everything else is "not found", identical to a missing item. Removing access is effective on the next request.
- **Invitations:** secrets are stored only as hashes, shown once, valid 7 days, single use, and accepted only by a signed-in account
  whose **confirmed email is the invited address** (a leaked link alone grants nothing).
- **Approvals:** only a client approver of the milestone's own organization; atomic (two simultaneous approvals record one);
  recorded with who and when; **locked** afterwards (staff can neither edit nor delete an approved milestone, nor set one to approved).
- **Audit:** every change writes its audit entry in the same transaction; client actions are attributed to the client
  (`audit_logs.client_actor_id`); entries hold ids, roles, statuses and counts only.
- **Verified, on the real stack:** `go vet`, gofmt, the whole Go suite against Postgres 16; the RLS check (12 kinds of caller against
  all 7 portal tables, plus direct-write attempts); migration and backup drills; the API contract test (116 of 116 operations, 820 staff
  role checks, 35 client access checks, and a full walk through every portal operation with response bodies validated against the
  spec); 709 website tests; 150 browser tests on the real stack (142 existing, all still passing, plus 8 new for the project manager
  role and tenant isolation). New Go tests: roles, organizations, the invitation flow (wrong account, unconfirmed email, expired,
  withdrawn, reused, archived, deactivated), member management, tenant isolation, what a client is shown, approvals (including 8
  concurrent approvers), staff rules and audit privacy. **Mutation checks**: removing the membership check, the approver check, the
  draft filter, the invitation email check and the status check were each caught by the tests. The RLS check itself caught two real
  inconsistencies while it was being written (a deactivated account could still read its own row; the check was also tightened so an
  earlier test's identity cannot leak into the next).
- **Not built (and not claimed):** the client sign-in page and project pages, and the staff screens for organizations, projects and
  milestones (round 9b). Until then the portal is used through the API. Also later: documents with private storage and short-lived
  signed links, project discussions, change requests, invoices, and the whole Technology Academy.
- **Not exercised anywhere:** client sign-up and sign-in against a real Supabase project (locally it is the dev stand-in
  `/dev/portal-login`), real invitation emails, and a retention job for old invitations (they keep the invited email address; the
  period is a decision for you and your lawyer).

## Round 9b: client portal screens (Phase 3, second slice)

The screens on top of the round 9a foundation. Full description: `docs/portal.md`.

- **Clients:** sign in, create an account, an invitation page that shows who invited you (before you sign in), your projects, and a project page with milestones, published updates and a two-step **Approve** for approvers. Private pages: never indexed, never cached, own cookies.
- **Staff** (owners, admins, project managers): **Clients** in the admin menu. Organizations (add, rename, archive), people (invite by email with the link shown once, change role, remove or restore access, withdraw an invitation), projects (details, manager, dates) and the project editor (milestones, progress updates with draft, publish and take back). An approved milestone is shown as a locked record.
- **Small API additions:** `POST /portal/invitations/preview` (anonymous, rate limited, identical answer for every kind of invalid invitation) and `GET /admin/portal/managers`. The spec is now 118 operations. A development-only `POST /dev/portal-signup`.
- **A gap in 9a closed:** my docs said an account is a client or staff, but accepting an invitation did not stop a staff account joining a client organization. It now refuses (tested, and mutation-checked).
- **A real bug the browser tests caught:** `Referrer-Policy: no-referrer` on portal pages (meant to keep the invitation secret out of Referer headers) made browsers send `Origin: null` on form posts, so the same-origin check refused every sign-in and sign-out. Unit tests could not see it. The policy is now `same-origin` (still never sent to another site), and a test and a code comment guard it.
- **Also fixed:** seven older test files had a latent pattern (`beforeEach(() => mock.mockReset())` returns the mock, which Vitest then calls as a cleanup hook). Harmless by luck; now correct.
- **Verified on the real stack:** `go vet`, gofmt, the whole Go suite against Postgres 16, the RLS check, migration and backup drills, the contract test (118 of 118 operations, 830 staff role checks, 35 client access checks, a full walk through the portal flow), 254 AI tests, **837 website tests** (128 new), and **169 browser tests** (19 new: the full journey of a project manager setting up a client, the invited person opening the link, joining, approving, staff seeing the locked record, another client getting 404, access removal taking effect at once; security headers; sign-in and sign-out; accessibility of every new client and staff screen in light and dark themes; phone layouts). Mutation checks (open-redirect guard, the proxy's anonymous allowance, cookie separation, the Approve button, the staff-as-client block) were each caught.
- **Not verified, and not claimed:**
  - **Real Supabase sign-in and sign-up.** The browser tests stand in for the sign-in step with a session (the website refuses its development sign-in in any production build, deliberately). Turn email confirmation ON in Supabase.
  - **Email.** Invitation emails are tested with a capturing sender, not a real inbox. **Clients are not yet emailed** when an update is published or a milestone is waiting for approval, and staff are not emailed when a client approves (it is audited and visible). Notifications belong to round 9d.
  - **A human screen-reader and keyboard review** of the new screens. Automated axe checks pass in both themes.
- **Next:** documents and deliverables (9c), discussions, feedback and change requests with notifications (9d), the Academy (9e, 9f).

## Round 9c (checkpoint): portal collaboration backend

**Status at this checkpoint: the backend is built and tested; the screens are not yet.** (The earlier attempt at this round was lost in a sandbox reset before it was saved, so it was rebuilt and is saved here before continuing.)

- Migration `0014`: shared **documents** (private storage, hidden until shared, optional client approval, locked once approved), one append-only **discussion** thread per project, and **change requests**. Row level security tested with the same 12 kinds of caller as the other portal tables.
- 11 new API operations (the spec is 129): staff upload (content inspected, never the name), share, hide, delete, download, post messages and decide change requests; clients download, approve a document, post messages, submit and withdraw change requests.
- **Downloads leave only through the API after a fresh membership check.** There is no link to storage and nothing to share or leak, which is stronger than the short-lived signed links the brief suggested. Another organization's document answers exactly like a missing one. Plain text is accepted by content and stored as inert `.txt` served as an attachment that cannot be sniffed or run.
- **Notifications:** clients and the project manager are emailed that something is new, with a link, never its content. Drafts, edits and "under review" send nothing; removed members, deactivated accounts, other organizations and outsiders are never emailed (each tested independently).
- Verified: the whole Go suite against Postgres, the RLS check, the contract test (129 of 129 operations, 890 role checks, 70 client access checks). Mutation checks (unshared documents downloadable, cross-organization downloads, the approver rule, removed members and deactivated accounts still emailed, a notification carrying content) were each caught.
- **Not yet:** the screens for clients and staff, website tests, browser tests and the final documentation for this round.

## Round 9d: portal collaboration screens

Client and staff screens for documents, discussion and change requests are built (this supersedes "Not yet: the screens" in 9c). Remaining in Phase 3: the Technology Academy.

## Phase 3: Client portal and Academy (remaining)
The portal foundation and screens are built (rounds 9a and 9b above). Remaining: documents (9c), discussions, change requests and notifications (9d), the Academy (9e, 9f). The next migration number is 0014.

## Phase 4: LMS, subscriptions, billing
Designed for, not built.

## Verified in the authoring sandbox
- Web: `tsc`, `vitest` (26 tests incl. content integrity, wizard walkthrough, markdown sanitising, revalidation auth) and `next build` pass. A crawl of the running site found 32 pages and no broken internal links.
- AI service: `pytest` (4 tests) pass.
- Go API: `go vet` and `go test` pass (inquiry validation, handler, notifier, email provider, real Postgres save).
- End-to-end with curl: 201 on valid, 422 on invalid, bot silently dropped, 429 on rate limit, logs contain only the reference.
- SQL: migration applies cleanly; `database/tests/rls_check.sql` confirms anonymous users see only published rows and no leads, audit logs or profiles.
- Content (1d), tested end to end against Postgres with hostile sample data (removed afterwards): drafts, archived, future-dated and not-yet-due scheduled items never appear in lists, details, related links or search; search wildcards are literal; `<script>`, `onerror` and `javascript:` in article text are inert; JSON-LD stays valid JSON even with `</script>` in a title; the database rejects `javascript:` URLs.
- Outage behaviour: a page that was cached keeps serving normally after the API goes down, including past the 60 second window. Uncached pages show the error page. Empty ("nothing published yet") and unavailable states are distinct.
- Content publishes with up to 60 seconds delay, or instantly when the admin calls `POST /api/revalidate` with `x-revalidate-secret` (set `REVALIDATE_SECRET`).
- Builder end to end: web proxy to Go API to Postgres confirmed. The server regenerates the requirements text from validated fields and ignores any text the browser sends. Consultation requests are flagged on the lead (`source = project_builder_consultation`).
- Admin (1e), tested end to end in production mode (Go API + built Next.js + Postgres + a fake Supabase Auth server that issues real signed tokens): 74 scripted checks pass across signed-out visitors, sign-in, role permissions, lead changes with CSRF and audit, content publishing to the public site, session refresh with token rotation, and sign-out. Hostile text is inert everywhere; no tokens, secrets or passwords appear in logs. Deliberately breaking the CSRF check, the open-redirect guard, the export permission, CSV formula protection and audit logging each makes tests fail.
- AI consultant (2a): 141 tests, including the exact request each of the three vendor adapters sends, every failure path, fallback across vendors, prompt-injection and invented-claim handling, and a live uvicorn run against a fake vendor over real HTTP. Five guardrail breakages (unchecked prices, pricing sent to the model, safety block retried elsewhere, key in a URL, visitor text in the system prompt) each make tests fail. Not tested against the real Gemini or OpenAI servers (no keys, and those hosts are not reachable from the sandbox); the Anthropic endpoint and error format were confirmed with real unauthenticated requests.
- 2b, tested end to end in production mode (real AI service, two simulated vendors, Go API, built Next.js, Postgres, fake Supabase Auth): 40 checks pass. Covers chatting, history, escalation without calling a model, injection attempts, invented prices and links being removed, Gemini failing over to OpenAI, both vendors down, per-visitor rate limiting behind the web server (including a spoofing attempt), an owner switching provider live and visitors being answered by the new one, audit of the switch, role restrictions, the AI service going away, and clean logs. Go (9 packages), Python (142) and web (128 tests) pass.
- 2c, tested end to end in production mode: 27 checks pass (brief prepared from a real chat, model sees only the visitor's words, a hostile model cannot smuggle in values outside the builder's options or links, unusable output and every vendor being down fall back to the visitor's words, session and payload validation, submission through the builder with the lead labelled `assistant_brief`, staff see it in the dashboard, brief requests share the strict chat rate limit, clean logs). The 2b suite (40 checks) still passes. Unit and integration: AI service 177, Go 9 packages, web 182. Four brief guardrails (assistant text in the transcript, trusted category, links kept, unchecked budget) were each broken on purpose and caught by tests.
- Changed in 2c: the chat button now asks a status endpoint at page load instead of depending on a cached page. The end-to-end test showed the cached approach could take up to two minutes to show the button after the assistant was switched on.
- 2d, tested end to end in production mode: 44 checks pass (scores on real submissions with exact point totals, priority sorting and filtering, explanations with no personal data, overrides with reasons and audit, scoring settings and rescoring, impossible settings refused, AI draft requests proven to carry no name, email, organization, country or contact details to the vendor, a misbehaving model unable to put prices, timelines or links into a draft, template fallback, reports and funnel from status history). Re-running the earlier suites after these changes: admin 74, chat 40, chat-to-brief 27, all pass, so 185 scripted checks in total. Unit and integration: Go 10 packages, AI service 211, web 199. Four insight guardrails and three privacy and permission controls were each broken on purpose and caught by tests.
- Bugs found by the 2d tests and fixed: the lead detail page failed after my first scoring change (an edit matched the wrong query), and a database constraint let an override be saved without a reason (a CHECK passes on NULL).
- 2e and 2f, tested end to end in production mode: consultation booking 34 checks (closed by default, an owner opens it, times offered in the right hours, a booked slot disappears, fifteen visitors racing for one slot produce exactly one booking, bad requests refused, staff confirm and cancel, a cancelled time can be booked again, leads created and scored, closing booking again) and team management 28 checks (access changes apply to a live session at once, admins cannot escalate, nobody changes their own access, an owner always remains). Unit and integration: Go 11 packages, web 271 tests. Seven protections (slot check, cancelled slots freeing, staff notes kept out of visitor emails, no self-changes, no admin escalation, no admin control of owners, last-owner rule) were each broken on purpose and caught by tests. One mutation survived at first, showing my race test never reached the last-owner rule; I added a deterministic test that does.
- Bugs found by these tests: the booking form hid the "that time was just taken" explanation when it cleared the chosen time, and a test used a booking horizon that made a daylight-saving check pass vacuously (fixed so it asserts real slots exist).
- Fixed in 2b: the API rate limiter keyed on the connecting address, which behind the web server is always the same, so every visitor shared one limit (affecting the inquiry and brief forms from earlier steps too). It now reads the visitor address safely (`API_TRUSTED_PROXY_HOPS`). Also found by the end-to-end test: an admin switching provider now clears any temporary pause on the chosen provider.
- 2g, article retrieval: verified against real Postgres 16 with hostile data. Drafts, archived and future-scheduled articles are never returned; search operators and SQL in visitor text are inert; a failing or hanging lookup does not delay or break a chat; escalated answers carry no article suggestions; hostile article text stays inside one flat reference line; the model cannot use an article to state a price. Unit and integration: Go 11 packages, AI service 229, web 271. Ten protections (article path allow-list, link allow-list, data label, flattening, control characters, count cap, visibility rule, slug check, lookup timeout, suggestions only on real answers) were each broken on purpose and caught by tests; one survived at first because an earlier step hid the change, and a test was added for it. End to end through the real Go API, AI service and database: only the published article surfaced, pricing questions escalated, and logs contained no visitor text. Not tested with a real LLM vendor.
- 2h, saved conversations: verified against real Postgres 16. Contact details are removed from both sides before saving; nothing is saved unless a retention period is set; a failing or hanging database never delays or breaks a chat; 12 simultaneous messages in one session are all kept; a conversation stops growing at 200 messages; shortening retention brings existing conversations forward, and switching saving off does not wipe unexpired ones; deleting a conversation deletes its messages. Staff access: anonymous 401, clients and editors 403, sales can read but not erase, owner and admin can erase; viewing and erasing are audited without any visitor text; expired conversations are hidden even before the purge; search treats `%` and `_` literally. The database has no public access (checked in `database/tests/rls_check.sql`, which fails if a public policy is added). The web part: chat window notice, a Privacy Policy that never says "not stored" while saving is on, the admin list and detail pages, and an erase button that asks first. Tests: Go 11 packages, AI service 229, web 302, and the production build succeeds. Twenty-six protections were each broken on purpose; 25 were caught, and the 26th (a redundant check in the handler) changes nothing, because a failed AI answer never has a session id and was already excluded. Run end to end with the real Go API, AI service and database: personal details removed, pricing question flagged, sales could read but not erase, audit rows written, server logs held no visitor words. Not tested with a real LLM vendor, a real Supabase login, or a legal review of the Privacy Policy wording.
- Not yet verified: a real Supabase project (sign-in was tested against a stand-in that mimics its password and refresh endpoints; the asymmetric-key path was tested with a locally generated key), real Resend delivery, wizard in a real browser (covered by jsdom tests only; Playwright E2E is planned for the testing pass) (needs your API key and a verified sender domain).

## Round 10a: Technology Academy, public side

Catalogue, dates, registration requests and emails (migration 0016). Admin screens (round 10b) are at /admin/academy: courses, dates, registration status and deletion.

## Round 11a: lessons, enrolment, progress

Migration 0017. Staff add lessons and enrol an existing account by email; students read them at /portal/learning. Not yet: student self sign-up, quizzes, certificates.

## Round 11b: quizzes and student sign-up

Migration 0018. Multiple-choice questions per lesson, graded on the server. Students create accounts with the existing sign-up page (/portal/signup?next=/portal/learning); enrolment needs a confirmed email. Not yet: certificates.

## Round 11c: certificates
Migration 0019. Rules: at least 75% attendance (staff record attended / classes held per student), every lesson and quiz complete, then approval by the account in CERTIFICATE_APPROVER_EMAIL (owner role). Anyone with the number can check it at /certificates/<number>. No accreditation is claimed. A course with no classes recorded cannot issue a certificate.
Next: payments (M-Pesa default, Stripe for cards).

## Round 12a: course payments

Migration 0020. M-Pesa STK push (default) and Stripe Checkout, KES, for course registrations at /pay. A method is off until its keys are set. Not handled: refunds, lost M-Pesa callbacks (the payment stays pending), subscriptions, project invoices.

## Round 13: careers roles and course modules

Migration 0023. Open roles are managed at /admin/careers (the page still needs NEXT_PUBLIC_CAREERS_ENABLED=true). Lessons can carry a module name.

## Round 14: retries, downloads, instructors

Migration 0024. Failed emails (except ones carrying sign-in tokens) are retried for about ten hours. Lessons can link one download. Instructor pages at /academy/instructors/<name>.

## Round 15: business report and calendar feed

/admin/business (owner, admin): twelve months of inquiries, consultations, registrations, invoiced and received KES, with CSV. Read-only calendar feed, off until CALENDAR_FEED_TOKEN is set. Not built: subscriptions, automatic refunds, document text extraction, two-way calendar sync.

## Round 16: refunds and document text
Migration 0025. Owners refund whole payments at /admin/payments: card refunds go through Stripe; M-Pesa money is returned in M-Pesa by hand and its code recorded. Owners and admins can read the text of an attached PDF, Word or text file (no scanned images, nothing stored). Subscriptions are not built.

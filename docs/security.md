# Security

This page says what the platform does about security, how vulnerable dependencies are handled, and what is **not** claimed. Nothing here is a certification, a penetration test or a guarantee: no independent assessment has been done.

## What the platform does

The details are in the pages named; this is the map.

| Area | What is in place | Where |
|---|---|---|
| Staff access | Sign-in through Supabase (or a development login that is refused in production), a role looked up on every request, owner/admin/editor/sales/client roles enforced by the API and again by database row level security, anti-forgery checks on every admin write, a session cookie the browser scripts cannot read | `docs/admin.md`, `docs/architecture.md` |
| Public input | Validation on both the website and the API, a hidden spam field, rate limits per visitor (inquiries, uploads, chat), request size limits, no raw HTML anywhere | `docs/api.md` |
| Files from visitors | Checked by their content (never the name or declared type), stored under random names in private storage, only staff can download, always as a download that cannot run, every download audited | `docs/deployment.md` |
| Pictures staff publish | Hidden data such as GPS location removed, only library pictures reachable from the web, strict policy on every picture response | `docs/deployment.md` |
| Client portal (organizations, projects, milestones, approvals) | Separate client sign-in cookies, same-origin checks and a `same-origin` referrer policy on portal pages (so an invitation secret in the address never goes to another site); tenant isolation by active membership, one definition of "yours" used by every client query; other organizations' items answered as "not found"; access removed on the next request; invitation secrets stored as hashes only and usable only by the invited, confirmed email; approvals atomic, attributed and locked; client actions audited in the same transaction; row level security tested with 12 kinds of callers against all portal tables | `docs/portal.md` |
| Company details, notification recipients, budget and timeline choices | Owners and admins only, checked by the API and by row level security; validated on the server (one plain address, https links on the right network); re-checked before anything reaches the public site; recipients never exposed publicly; choice labels limited to short plain text (no semicolons, angle brackets, quotes or control characters) because they reach drop-downs, emails and the AI prompt, and checked again by the website and the AI service; changes audited by field name and count, never by value | `docs/api.md` |
| Browser protections | A Content Security Policy on every page (`CSP_MODE`), a stricter one on downloaded files and pictures that cannot be switched off, secure headers | `apps/web/csp.mjs`, `apps/web/next.config.mjs` |
| Secrets | Only in environment variables; the compose check refuses to give the database service key to anything but the API | `infra/check_compose.py` |
| The AI assistant | Server-side only, bounded, optional, never given database access | `docs/ai.md` |
| Audit | Sensitive staff actions are recorded without personal text | `docs/admin.md` |

## Vulnerable dependencies

### What is checked

| Part | Tool | Where it runs | What blocks a merge |
|---|---|---|---|
| Website (production dependencies) | `npm audit --omit=dev` | CI job `security` | any **high** or **critical** finding |
| AI service | `pip-audit` | CI job `security` | any finding |
| Go API | `govulncheck` (dependencies and the standard library parts actually used) | CI job `security` | any finding it reports as reachable |
| Container images | Trivy (operating system packages and libraries) | CI job `container-scan` | HIGH or CRITICAL with a fix available |
| All of the above | Dependabot opens update pull requests weekly, and at once for a published vulnerability | `.github/dependabot.yml` | nothing: it only proposes |

Run the same checks by hand:

```
cd apps/web && npm audit --omit=dev          # production dependencies: expect "found 0 vulnerabilities"
cd services/ai && pip install pip-audit && pip-audit -r requirements.txt
cd services/api && go run golang.org/x/vuln/cmd/govulncheck@latest ./...
```

### What was done in round 8a

- **Next.js 14.2.15 to 15.5.29 and React 18 to 19.** Next 14 is no longer maintained and the audit listed advisories (denial of service in Server Components, cache poisoning, request smuggling, server-side request forgery on WebSocket upgrades, two remote code execution issues) that are fixed only in 15.5.x and later, so they could not be patched while staying on 14. The code was moved to the new asynchronous request APIs with the official codemod.
- **zod 3 to 4** (with `@hookform/resolvers` 5 and `react-hook-form` 7.92) for the form validation library's published denial-of-service advisory. zod 4 tests whether the browser allows `new Function`, which the site's strict Content Security Policy forbids and browsers report as a violation, so its optimisation is switched off project-wide in `apps/web/src/lib/zod.ts`, with a test that proves no attempt is made.
- **postcss** raised to 8.5.x everywhere, including the copy inside Next (`overrides` in `apps/web/package.json`).
- **AI service:** FastAPI 0.115.0 to 0.163.1 (which brings Starlette 0.38.6 to 1.10.0 and clears 15 advisories), pytest to 9.2.0, uvicorn, pydantic and httpx to current releases.
- **Go API:** `golang-jwt/jwt` 5.2.1 to 5.3.1 (the library that verifies staff sign-in tokens). Docker and CI now build with the newest Go release instead of Go 1.22, which no longer receives security fixes.
- **Browser-test package:** Playwright 1.49.1 to 1.65.1 (the old version downloaded browsers without verifying certificates).

Result: `npm audit --omit=dev` on the website reports **0 vulnerabilities**; `pip-audit` on the AI service reports **no known vulnerabilities**; the browser-test package reports 0.

### What is accepted, and why

`npm audit` (without `--omit=dev`) still reports 7 findings in the website's **development-only** tooling: the test runner **vitest 2** and what it brings (vite, vite-node, esbuild, tinypool, `@vitest/mocker`), plus a CSS selector parser used by the build. None of it is shipped to visitors or runs on a server. The advisories describe attacks on a developer's machine: the runner's own web interface or API server being open while the developer visits a hostile website, or its development server being reachable. This project only runs `vitest run` (no interface, no API server, no development server for tests), so those conditions do not occur. The fix is the test runner's next major version, which did not install cleanly with the npm in use (npm stopped on an internal error while resolving it), so it is left for a later round and Dependabot will keep proposing it. Until then: do not run `vitest --ui` or `vitest --api`, and do not leave a Vite development server running while browsing the web.

### What is not checked here

- **Go dependencies by `govulncheck`, and the container scan:** the vulnerability database those tools use could not be reached from the sandbox where this was built, so they are configured in CI but have **not been run**. The CI jobs `security`, `container-scan` and `browser-tests` have not run on GitHub Actions yet.
- Operating-system packages inside the three images, for the same reason. The Docker images were not built (no Docker in the sandbox).

## Reporting a vulnerability

Publish a security contact address of your own (for example in a `security.txt`). This repository does not invent one.

## Not claimed

The platform is not certified, not compliant with any named standard, and has not been penetration tested. The Privacy Policy and Terms are drafts for a lawyer to review.

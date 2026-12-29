import { expect, type APIRequestContext, type BrowserContext, type Page } from "@playwright/test";

export const API = process.env.E2E_API_URL ?? "http://localhost:8080";
export type Who = "owner" | "admin" | "sales" | "editor" | "pm";
export type Client = "ca" | "cm" | "cb" | "cnew" | "cout";

/** Signs a seeded staff member in through the API's development login and returns the access token. */
export async function staffToken(request: APIRequestContext, who: Who): Promise<string> {
  const res = await request.post(`${API}/api/v1/dev/login`, { data: { email: `e2e-${who}@test.local` } });
  expect(res.ok(), `dev login for ${who}`).toBeTruthy();
  return (await res.json()).data.accessToken as string;
}

/** Puts the same httpOnly session cookie a real sign-in would, so the admin pages see a signed-in person. */
/** Signs a seeded client in the way local development does (the stand-in for Supabase sign-in) and returns their access token. */
export async function clientToken(request: APIRequestContext, who: Client): Promise<string> {
  const res = await request.post(`${API}/api/v1/dev/portal-login`, { data: { email: `e2e-${who}@test.local` } });
  if (!res.ok()) throw new Error(`client sign-in failed for ${who}: ${res.status()}`);
  return (await res.json()).data.accessToken;
}

/** Signs a seeded client into the portal pages (the client counterpart of signInAs). */
export async function signInClient(context: BrowserContext, request: APIRequestContext, who: Client) {
  const value = await clientToken(request, who);
  await context.addCookies([{ name: "pm_client", value, domain: "localhost", path: "/", httpOnly: true, sameSite: "Lax" }]);
}

export async function portalGet(request: APIRequestContext, who: Client, path: string) {
  return request.get(`${API}/api/v1/portal${path}`, { headers: { Authorization: `Bearer ${await clientToken(request, who)}` } });
}

export async function portalPost(request: APIRequestContext, who: Client, path: string, body: unknown) {
  return request.post(`${API}/api/v1/portal${path}`, { headers: { Authorization: `Bearer ${await clientToken(request, who)}` }, data: body });
}

export async function signInAs(context: BrowserContext, request: APIRequestContext, who: Who) {
  const value = await staffToken(request, who);
  await context.addCookies([{ name: "pm_session", value, domain: "localhost", path: "/", httpOnly: true, sameSite: "Lax" }]);
}

/** Calls the admin API directly as a staff member. */
export async function adminGet(request: APIRequestContext, who: Who, path: string) {
  const token = await staffToken(request, who);
  return request.get(`${API}/api/v1/admin${path}`, { headers: { Authorization: `Bearer ${token}` } });
}

/** Collects things that should never happen on a healthy page: script errors and failed same-site requests. */
export function watch(page: Page, allow: RegExp[] = []) {
  const problems: string[] = [];
  page.on("pageerror", (e) => problems.push(`script error: ${e.message}`));
  page.on("console", (m) => { if (m.type() === "error") problems.push(`console error: ${m.text()}`); });
  page.on("response", (r) => {
    const url = r.url();
    if (r.status() >= 400 && url.startsWith("http://localhost") && !allow.some((a) => a.test(url))) problems.push(`${r.status()} ${url}`);
  });
  return problems;
}

/** Sends one chat message straight to the API (no browser) and returns the session id. */
export async function chatOnce(request: APIRequestContext, message: string, sessionId?: string) {
  const res = await request.post(`${API}/api/v1/assistant/chat`, { data: { message, sessionId } });
  expect(res.ok()).toBeTruthy();
  return (await res.json()).data as { sessionId: string; reply: string; mode: string; escalate: boolean };
}

/** Records every time the browser blocks something because of the site's Content Security Policy. Call before navigating. */
export async function trackCsp(page: Page) {
  await page.addInitScript(() => {
    (window as unknown as { __csp: string[] }).__csp = [];
    document.addEventListener("securitypolicyviolation", (e) => (window as unknown as { __csp: string[] }).__csp.push(`${e.effectiveDirective} blocked ${e.blockedURI}`));
  });
  const refused: string[] = [];
  page.on("console", (m) => { if (/Content Security Policy|Refused to/i.test(m.text())) refused.push(m.text().slice(0, 160)); });
  return async () => [...(await page.evaluate(() => (window as unknown as { __csp?: string[] }).__csp ?? [])), ...refused];
}

/** Calls the admin API directly with a change (create, replace). */
export async function adminSend(request: APIRequestContext, who: Who, method: "POST" | "PUT" | "PATCH", path: string, body: unknown) {
  const token = await staffToken(request, who);
  return request.fetch(`${API}/api/v1/admin${path}`, { method, headers: { Authorization: `Bearer ${token}` }, data: body });
}

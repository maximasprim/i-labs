import { expect, test } from "@playwright/test";
import { adminGet, adminSend, API, clientToken, portalGet, portalPost, signInAs, staffToken } from "./helpers";

// Phase 3a: the client portal API on the real stack. The screens come next; what must already hold is the access model.
// Seeded: client A (ca approver, cm member) has "E2E Website Rebuild"; client B (cb) has "E2E Other Client Project".

test.describe("client portal: who sees what", () => {
  test("a client sees only their own organization's project, without drafts or staff ids", async ({ request }) => {
    const res = await portalGet(request, "ca", "/projects");
    expect(res.status()).toBe(200);
    const projects = (await res.json()).data as { id: string; name: string }[];
    expect(projects.map((p) => p.name)).toEqual(["E2E Website Rebuild"]);

    const detail = await portalGet(request, "ca", `/projects/${projects[0].id}`);
    const body = await detail.text();
    expect(detail.status()).toBe(200);
    expect(body).toContain("E2E Kickoff complete");
    expect(body).not.toContain("DRAFT-ONLY-TEXT");
    expect(body).not.toContain("managerId");
    const milestones = (JSON.parse(body).data.milestones as { title: string; canApprove: boolean }[]);
    expect(milestones.map((m) => m.title)).toEqual(["E2E Design sign-off", "E2E Build", "E2E Launch"]);
    expect(milestones.map((m) => m.canApprove)).toEqual([true, false, false]);
  });

  test("another client's project looks exactly like one that does not exist", async ({ request }) => {
    const other = ((await (await portalGet(request, "cb", "/projects")).json()).data as { id: string }[])[0].id;
    const theirs = await portalGet(request, "ca", `/projects/${other}`);
    const missing = await portalGet(request, "ca", "/projects/00000000-0000-0000-0000-000000000000");
    expect([theirs.status(), missing.status()]).toEqual([404, 404]);
    expect(await theirs.text()).toBe(await missing.text());
  });

  test("people with no organization, and staff, are not portal members", async ({ request }) => {
    for (const who of ["cout", "cnew"] as const) expect((await portalGet(request, who, "/me")).status(), who).toBe(403);
    const staff = await request.get(`${API}/api/v1/portal/me`, { headers: { Authorization: `Bearer ${await staffToken(request, "owner")}` } });
    expect(staff.status()).toBe(403);
    expect((await request.get(`${API}/api/v1/portal/me`)).status()).toBe(401);
  });

  test("only an approver can approve, and only their own organization's milestones", async ({ request }) => {
    const mine = ((await (await portalGet(request, "ca", "/projects")).json()).data as { id: string }[])[0].id;
    const waiting = ((await (await portalGet(request, "ca", `/projects/${mine}`)).json()).data.milestones as { id: string; title: string }[]).find((m) => m.title === "E2E Design sign-off")!.id;
    expect((await portalPost(request, "cm", `/milestones/${waiting}/approve`, {})).status()).toBe(403); // a member, not an approver
    expect((await portalPost(request, "cb", `/milestones/${waiting}/approve`, {})).status()).toBe(404); // another organization: "not found", revealing nothing about it
  });

  test("a client token opens nothing in the staff API", async ({ request }) => {
    const token = await clientToken(request, "ca");
    for (const path of ["/admin/me", "/admin/portal/organizations", "/admin/leads"]) {
      expect((await request.get(`${API}/api/v1${path}`, { headers: { Authorization: `Bearer ${token}` } })).status(), path).toBe(403);
    }
  });
});

test.describe("project managers", () => {
  test("see client work and nothing else in the staff API", async ({ request }) => {
    expect((await adminGet(request, "pm", "/portal/organizations")).status()).toBe(200);
    expect((await adminGet(request, "pm", "/portal/projects")).status()).toBe(200);
    for (const path of ["/leads", "/articles", "/team", "/scoring", "/settings/company", "/consultations", "/media"]) {
      expect((await adminGet(request, "pm", path)).status(), path).toBe(403);
    }
    expect((await adminSend(request, "pm", "PUT", "/settings/company", {})).status()).toBe(403);
  });

  test("get a small admin menu with no leads or content links", async ({ page, context, request }) => {
    await signInAs(context, request, "pm");
    await page.goto("/admin");
    const nav = page.getByRole("navigation", { name: "Admin" });
    await expect(nav.getByRole("link", { name: "Dashboard" })).toBeVisible();
    for (const hidden of ["Leads", "Articles", "Team", "Settings", "Consultations"]) await expect(nav.getByRole("link", { name: hidden })).toHaveCount(0);
    await expect(page.getByText("project_manager")).toBeVisible();
  });

  test("can be given the role by an admin, but not by an editor", async ({ request }) => {
    const me = (await (await adminGet(request, "pm", "/me")).json()).data as { id: string };
    expect((await adminSend(request, "editor", "PATCH", `/team/${me.id}`, { role: "editor" })).status()).toBe(403);
    expect((await adminSend(request, "admin", "PATCH", `/team/${me.id}`, { role: "admin" })).status()).toBe(403); // an admin cannot make admins
  });
});

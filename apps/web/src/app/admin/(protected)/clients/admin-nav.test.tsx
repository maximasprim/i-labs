import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";

const h = vi.hoisted(() => ({ adminFetch: vi.fn() }));
vi.mock("@/lib/admin/api", () => ({ adminFetch: h.adminFetch }));
import AdminLayout from "../layout";
afterEach(cleanup);

const nav = async (role: string) => { h.adminFetch.mockResolvedValue({ status: "ok", data: { name: "Pat", role } }); render(await AdminLayout({ children: <p>x</p> })); return screen.getByRole("navigation", { name: "Admin" }); };
const links = (n: HTMLElement) => [...n.querySelectorAll("a")].map((a) => a.textContent);

describe("admin menu by role", () => {
  it("gives a project manager Clients and nothing about leads, content or settings", async () => {
    const l = links(await nav("project_manager"));
    expect(l).toContain("Clients");
    for (const hidden of ["Leads", "Consultations", "Articles", "Projects", "Products", "Team", "Settings", "Scoring"]) expect(l, hidden).not.toContain(hidden);
  });
  it("gives owners and admins Clients too, and everyone else none", async () => {
    expect(links(await nav("owner"))).toContain("Clients"); cleanup();
    expect(links(await nav("admin"))).toContain("Clients"); cleanup();
    expect(links(await nav("sales"))).not.toContain("Clients"); cleanup();
    expect(links(await nav("editor"))).not.toContain("Clients");
  });
});

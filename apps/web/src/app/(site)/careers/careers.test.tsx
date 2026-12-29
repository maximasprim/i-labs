import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";

vi.mock("next/navigation", () => ({ notFound: () => { throw new Error("NEXT_NOT_FOUND"); } }));

async function load(env: Record<string, string>) {
  vi.resetModules();
  for (const k of ["NEXT_PUBLIC_CAREERS_ENABLED", "NEXT_PUBLIC_CAREERS_EMAIL", "NEXT_PUBLIC_CAREERS_ROLES", "NEXT_PUBLIC_CONTACT_EMAIL"]) vi.stubEnv(k, env[k] ?? "");
  return import("./page");
}
beforeEach(() => vi.unstubAllEnvs());
afterEach(() => { cleanup(); vi.unstubAllEnvs(); });

describe("careers page", () => {
  it("does not exist while recruitment is off", async () => {
    const { default: Careers } = await load({});
    await expect(Careers()).rejects.toThrow("NEXT_NOT_FOUND");
  });
  it("lists configured roles with an https apply link", async () => {
    const roles = JSON.stringify([{ title: "Backend Engineer", location: "Remote", type: "Full time", summary: "Build APIs.", applyUrl: "https://jobs.example.com/be" }]);
    const { default: Careers } = await load({ NEXT_PUBLIC_CAREERS_ENABLED: "true", NEXT_PUBLIC_CAREERS_ROLES: roles });
    render(await Careers());
    expect(screen.getByRole("heading", { level: 1 }).textContent).toMatch(/Careers/);
    expect(screen.getByRole("heading", { level: 3, name: "Backend Engineer" })).toBeTruthy();
    expect(screen.getByRole("link", { name: "Apply for Backend Engineer" }).getAttribute("href")).toBe("https://jobs.example.com/be");
  });
  it("falls back to email applying, and never renders a javascript: link", async () => {
    const roles = JSON.stringify([{ title: "Designer", applyUrl: "javascript:alert(1)" }]);
    const { default: Careers } = await load({ NEXT_PUBLIC_CAREERS_ENABLED: "true", NEXT_PUBLIC_CAREERS_ROLES: roles, NEXT_PUBLIC_CAREERS_EMAIL: "jobs@x.test" });
    const { container } = render(await Careers());
    expect(screen.getByRole("link", { name: /Apply for Designer by email/ }).getAttribute("href")).toBe("mailto:jobs@x.test?subject=Application%3A%20Designer");
    expect(container.innerHTML).not.toContain("javascript:");
  });
  it("says plainly when there are no roles, and invents none", async () => {
    const { default: Careers } = await load({ NEXT_PUBLIC_CAREERS_ENABLED: "true" });
    render(await Careers());
    expect(screen.getByText(/no open roles listed/i)).toBeTruthy();
    expect(screen.queryAllByRole("heading", { level: 3 })).toHaveLength(0);
    expect(screen.queryByRole("link")).toBeNull(); // no email configured, so nothing to point to
  });
});

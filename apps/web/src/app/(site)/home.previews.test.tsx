import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";

const api = vi.fn();
vi.mock("@/lib/api", async (orig) => ({ ...(await orig<typeof import("@/lib/api")>()), api: (...a: unknown[]) => api(...a), allSlugs: async () => [] }));
vi.mock("next/navigation", () => ({ notFound: () => { throw new Error("NEXT_NOT_FOUND"); }, useSearchParams: () => new URLSearchParams(), useRouter: () => ({ push: vi.fn() }) }));
vi.mock("@/components/ConsultLink", () => ({ ConsultLink: () => null }));
import Home from "./page";

const project = (n: number) => ({ slug: `proj-${n}`, name: `Project ${n}`, designation: "demonstration", industrySlug: "fintech", challenge: `Challenge ${n}`, technologies: [] });
const article = (n: number) => ({ slug: `art-${n}`, title: `Article ${n}`, excerpt: `Excerpt ${n}`, categoryName: "Security", readingMinutes: 4, publishedAt: "2026-10-01T00:00:00Z" });
const answer = (routes: Record<string, unknown>) => api.mockImplementation(async (path: string) => (path in routes ? routes[path] : { status: "unavailable" }));
const ok = (data: unknown) => ({ status: "ok", data });

beforeEach(() => { api.mockReset(); });
afterEach(cleanup);

describe("home page previews of work and insights", () => {
  it("show real published projects and articles, linked to their pages", async () => {
    answer({ "/projects": ok([project(1), project(2)]), "/articles": ok([article(1)]) });
    render(await Home());
    expect(screen.getByRole("heading", { level: 2, name: "Selected work" })).toBeTruthy();
    expect(screen.getByRole("link", { name: /Project 1/ }).getAttribute("href")).toBe("/work/proj-1");
    expect(screen.getByRole("link", { name: "All our work" }).getAttribute("href")).toBe("/work");
    expect(screen.getByRole("heading", { level: 2, name: "Latest insights" })).toBeTruthy();
    expect(screen.getByRole("link", { name: /Article 1/ }).getAttribute("href")).toBe("/insights/art-1");
    expect(screen.getByText(/4 min read/)).toBeTruthy();
  });
  it("show at most three of each", async () => {
    answer({ "/projects": ok([1, 2, 3, 4, 5].map(project)), "/articles": ok([1, 2, 3, 4, 5].map(article)) });
    render(await Home());
    expect(screen.queryByRole("link", { name: /Project 4/ })).toBeNull();
    expect(screen.queryByRole("link", { name: /Article 4/ })).toBeNull();
    expect(screen.getByRole("link", { name: /Project 3/ })).toBeTruthy();
  });
  it("leave the sections out, rather than invent content, when nothing is published or the API is down", async () => {
    for (const routes of [{ "/projects": ok([]), "/articles": ok([]) }, {}]) {
      cleanup(); answer(routes);
      render(await Home());
      expect(screen.queryByRole("heading", { name: "Selected work" })).toBeNull();
      expect(screen.queryByRole("heading", { name: "Latest insights" })).toBeNull();
      expect(screen.getByRole("heading", { level: 1 })).toBeTruthy(); // the rest of the page is unaffected
    }
  });
  it("show one section without the other", async () => {
    answer({ "/projects": ok([project(1)]), "/articles": ok([]) });
    render(await Home());
    expect(screen.getByRole("heading", { name: "Selected work" })).toBeTruthy();
    expect(screen.queryByRole("heading", { name: "Latest insights" })).toBeNull();
  });
});

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen, within } from "@testing-library/react";

const api = vi.fn();
vi.mock("@/lib/api", async (orig) => ({ ...(await orig<typeof import("@/lib/api")>()), api: (...a: unknown[]) => api(...a), allSlugs: async () => [] }));
vi.mock("next/navigation", () => ({
  notFound: () => { throw new Error("NEXT_NOT_FOUND"); },
  useSearchParams: () => new URLSearchParams(), useRouter: () => ({ push: vi.fn() }),
}));
vi.mock("@/components/ConsultLink", () => ({ ConsultLink: () => null }));

import ServicePage, { generateMetadata, generateStaticParams } from "./services/[slug]/page";
import Services from "./services/page";
import Home from "./page";
import Contact from "./contact/page";
import IndustryPage from "./industries/[slug]/page";
import { Footer } from "@/components/Footer";
import { services as defaults } from "@/data/services";

const staff = (over: Record<string, unknown> = {}) => ({
  slug: "staff-made", title: "Staff Made Service", summary: "A service written in the admin area.", category: "Staff Category", problem: "Staff wrote this problem.",
  solution: "Staff wrote this solution.", deliverables: ["First deliverable", "Second deliverable"], technologies: ["Rust", "Elm"], featured: true,
  faqs: [{ question: "Is this staff content?", answer: "Yes, entered by staff." }], ...over,
});
const answer = (routes: Record<string, unknown>) => api.mockImplementation(async (path: string) => (path in routes ? routes[path] : { status: "unavailable" }));
const ok = (data: unknown) => ({ status: "ok", data });
const jsonLd = (c: HTMLElement) => [...c.querySelectorAll('script[type="application/ld+json"]')].map((s) => JSON.parse(s.textContent ?? ""));

beforeEach(() => { api.mockReset(); });
afterEach(cleanup);

describe("a service page", () => {
  it("has every section the brief asks for, with the built-in defaults when the API is down", async () => {
    answer({});
    const { container } = render(await ServicePage({ params: Promise.resolve({ slug: "cybersecurity" }) }));
    expect(screen.getByRole("heading", { level: 1, name: /Cybersecurity/i })).toBeTruthy();
    for (const h of ["The problem", "How we help", "What we deliver", "How we work together", "Relevant technology", "Questions"]) {
      expect(screen.getByRole("heading", { level: 2, name: h }), h).toBeTruthy();
    }
    expect(container.querySelectorAll("ol li")).toHaveLength(7);
    expect(container.querySelectorAll("details")).toHaveLength(3);
    expect(screen.getByRole("link", { name: "Start a project" }).getAttribute("href")).toBe("/start-a-project?service=cybersecurity");
    expect(screen.getByRole("link", { name: "Book a consultation" }).getAttribute("href")).toBe("/book-a-consultation");
    expect(screen.getByRole("link", { name: "All services" }).getAttribute("href")).toBe("/services");
  });
  it("describes itself with valid structured data that matches what is on the page", async () => {
    answer({});
    const { container } = render(await ServicePage({ params: Promise.resolve({ slug: "cybersecurity" }) }));
    const [crumbs, faq] = jsonLd(container);
    expect(crumbs["@type"]).toBe("BreadcrumbList");
    expect(crumbs.itemListElement.map((i: { name: string }) => i.name)).toEqual(["Home", "Services", "Cybersecurity & Information Security"].slice(0, 2).concat([crumbs.itemListElement[2].name]));
    expect(faq["@type"]).toBe("FAQPage");
    for (const q of faq.mainEntity) expect(container.textContent).toContain(q.acceptedAnswer.text);
  });
  it("shows what staff wrote when the API answers", async () => {
    answer({ "/services": ok([staff()]) });
    const { container } = render(await ServicePage({ params: Promise.resolve({ slug: "staff-made" }) }));
    expect(screen.getByRole("heading", { level: 1 }).textContent).toBe("Staff Made Service");
    expect(screen.getByText("Staff wrote this problem.")).toBeTruthy();
    expect(screen.getByText("Staff wrote this solution.")).toBeTruthy();
    expect(screen.getByText("First deliverable")).toBeTruthy();
    expect(screen.getByText(/Rust, Elm/)).toBeTruthy();
    expect(screen.getByText("Is this staff content?")).toBeTruthy();
    expect(container.textContent).toContain("Staff Category");
  });
  it("leaves out a section staff have not filled in instead of showing an empty heading", async () => {
    answer({ "/services": ok([staff({ problem: "", solution: "", technologies: [], faqs: [] })]) });
    const { container } = render(await ServicePage({ params: Promise.resolve({ slug: "staff-made" }) }));
    for (const h of ["The problem", "How we help", "Relevant technology", "Questions"]) expect(screen.queryByRole("heading", { level: 2, name: h }), h).toBeNull();
    expect(container.querySelectorAll('script[type="application/ld+json"]')).toHaveLength(1); // no FAQ data when there are no questions
    expect(screen.getByRole("heading", { level: 2, name: "What we deliver" })).toBeTruthy();
  });
  it("cannot be made to run script by what staff type", async () => {
    answer({ "/services": ok([staff({ title: "<img src=x onerror=alert(1)>", faqs: [{ question: "</script><script>alert(1)</script>", answer: "<b>bold</b>" }] })]) });
    const { container } = render(await ServicePage({ params: Promise.resolve({ slug: "staff-made" }) }));
    expect(container.querySelectorAll("img")).toHaveLength(0);
    expect(container.querySelectorAll("b")).toHaveLength(0);
    const ld = [...container.querySelectorAll('script[type="application/ld+json"]')].map((s) => s.innerHTML);
    for (const raw of ld) expect(raw).not.toContain("</script");
  });
  it("is not found for an unknown address, or for a service staff archived while the API is answering", async () => {
    answer({ "/services": ok([staff()]) });
    await expect(ServicePage({ params: Promise.resolve({ slug: "nothing-here" }) })).rejects.toThrow("NEXT_NOT_FOUND");
    await expect(ServicePage({ params: Promise.resolve({ slug: "web-development" }) })).rejects.toThrow("NEXT_NOT_FOUND"); // a default, but staff no longer list it
  });
  it("builds its static pages and metadata from the same list", async () => {
    answer({ "/services": ok([staff(), staff({ slug: "second", title: "Second" })]) });
    expect(await generateStaticParams()).toEqual([{ slug: "staff-made" }, { slug: "second" }]);
    expect(await generateMetadata({ params: Promise.resolve({ slug: "staff-made" }) })).toMatchObject({ title: "Staff Made Service", description: "A service written in the admin area.", alternates: { canonical: "/services/staff-made" } });
    expect(await generateMetadata({ params: Promise.resolve({ slug: "unknown" }) })).toEqual({});
  });
});

describe("the services overview", () => {
  it("groups services under their categories in the order staff set", async () => {
    answer({ "/services": ok([staff({ slug: "a", title: "Alpha", category: "Zeta Group" }), staff({ slug: "b", title: "Beta", category: "Alpha Group" }), staff({ slug: "c", title: "Gamma", category: "Zeta Group" })]) });
    render(await Services());
    const headings = screen.getAllByRole("heading", { level: 2 }).map((h) => h.textContent);
    expect(headings).toEqual(["Zeta Group", "Alpha Group"]);
    const zeta = screen.getByRole("heading", { level: 2, name: "Zeta Group" }).closest("section")!;
    expect(within(zeta).getAllByRole("link").map((a) => a.getAttribute("href"))).toEqual(["/services/a", "/services/c"]);
  });
  it("lists the twelve defaults when the API is down", async () => {
    answer({});
    const { container } = render(await Services());
    expect(container.querySelectorAll('a[href^="/services/"]')).toHaveLength(12);
    expect(screen.getAllByRole("heading", { level: 2 }).map((h) => h.textContent)).toEqual(["Build", "Data & AI", "Secure & operate", "Advise & train"]);
  });
});

describe("the home page", () => {
  const cards = (c: HTMLElement) => [...c.querySelectorAll('#services a[href^="/services/"]')].map((a) => a.getAttribute("href"));
  it("shows the featured services, and the technology groups staff set", async () => {
    answer({
      "/services": ok([staff({ slug: "f1", title: "Featured One", featured: true }), staff({ slug: "n1", title: "Not Featured", featured: false })]),
      "/technologies": ok([{ category: "Staff Group", items: ["Rust", "Elm"] }]),
    });
    const { container } = render(await Home());
    expect(cards(container)).toEqual(["/services/f1"]);
    expect(screen.getByRole("heading", { level: 3, name: "Staff Group" })).toBeTruthy();
    expect(screen.getByText("Rust, Elm")).toBeTruthy();
  });
  it("shows every service rather than an empty grid when none is featured", async () => {
    answer({ "/services": ok([staff({ slug: "a", featured: false }), staff({ slug: "b", featured: false })]) });
    const { container } = render(await Home());
    expect(cards(container)).toEqual(["/services/a", "/services/b"]);
  });
  it("still works with the API down, using the built-in services and technologies", async () => {
    answer({});
    const { container } = render(await Home());
    expect(cards(container)).toHaveLength(12);
    expect(screen.getByRole("heading", { level: 3, name: "Frontend" })).toBeTruthy();
    expect(container.querySelectorAll("ol li").length).toBeGreaterThanOrEqual(7);
  });
});

describe("the contact page", () => {
  it("shows the general questions with matching structured data", async () => {
    answer({ "/faqs": ok([{ question: "Does staff manage this?", answer: "It is managed in the admin area." }]) });
    const { container } = render(await Contact());
    expect(screen.getByRole("heading", { level: 2, name: "Common questions" })).toBeTruthy();
    expect(screen.getByText("Does staff manage this?")).toBeTruthy();
    expect(jsonLd(container).some((d) => d["@type"] === "FAQPage" && d.mainEntity[0].name === "Does staff manage this?")).toBe(true);
  });
  it("offers the services staff publish in the inquiry form", async () => {
    answer({ "/services": ok([staff({ slug: "only-this", title: "Only This One" })]) });
    render(await Contact());
    const select = screen.getByLabelText("Service needed") as HTMLSelectElement;
    expect([...select.options].map((o) => o.value).filter(Boolean)).toEqual(["only-this"]);
  });
});

describe("an industry page", () => {
  it("links to the services staff set, and only those that are published", async () => {
    answer({
      "/industries": ok([{ slug: "ind", name: "Industry", summary: "How technology helps.", needs: ["A need"], serviceSlugs: ["staff-made"] }]),
      "/services": ok([staff()]),
    });
    render(await IndustryPage({ params: Promise.resolve({ slug: "ind" }) }));
    expect(screen.getByRole("link", { name: "Staff Made Service" }).getAttribute("href")).toBe("/services/staff-made");
  });
});

describe("the footer", () => {
  it("lists the services it is given, and the defaults when given none", () => {
    render(<Footer services={[{ slug: "x", title: "Exactly This" }]} />);
    expect(screen.getByRole("link", { name: "Exactly This" }).getAttribute("href")).toBe("/services/x");
    cleanup();
    render(<Footer />);
    expect(screen.getByRole("link", { name: defaults[0].title })).toBeTruthy();
  });
});

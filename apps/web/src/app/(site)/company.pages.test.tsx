import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";

const api = vi.fn();
vi.mock("@/lib/api", async (orig) => ({ ...(await orig<typeof import("@/lib/api")>()), api: (...a: unknown[]) => api(...a), allSlugs: async () => [] }));
vi.mock("next/navigation", () => ({ notFound: () => { throw new Error("NEXT_NOT_FOUND"); }, useSearchParams: () => new URLSearchParams(), useRouter: () => ({ push: vi.fn() }), usePathname: () => "/" }));
vi.mock("next/font/google", () => ({ Inter: () => ({ className: "", variable: "" }), Space_Grotesk: () => ({ className: "", variable: "" }) }));

const saved = { email: "saved@example.com", phone: "+254 700 000000", address: "1 Example Road\nMombasa", social: { linkedin: "https://www.linkedin.com/company/saved", github: "", x: "" } };
const answer = (company: unknown) => api.mockImplementation(async (path: string) => (path === "/site/company" && company ? { status: "ok", data: company } : { status: "unavailable" }));

async function load(env: Record<string, string> = {}) {
  vi.resetModules();
  for (const k of ["NEXT_PUBLIC_CONTACT_EMAIL", "NEXT_PUBLIC_CONTACT_PHONE", "NEXT_PUBLIC_SOCIAL_LINKEDIN", "NEXT_PUBLIC_SOCIAL_GITHUB", "NEXT_PUBLIC_SOCIAL_X"]) vi.stubEnv(k, env[k] ?? "");
  const [contact, terms, privacy, layout, footer, content] = await Promise.all([import("./contact/page"), import("./terms/page"), import("./privacy/page"), import("../layout"), import("@/components/Footer"), import("@/lib/siteContent")]);
  return { Contact: contact.default, Terms: terms.default, Privacy: privacy.default, RootLayout: layout.default, Footer: footer.Footer, getCompany: content.getCompany };
}
beforeEach(() => { api.mockReset(); });
afterEach(() => { cleanup(); vi.unstubAllEnvs(); });

describe("company details on the public site", () => {
  it("show what staff saved on the contact page, with the address on its own lines", async () => {
    answer(saved);
    const { Contact } = await load({ NEXT_PUBLIC_CONTACT_EMAIL: "env@example.com" });
    const { container } = render(await Contact());
    expect(screen.getByRole("link", { name: "saved@example.com" }).getAttribute("href")).toBe("mailto:saved@example.com");
    expect(container.textContent).toContain("+254 700 000000");
    expect(container.textContent).toMatch(/Address: 1 Example Road\s*Mombasa/);
    expect(screen.getByRole("link", { name: /linkedin.com\/company\/saved/ })).toBeTruthy();
    expect(container.textContent).not.toContain("env@example.com");
  });
  it("fall back to the deployment settings, field by field, for anything staff left empty", async () => {
    answer({ ...saved, email: "", phone: "" });
    const { Contact } = await load({ NEXT_PUBLIC_CONTACT_EMAIL: "env@example.com", NEXT_PUBLIC_CONTACT_PHONE: "+1 555 0100" });
    const { container } = render(await Contact());
    expect(screen.getByRole("link", { name: "env@example.com" })).toBeTruthy();
    expect(container.textContent).toContain("+1 555 0100");
    expect(container.textContent).toContain("1 Example Road"); // saved address still used
  });
  it("use the deployment settings alone when the API is unavailable", async () => {
    answer(null);
    const { Contact } = await load({ NEXT_PUBLIC_CONTACT_EMAIL: "env@example.com" });
    render(await Contact());
    expect(screen.getByRole("link", { name: "env@example.com" })).toBeTruthy();
  });
  it("show no contact block at all when nothing is configured anywhere", async () => {
    answer(null);
    const { Contact } = await load();
    const { container } = render(await Contact());
    expect(container.textContent).not.toMatch(/Email:|Phone:|Address:/);
  });
  it("put the saved email in the Terms and the Privacy Policy, and keep the registered address as a to-do", async () => {
    answer(saved);
    const { Terms, Privacy } = await load();
    const t = render(await Terms());
    expect(t.container.textContent).toContain("Questions about these terms: saved@example.com.");
    cleanup();
    const p = render(await Privacy());
    expect(p.container.textContent).toContain("Contact: saved@example.com.");
    expect(p.container.textContent).toContain("[to be completed by"); // the REGISTERED address is a legal matter, not the contact address
  });
  it("show them in the footer, and an empty footer when none are set", async () => {
    answer(saved);
    const a = await load();
    const company = await a.getCompany();
    render(<a.Footer company={company} />);
    expect(screen.getByRole("link", { name: "saved@example.com" })).toBeTruthy();
    expect(screen.getByText(/1 Example Road/)).toBeTruthy();
    cleanup();
    const b = await load();
    render(<b.Footer company={{ social: {} }} />);
    expect(screen.queryByRole("link", { name: /@/ })).toBeNull();
  });
  it("describe the organisation to search engines using the saved details, and nothing harmful", async () => {
    answer({ ...saved, social: { linkedin: "javascript:alert(1)", github: "https://github.com/saved", x: "" } });
    const { RootLayout } = await load();
    const { container } = render(await RootLayout({ children: <p>page</p> }));
    const org = JSON.parse([...container.querySelectorAll('script[type="application/ld+json"]')].map((s) => s.textContent ?? "").find((t) => t.includes("Organization")) ?? "[]");
    const o = Array.isArray(org) ? org.find((x: { "@type": string }) => x["@type"] === "Organization") : org;
    expect(o.email).toBe("saved@example.com");
    expect(o.telephone).toBe("+254 700 000000");
    expect(o.address).toEqual({ "@type": "PostalAddress", streetAddress: "1 Example Road, Mombasa" });
    expect(o.sameAs).toEqual(["https://github.com/saved"]);
    expect(container.innerHTML).not.toContain("javascript:");
  });
});

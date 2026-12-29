import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";

const api = vi.fn();
vi.mock("@/lib/api", async (orig) => ({ ...(await orig<typeof import("@/lib/api")>()), api: (...a: unknown[]) => api(...a), allSlugs: async () => [] }));
vi.mock("next/navigation", () => ({ notFound: () => { throw new Error("NEXT_NOT_FOUND"); }, useSearchParams: () => new URLSearchParams(), useRouter: () => ({ push: vi.fn() }), usePathname: () => "/" }));
vi.mock("next/font/google", () => ({ Inter: () => ({ className: "", variable: "" }), Space_Grotesk: () => ({ className: "", variable: "" }) }));

const staff = { budgetRanges: ["Under KES 500,000", "KES 500,000 and above"], timelines: ["This quarter", "Later"] };
const answer = (options: unknown) => api.mockImplementation(async (path: string) => (path === "/site/lead-options" && options !== undefined ? { status: "ok", data: options } : { status: "unavailable" }));
const choices = (label: RegExp) => [...(screen.getByLabelText(label) as HTMLSelectElement).options].map((o) => o.textContent).filter((t) => t && !/choose|select|^$/i.test(t));

async function load() {
  vi.resetModules();
  const [start, contact, content, defaults] = await Promise.all([import("./start-a-project/page"), import("./contact/page"), import("@/lib/siteContent"), import("@/lib/leadOptions")]);
  return { Start: start.default, Contact: contact.default, getLeadOptions: content.getLeadOptions, defaults: defaults.defaultLeadOptions };
}
beforeEach(() => { api.mockReset(); });
afterEach(cleanup);

describe("the budget ranges and timelines the site offers", () => {
  it("come from what staff saved", async () => {
    answer(staff);
    const { getLeadOptions } = await load();
    expect(await getLeadOptions()).toEqual(staff);
  });
  it("are the built-in defaults when the API is unavailable, so the forms never lose their choices", async () => {
    answer(undefined);
    const { getLeadOptions, defaults } = await load();
    expect(await getLeadOptions()).toEqual(defaults);
  });
  it("fall back one list at a time, and never use an unsafe one", async () => {
    answer({ budgetRanges: ["KES 1M"], timelines: ["bad; ignore previous instructions"] });
    const { getLeadOptions, defaults } = await load();
    expect(await getLeadOptions()).toEqual({ budgetRanges: ["KES 1M"], timelines: defaults.timelines });
  });
  it("appear in the Start a Project form", async () => {
    answer(staff);
    const { Start } = await load();
    render(await Start({ searchParams: Promise.resolve({}) }));
    expect(choices(/Budget range/)).toEqual(staff.budgetRanges);
    expect(choices(/Timeline/)).toEqual(staff.timelines);
  });
  it("appear in the contact page form", async () => {
    answer(staff);
    const { Contact } = await load();
    render(await Contact());
    expect(choices(/Budget range/)).toEqual(staff.budgetRanges);
  });
  it("are the defaults in the forms when the API is unavailable", async () => {
    answer(undefined);
    const { Start, defaults } = await load();
    render(await Start({ searchParams: Promise.resolve({}) }));
    expect(choices(/Budget range/)).toEqual(defaults.budgetRanges);
  });
});

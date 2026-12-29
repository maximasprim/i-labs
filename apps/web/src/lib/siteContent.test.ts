import { beforeEach, describe, expect, it, vi } from "vitest";

const api = vi.fn();
vi.mock("@/lib/api", async (orig) => ({ ...(await orig<typeof import("@/lib/api")>()), api: (...a: unknown[]) => api(...a) }));

import { services as defaultServices } from "@/data/services";
import { industries as defaultIndustries } from "@/data/industries";
import { generalFaqs } from "@/data/faqs";
import { technologyGroups } from "@/data/technologies";
import { getGeneralFaqs, getIndustries, getIndustry, getService, getServices, getTechnologyGroups, groupByCategory } from "./siteContent";

const apiService = { slug: "from-api", title: "From the API", summary: "Edited by staff in the admin area.", category: "Staff Cat", problem: "P", solution: "S",
  deliverables: ["D1", "D2"], technologies: ["T1"], featured: false, faqs: [{ question: "Q?", answer: "A." }] };

beforeEach(() => { api.mockReset(); });

describe("services", () => {
  it("shows what staff manage, in the site's own shape", async () => {
    api.mockResolvedValue({ status: "ok", data: [apiService] });
    const got = await getServices();
    expect(got).toEqual([{ slug: "from-api", title: "From the API", summary: "Edited by staff in the admin area.", category: "Staff Cat", problem: "P", solution: "S",
      items: ["D1", "D2"], tech: ["T1"], faqs: [{ question: "Q?", answer: "A." }], featured: false }]);
    expect(api).toHaveBeenCalledWith("/services");
  });
  it.each([["unavailable", { status: "unavailable" }], ["not found", { status: "notfound" }], ["an empty list", { status: "ok", data: [] }], ["something that is not a list", { status: "ok", data: { oops: 1 } }]])(
    "falls back to the built-in defaults when the API gives %s", async (_n, answer) => {
      api.mockResolvedValue(answer);
      expect(await getServices()).toBe(defaultServices);
    });
  it("looks one up by address, and an archived or unknown one is simply not there", async () => {
    api.mockResolvedValue({ status: "ok", data: [apiService] });
    expect((await getService("from-api"))?.title).toBe("From the API");
    // the defaults are NOT used when the API answered: a service staff archived stays gone
    expect(await getService("web-development")).toBeUndefined();
  });
  it("with the API down, every default service can still be found", async () => {
    api.mockResolvedValue({ status: "unavailable" });
    for (const s of defaultServices) expect((await getService(s.slug))?.title).toBe(s.title);
  });
});

describe("industries", () => {
  it("maps the API's names to the site's", async () => {
    api.mockResolvedValue({ status: "ok", data: [{ slug: "i", name: "Industry", summary: "How technology helps.", needs: ["N"], serviceSlugs: ["a", "b"] }] });
    expect(await getIndustries()).toEqual([{ slug: "i", name: "Industry", note: "How technology helps.", needs: ["N"], services: ["a", "b"] }]);
    expect((await getIndustry("i"))?.name).toBe("Industry");
    expect(await getIndustry("nope")).toBeUndefined();
  });
  it("falls back to the defaults when the API is down or empty", async () => {
    api.mockResolvedValue({ status: "unavailable" });
    expect(await getIndustries()).toBe(defaultIndustries);
    api.mockResolvedValue({ status: "ok", data: [] });
    expect(await getIndustries()).toBe(defaultIndustries);
  });
});

describe("questions and technology", () => {
  it("returns the API's general questions, or the defaults", async () => {
    api.mockResolvedValue({ status: "ok", data: [{ question: "Q1?", answer: "A1." }] });
    expect(await getGeneralFaqs()).toEqual([{ question: "Q1?", answer: "A1." }]);
    api.mockResolvedValue({ status: "unavailable" });
    expect(await getGeneralFaqs()).toBe(generalFaqs);
  });
  it("maps the catalogue groups, or falls back", async () => {
    api.mockResolvedValue({ status: "ok", data: [{ category: "Group", items: ["X", "Y"] }] });
    expect(await getTechnologyGroups()).toEqual([{ group: "Group", items: ["X", "Y"] }]);
    api.mockResolvedValue({ status: "ok", data: [] });
    expect(await getTechnologyGroups()).toBe(technologyGroups);
  });
});

describe("groupByCategory", () => {
  const svc = (slug: string, category: string) => ({ ...defaultServices[0], slug, category });
  it("keeps the order the API gave, grouping each category where it first appears", () => {
    // "Secure" comes first from the API, so it must stay first even though "Build" sorts before it alphabetically
    const g = groupByCategory([svc("a", "Secure"), svc("b", "Secure"), svc("c", "Build"), svc("d", "Secure")]);
    expect(g.map((x) => x.category)).toEqual(["Secure", "Build"]);
    expect(g[0].services.map((s) => s.slug)).toEqual(["a", "b", "d"]);
    expect(g[1].services.map((s) => s.slug)).toEqual(["c"]);
  });
  it("copes with nothing", () => expect(groupByCategory([])).toEqual([]));
});

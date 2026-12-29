import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";

const { push, refresh } = vi.hoisted(() => ({ push: vi.fn(), refresh: vi.fn() }));
vi.mock("next/navigation", () => ({ useRouter: () => ({ push, refresh }) }));
import { EntityForm } from "./EntityForm";
import { entities } from "@/lib/admin/entities";

beforeAll(() => {
  HTMLDialogElement.prototype.showModal = function () { this.setAttribute("open", ""); };
  HTMLDialogElement.prototype.close = function () { this.removeAttribute("open"); this.dispatchEvent(new Event("close")); };
});

const PIC = { id: "0f8e1a2b-3c4d-4e5f-8a9b-0c1d2e3f4a5b", name: "team.jpg", alt: "The team in Nairobi", kind: "jpeg", size: 1000, width: 40, height: 30, url: "/media/0f8e1a2b-3c4d-4e5f-8a9b-0c1d2e3f4a5b", uploadedBy: "Amina", createdAt: "2026-11-01T09:00:00Z" };
const fetchMock = vi.fn();
const reply = (status: number, body: unknown) => ({ ok: status < 400, status, json: async () => body });
beforeEach(() => {
  push.mockClear(); refresh.mockClear();
  fetchMock.mockReset().mockImplementation(async (url: string) => (url.startsWith("/api/admin/media") ? reply(200, { data: [PIC], meta: { page: 1, pageSize: 12, total: 1 } }) : reply(201, { data: { id: "new" } })));
  vi.stubGlobal("fetch", fetchMock);
});
afterEach(() => { cleanup(); vi.unstubAllGlobals(); });

const blank = (key: keyof typeof entities) => Object.fromEntries(entities[key].fields.map((f) => [f.name, entities[key].defaults[f.name] ?? ""]));
async function choose(u: ReturnType<typeof userEvent.setup>, field: HTMLElement) {
  await u.click(within(field.parentElement as HTMLElement).getByRole("button", { name: "Add from the picture library" }));
  await u.click(await screen.findByRole("button", { name: /Use team.jpg/ }));
}
const sentPayload = () => JSON.parse(fetchMock.mock.calls.find((c) => !String(c[0]).startsWith("/api/admin/media"))![1].body);

describe("pictures from the library in the editors", () => {
  it("adds a line to a project's images, keeping what was already there, and sends it as an image", async () => {
    const u = userEvent.setup();
    render(<EntityForm entityKey="projects" initial={{ ...blank("projects"), name: "Portal", images: "https://example.com/a.png | First picture" }} />);
    const box = screen.getByLabelText("Images") as HTMLTextAreaElement;
    await choose(u, box);
    expect(box.value).toBe("https://example.com/a.png | First picture\n/media/0f8e1a2b-3c4d-4e5f-8a9b-0c1d2e3f4a5b | The team in Nairobi");
    await u.click(screen.getByRole("button", { name: /Create project/ }));
    await waitFor(() => expect(fetchMock.mock.calls.some((c) => !String(c[0]).startsWith("/api/admin/media"))).toBe(true));
    expect(sentPayload().images).toEqual([{ url: "https://example.com/a.png", alt: "First picture" }, { url: PIC.url, alt: "The team in Nairobi" }]);
  });

  it("fills a product's images and its logo", async () => {
    const u = userEvent.setup();
    render(<EntityForm entityKey="products" initial={blank("products")} />);
    await choose(u, screen.getByLabelText("Images"));
    await choose(u, screen.getByLabelText("Logo"));
    expect((screen.getByLabelText("Images") as HTMLTextAreaElement).value).toBe(`${PIC.url} | ${PIC.alt}`);
    expect((screen.getByLabelText("Logo") as HTMLInputElement).value).toBe(PIC.url);
  });

  it("puts a picture in an article where the cursor is, as its own paragraph", async () => {
    const u = userEvent.setup();
    render(<EntityForm entityKey="articles" initial={{ ...blank("articles"), title: "Launch", bodyMd: "First paragraph. Second paragraph." }} />);
    const body = screen.getByLabelText("Article (Markdown)") as HTMLTextAreaElement;
    body.focus(); body.setSelectionRange(16, 16); // after "First paragraph."
    await choose(u, body);
    expect(body.value).toBe(`First paragraph.\n\n![The team in Nairobi](${PIC.url})\n\n Second paragraph.`);
    await waitFor(() => expect(document.activeElement).toBe(body)); // back where the writer was
    await u.click(screen.getByRole("button", { name: /Create article/ }));
    await waitFor(() => expect(fetchMock.mock.calls.some((c) => !String(c[0]).startsWith("/api/admin/media"))).toBe(true));
    expect(sentPayload().bodyMd).toContain(`![The team in Nairobi](${PIC.url})`);
  });

  it("offers the button only where a picture makes sense", () => {
    for (const key of ["projects", "products", "articles"] as const) {
      const { unmount } = render(<EntityForm entityKey={key} initial={blank(key)} />);
      expect(screen.getAllByRole("button", { name: "Add from the picture library" }).length).toBeGreaterThan(0);
      unmount();
    }
    for (const key of ["services", "industries", "faqs", "technologies"] as const) {
      const { unmount } = render(<EntityForm entityKey={key} initial={blank(key)} />);
      expect(screen.queryByRole("button", { name: "Add from the picture library" })).toBeNull();
      unmount();
    }
  });

  it("still lets a person type an https link by hand", async () => {
    const u = userEvent.setup();
    render(<EntityForm entityKey="products" initial={blank("products")} />);
    await u.type(screen.getByLabelText("Logo"), "https://example.com/logo.png");
    expect((screen.getByLabelText("Logo") as HTMLInputElement).value).toBe("https://example.com/logo.png");
  });
});

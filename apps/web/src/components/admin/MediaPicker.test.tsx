import { afterEach, beforeAll, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MediaPicker } from "./MediaPicker";
import type { MediaItem } from "@/lib/admin/media";

// jsdom has no modal dialog: give it the two methods the browser provides.
beforeAll(() => {
  HTMLDialogElement.prototype.showModal = function () { this.setAttribute("open", ""); };
  HTMLDialogElement.prototype.close = function () { this.removeAttribute("open"); this.dispatchEvent(new Event("close")); };
});

const pic = (n: number, over: Partial<MediaItem> = {}): MediaItem => ({ id: `00000000-0000-4000-8000-00000000000${n}`, name: `photo-${n}.jpg`, alt: `Description ${n}`, kind: "jpeg", size: 1000, width: 40, height: 30, url: `/media/00000000-0000-4000-8000-00000000000${n}`, uploadedBy: "Amina", createdAt: "2026-11-01T09:00:00Z", ...over });
const fetchMock = vi.fn();
const reply = (status: number, body: unknown) => ({ ok: status < 400, status, json: async () => body });
beforeEach(() => { fetchMock.mockReset().mockResolvedValue(reply(200, { data: [pic(1), pic(2)], meta: { page: 1, pageSize: 12, total: 2 } })); vi.stubGlobal("fetch", fetchMock); });
afterEach(() => { cleanup(); vi.unstubAllGlobals(); });

async function open(onPick = vi.fn()) {
  const u = userEvent.setup();
  render(<MediaPicker onPick={onPick} />);
  await u.click(screen.getByRole("button", { name: "Add from the picture library" }));
  return { u, onPick, dialog: await screen.findByRole("dialog", { name: "Choose a picture" }) };
}
const lastUrl = () => new URL(`http://x${fetchMock.mock.calls.at(-1)![0]}`);

describe("the picture picker", () => {
  it("opens a dialog listing the pictures with their names and descriptions", async () => {
    const { dialog } = await open();
    expect(await within(dialog).findByRole("button", { name: "Use photo-1.jpg: Description 1" })).toBeTruthy();
    expect(within(dialog).getByRole("button", { name: "Use photo-2.jpg: Description 2" })).toBeTruthy();
    expect(fetchMock.mock.calls[0][0]).toMatch(/^\/api\/admin\/media\?/);
    expect(lastUrl().searchParams.get("page")).toBe("1");
    expect(lastUrl().searchParams.get("pageSize")).toBe("12");
  });

  it("hands the chosen picture over and closes", async () => {
    const { u, onPick, dialog } = await open();
    await u.click(await within(dialog).findByRole("button", { name: /Use photo-2.jpg/ }));
    expect(onPick).toHaveBeenCalledTimes(1);
    expect(onPick.mock.calls[0][0]).toMatchObject({ id: pic(2).id, url: pic(2).url, alt: "Description 2" });
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  });

  it("closes without choosing", async () => {
    const { u, onPick } = await open();
    await u.click(screen.getByRole("button", { name: "Close" }));
    expect(onPick).not.toHaveBeenCalled();
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
  });

  it("searches, starting again from the first page", async () => {
    const { u, dialog } = await open();
    await within(dialog).findByRole("button", { name: /photo-1/ });
    await u.type(within(dialog).getByLabelText("Search by name or description"), "team");
    await waitFor(() => expect(lastUrl().searchParams.get("q")).toBe("team"));
    expect(lastUrl().searchParams.get("page")).toBe("1");
  });

  it("goes back to the first page when the search changes after paging", async () => {
    fetchMock.mockResolvedValue(reply(200, { data: [pic(1), pic(2)], meta: { page: 1, pageSize: 12, total: 30 } }));
    const { u, dialog } = await open();
    await within(dialog).findByRole("button", { name: /photo-1/ });
    await u.click(within(dialog).getByRole("button", { name: "Show more" }));
    await waitFor(() => expect(lastUrl().searchParams.get("page")).toBe("2"));
    await u.type(within(dialog).getByLabelText("Search by name or description"), "t");
    await waitFor(() => expect(lastUrl().searchParams.get("q")).toBe("t"));
    expect(lastUrl().searchParams.get("page")).toBe("1"); // page 2 of a different search would show the wrong pictures
  });

  it("shows more pictures after the first twelve, adding to the list", async () => {
    fetchMock.mockResolvedValueOnce(reply(200, { data: [pic(1), pic(2)], meta: { page: 1, pageSize: 12, total: 3 } })).mockResolvedValueOnce(reply(200, { data: [pic(3)], meta: { page: 2, pageSize: 12, total: 3 } }));
    const { u, dialog } = await open();
    await within(dialog).findByRole("button", { name: /photo-1/ });
    await u.click(within(dialog).getByRole("button", { name: "Show more" }));
    await within(dialog).findByRole("button", { name: /photo-3/ });
    expect(within(dialog).getByRole("button", { name: /photo-1/ })).toBeTruthy(); // earlier ones stay
    expect(lastUrl().searchParams.get("page")).toBe("2");
    expect(within(dialog).queryByRole("button", { name: "Show more" })).toBeNull(); // all shown
  });

  it("points to the library when it is empty, and says so when a search finds nothing", async () => {
    fetchMock.mockResolvedValue(reply(200, { data: [], meta: { page: 1, pageSize: 12, total: 0 } }));
    const { u, dialog } = await open();
    expect((await within(dialog).findByRole("link", { name: "Add some in the library" })).getAttribute("href")).toBe("/admin/media");
    await u.type(within(dialog).getByLabelText("Search by name or description"), "x");
    expect(await within(dialog).findByText("No pictures match this search.")).toBeTruthy();
  });

  it.each([
    [503, /needs file storage/],
    [403, /do not have access/],
    [500, /could not be loaded/],
  ])("explains a %i answer in plain words", async (status, text) => {
    fetchMock.mockResolvedValue(reply(status, { error: { code: "x", message: "internal detail" } }));
    const { dialog } = await open();
    const alert = await within(dialog).findByRole("alert");
    expect(alert.textContent).toMatch(text);
    expect(alert.textContent).not.toMatch(/internal detail/);
  });

  it("explains a lost connection", async () => {
    fetchMock.mockRejectedValue(new TypeError("Failed to fetch"));
    const { dialog } = await open();
    expect((await within(dialog).findByRole("alert")).textContent).toMatch(/Check your connection/);
  });

  it("starts fresh each time it is opened", async () => {
    const { u, dialog } = await open();
    await u.type(within(dialog).getByLabelText("Search by name or description"), "old");
    await u.click(screen.getByRole("button", { name: "Close" }));
    await u.click(screen.getByRole("button", { name: "Add from the picture library" }));
    const again = await screen.findByRole("dialog");
    expect((within(again).getByLabelText("Search by name or description") as HTMLInputElement).value).toBe("");
  });

  it("shows pictures as decoration, since the button already says what each one is", async () => {
    const { dialog } = await open();
    await within(dialog).findByRole("button", { name: /photo-1/ });
    for (const img of dialog.querySelectorAll("img")) expect(img.getAttribute("alt")).toBe("");
  });
});

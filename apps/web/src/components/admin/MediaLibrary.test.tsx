import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";

const { refresh } = vi.hoisted(() => ({ refresh: vi.fn() }));
vi.mock("next/navigation", () => ({ useRouter: () => ({ refresh, push: vi.fn() }) }));
import { MediaLibrary } from "./MediaLibrary";
import type { MediaItem } from "@/lib/admin/media";

const MAX = 4 * 1024 * 1024;
const pic = (n: number, over: Partial<MediaItem> = {}): MediaItem => ({ id: `00000000-0000-4000-8000-00000000000${n}`, name: `photo-${n}.jpg`, alt: `Description ${n}`, kind: "jpeg", size: 2048, width: 40, height: 30, url: `/media/00000000-0000-4000-8000-00000000000${n}`, uploadedBy: "Amina Otieno", createdAt: "2026-11-01T09:00:00Z", ...over });
const fetchMock = vi.fn();
const reply = (status: number, body: unknown) => ({ ok: status < 400, status, json: async () => body });
const writeText = vi.fn();
beforeEach(() => {
  refresh.mockClear(); writeText.mockReset().mockResolvedValue(undefined);
  fetchMock.mockReset().mockResolvedValue(reply(201, { data: { name: "new.png" } }));
  vi.stubGlobal("fetch", fetchMock);
  Object.defineProperty(navigator, "clipboard", { value: { writeText }, configurable: true });
});
afterEach(() => { cleanup(); vi.unstubAllGlobals(); });

const png = (name = "new.png", size = 100) => new File([new Uint8Array(size)], name, { type: "image/png" });
const user = () => userEvent.setup({ applyAccept: false });
// userEvent.setup() installs its own clipboard, so the spy goes in after it.
const spyOnClipboard = () => Object.defineProperty(navigator, "clipboard", { value: { writeText }, configurable: true });
const add = () => within(screen.getByRole("form", { name: "Add a picture" }));

async function fillAndSend(u: ReturnType<typeof userEvent.setup>, file = png(), alt = "A new team photo") {
  await u.upload(add().getByLabelText("Picture"), file);
  await u.type(add().getByLabelText(/Description/), alt);
  await u.click(add().getByRole("button", { name: "Add picture" }));
}

describe("adding a picture", () => {
  it("sends the description and the file with the anti-forgery header, then refreshes and resets", async () => {
    const u = user();
    render(<MediaLibrary items={[]} maxBytes={MAX} />);
    await fillAndSend(u);
    await waitFor(() => expect(refresh).toHaveBeenCalled());
    const [url, init] = fetchMock.mock.calls[0];
    expect(url).toBe("/api/admin/media");
    expect(init.method).toBe("POST");
    expect(init.headers["X-Requested-With"]).toBe("pm-admin");
    expect(init.headers["Content-Type"]).toBeUndefined(); // the browser sets the form boundary itself
    expect((init.body as FormData).get("alt")).toBe("A new team photo");
    expect((init.body as FormData).get("file")).toBeInstanceOf(File);
    expect(screen.getByText("new.png was added.")).toBeTruthy();
    expect((add().getByLabelText(/Description/) as HTMLInputElement).value).toBe("");
  });

  it("checks before sending: no picture, a short description, the wrong type, too large", async () => {
    const u = user();
    render(<MediaLibrary items={[]} maxBytes={MAX} />);
    await u.click(add().getByRole("button", { name: "Add picture" }));
    expect(add().getByText("Choose a picture.")).toBeTruthy();
    expect(add().getByText(/Describe the picture in 3 to 200/)).toBeTruthy();
    await u.upload(add().getByLabelText("Picture"), png("diagram.svg"));
    expect(add().getByText(/Only PNG and JPEG/)).toBeTruthy();
    await u.upload(add().getByLabelText("Picture"), png("big.png", MAX + 1));
    expect(add().getByText("That picture is larger than 4 MB.")).toBeTruthy();
    expect(fetchMock).not.toHaveBeenCalled();
    expect(add().getByLabelText("Picture").getAttribute("aria-invalid")).toBe("true");
  });

  it("will not send a picture that fails the checks even if the button is pressed anyway", async () => {
    const u = user();
    render(<MediaLibrary items={[]} maxBytes={MAX} />);
    await u.upload(add().getByLabelText("Picture"), png("diagram.svg"));
    await u.type(add().getByLabelText(/Description/), "A perfectly good description");
    await u.click(add().getByRole("button", { name: "Add picture" }));
    expect(add().getByText(/Only PNG and JPEG/)).toBeTruthy();
    expect(fetchMock).not.toHaveBeenCalled();
    await u.upload(add().getByLabelText("Picture"), png("big.png", MAX + 1));
    await u.click(add().getByRole("button", { name: "Add picture" }));
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it("puts the server's complaints on the right field", async () => {
    const u = user();
    fetchMock.mockResolvedValue(reply(422, { error: { code: "validation_failed", message: "Some fields need attention.", fields: { file: "That file's content does not match a PNG." } } }));
    render(<MediaLibrary items={[]} maxBytes={MAX} />);
    await fillAndSend(u);
    expect(await add().findByText("That file's content does not match a PNG.")).toBeTruthy();
    expect(refresh).not.toHaveBeenCalled();
    fetchMock.mockResolvedValue(reply(422, { error: { code: "validation_failed", message: "Some fields need attention.", fields: { alt: "Describe the picture better." } } }));
    await u.click(add().getByRole("button", { name: "Add picture" }));
    expect(await add().findByText("Describe the picture better.")).toBeTruthy();
  });

  it.each([[503, "File storage is not configured."], [413, "That picture is larger than 4 MB."]])("shows a %i answer", async (status, message) => {
    const u = user();
    fetchMock.mockResolvedValue(reply(status, { error: { code: "x", message } }));
    render(<MediaLibrary items={[]} maxBytes={MAX} />);
    await fillAndSend(u);
    expect(await screen.findByText(message)).toBeTruthy();
  });

  it("explains a lost connection", async () => {
    const u = user();
    fetchMock.mockRejectedValue(new TypeError("Failed to fetch"));
    render(<MediaLibrary items={[]} maxBytes={MAX} />);
    await fillAndSend(u);
    expect(await screen.findByText(/Could not reach the server/)).toBeTruthy();
  });

  it("does not send twice while working", async () => {
    const u = user();
    let finish!: (v: unknown) => void;
    fetchMock.mockImplementation(() => new Promise((r) => { finish = r; }));
    render(<MediaLibrary items={[]} maxBytes={MAX} />);
    await fillAndSend(u);
    expect((add().getByRole("button", { name: "Working…" }) as HTMLButtonElement).disabled).toBe(true);
    finish(reply(201, { data: { name: "x.png" } }));
    await waitFor(() => expect(refresh).toHaveBeenCalled());
    expect(fetchMock).toHaveBeenCalledTimes(1);
  });
});

describe("the pictures", () => {
  it("shows each with its description, size and who added it, and the description as plain text", () => {
    render(<MediaLibrary items={[pic(1), pic(2, { name: "<img src=x onerror=alert(1)>.png", alt: "<b>bold</b> text" })]} maxBytes={MAX} />);
    const list = within(screen.getByRole("list", { name: "Pictures" }));
    expect(list.getByAltText("Description 1").getAttribute("src")).toBe(pic(1).url);
    expect(list.getAllByText(/JPEG · 40×30 · 2 KB · Amina Otieno/)).toHaveLength(2);
    expect(list.getByText("<img src=x onerror=alert(1)>.png")).toBeTruthy();
    expect(list.getByText("<b>bold</b> text", { selector: "p" })).toBeTruthy();
    expect(document.querySelectorAll("b").length).toBe(0);
  });
  it("says so when there are none", () => {
    render(<MediaLibrary items={[]} maxBytes={MAX} />);
    expect(screen.getByText("There are no pictures yet.")).toBeTruthy();
  });

  it("copies Markdown for an article and an image line for portfolio and product lists", async () => {
    const u = user(); spyOnClipboard();
    render(<MediaLibrary items={[pic(1, { alt: "Team [Nairobi]" })]} maxBytes={MAX} />);
    await u.click(screen.getByRole("button", { name: "Copy article text for photo-1.jpg" }));
    expect(writeText).toHaveBeenLastCalledWith(`![Team \\[Nairobi\\]](${pic(1).url})`);
    expect(screen.getByText("Copied the article text.")).toBeTruthy();
    await u.click(screen.getByRole("button", { name: "Copy image line for photo-1.jpg" }));
    expect(writeText).toHaveBeenLastCalledWith(`${pic(1).url} | Team [Nairobi]`);
  });

  it("shows the text to copy by hand when the browser refuses", async () => {
    const u = user(); spyOnClipboard();
    writeText.mockRejectedValue(new Error("denied"));
    render(<MediaLibrary items={[pic(1)]} maxBytes={MAX} />);
    await u.click(screen.getByRole("button", { name: "Copy image line for photo-1.jpg" }));
    const box = await screen.findByLabelText(/did not allow copying/);
    expect((box as HTMLInputElement).value).toBe(`${pic(1).url} | Description 1`);
    expect((box as HTMLInputElement).readOnly).toBe(true);
  });
});

describe("changing a description", () => {
  it("saves a new description and refreshes", async () => {
    const u = user();
    fetchMock.mockResolvedValue(reply(200, { data: pic(1) }));
    render(<MediaLibrary items={[pic(1)]} maxBytes={MAX} />);
    await u.click(screen.getByRole("button", { name: "Change description of photo-1.jpg" }));
    const box = screen.getByLabelText("Description", { selector: `#alt-${pic(1).id}` });
    await u.clear(box); await u.type(box, "A better description");
    await u.click(screen.getByRole("button", { name: "Save" }));
    await waitFor(() => expect(refresh).toHaveBeenCalled());
    const [url, init] = fetchMock.mock.calls[0];
    expect(url).toBe(`/api/admin/media/${pic(1).id}`);
    expect(init.method).toBe("PATCH");
    expect(init.headers["X-Requested-With"]).toBe("pm-admin");
    expect(JSON.parse(init.body)).toEqual({ alt: "A better description" });
  });
  it("shows the server's reason and keeps the box open when the description is refused", async () => {
    const u = user();
    fetchMock.mockResolvedValue(reply(422, { error: { code: "validation_failed", message: "Some fields need attention.", fields: { alt: "Describe the picture in 3 to 200 characters, for people who cannot see it." } } }));
    render(<MediaLibrary items={[pic(1)]} maxBytes={MAX} />);
    await u.click(screen.getByRole("button", { name: "Change description of photo-1.jpg" }));
    await u.click(screen.getByRole("button", { name: "Save" }));
    expect((await screen.findByRole("alert")).textContent).toMatch(/3 to 200 characters/);
    expect(screen.getByRole("button", { name: "Save" })).toBeTruthy();
    expect(refresh).not.toHaveBeenCalled();
  });
  it("cancels without sending anything", async () => {
    const u = user();
    render(<MediaLibrary items={[pic(1)]} maxBytes={MAX} />);
    await u.click(screen.getByRole("button", { name: "Change description of photo-1.jpg" }));
    await u.click(screen.getByRole("button", { name: "Cancel" }));
    expect(fetchMock).not.toHaveBeenCalled();
    expect(screen.queryByRole("button", { name: "Save" })).toBeNull();
  });
});

describe("erasing a picture", () => {
  it("asks first, then erases and refreshes", async () => {
    const u = user();
    fetchMock.mockResolvedValue(reply(200, { data: { erased: true } }));
    render(<MediaLibrary items={[pic(1)]} maxBytes={MAX} />);
    await u.click(screen.getByRole("button", { name: "Erase photo-1.jpg" }));
    expect(fetchMock).not.toHaveBeenCalled();
    expect(screen.getByRole("group", { name: "Confirm erasing photo-1.jpg" })).toBeTruthy();
    await u.click(screen.getByRole("button", { name: "Yes, erase it" }));
    await waitFor(() => expect(refresh).toHaveBeenCalled());
    expect(fetchMock.mock.calls[0][0]).toBe(`/api/admin/media/${pic(1).id}/erase`);
    expect(fetchMock.mock.calls[0][1].method).toBe("POST");
    expect(fetchMock.mock.calls[0][1].headers["X-Requested-With"]).toBe("pm-admin");
  });
  it("names the page that still shows the picture, and leaves it alone", async () => {
    const u = user();
    fetchMock.mockResolvedValue(reply(409, { error: { code: "media_in_use", message: 'This picture is still used by article "Our Big Launch". Remove it there first, then erase it.' } }));
    render(<MediaLibrary items={[pic(1)]} maxBytes={MAX} />);
    await u.click(screen.getByRole("button", { name: "Erase photo-1.jpg" }));
    await u.click(screen.getByRole("button", { name: "Yes, erase it" }));
    expect((await screen.findByRole("alert")).textContent).toMatch(/Our Big Launch/);
    expect(refresh).not.toHaveBeenCalled();
  });
  it("keeps the picture when the person changes their mind", async () => {
    const u = user();
    render(<MediaLibrary items={[pic(1)]} maxBytes={MAX} />);
    await u.click(screen.getByRole("button", { name: "Erase photo-1.jpg" }));
    await u.click(screen.getByRole("button", { name: "Keep it" }));
    expect(fetchMock).not.toHaveBeenCalled();
    expect(screen.queryByRole("group")).toBeNull();
  });
});

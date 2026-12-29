import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { AttachmentPicker } from "./AttachmentPicker";

const config = { data: { enabled: true, maxBytes: 4 * 1024 * 1024, maxFiles: 3, accept: [".pdf", ".png", ".jpg,.jpeg", ".txt", ".docx", ".xlsx"], pendingHours: 24 } };
const reply = (status: number, body: unknown) => ({ ok: status < 400, status, json: async () => body });

let uploads: ReturnType<typeof vi.fn>;
let n = 0;
const okUpload = async (_i: unknown, init: { body: FormData }) => {
  const f = init.body.get("file") as File;
  return reply(201, { data: { id: `00000000-0000-4000-8000-00000000000${++n}`, name: f.name, kind: "pdf", size: f.size } });
};
function stub(cfg: unknown = config) {
  uploads = vi.fn(okUpload);
  vi.stubGlobal("fetch", vi.fn(async (url: string, init: never) => (url === "/api/uploads/config" ? reply(200, cfg) : uploads(url, init))));
}
beforeEach(() => { n = 0; });
afterEach(() => { cleanup(); vi.unstubAllGlobals(); });

const pdf = (name = "brief.pdf", size = 20) => new File([new Uint8Array(size)], name, { type: "application/pdf" });
// applyAccept off: the browser's own file dialog filters by type, but dropped or scripted files are not filtered.
const setup = () => userEvent.setup({ applyAccept: false });
const input = () => screen.getByLabelText("Attachments (optional)") as HTMLInputElement;

async function mount(props: Partial<React.ComponentProps<typeof AttachmentPicker>> = {}) {
  const onChange = vi.fn(), onBusyChange = vi.fn();
  const r = render(<AttachmentPicker onChange={onChange} onBusyChange={onBusyChange} {...props} />);
  await screen.findByLabelText("Attachments (optional)");
  return { onChange, onBusyChange, ...r };
}
const list = () => within(screen.getByRole("list", { name: "Files to attach" }));
const lastIds = (f: ReturnType<typeof vi.fn>) => f.mock.calls.at(-1)?.[0];

describe("when attachments are switched off", () => {
  it.each([
    ["the API says disabled", { data: { enabled: false } }],
    ["the settings are garbage", { nonsense: true }],
  ])("shows nothing at all when %s", async (_n, cfg) => {
    stub(cfg);
    const { container } = render(<AttachmentPicker onChange={vi.fn()} />);
    await new Promise((r) => setTimeout(r, 30));
    expect(container.innerHTML).toBe("");
  });
  it("shows nothing if the settings cannot be fetched, and does not break", async () => {
    vi.stubGlobal("fetch", vi.fn().mockRejectedValue(new Error("offline")));
    const { container } = render(<AttachmentPicker onChange={vi.fn()} />);
    await new Promise((r) => setTimeout(r, 30));
    expect(container.innerHTML).toBe("");
  });
});

describe("the picker", () => {
  it("states the limits and what happens to the files", async () => {
    stub();
    await mount();
    const help = document.getElementById(input().getAttribute("aria-describedby")!.split(" ")[0])!.textContent!;
    expect(help).toMatch(/up to 3 files, 4 MB each/i);
    expect(help).toMatch(/only our team can open/i);
    expect(help).toMatch(/within 24 hours/i);
    expect(input().accept).toBe(".pdf,.png,.jpg,.jpeg,.txt,.docx,.xlsx");
    expect(input().multiple).toBe(true);
  });

  it("uploads a chosen file, reports its id, and announces it", async () => {
    stub();
    const { onChange, onBusyChange } = await mount();
    await setup().upload(input(), pdf("brief.pdf"));
    expect(await screen.findByText("Attached")).toBeTruthy();
    expect(lastIds(onChange)).toEqual(["00000000-0000-4000-8000-000000000001"]);
    expect(onBusyChange.mock.calls.map((c) => c[0])).toContain(true);
    expect(lastIds(onBusyChange)).toBe(false);
    expect(screen.getByRole("status").textContent).toBe("brief.pdf attached.");
    const [url, init] = uploads.mock.calls[0];
    expect(url).toBe("/api/uploads");
    expect(init.method).toBe("POST");
    expect((init.body as FormData).get("file")).toBeInstanceOf(File);
  });

  it("shows why a file failed, in plain words, and sends no id for it", async () => {
    stub();
    uploads.mockResolvedValue(reply(422, { error: { code: "file_rejected", message: "That file's content does not match a PDF." } }));
    const { onChange } = await mount();
    await setup().upload(input(), pdf("fake.pdf"));
    expect(await screen.findByText("That file's content does not match a PDF.")).toBeTruthy();
    expect(lastIds(onChange)).toEqual([]);
  });

  it("explains a lost connection without technical detail", async () => {
    stub();
    uploads.mockRejectedValue(new TypeError("Failed to fetch"));
    await mount();
    await setup().upload(input(), pdf());
    await waitFor(() => expect(list().getByText(/could not reach our servers/i)).toBeTruthy());
    expect(document.body.textContent).not.toMatch(/Failed to fetch/);
    expect(screen.getByRole("status").textContent).toMatch(/could not reach our servers/i); // and it is announced too
  });

  it("checks size and type before sending anything", async () => {
    stub();
    await mount();
    const u = setup();
    await u.upload(input(), new File([new Uint8Array(5 * 1024 * 1024)], "huge.pdf"));
    await u.upload(input(), new File(["MZ"], "tool.exe"));
    await u.upload(input(), new File([], "empty.pdf"));
    expect(await screen.findByText("That file is larger than 4 MB.")).toBeTruthy();
    expect(screen.getByText(/cannot be attached/)).toBeTruthy();
    expect(screen.getByText("That file is empty.")).toBeTruthy();
    expect(uploads).not.toHaveBeenCalled();
  });

  it("stops at the file limit and says so", async () => {
    stub();
    const { onChange } = await mount();
    await setup().upload(input(), [pdf("1.pdf"), pdf("2.pdf"), pdf("3.pdf"), pdf("4.pdf")]);
    await waitFor(() => expect(lastIds(onChange)).toHaveLength(3));
    expect(uploads).toHaveBeenCalledTimes(3);
    expect(screen.getByText("You can attach up to 3 files.")).toBeTruthy();
  });

  it("frees a slot when a file is removed, and removal takes its id away", async () => {
    stub();
    const { onChange } = await mount();
    const u = setup();
    await u.upload(input(), [pdf("1.pdf"), pdf("2.pdf"), pdf("3.pdf")]);
    await waitFor(() => expect(lastIds(onChange)).toHaveLength(3));
    await u.click(screen.getByRole("button", { name: "Remove 2.pdf" }));
    expect(lastIds(onChange)).toEqual(["00000000-0000-4000-8000-000000000001", "00000000-0000-4000-8000-000000000003"]);
    expect(screen.getByRole("status").textContent).toBe("2.pdf removed.");
    await u.upload(input(), pdf("4.pdf"));
    await waitFor(() => expect(lastIds(onChange)).toHaveLength(3));
    expect(uploads).toHaveBeenCalledTimes(4);
  });

  it("counts a failed file as not using a slot", async () => {
    stub();
    const { onChange } = await mount();
    const u = setup();
    await u.upload(input(), new File(["MZ"], "tool.exe"));
    await u.upload(input(), [pdf("1.pdf"), pdf("2.pdf"), pdf("3.pdf")]);
    await waitFor(() => expect(lastIds(onChange)).toHaveLength(3));
  });

  it("reports busy while a file is uploading, so the form can wait", async () => {
    stub();
    let finish!: (v: unknown) => void;
    uploads.mockImplementation(() => new Promise((r) => { finish = r; }));
    const { onBusyChange } = await mount();
    await setup().upload(input(), pdf());
    await waitFor(() => expect(lastIds(onBusyChange)).toBe(true));
    expect(screen.getByText("Attaching…")).toBeTruthy();
    finish(reply(201, { data: { id: "00000000-0000-4000-8000-0000000000aa" } }));
    await waitFor(() => expect(lastIds(onBusyChange)).toBe(false));
  });

  it("shows a file name as plain text, never as markup", async () => {
    stub();
    await mount();
    const evil = '<img src=x onerror="alert(1)">.pdf';
    await setup().upload(input(), pdf(evil));
    await waitFor(() => expect(list().getByText(evil, { exact: false })).toBeTruthy());
    expect(document.querySelector("img")).toBeNull();
    expect(screen.getByRole("button", { name: `Remove ${evil}` })).toBeTruthy();
  });

  it("lets the same file be chosen again after removing it", async () => {
    stub();
    await mount();
    const u = setup();
    await u.upload(input(), pdf("same.pdf"));
    await screen.findByText("Attached");
    await u.click(screen.getByRole("button", { name: "Remove same.pdf" }));
    expect(input().value).toBe("");
  });

  it("shows an error from the form next to the picker and links it to the input", async () => {
    stub();
    await mount({ error: "One of your attachments expired. Please attach it again." });
    const alert = screen.getByRole("alert");
    expect(alert.textContent).toMatch(/attach it again/);
    expect(input().getAttribute("aria-invalid")).toBe("true");
    expect(input().getAttribute("aria-describedby")).toContain(alert.id);
  });
});

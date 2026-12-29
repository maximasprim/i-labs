import AxeBuilder from "@axe-core/playwright";
import { expect, test, type APIRequestContext, type Page } from "@playwright/test";
import { adminGet, adminSend, signInAs, watch } from "./helpers";
import { deflateSync } from "node:zlib";

// The stack from e2e/scripts/start-stack.sh has file storage switched on, so the picture library is available.

// These tests share one picture library and some erase pictures, so a page listing pictures could briefly show one that another
// test just erased. Running the file's tests one after another keeps each test's view stable.
test.describe.configure({ mode: "serial" });

const unique = () => `${Date.now().toString(36)}${Math.random().toString(36).slice(2, 6)}`;

function crc32(buf: Buffer): number {
  let c, crc = 0xffffffff;
  for (let i = 0; i < buf.length; i++) { c = (crc ^ buf[i]) & 0xff; for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1; crc = (crc >>> 8) ^ c; }
  return (crc ^ 0xffffffff) >>> 0;
}
const chunk = (type: string, data: Buffer) => {
  const body = Buffer.concat([Buffer.from(type), data]);
  const len = Buffer.alloc(4); len.writeUInt32BE(data.length);
  const crc = Buffer.alloc(4); crc.writeUInt32BE(crc32(body));
  return Buffer.concat([len, body, crc]);
};
/** A valid PNG with a hidden text chunk standing in for what a camera or editor adds. */
function png(w = 16, h = 12, hidden = "Comment\0GPSLatitude=-4.0435 secret-owner"): Buffer {
  const rows: number[] = [];
  for (let y = 0; y < h; y++) { rows.push(0); for (let x = 0; x < w; x++) rows.push((x * 9) % 256, (y * 13) % 256, 120); }
  const ihdr = Buffer.alloc(13); ihdr.writeUInt32BE(w, 0); ihdr.writeUInt32BE(h, 4); ihdr[8] = 8; ihdr[9] = 2;
  return Buffer.concat([Buffer.from("\x89PNG\r\n\x1a\n", "latin1"), chunk("IHDR", ihdr), chunk("tEXt", Buffer.from(hidden, "latin1")), chunk("IDAT", deflateSync(Buffer.from(rows))), chunk("IEND", Buffer.alloc(0))]);
}

async function addPicture(page: Page, name: string, alt: string, buffer = png()) {
  await page.getByLabel("Picture", { exact: true }).setInputFiles({ name, mimeType: "image/png", buffer });
  await page.getByLabel(/^Description/).fill(alt);
  await page.getByRole("button", { name: "Add picture" }).click();
  await expect(page.getByText(`${name.replace(/\.png$/i, "")}`, { exact: false }).first()).toBeVisible();
}

async function find(request: APIRequestContext, q: string) {
  const list = await (await adminGet(request, "editor", `/media?q=${encodeURIComponent(q)}`)).json();
  return list.data as { id: string; name: string; alt: string; url: string; width: number; height: number }[];
}

test.describe("the picture library", () => {
  test("an editor adds a picture and it is published clean, on the site's own address", async ({ page, context, request }) => {
    const problems = watch(page);
    const tag = unique();
    await signInAs(context, request, "editor");
    await page.goto("/admin/media");
    await expect(page.getByRole("heading", { name: "Picture library" })).toBeVisible();
    await addPicture(page, `e2e-${tag}.png`, `A test picture ${tag}`);
    await expect(page.getByRole("status").filter({ hasText: "was added" })).toBeVisible();
    const [pic] = await find(request, tag);
    expect(pic).toMatchObject({ alt: `A test picture ${tag}`, width: 16, height: 12, url: `/media/${pic.id}` });
    // The public address (no sign-in needed) serves a valid picture without the hidden text, cached for a year.
    const res = await request.get(pic.url);
    expect(res.status()).toBe(200);
    const body = await res.body();
    expect(body.subarray(0, 4).toString("latin1")).toBe("\x89PNG");
    expect(body.includes(Buffer.from("secret-owner")) || body.includes(Buffer.from("tEXt"))).toBe(false);
    expect(res.headers()["content-type"]).toBe("image/png");
    expect(res.headers()["cache-control"]).toContain("immutable");
    expect(res.headers()["content-security-policy"]).toBe("default-src 'none'; sandbox");
    expect((await request.get(pic.url, { headers: { "if-none-match": res.headers()["etag"] } })).status()).toBe(304);
    expect(problems).toEqual([]);
  });

  test("a picture needs a description and has to be a PNG or JPEG", async ({ page, context, request }) => {
    await signInAs(context, request, "editor");
    await page.goto("/admin/media");
    await page.getByRole("button", { name: "Add picture" }).click();
    await expect(page.getByText("Choose a picture.")).toBeVisible();
    await expect(page.getByText(/Describe the picture in 3 to 200/)).toBeVisible();
    await page.getByLabel("Picture", { exact: true }).setInputFiles({ name: "diagram.svg", mimeType: "image/svg+xml", buffer: Buffer.from("<svg onload=alert(1)></svg>") });
    await expect(page.getByText(/Only PNG and JPEG/)).toBeVisible();
    // A program renamed to .png gets past the browser's quick check; the server reads the file and refuses it.
    await page.getByLabel("Picture", { exact: true }).setInputFiles({ name: "tool.png", mimeType: "image/png", buffer: Buffer.from("MZ\x90\x00 a program, not a picture") });
    await page.getByLabel(/^Description/).fill("Not really a picture");
    await page.getByRole("button", { name: "Add picture" }).click();
    await expect(page.getByRole("alert").filter({ hasText: /not accepted|does not match|cannot|damaged/i })).toBeVisible();
    expect((await find(request, "tool")).length).toBe(0);
  });

  test("a description can be changed, and a picture that a page shows cannot be erased", async ({ page, context, request }) => {
    const tag = unique();
    await signInAs(context, request, "editor");
    await page.goto("/admin/media");
    await addPicture(page, `used-${tag}.png`, `Original description ${tag}`);
    const [pic] = await find(request, `used-${tag}`);
    await page.getByRole("button", { name: new RegExp(`Change description of used-${tag}`) }).click();
    await page.getByLabel("Description", { exact: true }).fill(`Better description ${tag}`);
    await page.getByRole("button", { name: "Save", exact: true }).click();
    await expect(page.getByText(`Better description ${tag}`)).toBeVisible();
    // An article that shows the picture
    const res = await adminSend(request, "editor", "POST", "/articles", { title: `Uses a picture ${tag}`, bodyMd: `Intro text for the article.\n\n![Better description ${tag}](${pic.url})\n\nMore text after the picture.`, status: "published" });
    expect(res.status(), await res.text()).toBe(201);
    await page.reload();
    await page.getByRole("button", { name: new RegExp(`^Erase used-${tag}`) }).click();
    await page.getByRole("button", { name: "Yes, erase it" }).click();
    await expect(page.getByRole("alert").filter({ hasText: `Uses a picture ${tag}` })).toBeVisible();
    expect((await request.get(pic.url)).status()).toBe(200); // still there
    // Visitors see the picture in the article, and it really loads
    await page.goto(`/insights/uses-a-picture-${tag}`);
    const img = page.locator(`img[src="${pic.url}"]`);
    await expect(img).toHaveAttribute("alt", `Better description ${tag}`);
    await expect.poll(async () => img.evaluate((el: HTMLImageElement) => el.complete && el.naturalWidth)).toBe(16);
  });

  test("an unused picture can be erased after confirming, and then it is gone for everyone", async ({ page, context, request }) => {
    const tag = unique();
    await signInAs(context, request, "editor");
    await page.goto("/admin/media");
    await addPicture(page, `gone-${tag}.png`, `To be erased ${tag}`);
    const [pic] = await find(request, `gone-${tag}`);
    await page.getByRole("button", { name: new RegExp(`^Erase gone-${tag}`) }).click();
    await page.getByRole("button", { name: "Keep it" }).click();
    expect((await request.get(pic.url)).status()).toBe(200);
    await page.getByRole("button", { name: new RegExp(`^Erase gone-${tag}`) }).click();
    await page.getByRole("button", { name: "Yes, erase it" }).click();
    await expect(page.getByText(`gone-${tag}.png was erased.`)).toBeVisible();
    expect((await request.get(pic.url)).status()).toBe(404);
    expect((await find(request, `gone-${tag}`)).length).toBe(0);
  });
});

test.describe("choosing pictures in the editors", () => {
  test("the picker puts a picture where the writer's cursor is, and the saved article shows it", async ({ page, context, request }) => {
    const tag = unique();
    await signInAs(context, request, "editor");
    await page.goto("/admin/media");
    await addPicture(page, `picker-${tag}.png`, `Picker picture ${tag}`);
    await page.goto("/admin/articles/new");
    await page.getByLabel(/^Title/).fill(`Picker article ${tag}`);
    const body = page.getByLabel("Article (Markdown)");
    await body.fill("First paragraph. Second paragraph.");
    await body.evaluate((el: HTMLTextAreaElement) => { el.focus(); el.setSelectionRange(16, 16); });
    await page.getByRole("button", { name: "Add from the picture library" }).first().click();
    const dialog = page.getByRole("dialog", { name: "Choose a picture" });
    await expect(dialog).toBeVisible();
    await dialog.getByLabel("Search by name or description").fill(`picker-${tag}`);
    await dialog.getByRole("button", { name: new RegExp(`Use picker-${tag}`) }).click();
    await expect(dialog).toBeHidden();
    await expect(body).toHaveValue(new RegExp(`^First paragraph\\.\\n\\n!\\[Picker picture ${tag}\\]\\(/media/[0-9a-f-]{36}\\)\\n\\n Second paragraph\\.$`));
    await page.getByLabel("Status").selectOption("published");
    await page.getByRole("button", { name: /Create article/ }).click();
    await expect(page).toHaveURL(/\/admin\/articles\/[0-9a-f-]{36}/);
    await page.goto(`/insights/picker-article-${tag}`);
    await expect(page.locator(`article img[alt="Picker picture ${tag}"], main img[alt="Picker picture ${tag}"]`).first()).toBeVisible();
  });

  test("the picker works with the keyboard: Escape closes it and focus returns to its button", async ({ page, context, request }) => {
    await signInAs(context, request, "editor");
    await page.goto("/admin/articles/new");
    const open = page.getByRole("button", { name: "Add from the picture library" }).first();
    await open.focus();
    await page.keyboard.press("Enter");
    const dialog = page.getByRole("dialog", { name: "Choose a picture" });
    await expect(dialog).toBeVisible();
    await expect(dialog.getByLabel("Search by name or description")).toBeVisible();
    const results = await new AxeBuilder({ page }).include("dialog").withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa"]).analyze();
    expect(results.violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target.join(" ")).join(", ")}`)).toEqual([]);
    await page.keyboard.press("Escape");
    await expect(dialog).toBeHidden();
    await expect(open).toBeFocused();
  });

  test("a project's images and a product's logo can be filled from the library", async ({ page, context, request }) => {
    const tag = unique();
    await signInAs(context, request, "editor");
    await page.goto("/admin/media");
    await addPicture(page, `lib-${tag}.png`, `Library picture ${tag}`);
    await page.goto("/admin/projects/new");
    await page.getByRole("button", { name: "Add from the picture library" }).click();
    const dialog = page.getByRole("dialog", { name: "Choose a picture" });
    await dialog.getByLabel("Search by name or description").fill(`lib-${tag}`);
    await dialog.getByRole("button", { name: new RegExp(`Use lib-${tag}`) }).click();
    await expect(page.getByLabel("Images")).toHaveValue(new RegExp(`^/media/[0-9a-f-]{36} \\| Library picture ${tag}$`));
    await page.goto("/admin/products/new");
    await page.getByRole("button", { name: "Add from the picture library" }).first().click(); // on a product the Logo comes before the Images
    await page.getByRole("dialog", { name: "Choose a picture" }).getByRole("button", { name: new RegExp(`Use lib-${tag}`) }).click();
    await expect(page.getByLabel("Logo")).toHaveValue(new RegExp(`^/media/[0-9a-f-]{36}$`));
  });
});

test.describe("who can use the library", () => {
  test("sales cannot see or use it, and the page and API say so", async ({ page, context, request }) => {
    await signInAs(context, request, "sales");
    await page.goto("/admin");
    await expect(page.getByRole("link", { name: "Pictures" })).toHaveCount(0);
    await page.goto("/admin/media");
    await expect(page.getByRole("heading", { name: "You do not have access to this page" })).toBeVisible();
    expect((await adminGet(request, "sales", "/media")).status()).toBe(403);
  });

  test("the library page passes the automated accessibility checks", async ({ page, context, request }) => {
    await signInAs(context, request, "editor");
    await page.goto("/admin/media");
    await expect(page.getByRole("heading", { name: "Picture library" })).toBeVisible();
    const results = await new AxeBuilder({ page }).withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa"]).analyze();
    expect(results.violations.map((v) => `${v.id}: ${v.nodes.map((n) => n.target.join(" ")).join(", ")}`)).toEqual([]);
  });
});

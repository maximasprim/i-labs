import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { POST } from "./route";

const upstream = vi.fn();
beforeEach(() => {
  upstream.mockReset().mockResolvedValue(new Response(JSON.stringify({ data: { id: "11111111-1111-4111-8111-111111111111", name: "a.pdf", kind: "pdf", size: 8 } }), { status: 201, headers: { "content-type": "application/json" } }));
  vi.stubGlobal("fetch", upstream);
  vi.stubEnv("API_BASE_URL", "http://api.internal:8080");
});
afterEach(() => { vi.unstubAllGlobals(); vi.unstubAllEnvs(); });

const send = (form: FormData, headers: Record<string, string> = {}) => POST(new Request("http://site.test/api/uploads", { method: "POST", body: form, headers }));
const pdf = (name = "a.pdf") => new File(["%PDF-1.4\n"], name, { type: "application/pdf" });

describe("upload proxy", () => {
  it("passes on only the file, to the API, with the visitor's address for rate limiting", async () => {
    const form = new FormData();
    form.append("file", pdf("brief.pdf"));
    form.append("role", "admin");
    form.append("extra", pdf("second.pdf"));
    const res = await send(form, { "x-forwarded-for": "203.0.113.9" });
    expect(res.status).toBe(201);
    expect((await res.json()).data.kind).toBe("pdf");
    const [url, init] = upstream.mock.calls[0];
    expect(url).toBe("http://api.internal:8080/api/v1/uploads");
    expect(init.headers["X-Forwarded-For"]).toBe("203.0.113.9");
    const sent = init.body as FormData;
    expect([...sent.keys()]).toEqual(["file"]);
    expect((sent.get("file") as File).name).toBe("brief.pdf");
    expect(await (sent.get("file") as File).text()).toBe("%PDF-1.4\n");
  });

  it.each([[201], [413], [422], [429], [503]])("passes the API's %i answer through unchanged", async (status) => {
    const body = status === 201 ? { data: { id: "x" } } : { error: { code: "c", message: "m" } };
    upstream.mockResolvedValue(new Response(JSON.stringify(body), { status, headers: { "content-type": "application/json" } }));
    const form = new FormData(); form.append("file", pdf());
    const res = await send(form);
    expect(res.status).toBe(status);
    expect(await res.json()).toEqual(body);
  });

  it("refuses anything that is not a multipart upload, without calling the API", async () => {
    for (const [type, body] of [["application/json", "{}"], ["text/plain", "hi"], ["", "x"]] as const) {
      const res = await POST(new Request("http://site.test/api/uploads", { method: "POST", body, headers: type ? { "content-type": type } : {} }));
      expect(res.status, type).toBe(400);
    }
    expect(upstream).not.toHaveBeenCalled();
  });

  it("refuses a request with no file, or a text field called file", async () => {
    const none = new FormData(); none.append("note", "hello");
    expect((await send(none)).status).toBe(400);
    const text = new FormData(); text.append("file", "not a file");
    expect((await send(text)).status).toBe(400);
    expect(upstream).not.toHaveBeenCalled();
  });

  it("refuses a declared size over the ceiling before reading anything", async () => {
    const form = new FormData(); form.append("file", pdf());
    const res = await send(form, { "content-length": String(20 * 1024 * 1024) });
    expect(res.status).toBe(413);
    expect(upstream).not.toHaveBeenCalled();
  });

  it("stops reading a body that grows past the ceiling even when no size was declared", async () => {
    let produced = 0;
    const stream = new ReadableStream<Uint8Array>({
      pull(controller) {
        if (produced >= 40) return controller.close();
        produced++;
        controller.enqueue(new Uint8Array(1024 * 1024));
      },
    });
    const req = new Request("http://site.test/api/uploads", { method: "POST", body: stream, headers: { "content-type": "multipart/form-data; boundary=x" }, duplex: "half" } as RequestInit);
    const res = await POST(req);
    expect(res.status).toBe(413);
    expect(produced).toBeLessThan(40); // it did not drain the whole 40 MB
    expect(upstream).not.toHaveBeenCalled();
  });

  it("answers plainly when the API is unreachable or replies with something that is not JSON", async () => {
    const form = () => { const f = new FormData(); f.append("file", pdf()); return f; };
    upstream.mockRejectedValue(new Error("connect ECONNREFUSED 10.0.0.5:8080"));
    let res = await send(form());
    expect(res.status).toBe(503);
    expect(JSON.stringify(await res.json())).not.toMatch(/ECONNREFUSED|10\.0\.0\.5/);
    upstream.mockResolvedValue(new Response("<html>Bad gateway</html>", { status: 502 }));
    res = await send(form());
    expect(res.status).toBe(502);
    expect(JSON.stringify(await res.json())).not.toMatch(/html|gateway/i);
  });
});

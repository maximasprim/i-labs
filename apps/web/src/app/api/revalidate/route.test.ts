import { afterEach, describe, expect, it, vi } from "vitest";

const revalidateTag = vi.fn();
vi.mock("next/cache", () => ({ revalidateTag }));

const call = async (secret?: string) => {
  const { POST } = await import("./route");
  return POST(new Request("http://x/api/revalidate", { method: "POST", headers: secret ? { "x-revalidate-secret": secret } : {} }));
};

afterEach(() => { vi.unstubAllEnvs(); revalidateTag.mockClear(); });

describe("revalidate endpoint", () => {
  it("is disabled when no secret is configured", async () => {
    vi.stubEnv("REVALIDATE_SECRET", "");
    expect((await call("anything")).status).toBe(501);
    expect(revalidateTag).not.toHaveBeenCalled();
  });
  it("rejects missing and wrong secrets", async () => {
    vi.stubEnv("REVALIDATE_SECRET", "s3cret-value");
    expect((await call()).status).toBe(401);
    expect((await call("wrong")).status).toBe(401);
    expect((await call("s3cret-valuX")).status).toBe(401);
    expect(revalidateTag).not.toHaveBeenCalled();
  });
  it("revalidates content with the right secret", async () => {
    vi.stubEnv("REVALIDATE_SECRET", "s3cret-value");
    expect((await call("s3cret-value")).status).toBe(200);
    expect(revalidateTag).toHaveBeenCalledWith("content");
  });
});

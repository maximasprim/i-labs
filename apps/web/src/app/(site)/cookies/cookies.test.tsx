import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";

async function load(env: Record<string, string>) {
  vi.resetModules();
  for (const k of ["NEXT_PUBLIC_ANALYTICS_PROVIDER", "NEXT_PUBLIC_ANALYTICS_DOMAIN", "NEXT_PUBLIC_ANALYTICS_SRC"]) vi.stubEnv(k, env[k] ?? "");
  const [cookies, privacy] = await Promise.all([import("./page"), import("../privacy/page")]);
  // The privacy page is an async server component, so it is awaited into plain elements before rendering.
  return { Cookies: cookies.default, privacy: await privacy.default() };
}
afterEach(() => { cleanup(); vi.unstubAllEnvs(); });

describe("cookie and privacy policies", () => {
  it("say there is no analytics while it is switched off", async () => {
    const { Cookies, privacy } = await load({});
    const { container } = render(<><Cookies />{privacy}</>);
    expect(container.textContent).toMatch(/does not set analytics, advertising or tracking cookies/);
    expect(container.textContent).not.toMatch(/Cookie preferences/);
  });
  it("describe the consent, the do-not-track rule and the provider when it is switched on", async () => {
    const { Cookies, privacy } = await load({ NEXT_PUBLIC_ANALYTICS_PROVIDER: "plausible", NEXT_PUBLIC_ANALYTICS_DOMAIN: "primus.example" });
    const { container } = render(<><Cookies />{privacy}</>);
    const text = container.textContent ?? "";
    expect(text).toMatch(/off until you accept/);
    expect(text).toMatch(/Do Not Track/);
    expect(text).toMatch(/never receives what you type into any form/);
    expect(text).toContain("plausible.io");
    expect(text).not.toMatch(/does not set analytics, advertising or tracking cookies/);
    expect(screen.getAllByRole("heading", { level: 2 }).length).toBeGreaterThan(3);
  });
});

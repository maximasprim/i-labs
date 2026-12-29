import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { act, cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { AnalyticsProvider, type AnalyticsConfig } from "./AnalyticsProvider";
import { CookiePreferences } from "./CookiePreferences";

const on: AnalyticsConfig = { enabled: true, domain: "primus.example", scriptSrc: "https://plausible.io/js/script.js" };
const scripts = () => [...document.head.querySelectorAll("script")].filter((s) => s.src.includes("plausible.io"));
const setSignal = (v: Record<string, unknown>) => { for (const [k, val] of Object.entries(v)) Object.defineProperty(navigator, k, { value: val, configurable: true }); };

beforeEach(() => { localStorage.clear(); setSignal({ doNotTrack: null, globalPrivacyControl: undefined }); });
afterEach(() => { cleanup(); document.head.querySelectorAll("script").forEach((s) => s.remove()); delete (window as unknown as { plausible?: unknown }).plausible; });

describe("analytics provider", () => {
  it("does nothing at all when analytics is not configured", () => {
    const { container } = render(<AnalyticsProvider config={{ enabled: false }} />);
    expect(container.innerHTML).toBe("");
    expect(scripts()).toHaveLength(0);
  });
  it("asks first, and loads nothing before the visitor answers", async () => {
    render(<AnalyticsProvider config={on} />);
    expect(await screen.findByRole("region", { name: "Analytics preferences" })).toBeTruthy();
    expect(scripts()).toHaveLength(0);
    expect(screen.getByRole("button", { name: "Accept analytics" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Decline" })).toBeTruthy(); // refusing is as easy as accepting
  });
  it("loads the script, with the configured domain, only after Accept, and the banner goes away", async () => {
    const user = userEvent.setup();
    render(<AnalyticsProvider config={on} />);
    await user.click(await screen.findByRole("button", { name: "Accept analytics" }));
    expect(scripts()).toHaveLength(1);
    expect(scripts()[0].dataset.domain).toBe("primus.example");
    expect(screen.queryByRole("region")).toBeNull();
    expect(localStorage.getItem("plausible_ignore")).toBeNull();
  });
  it("loads nothing after Decline, remembers it, and tells the script to stay quiet", async () => {
    const user = userEvent.setup();
    const { unmount } = render(<AnalyticsProvider config={on} />);
    await user.click(await screen.findByRole("button", { name: "Decline" }));
    expect(scripts()).toHaveLength(0);
    expect(localStorage.getItem("plausible_ignore")).toBe("true");
    unmount();
    render(<AnalyticsProvider config={on} />); // a later visit
    await act(async () => {});
    expect(screen.queryByRole("region")).toBeNull();
    expect(scripts()).toHaveLength(0);
  });
  it("respects a do-not-track signal: no banner, no script, even if they said yes earlier", async () => {
    localStorage.setItem("primus-analytics-consent-v1", "granted");
    setSignal({ globalPrivacyControl: true });
    render(<AnalyticsProvider config={on} />);
    await act(async () => {});
    expect(screen.queryByRole("region")).toBeNull();
    expect(scripts()).toHaveLength(0);
  });
  it("lets the visitor change their mind from the footer, and tells the script to stop", async () => {
    const user = userEvent.setup();
    localStorage.setItem("primus-analytics-consent-v1", "granted");
    render(<><AnalyticsProvider config={on} /><CookiePreferences /></>);
    await act(async () => {});
    expect(scripts()).toHaveLength(1);
    await user.click(screen.getByRole("button", { name: "Cookie preferences" }));
    await user.click(await screen.findByRole("button", { name: "Decline" }));
    expect(localStorage.getItem("plausible_ignore")).toBe("true");
    expect(screen.queryByRole("region")).toBeNull();
  });
  it("reports a click on a marked button only after consent, and sends the label, not the person", async () => {
    const user = userEvent.setup();
    const plausible = vi.fn();
    render(<><AnalyticsProvider config={on} /><a href="#x" data-track="hero">Start</a></>);
    await act(async () => {});
    (window as unknown as { plausible: unknown }).plausible = plausible;
    await user.click(screen.getByRole("link", { name: "Start" }));
    expect(plausible).not.toHaveBeenCalled(); // not agreed yet
    await user.click(screen.getByRole("button", { name: "Accept analytics" }));
    (window as unknown as { plausible: unknown }).plausible = plausible;
    await user.click(screen.getByRole("link", { name: "Start" }));
    expect(plausible).toHaveBeenCalledWith("cta_click", { props: { location: "hero" } });
  });
});

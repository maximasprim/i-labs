import { afterEach, describe, expect, it } from "vitest";
import { cleanup, render, screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { Nav } from "./Nav";

afterEach(cleanup);
const services = [{ slug: "ai-ml", title: "AI & Machine Learning" }, { slug: "cybersecurity", title: "Cybersecurity" }];
const industries = [{ slug: "fintech", name: "Financial services and fintech" }];
const setup = () => render(<Nav services={services} industries={industries} />);

describe("desktop navigation menus", () => {
  it("starts closed, as buttons that say so", () => {
    setup();
    for (const n of ["Services", "Industries"]) expect(screen.getByRole("button", { name: n }).getAttribute("aria-expanded")).toBe("false");
    // Closed panels are hidden from everyone, so the links are not announced or tabbed to until opened.
    expect(screen.queryByRole("link", { name: "Cybersecurity" })).toBeNull();
  });
  it("opens a panel with every published service and a link to the full list", async () => {
    const user = userEvent.setup();
    setup();
    await user.click(screen.getByRole("button", { name: "Services" }));
    expect(screen.getByRole("button", { name: "Services" }).getAttribute("aria-expanded")).toBe("true");
    expect(screen.getByRole("link", { name: "Cybersecurity" }).getAttribute("href")).toBe("/services/cybersecurity");
    expect(screen.getByRole("link", { name: "All services" }).getAttribute("href")).toBe("/services");
  });
  it("only ever has one panel open", async () => {
    const user = userEvent.setup();
    setup();
    await user.click(screen.getByRole("button", { name: "Services" }));
    await user.click(screen.getByRole("button", { name: "Industries" }));
    expect(screen.getByRole("button", { name: "Services" }).getAttribute("aria-expanded")).toBe("false");
    expect(screen.getByRole("link", { name: "Financial services and fintech" }).getAttribute("href")).toBe("/industries/fintech");
  });
  it("closes on Escape and puts focus back on its button", async () => {
    const user = userEvent.setup();
    setup();
    await user.click(screen.getByRole("button", { name: "Services" }));
    await user.keyboard("{Escape}");
    const b = screen.getByRole("button", { name: "Services" });
    expect(b.getAttribute("aria-expanded")).toBe("false");
    expect(document.activeElement).toBe(b);
  });
  it("closes when the visitor clicks elsewhere, and when they choose a link", async () => {
    const user = userEvent.setup();
    setup();
    await user.click(screen.getByRole("button", { name: "Services" }));
    await user.click(document.body);
    expect(screen.getByRole("button", { name: "Services" }).getAttribute("aria-expanded")).toBe("false");
    await user.click(screen.getByRole("button", { name: "Services" }));
    await user.click(screen.getByRole("link", { name: "AI & Machine Learning" }));
    expect(screen.getByRole("button", { name: "Services" }).getAttribute("aria-expanded")).toBe("false");
  });
  it("is fully keyboard operable: Enter opens, Tab reaches the links", async () => {
    const user = userEvent.setup();
    setup();
    screen.getByRole("button", { name: "Services" }).focus();
    await user.keyboard("{Enter}");
    await user.tab();
    expect(document.activeElement).toBe(screen.getByRole("link", { name: "All services" }));
  });
  it("keeps the other links, the call to action and the theme switch in place", () => {
    setup();
    const nav = screen.getByRole("navigation", { name: "Main" });
    for (const n of ["Our work", "Insights", "About", "Contact"]) expect(within(nav).getAllByRole("link", { name: n }).length).toBeGreaterThan(0);
    expect(within(nav).getAllByRole("link", { name: "Start a project" }).length).toBeGreaterThan(0);
    expect(within(nav).getByRole("button", { name: /theme/i })).toBeTruthy();
  });
  it("keeps the links of closed panels in the page for search engines", () => {
    const { container } = setup();
    expect(container.querySelector('#menu-services a[href="/services/ai-ml"]')).toBeTruthy();
    expect(container.querySelector("#menu-services")?.hasAttribute("hidden")).toBe(true);
  });
});

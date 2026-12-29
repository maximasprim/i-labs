import { afterEach, describe, expect, it } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { CapabilitiesStrip } from "./CapabilitiesStrip";
import { Footer } from "./Footer";

afterEach(cleanup);

describe("capabilities strip", () => {
  it("shows the six areas from the brief, each linking to its published service", () => {
    render(<CapabilitiesStrip publishedSlugs={["custom-software", "ai-ml", "cloud-devops", "cybersecurity", "it-consulting", "training"]} />);
    expect(screen.getAllByRole("link")).toHaveLength(6);
    expect(screen.getByRole("link", { name: "Cybersecurity" }).getAttribute("href")).toBe("/services/cybersecurity");
    expect(screen.getByRole("link", { name: "Technology Training" }).getAttribute("href")).toBe("/services/training");
  });
  it("never links to a service staff have archived", () => {
    render(<CapabilitiesStrip publishedSlugs={["ai-ml"]} />);
    expect(screen.getByRole("link", { name: "Artificial Intelligence" }).getAttribute("href")).toBe("/services/ai-ml");
    expect(screen.getByRole("link", { name: "Cybersecurity" }).getAttribute("href")).toBe("/services");
  });
  it("shows no credentials, clients or figures when none are configured", () => {
    const { container } = render(<CapabilitiesStrip publishedSlugs={[]} />);
    expect(container.querySelectorAll("strong")).toHaveLength(0);
  });
});

describe("footer", () => {
  it("has no Careers link while recruitment is off", () => {
    render(<Footer />);
    expect(screen.queryByRole("link", { name: "Careers" })).toBeNull();
  });
});

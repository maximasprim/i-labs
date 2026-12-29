import { afterEach, describe, expect, it } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { SolutionsExplorer } from "./SolutionsExplorer";
import { services as defaults } from "@/data/services";

afterEach(cleanup);
const only = (...slugs: string[]) => defaults.filter((s) => slugs.includes(s.slug));

describe("the solutions explorer when staff change the services", () => {
  it("does not break when none of the usual suggestions are published", async () => {
    render(<SolutionsExplorer services={[{ ...defaults[0], slug: "something-new", title: "Something New" }]} />);
    expect(screen.getByText(/browse all services/i).getAttribute("href")).toBe("/services");
    expect(screen.getByRole("link", { name: /Plan my automation|automation/i }).getAttribute("href")).toBe("/start-a-project");
    for (const radio of screen.getAllByRole("radio")) await userEvent.click(radio); // every challenge, none may throw
    expect(screen.getAllByRole("radio").length).toBeGreaterThanOrEqual(7);
  });
  it("does not break when there are no services at all", () => {
    render(<SolutionsExplorer services={[]} />);
    expect(screen.getByText(/browse all services/i)).toBeTruthy();
  });
  it("suggests only the services that exist, and points the button at the first of them", () => {
    render(<SolutionsExplorer services={only("ai-ml", "system-architecture")} />);
    const links = screen.getAllByRole("link").map((a) => a.getAttribute("href"));
    expect(links).toContain("/services/ai-ml");
    expect(links).toContain("/services/system-architecture");
    expect(links).not.toContain("/services/custom-software");
    expect(links).toContain("/start-a-project?service=ai-ml");
  });
  it("works unchanged with the built-in defaults", () => {
    render(<SolutionsExplorer />);
    expect(screen.getAllByRole("link").map((a) => a.getAttribute("href"))).toContain("/start-a-project?service=custom-software");
  });
});

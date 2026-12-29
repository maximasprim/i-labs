import { afterEach, describe, expect, it } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { Markdown } from "./Markdown";
import { Pagination } from "./Pagination";
import { EmptyState } from "./Notice";
import { breadcrumb, jsonLdString } from "@/lib/jsonld";

afterEach(cleanup);

describe("Markdown", () => {
  it("never renders raw HTML or javascript: links", () => {
    const { container } = render(<Markdown>{'# Title\n\n<script>alert(1)</script>\n\n[bad](javascript:alert(1)) and [good](https://example.com)\n\n<img src=x onerror=alert(1)>'}</Markdown>);
    expect(container.querySelector("script")).toBeNull();
    expect(container.querySelector("[onerror]")).toBeNull();
    const hrefs = Array.from(container.querySelectorAll("a")).map((a) => a.getAttribute("href"));
    expect(hrefs.some((h) => h?.startsWith("javascript:"))).toBe(false);
    expect(hrefs).toContain("https://example.com");
  });
  it("demotes h1 to h2 and marks links noopener", () => {
    const { container } = render(<Markdown>{"# Big\n\n[x](https://example.com)"}</Markdown>);
    expect(container.querySelector("h1")).toBeNull();
    expect(container.querySelector("h2")?.textContent).toBe("Big");
    expect(container.querySelector("a")?.getAttribute("rel")).toBe("noopener noreferrer");
  });
});

describe("JSON-LD", () => {
  it("cannot be broken out of its script tag", () => {
    expect(jsonLdString({ headline: "</script><script>alert(1)</script>" })).not.toContain("</script>");
  });
  it("builds ordered breadcrumbs with absolute URLs", () => {
    const b = breadcrumb("https://x.test", [{ name: "Home", path: "/" }, { name: "Insights", path: "/insights" }]);
    expect(b.itemListElement[1]).toMatchObject({ position: 2, item: "https://x.test/insights" });
  });
});

describe("Pagination", () => {
  it("renders nothing for a single page", () => {
    const { container } = render(<Pagination meta={{ page: 1, pageSize: 12, total: 5 }} basePath="/insights" params={{}} />);
    expect(container.firstChild).toBeNull();
  });
  it("keeps filters in links and omits page=1", () => {
    render(<Pagination meta={{ page: 2, pageSize: 10, total: 35 }} basePath="/insights" params={{ q: "ai", category: "guides", page: "2" }} />);
    expect(screen.getByText("Page 2 of 4")).toBeTruthy();
    expect(screen.getByText("Previous").getAttribute("href")).toBe("/insights?q=ai&category=guides");
    expect(screen.getByText("Next").getAttribute("href")).toBe("/insights?q=ai&category=guides&page=3");
  });
});

describe("EmptyState", () => {
  it("explains filtered vs genuinely empty differently", () => {
    const { rerender } = render(<EmptyState title="No articles yet" text="Check back soon." />);
    expect(screen.getByText("No articles yet")).toBeTruthy();
    rerender(<EmptyState title="No articles yet" text="Check back soon." filtered clearHref="/insights" />);
    expect(screen.getByText("Nothing matches those filters")).toBeTruthy();
    expect(screen.getByText("Clear filters").getAttribute("href")).toBe("/insights");
  });
});

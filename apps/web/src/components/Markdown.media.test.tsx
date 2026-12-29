import { afterEach, describe, expect, it } from "vitest";
import { cleanup, render } from "@testing-library/react";
import { Markdown } from "./Markdown";
import { mediaMarkdown } from "@/lib/admin/media";

afterEach(cleanup);
const id = "0f8e1a2b-3c4d-4e5f-8a9b-0c1d2e3f4a5b";

describe("a library picture inside an article", () => {
  it("is shown as a picture on the site's own address, with its description", () => {
    const { container } = render(<Markdown>{`Intro\n\n${mediaMarkdown({ url: `/media/${id}`, alt: "The team [Nairobi]" })}\n\nOutro`}</Markdown>);
    const img = container.querySelector("img")!;
    expect(img.getAttribute("src")).toBe(`/media/${id}`);
    expect(img.getAttribute("alt")).toBe("The team [Nairobi]");
    expect(img.getAttribute("loading")).toBe("lazy");
  });
  it("cannot smuggle a link or markup out through the description", () => {
    const { container } = render(<Markdown>{mediaMarkdown({ url: `/media/${id}`, alt: "a](https://evil.example) <script>alert(1)</script>" })}</Markdown>);
    expect(container.querySelectorAll("a")).toHaveLength(0);
    expect(container.querySelector("script")).toBeNull();
    expect(container.querySelectorAll("img")).toHaveLength(1);
    expect(container.querySelector("img")!.getAttribute("src")).toBe(`/media/${id}`);
  });
});

// @vitest-environment jsdom
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { Collaboration } from "./Collaboration";

const send = vi.fn(async (..._a: unknown[]) => ({ ok: true, status: 201, json: {} }));
vi.mock("@/lib/portal/request", () => ({ portalSend: (...a: unknown[]) => send(...a) }));
vi.mock("next/navigation", () => ({ useRouter: () => ({ refresh: vi.fn() }) }));
afterEach(cleanup);

const project = {
  id: "p1", messages: [], changeRequests: [],
  documents: [{ id: "d1", title: "Plan", description: "", fileName: "plan.pdf", approvedAt: null, canApprove: false }],
} as never;

it("offers a download, no approval without the right, and sends a message", async () => {
  render(<Collaboration project={project} />);
  expect(screen.getByRole("link", { name: "Download plan.pdf" }).getAttribute("href")).toBe("/api/portal/documents/d1/download");
  expect(screen.queryByRole("button", { name: "Approve Plan" })).toBeNull();
  fireEvent.change(screen.getByLabelText("New message"), { target: { value: "Hello" } });
  fireEvent.submit(screen.getByRole("button", { name: "Send message" }).closest("form")!);
  await waitFor(() => expect(send).toHaveBeenCalledWith("POST", "/projects/p1/messages", { body: "Hello" }, "/portal/projects/p1"));
});

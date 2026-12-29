import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { InquiryForm } from "./InquiryForm";
import { ProjectBuilder } from "./ProjectBuilder";
import { defaultLeadOptions } from "@/lib/leadOptions";
import { BRIEF_KEY } from "@/lib/briefPrefill";

vi.mock("next/navigation", () => ({ useSearchParams: () => new URLSearchParams(), useRouter: () => ({ push: vi.fn() }) }));
beforeEach(() => sessionStorage.clear());
afterEach(cleanup);

const staff = { budgetRanges: ["Under KES 500,000", "KES 500,000 and above"], timelines: ["This quarter", "Later"] };
const choices = (label: RegExp) => [...(screen.getByLabelText(label) as HTMLSelectElement).options].map((o) => o.textContent).filter((t) => t && !/select|choose|^$/i.test(t));

describe("the inquiry form offers the choices staff set", () => {
  it("shows exactly the budget ranges and timelines it is given, in order", () => {
    render(<InquiryForm options={staff} />);
    expect(choices(/Budget range/)).toEqual(staff.budgetRanges);
    expect(choices(/Timeline/)).toEqual(staff.timelines);
  });
  it("shows the built-in defaults when it is given none", () => {
    render(<InquiryForm />);
    expect(choices(/Budget range/)).toEqual(defaultLeadOptions.budgetRanges);
    expect(choices(/Timeline/)).toEqual(defaultLeadOptions.timelines);
  });
});

describe("the Project Builder offers the choices staff set", () => {
  // A brief from the assistant opens the builder with a category and objectives filled in, so Continue works up to the timeline step.
  const seed = { category: "ai", features: [], platforms: [], integrations: [], objectives: "Answer customer questions from our documents.", audience: "Support agents", timeline: "", budgetRange: "", extra: "" };
  async function toTimelineStep(options?: typeof staff) {
    sessionStorage.setItem(BRIEF_KEY, JSON.stringify(seed));
    const { default: userEvent } = await import("@testing-library/user-event");
    const user = userEvent.setup();
    render(<ProjectBuilder options={options} />);
    await screen.findByText(/prepared from your chat/);
    for (let i = 0; i < 4; i++) await user.click(screen.getByRole("button", { name: "Continue" }));
  }
  it("shows exactly the budget ranges and timelines it is given", async () => {
    await toTimelineStep(staff);
    expect(choices(/budget range/i)).toEqual(staff.budgetRanges);
    expect(choices(/timeline/i)).toEqual(staff.timelines);
  });
  it("shows the built-in defaults when it is given none", async () => {
    await toTimelineStep();
    expect(choices(/budget range/i)).toEqual(defaultLeadOptions.budgetRanges);
    expect(choices(/timeline/i)).toEqual(defaultLeadOptions.timelines);
  });
  it("drops an assistant-suggested budget that staff no longer offer, instead of selecting something that is not there", async () => {
    sessionStorage.setItem(BRIEF_KEY, JSON.stringify({ ...seed, budgetRange: defaultLeadOptions.budgetRanges[0], timeline: staff.timelines[1] }));
    const { default: userEvent } = await import("@testing-library/user-event");
    const user = userEvent.setup();
    render(<ProjectBuilder options={staff} />);
    await screen.findByText(/prepared from your chat/);
    for (let i = 0; i < 4; i++) await user.click(screen.getByRole("button", { name: "Continue" }));
    expect((screen.getByLabelText(/budget range/i) as HTMLSelectElement).value).toBe("");
    expect((screen.getByLabelText(/timeline/i) as HTMLSelectElement).value).toBe("Later");
  });
});

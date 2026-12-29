import type { MilestoneStatus, ProjectStatus, Role } from "@/lib/portal/types";

// Staff-side shapes for client work (see docs/openapi.yaml, "Admin - client portal").
export type Org = { id: string; name: string; slug: string; status: "active" | "archived"; memberCount: number; projectCount: number; createdAt: string };
export type Member = { id: string; userId: string; fullName: string; email: string; role: Role; isActive: boolean; createdAt: string };
export type Invitation = { id: string; email: string; role: Role; expiresAt: string; createdAt: string; expired: boolean };
export type OrgDetail = Org & { members: Member[]; invitations: Invitation[] };
export type Manager = { id: string; name: string; role: string };
export type StaffMilestone = {
  id: string; title: string; description: string; dueOn: string | null; status: MilestoneStatus; sortOrder: number; requiresApproval: boolean;
  approvedAt: string | null; approvedBy: string | null; approvalComment: string | null;
};
export type StaffUpdate = { id: string; title: string; body: string; publishedAt: string | null; createdAt: string };
export type StaffProject = {
  id: string; organizationId: string; organizationName: string; name: string; summary: string; status: ProjectStatus;
  startsOn: string | null; targetDate: string | null; managerId?: string; managerName: string | null; milestonesTotal: number; milestonesDone: number;
  createdAt: string; updatedAt: string;
};
export type StaffProjectDetail = StaffProject & {
  milestones: StaffMilestone[]; updates: StaffUpdate[]; messages: Message[]; changeRequests: ChangeRequest[];
  documents: (SharedDocument & { shared: boolean; requiresApproval: boolean })[];
};
import type { ChangeRequest, Message, SharedDocument } from "@/lib/portal/types";

export const projectStatuses: ProjectStatus[] = ["planning", "active", "on_hold", "completed", "cancelled"];
/** Staff can never set a milestone to "approved": only a client approver can. */
export const settableMilestoneStatuses: Exclude<MilestoneStatus, "approved">[] = ["upcoming", "in_progress", "awaiting_approval", "done"];
export const roleOptions: { value: Role; label: string }[] = [{ value: "member", label: "Member (can view)" }, { value: "approver", label: "Approver (can view and approve)" }];

/** Only a milestone that asks for approval can be waiting for it. */
export const statusesFor = (requiresApproval: boolean) => settableMilestoneStatuses.filter((s) => requiresApproval || s !== "awaiting_approval");

export const blankToNull = (v: string) => (v.trim() === "" ? null : v.trim());

// The shapes the client portal API returns (see docs/openapi.yaml, "Client portal").
export type Role = "member" | "approver";
export type ProjectStatus = "planning" | "active" | "on_hold" | "completed" | "cancelled";
export type MilestoneStatus = "upcoming" | "in_progress" | "awaiting_approval" | "approved" | "done";

export type Me = { id: string; name: string; organizations: { organizationId: string; organizationName: string; role: Role }[] };

export type Milestone = {
  id: string; title: string; description: string; dueOn: string | null; status: MilestoneStatus; sortOrder: number; requiresApproval: boolean;
  approvedAt: string | null; approvedBy: string | null; approvalComment: string | null; canApprove?: boolean;
};
export type Update = { id: string; title: string; body: string; publishedAt: string | null; createdAt: string };
export type Project = {
  id: string; organizationId: string; organizationName: string; name: string; summary: string; status: ProjectStatus;
  startsOn: string | null; targetDate: string | null; managerId?: string; managerName: string | null;
  milestonesTotal: number; milestonesDone: number; createdAt: string; updatedAt: string;
};
export type ProjectDetail = Project & { milestones: Milestone[]; updates: Update[]; yourRole?: Role;
  documents: SharedDocument[]; messages: Message[]; changeRequests: ChangeRequest[];
};
export type SharedDocument = { id: string; title: string; description: string; fileName: string; approvedAt: string | null; approvedBy: string | null; canApprove?: boolean };
export type Message = { id: string; authorName: string; fromStaff: boolean; body: string; createdAt: string };
export type ChangeRequest = { id: string; title: string; description: string; status: string; requestedBy: string; staffResponse: string | null; createdAt: string; canWithdraw?: boolean };
export type Preview = { organizationName: string; role: Role; email: string };

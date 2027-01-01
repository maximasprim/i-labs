import { cookies } from "next/headers";
import { redirect } from "next/navigation";
import { hasSecondFactor, SESSION_COOKIE } from "@/lib/admin/session";
import { adminFetch } from "@/lib/admin/api";
import { Forbidden, Unavailable } from "@/components/admin/ui";
import { AdminShell } from "@/components/admin/AdminShell";

export const dynamic = "force-dynamic";

type Me = { id: string; name: string; role: string };

export default async function ProtectedLayout({ children }: { children: React.ReactNode }) {
  // The API decides who is allowed in. A valid login that is not staff gets "Forbidden" here, and nothing below it renders.
  const me = await adminFetch<Me>("/me");
  const shell = (body: React.ReactNode) => <main className="mx-auto max-w-3xl px-5 py-16">{body}</main>;
  if (me.status === "forbidden" && process.env.STAFF_MFA_REQUIRED === "true") {
    const token = (await cookies()).get(SESSION_COOKIE)?.value;
    if (token && !hasSecondFactor(token)) redirect("/admin/mfa");
  }
  if (me.status === "forbidden") return shell(<><Forbidden /><form action="/api/admin/logout" method="post" className="mt-6 text-center"><button className="text-sm text-signal underline">Sign out</button></form></>);
  if (me.status !== "ok") return shell(<Unavailable />);

  const { role, name } = me.data;
  const leads = ["owner", "admin", "sales"].includes(role);
  const content = ["owner", "admin", "editor"].includes(role);
  const manage = ["owner", "admin"].includes(role);
  const clients = ["owner", "admin", "project_manager"].includes(role);
  const item = (href: string, label: string, icon: string) => ({ href, label, icon });
  // Hiding links is only a convenience: the API enforces every permission.
  const groups = [
    { title: "", items: [item("/admin", "Dashboard", "home")] },
    { title: "Sales", items: leads ? [item("/admin/leads", "Leads", "users"), item("/admin/consultations", "Consultations", "calendar"), item("/admin/conversations", "Conversations", "chat"), item("/admin/reports", "Reports", "chart")] : [] },
    { title: "Clients and money", items: [...(clients ? [item("/admin/clients", "Clients", "briefcase")] : []), ...(role === "owner" ? [item("/admin/payments", "Payments", "card")] : []), item("/admin/academy", "Academy", "book"), ...(manage ? [item("/admin/business", "Business", "briefcase")] : [])] },
    { title: "Website", items: [
      ...(manage ? [item("/admin/home-page", "Home page", "home"), item("/admin/careers", "Careers", "users")] : []),
      ...(content ? [item("/admin/articles", "Articles", "file"), item("/admin/projects", "Projects", "grid"), item("/admin/products", "Products", "grid"), item("/admin/services", "Services", "star"), item("/admin/industries", "Industries", "briefcase"), item("/admin/faqs", "Questions", "help"), item("/admin/technologies", "Technology", "gear"), item("/admin/media", "Pictures", "image")] : []),
    ] },
    { title: "System", items: manage ? [item("/admin/assistant", "Assistant", "chat"), item("/admin/availability", "Availability", "clock"), item("/admin/team", "Team", "users"), item("/admin/scoring", "Scoring", "star"), item("/admin/settings", "Settings", "gear")] : [] },
  ].filter((g) => g.items.length > 0);
  return <AdminShell groups={groups} name={name} role={role} canSearch={leads}>{children}</AdminShell>;
}

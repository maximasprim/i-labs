import Link from "next/link";
import { cookies } from "next/headers";
import { redirect } from "next/navigation";
import { hasSecondFactor, SESSION_COOKIE } from "@/lib/admin/session";
import { adminFetch } from "@/lib/admin/api";
import { Forbidden, Unavailable } from "@/components/admin/ui";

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
  const link = "rounded-md px-3 py-1.5 text-sm text-mist/80 hover:bg-edge hover:text-white";
  return (
    <div className="min-h-screen">
      <header className="border-b border-edge/60 bg-navy/60">
        <nav aria-label="Admin" className="mx-auto flex max-w-6xl flex-wrap items-center gap-1 px-5 py-3">
          <Link href="/admin" className="mr-3 font-display font-semibold">PriMus Admin</Link>
          <Link href="/admin" className={link}>Dashboard</Link>
          <Link href="/admin/academy" className={link}>Academy</Link>
          {me.data.role === "owner" && <Link href="/admin/payments" className={link}>Payments</Link>}
          {manage && <Link href="/admin/business" className={link}>Business</Link>}
          {manage && <Link href="/admin/careers" className={link}>Careers</Link>}
          {manage && <Link href="/admin/home-page" className={link}>Home page</Link>}
          {clients && <Link href="/admin/clients" className={link}>Clients</Link>}
          {/* Hiding links is only a convenience: the API enforces every permission. */}
          {leads && <><Link href="/admin/leads" className={link}>Leads</Link><Link href="/admin/consultations" className={link}>Consultations</Link><Link href="/admin/conversations" className={link}>Conversations</Link><Link href="/admin/reports" className={link}>Reports</Link></>}
          {content && <><Link href="/admin/articles" className={link}>Articles</Link><Link href="/admin/projects" className={link}>Projects</Link><Link href="/admin/products" className={link}>Products</Link><Link href="/admin/services" className={link}>Services</Link><Link href="/admin/industries" className={link}>Industries</Link><Link href="/admin/faqs" className={link}>Questions</Link><Link href="/admin/technologies" className={link}>Technology</Link><Link href="/admin/media" className={link}>Pictures</Link></>}
          {manage && <><Link href="/admin/assistant" className={link}>Assistant</Link><Link href="/admin/availability" className={link}>Availability</Link><Link href="/admin/team" className={link}>Team</Link><Link href="/admin/scoring" className={link}>Scoring</Link><Link href="/admin/settings" className={link}>Settings</Link></>}
          <span className="ml-auto flex items-center gap-3 text-xs text-mist/60">
            {name} · {role}
            <form action="/api/admin/logout" method="post"><button className="text-signal underline">Sign out</button></form>
          </span>
        </nav>
      </header>
      <main className="mx-auto max-w-6xl px-5 py-10">{children}</main>
    </div>
  );
}

import Link from "next/link";
import { portalFetch } from "@/lib/portal/api";
import { Wordmark } from "@/components/Nav";
import { roleLabel } from "@/lib/portal/format";
import type { Me } from "@/lib/portal/types";

export const dynamic = "force-dynamic";

export default async function PortalApp({ children }: { children: React.ReactNode }) {
  const me = await portalFetch<Me>("/me");
  const signOut = (
    <form action="/api/portal/logout" method="post"><button className="rounded-md px-3 py-1.5 text-sm text-mist/80 hover:bg-edge hover:text-white">Sign out</button></form>
  );
  const shell = (body: React.ReactNode) => <main className="mx-auto max-w-xl px-5 py-16">{body}<div className="mt-8">{signOut}</div></main>;
  if (me.status === "no_organization") {
    return shell(<>
      <h1 className="font-display text-3xl font-semibold">You are not linked to a project yet</h1>
      <p className="mt-3 text-mist/80">Your account is not part of a client organization. Open the invitation link we emailed you to join, or ask your project team to send a new one.</p>
    </>);
  }
  if (me.status !== "ok") return shell(<><h1 className="font-display text-3xl font-semibold">Please try again</h1><p role="alert" className="mt-3 text-mist/80">We could not load your portal just now. Reload this page in a moment.</p></>);
  const orgs = [...new Set(me.data.organizations.map((o) => o.organizationName))];
  const approver = me.data.organizations.some((o) => o.role === "approver");
  return (
    <div className="min-h-screen">
      <header className="border-b border-edge/60 bg-navy/60">
        <div className="mx-auto flex max-w-5xl flex-wrap items-center justify-between gap-3 px-5 py-3">
          <div className="flex items-center gap-4"><Wordmark /><Link href="/portal" className="text-sm text-mist/80 hover:text-white">Projects</Link></div>
          <div className="flex flex-wrap items-center gap-3 text-sm">
            <span className="text-mist/70">{me.data.name} · {orgs.join(", ")}{approver ? ` · ${roleLabel.approver}` : ""}</span>
            {signOut}
          </div>
        </div>
      </header>
      <main className="mx-auto max-w-5xl px-5 py-10">{children}</main>
    </div>
  );
}

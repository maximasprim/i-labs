import type { Metadata } from "next";
import { adminFetch } from "@/lib/admin/api";
import { Forbidden, Unavailable } from "@/components/admin/ui";
import { ProviderSwitcher, type AssistantStatus } from "@/components/admin/ProviderSwitcher";

export const metadata: Metadata = { title: "Assistant" };
export const dynamic = "force-dynamic";

type Data = { enabled: boolean; reachable?: boolean; status?: AssistantStatus };

export default async function AssistantAdmin() {
  const r = await adminFetch<Data>("/assistant");
  if (r.status === "forbidden") return <Forbidden />;
  if (r.status !== "ok") return <Unavailable />;
  const d = r.data;
  return (
    <div className="max-w-4xl">
      <h1 className="font-display text-3xl font-semibold">AI assistant</h1>
      {!d.enabled ? (
        <p role="status" className="mt-6 rounded-2xl border border-dashed border-edge p-8 text-sm text-mist/70">The assistant is not connected. Set <code>AI_SERVICE_URL</code> on the API to turn it on. Visitors will not see the chat until then.</p>
      ) : !d.reachable || !d.status ? (
        <p role="alert" className="mt-6 rounded-2xl border border-edge bg-navy/60 p-8 text-sm text-mist/80">The AI service did not respond. Visitors are shown a message pointing them to the project form until it is back.</p>
      ) : (
        <>
          <section className="mt-8 grid gap-4 sm:grid-cols-3">
            <div className="rounded-2xl border border-edge bg-navy/40 p-5"><p className="text-2xl font-semibold">{d.status.requestsToday}<span className="text-sm font-normal text-mist/60"> / {d.status.dailyLimit}</span></p><p className="text-xs text-mist/60">Model requests today (daily cap)</p></div>
            <div className="rounded-2xl border border-edge bg-navy/40 p-5"><p className="text-2xl font-semibold">{d.status.sessions}</p><p className="text-xs text-mist/60">Conversations in memory</p></div>
            <div className="rounded-2xl border border-edge bg-navy/40 p-5"><p className="text-2xl font-semibold">{d.status.chain.length === 0 ? "None" : d.status.chain.join(" → ")}</p><p className="text-xs text-mist/60">Order tried (active first, then backups)</p></div>
          </section>
          <section className="mt-10"><h2 className="font-display text-xl font-semibold">Provider</h2><div className="mt-4"><ProviderSwitcher status={d.status} /></div></section>
        </>
      )}
    </div>
  );
}

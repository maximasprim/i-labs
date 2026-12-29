import Link from "next/link";
import { notFound } from "next/navigation";
import type { Metadata } from "next";
import { adminFetch } from "@/lib/admin/api";
import { Forbidden, Unavailable } from "@/components/admin/ui";
import { EraseConversation } from "@/components/admin/EraseConversation";

export const metadata: Metadata = { title: "Conversation", robots: { index: false } };
export const dynamic = "force-dynamic";

type Detail = {
  conversation: { id: string; startedAt: string; lastMessageAt: string; expiresAt: string; messageCount: number; escalated: boolean };
  messages: { role: "visitor" | "assistant"; content: string; mode?: string; createdAt: string }[];
};
type Me = { role: string };

const when = (iso: string) => new Intl.DateTimeFormat("en-GB", { day: "numeric", month: "short", year: "numeric", hour: "2-digit", minute: "2-digit", hourCycle: "h23", timeZone: "UTC", timeZoneName: "short" }).format(new Date(iso));

export default async function ConversationPage(props: { params: Promise<{ id: string }> }) {
  const params = await props.params;
  const [r, me] = await Promise.all([adminFetch<Detail>(`/conversations/${encodeURIComponent(params.id)}`), adminFetch<Me>("/me")]);
  if (r.status === "notfound") notFound();
  if (r.status === "forbidden") return <Forbidden />;
  if (r.status !== "ok") return <Unavailable />;
  const canErase = me.status === "ok" && (me.data.role === "owner" || me.data.role === "admin");
  const { conversation: c, messages } = r.data;

  return (
    <>
      <Link href="/admin/conversations" className="text-sm text-signal hover:underline">← All conversations</Link>
      <h1 className="mt-3 font-display text-3xl font-semibold">Conversation</h1>
      <p className="mt-2 text-sm text-mist/70">Started {when(c.startedAt)} · last message {when(c.lastMessageAt)} · deleted automatically on {when(c.expiresAt)}{c.escalated && " · the assistant handed this to a human"}</p>
      <p role="note" className="mt-2 text-xs text-mist/60">Visitor text is shown exactly as typed, as plain text. Opening this page has been logged.</p>
      <ol className="mt-6 space-y-3">
        {messages.map((m, i) => (
          <li key={i} className={m.role === "visitor" ? "ml-8" : "mr-8"}>
            <p className="text-xs text-mist/60">{m.role === "visitor" ? "Visitor" : `Assistant${m.mode ? ` (${m.mode})` : ""}`} · {when(m.createdAt)}</p>
            <p className={`mt-1 whitespace-pre-wrap break-words rounded-xl px-3 py-2 text-sm ${m.role === "visitor" ? "bg-edge text-white" : "border border-edge text-mist/90"}`}>{m.content}</p>
          </li>
        ))}
      </ol>
      {canErase && <div className="mt-10 border-t border-edge/50 pt-6"><EraseConversation id={c.id} /></div>}
    </>
  );
}

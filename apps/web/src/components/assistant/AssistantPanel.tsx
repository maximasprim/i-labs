"use client";
import type { LeadOptions } from "@/lib/leadOptions";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useRef, useState } from "react";
import { requestBrief, saveBriefPrefill } from "@/lib/briefPrefill";
import { ConsultLink } from "@/components/ConsultLink";
import { MAX_MESSAGE, prefillFrom, savePrefill, sendMessage, type ChatMessage } from "@/lib/assistant";

const starters = ["I want to automate parts of my business", "I need a website or a mobile app", "I would like to add AI to our operations"];
const errors = {
  rate: "You are sending messages quickly. Please wait a moment and try again.",
  disabled: "The assistant is not available right now. You can use the project form instead.",
  invalid: "That message could not be sent. Please shorten it and try again.",
  network: "We could not reach the assistant. Check your connection and try again.",
} as const;

export function AssistantPanel({ onClose, retentionDays = 0, options }: { onClose: () => void; retentionDays?: number; options?: LeadOptions }) {
  const [messages, setMessages] = useState<ChatMessage[]>([]);
  const [input, setInput] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [briefBusy, setBriefBusy] = useState(false);
  const router = useRouter();
  const sessionId = useRef<string | undefined>(undefined);
  const nextId = useRef(1);
  const inputRef = useRef<HTMLTextAreaElement>(null);
  const endRef = useRef<HTMLDivElement>(null);
  const panelRef = useRef<HTMLElement>(null);

  useEffect(() => { inputRef.current?.focus(); }, []);
  // While a reply is loading the Send button is disabled, which drops keyboard focus to the page. Put it back in the
  // message box when the reply arrives, unless the person has deliberately moved on to something else.
  useEffect(() => {
    if (busy) return;
    const a = document.activeElement;
    if (!a || a === document.body || panelRef.current?.contains(a)) inputRef.current?.focus();
  }, [busy]);
  // Escape closes the chat from inside it, or from the bare page when focus was lost. It does not react to Escape
  // pressed inside some other field on the page, because the chat is not modal.
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== "Escape") return;
      const a = document.activeElement;
      if (!a || a === document.body || panelRef.current?.contains(a)) onClose();
    };
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, [onClose]);
  useEffect(() => { endRef.current?.scrollIntoView?.({ block: "end" }); }, [messages, busy]);

  async function send(text: string) {
    const msg = text.trim();
    if (!msg || busy) return;
    setError(null); setBusy(true); setInput("");
    setMessages((m) => [...m, { id: nextId.current++, role: "user", text: msg }]);
    const result = await sendMessage(msg, sessionId.current);
    setBusy(false);
    if (!result.ok) { setError(errors[result.kind]); setInput(msg); return; }
    sessionId.current = result.reply.sessionId || sessionId.current;
    setMessages((m) => [...m, { id: nextId.current++, role: "assistant", text: result.reply.reply, reply: result.reply }]);
  }

  const last = [...messages].reverse().find((m) => m.role === "assistant")?.reply;
  const userTurns = messages.filter((m) => m.role === "user").length;
  const showHandoff = !!last && (last.escalate || userTurns >= 2);
  const handoff = () => savePrefill(prefillFrom(messages));

  async function makeBrief() {
    if (!sessionId.current || briefBusy) return;
    setError(null); setBriefBusy(true);
    const r = await requestBrief(sessionId.current, options);
    setBriefBusy(false);
    if (!r.ok) {
      setError({ expired: "This conversation has ended. Please start a new chat.", nothing: "Tell me about your project first.", rate: errors.rate, unavailable: "I could not prepare the brief right now. You can still use the project form." }[r.kind]);
      return;
    }
    saveBriefPrefill(r.brief);
    router.push("/project-builder");
  }

  return (
    <section ref={panelRef} role="dialog" aria-modal="false" aria-labelledby="assistant-title"
      className="fixed bottom-20 right-4 z-50 flex max-h-[min(36rem,calc(100vh-7rem))] w-[calc(100vw-2rem)] max-w-sm flex-col rounded-2xl border border-edge bg-navy shadow-2xl">
      <header className="flex items-start justify-between gap-3 border-b border-edge px-4 py-3">
        <div>
          <h2 id="assistant-title" className="font-display text-base font-semibold">PriMus Technology Assistant</h2>
          <p className="text-xs text-mist/60">AI-generated answers. Preliminary, not a quote. <Link href="/privacy" className="underline">Privacy</Link></p>
          {retentionDays > 0 && <p data-testid="retention-notice" className="mt-1 text-xs text-warn">This chat is saved for {retentionDays} {retentionDays === 1 ? "day" : "days"} so our team can review it. Please do not share passwords or sensitive details.</p>}
        </div>
        <button type="button" onClick={onClose} aria-label="Close assistant" className="rounded-md px-2 py-1 text-mist/70 hover:bg-edge hover:text-white">×</button>
      </header>

      <div role="log" aria-live="polite" aria-relevant="additions" className="flex-1 space-y-3 overflow-y-auto px-4 py-3 text-sm">
        {messages.length === 0 && (
          <div>
            <p className="text-mist/80">Tell me what you are trying to achieve and I will point you to the right services and help prepare a project brief.</p>
            <ul className="mt-3 flex flex-col gap-2">
              {starters.map((s) => <li key={s}><button type="button" onClick={() => send(s)} className="w-full rounded-lg border border-edge px-3 py-2 text-left text-xs hover:border-signal">{s}</button></li>)}
            </ul>
          </div>
        )}
        {messages.map((m) => (
          <div key={m.id} className={m.role === "user" ? "ml-8" : "mr-4"}>
            <span className="sr-only">{m.role === "user" ? "You said:" : "Assistant said:"}</span>
            <p className={`whitespace-pre-wrap break-words rounded-xl px-3 py-2 ${m.role === "user" ? "bg-edge text-white" : "border border-edge text-mist/90"}`}>{m.text}</p>
            {m.reply && m.reply.recommendations.length > 0 && (
              <ul className="mt-2 flex flex-wrap gap-2">
                {m.reply.recommendations.map((r) => <li key={r.slug}><Link href={r.url} className="rounded-full border border-signal/60 px-3 py-1 text-xs text-signal hover:bg-edge">{r.title}</Link></li>)}
              </ul>
            )}
          </div>
        ))}
        {busy && <p role="status" className="text-xs text-mist/60">The assistant is writing…</p>}
        {error && <p role="alert" className="text-xs text-danger">{error}</p>}
        {showHandoff && (
          <div className="rounded-xl border border-signal/50 p-3 text-xs">
            <p className="text-mist/80">Ready to take this further? You will review everything first, and nothing is sent until you submit a form.</p>
            <div className="mt-2 flex flex-wrap gap-2">
              <Link href="/start-a-project" onClick={handoff} className="rounded-full bg-signal px-3 py-1.5 font-medium text-ink hover:bg-white">Continue to the project form</Link>
              <button type="button" onClick={makeBrief} disabled={briefBusy} className="rounded-full border border-edge px-3 py-1.5 hover:border-signal disabled:opacity-60">{briefBusy ? "Preparing your brief…" : "Create a project brief from this chat"}</button>
              <ConsultLink className="rounded-full border border-edge px-3 py-1.5 hover:border-signal">Book a consultation</ConsultLink>
            </div>
          </div>
        )}
        <div ref={endRef} />
      </div>

      <form onSubmit={(e) => { e.preventDefault(); send(input); }} className="border-t border-edge p-3">
        <label htmlFor="assistant-input" className="sr-only">Your message</label>
        <textarea id="assistant-input" ref={inputRef} rows={2} maxLength={MAX_MESSAGE} value={input} disabled={busy}
          onChange={(e) => setInput(e.target.value)}
          onKeyDown={(e) => { if (e.key === "Enter" && !e.shiftKey) { e.preventDefault(); send(input); } }}
          placeholder="Describe what you need" className="w-full resize-none rounded-lg border border-edge bg-ink px-3 py-2 text-sm text-white placeholder:text-mist/70" />
        <div className="mt-2 flex items-center justify-between">
          <span className="text-xs text-mist/60">{input.length > 800 ? `${input.length}/${MAX_MESSAGE}` : "Enter to send"}</span>
          <button disabled={busy || !input.trim()} className="rounded-full bg-signal px-4 py-1.5 text-sm font-medium text-ink hover:bg-white disabled:opacity-50">Send</button>
        </div>
      </form>
    </section>
  );
}

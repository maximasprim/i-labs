"use client";
import type { LeadOptions } from "@/lib/leadOptions";
import { track } from "@/lib/analytics";
import dynamic from "next/dynamic";
import { useEffect, useRef, useState } from "react";

// The chat code is only downloaded the first time a visitor opens it, so it costs the rest of the site nothing.
const Panel = dynamic(() => import("./AssistantPanel").then((m) => m.AssistantPanel), { ssr: false });

export function AssistantWidget({ options }: { options?: LeadOptions } = {}) {
  const [enabled, setEnabled] = useState(false);
  const [open, setOpen] = useState(false);
  const [retentionDays, setRetentionDays] = useState(0);
  // Asked at load time (not baked into the page), so switching the assistant on or off takes effect within seconds.
  useEffect(() => {
    let live = true;
    fetch("/api/assistant/status").then((r) => r.json()).then((j) => { if (!live) return; setEnabled(j?.data?.enabled === true); const d = j?.data?.retentionDays; setRetentionDays(Number.isInteger(d) && d > 0 ? d : 0); }).catch(() => {});
    return () => { live = false; };
  }, []);
  const launcher = useRef<HTMLButtonElement>(null);
  const close = () => { setOpen(false); launcher.current?.focus(); };
  if (!enabled) return null;
  const label = open ? "Close assistant" : "Ask our assistant";
  return (
    <>
      {open && <Panel onClose={close} retentionDays={retentionDays} options={options} />}
      <button ref={launcher} type="button" aria-expanded={open} aria-haspopup="dialog" aria-label={label} onClick={() => { if (open) close(); else { track("assistant_open"); setOpen(true); } }}
        className="group fixed bottom-4 right-4 z-50 flex h-12 items-center rounded-full bg-signal text-ink shadow-lg transition duration-300 hover:shadow-[0_0_24px_rgb(45_212_240/0.6)] active:scale-95">
        {/* Two slow rings, half a beat apart, invite a click while the chat is closed. */}
        {!open && [0, 1.2].map((delay) => <span key={delay} aria-hidden="true" style={{ animationDelay: `-${delay}s` }} className="pointer-events-none absolute inset-0 -z-10 rounded-full border-2 border-signal motion-safe:animate-[ping_2.4s_cubic-bezier(0,0,0.2,1)_infinite] group-hover:hidden group-focus-visible:hidden" />)}
        {/* The words slide out on hover or keyboard focus. */}
        <span aria-hidden="true" className="max-w-0 overflow-hidden whitespace-nowrap text-sm font-medium opacity-0 transition-all duration-300 group-hover:max-w-[12rem] group-hover:pl-5 group-hover:opacity-100 group-focus-visible:max-w-[12rem] group-focus-visible:pl-5 group-focus-visible:opacity-100">{label}</span>
        <span aria-hidden="true" className="grid h-12 w-12 place-items-center">
          <svg viewBox="0 0 24 24" className="h-6 w-6 fill-none stroke-current" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round">
            {open ? <path d="M6 6l12 12M18 6L6 18" /> : (
              <>
                <path d="M21 11.5a8.4 8.4 0 0 1-12.3 7.4L3 21l2.1-5.7A8.4 8.4 0 1 1 21 11.5z" />
                {[8.5, 12.5, 16.5].map((x, i) => <circle key={x} cx={x} cy="11.5" r="1.2" className="fill-current stroke-none motion-safe:animate-pulse" style={{ animationDelay: `${i * 0.3}s` }} />)}
              </>
            )}
          </svg>
        </span>
      </button>
    </>
  );
}
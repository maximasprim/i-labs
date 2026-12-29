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
  return (
    <>
      {open && <Panel onClose={close} retentionDays={retentionDays} options={options} />}
      <button ref={launcher} type="button" aria-expanded={open} aria-haspopup="dialog" onClick={() => { if (open) close(); else { track("assistant_open"); setOpen(true); } }}
        className="fixed bottom-4 right-4 z-50 rounded-full bg-signal px-5 py-3 text-sm font-medium text-ink shadow-lg hover:bg-white">
        {open ? "Close assistant" : "Ask our assistant"}
      </button>
    </>
  );
}

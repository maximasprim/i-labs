"use client";
import { useState } from "react";
import { useRouter } from "next/navigation";

export type ProviderStatus = { name: string; model: string | null; state: string; primary: boolean; fallback: boolean };
export type AssistantStatus = { providers: ProviderStatus[]; chain: string[]; requestsToday: number; dailyLimit: number; sessions: number };

const labels: Record<string, string> = { gemini: "Google Gemini", openai: "OpenAI", anthropic: "Anthropic Claude" };
const stateText: Record<string, string> = { ready: "Ready", cooling_down: "Paused after errors", not_configured: "No API key" };

export function ProviderSwitcher({ status }: { status: AssistantStatus }) {
  const router = useRouter();
  const [busy, setBusy] = useState<string | null>(null);
  const [msg, setMsg] = useState<{ ok: boolean; text: string } | null>(null);

  async function choose(name: string) {
    setBusy(name); setMsg(null);
    try {
      const res = await fetch("/api/admin/assistant/provider", { method: "POST", headers: { "Content-Type": "application/json", "X-Requested-With": "pm-admin" }, body: JSON.stringify({ provider: name }) });
      if (res.status === 401) { window.location.href = "/admin/login?expired=1"; return; }
      const json = await res.json().catch(() => ({}));
      if (res.ok) { setMsg({ ok: true, text: `${labels[name]} is now the active provider.` }); router.refresh(); }
      else setMsg({ ok: false, text: json.error?.message ?? "Could not switch provider." });
    } catch {
      setMsg({ ok: false, text: "Could not reach the server." });
    } finally {
      setBusy(null);
    }
  }

  return (
    <div>
      <div className="overflow-x-auto">
        <table className="w-full min-w-[520px] text-left text-sm">
          <caption className="sr-only">AI providers</caption>
          <thead className="text-xs text-mist/60"><tr><th className="py-2 pr-4">Provider</th><th className="pr-4">Model</th><th className="pr-4">State</th><th className="pr-4">Role</th><th><span className="sr-only">Action</span></th></tr></thead>
          <tbody>
            {status.providers.map((p) => (
              <tr key={p.name} className="border-t border-edge/50">
                <td className="py-3 pr-4 font-medium">{labels[p.name] ?? p.name}</td>
                <td className="pr-4 text-mist/70">{p.model ?? "Not set"}</td>
                <td className={`pr-4 ${p.state === "ready" ? "text-success" : p.state === "cooling_down" ? "text-warn" : "text-mist/60"}`}>{stateText[p.state] ?? p.state}</td>
                <td className="pr-4 text-mist/70">{p.primary ? "Active" : p.fallback ? "Backup" : ""}</td>
                <td>
                  {!p.primary && p.state !== "not_configured" && (
                    <button type="button" disabled={busy !== null} onClick={() => choose(p.name)} aria-label={`Make ${labels[p.name]} the active provider`}
                      className="rounded-full border border-signal px-3 py-1 text-xs hover:bg-navy disabled:opacity-50">{busy === p.name ? "Switching" : "Make active"}</button>
                  )}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      {msg && <p role={msg.ok ? "status" : "alert"} className={`mt-4 text-sm ${msg.ok ? "text-success" : "text-danger"}`}>{msg.text}</p>}
      <p className="mt-6 text-xs text-mist/60">Switching takes effect immediately and lasts until the AI service restarts. To make a choice permanent, set <code>LLM_PROVIDER</code> in the AI service settings. Providers with no API key cannot be selected.</p>
    </div>
  );
}

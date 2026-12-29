export type Rec = { slug: string; title: string; url: string };
export type AssistantReply = {
  sessionId: string; reply: string; mode: "ai" | "fallback" | "escalated" | "limited" | "unavailable";
  recommendations: Rec[]; escalate: boolean; cta: string; disclosure: string;
};
export type ChatMessage = { id: number; role: "user" | "assistant"; text: string; reply?: AssistantReply };

export const PREFILL_KEY = "pm_prefill";
export const MAX_MESSAGE = 1000;

/** What the visitor wrote, joined for the project form. Only their own words; the assistant's text is never copied. */
export function prefillFrom(messages: ChatMessage[], limit = 1500): string {
  return messages.filter((m) => m.role === "user").map((m) => m.text.trim()).join("\n\n").slice(0, limit);
}

export function savePrefill(text: string) {
  try { sessionStorage.setItem(PREFILL_KEY, text); } catch { /* storage can be blocked; the form simply opens empty */ }
}

export function takePrefill(): string {
  try {
    const v = sessionStorage.getItem(PREFILL_KEY) ?? "";
    sessionStorage.removeItem(PREFILL_KEY);
    return v.slice(0, 1500);
  } catch {
    return "";
  }
}

export type SendResult = { ok: true; reply: AssistantReply } | { ok: false; kind: "rate" | "disabled" | "invalid" | "network" };

export async function sendMessage(message: string, sessionId: string | undefined): Promise<SendResult> {
  try {
    const res = await fetch("/api/assistant/chat", { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ message, ...(sessionId ? { sessionId } : {}) }) });
    if (res.status === 429) return { ok: false, kind: "rate" };
    if (res.status === 503) return { ok: false, kind: "disabled" };
    if (res.status === 422 || res.status === 400) return { ok: false, kind: "invalid" };
    const json = await res.json();
    if (!res.ok || !json?.data) return { ok: false, kind: "network" };
    return { ok: true, reply: json.data as AssistantReply };
  } catch {
    return { ok: false, kind: "network" };
  }
}

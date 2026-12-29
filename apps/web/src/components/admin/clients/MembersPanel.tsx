"use client";
import { useRouter } from "next/navigation";
import { useId, useState } from "react";
import { adminSend, fieldsOf, message } from "@/lib/admin/request";
import { inputCls } from "../ui";
import { formatDate, roleLabel } from "@/lib/portal/format";
import { roleOptions, type Invitation, type Member } from "@/lib/admin/clients";
import type { Role } from "@/lib/portal/types";

const btn = "rounded-full bg-signal px-5 py-2 text-sm font-medium text-ink hover:bg-white disabled:opacity-60";
const small = "rounded-full border border-edge px-3 py-1 text-xs hover:border-signal disabled:opacity-60";

export function InviteForm({ orgId, disabled }: { orgId: string; disabled: boolean }) {
  const router = useRouter();
  const id = useId();
  const [email, setEmail] = useState("");
  const [role, setRole] = useState<Role>("member");
  const [err, setErr] = useState("");
  const [busy, setBusy] = useState(false);
  const [made, setMade] = useState<{ email: string; url: string; emailed: boolean } | null>(null);
  const [copied, setCopied] = useState(false);

  async function invite(e: React.FormEvent) {
    e.preventDefault();
    setBusy(true); setErr(""); setMade(null); setCopied(false);
    try {
      const r = await adminSend("POST", `/portal/organizations/${orgId}/invitations`, { email, role });
      if (!r) return;
      if (r.ok) {
        const d = r.json.data as { invitation: Invitation; acceptUrl: string; emailed: boolean };
        setMade({ email: d.invitation.email, url: d.acceptUrl, emailed: d.emailed }); setEmail(""); router.refresh();
        return;
      }
      setErr(fieldsOf(r).email ?? fieldsOf(r).role ?? message(r, "Could not send the invitation."));
    } catch { setErr("Could not reach the server."); } finally { setBusy(false); }
  }
  async function copy() {
    try { await navigator.clipboard.writeText(made!.url); setCopied(true); } catch { setCopied(false); }
  }
  return (
    <div>
      <form onSubmit={invite} className="flex flex-wrap items-end gap-3" noValidate>
        <div className="min-w-64 flex-1 text-sm"><label htmlFor={`${id}e`}>Invite by email</label><input id={`${id}e`} type="email" value={email} onChange={(e) => setEmail(e.target.value)} maxLength={200} required disabled={disabled} aria-invalid={!!err} aria-describedby={err ? `${id}x` : undefined} className={inputCls} placeholder="name@company.com" /></div>
        <div className="text-sm"><label htmlFor={`${id}r`}>Role</label><select id={`${id}r`} value={role} onChange={(e) => setRole(e.target.value as Role)} disabled={disabled} className={inputCls}>{roleOptions.map((o) => <option key={o.value} value={o.value}>{o.label}</option>)}</select></div>
        <button disabled={busy || disabled} className={btn}>{busy ? "Sending…" : "Send invitation"}</button>
      </form>
      {disabled && <p className="mt-2 text-xs text-mist/70">This organization is archived. Make it active to invite people.</p>}
      {err && <p id={`${id}x`} role="alert" className="mt-2 text-sm text-danger">{err}</p>}
      {made && (
        <div role="status" className="mt-4 space-y-2 rounded-xl border border-success/50 p-4 text-sm">
          <p>Invitation created for <strong>{made.email}</strong>. {made.emailed ? "We emailed them the link." : "Email is not set up here, so send them this link yourself."}</p>
          <p className="text-xs text-mist/70">This link is shown only now and cannot be looked up again. It works once, for 7 days, and only for that email address.</p>
          <div className="flex flex-wrap items-center gap-2">
            <input readOnly aria-label="Invitation link" value={made.url} onFocus={(e) => e.currentTarget.select()} className="min-w-64 flex-1 rounded-lg border border-edge bg-navy px-3 py-2 text-xs text-white" />
            <button type="button" onClick={copy} className={small}>{copied ? "Copied" : "Copy link"}</button>
          </div>
        </div>
      )}
    </div>
  );
}

export function InvitationList({ invitations }: { invitations: Invitation[] }) {
  const router = useRouter();
  const [busy, setBusy] = useState<string | null>(null);
  const [err, setErr] = useState("");
  async function revoke(i: Invitation) {
    setBusy(i.id); setErr("");
    try {
      const r = await adminSend("DELETE", `/portal/invitations/${i.id}`);
      if (!r) return;
      if (r.ok) router.refresh(); else setErr(message(r, "Could not withdraw the invitation."));
    } catch { setErr("Could not reach the server."); } finally { setBusy(null); }
  }
  if (invitations.length === 0) return <p className="text-sm text-mist/70">No invitations are waiting.</p>;
  return (
    <div>
      <ul className="divide-y divide-edge/60 rounded-xl border border-edge">
        {invitations.map((i) => (
          <li key={i.id} className="flex flex-wrap items-center justify-between gap-3 px-4 py-3 text-sm">
            <span>{i.email} <span className="text-mist/60">· {roleLabel[i.role]} · {i.expired ? "expired" : `expires ${formatDate(i.expiresAt.slice(0, 10))}`}</span></span>
            <button type="button" disabled={busy === i.id} onClick={() => revoke(i)} aria-label={`Withdraw invitation for ${i.email}`} className={small}>Withdraw</button>
          </li>
        ))}
      </ul>
      {err && <p role="alert" className="mt-2 text-sm text-danger">{err}</p>}
    </div>
  );
}

export function MembersTable({ members }: { members: Member[] }) {
  const router = useRouter();
  const [busy, setBusy] = useState<string | null>(null);
  const [err, setErr] = useState("");
  async function change(m: Member, patch: { role?: Role; isActive?: boolean }) {
    setBusy(m.id); setErr("");
    try {
      const r = await adminSend("PATCH", `/portal/members/${m.id}`, patch);
      if (!r) return;
      if (r.ok) router.refresh(); else setErr(message(r, "Could not change this member."));
    } catch { setErr("Could not reach the server."); } finally { setBusy(null); }
  }
  if (members.length === 0) return <p className="text-sm text-mist/70">Nobody has joined yet. Send an invitation above.</p>;
  return (
    <div className="overflow-x-auto">
      <table className="w-full text-left text-sm">
        <caption className="sr-only">People in this organization</caption>
        <thead><tr className="border-b border-edge text-mist/70"><th scope="col" className="py-2 pr-4 font-medium">Name</th><th scope="col" className="py-2 pr-4 font-medium">Email</th><th scope="col" className="py-2 pr-4 font-medium">Role</th><th scope="col" className="py-2 pr-4 font-medium">Access</th></tr></thead>
        <tbody>
          {members.map((m) => (
            <tr key={m.id} className="border-b border-edge/50">
              <th scope="row" className="py-2 pr-4 font-medium">{m.fullName}</th>
              <td className="py-2 pr-4 text-mist/80">{m.email}</td>
              <td className="py-2 pr-4">
                <select aria-label={`Role for ${m.fullName}`} value={m.role} disabled={busy === m.id || !m.isActive} onChange={(e) => change(m, { role: e.target.value as Role })} className="rounded-lg border border-edge bg-navy px-2 py-1 text-sm text-white">
                  {roleOptions.map((o) => <option key={o.value} value={o.value}>{roleLabel[o.value]}</option>)}
                </select>
              </td>
              <td className="py-2 pr-4">
                <span className={m.isActive ? "text-success" : "text-mist/60"}>{m.isActive ? "Active" : "Removed"}</span>{" "}
                <button type="button" disabled={busy === m.id} onClick={() => change(m, { isActive: !m.isActive })} aria-label={`${m.isActive ? "Remove access for" : "Restore access for"} ${m.fullName}`} className={small}>{m.isActive ? "Remove access" : "Restore access"}</button>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      {err && <p role="alert" className="mt-2 text-sm text-danger">{err}</p>}
    </div>
  );
}

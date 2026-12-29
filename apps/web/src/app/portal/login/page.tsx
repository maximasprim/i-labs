import Link from "next/link";
import { devLoginEnabled, supabaseConfigured } from "@/lib/admin/auth";
import { safePortalNext } from "@/lib/portal/session";
import { inputCls } from "@/components/admin/ui";
import { Wordmark } from "@/components/Nav";

const messages: Record<string, string> = {
  invalid: "Email or password is incorrect.",
  rate: "Too many attempts. Wait a minute and try again.",
  unavailable: "We could not reach the sign-in service. Try again shortly.",
  config: "Sign-in is not configured for this environment.",
};

export default async function PortalLogin(props: { searchParams: Promise<{ error?: string; expired?: string; next?: string }> }) {
  const sp = await props.searchParams;
  const next = safePortalNext(sp.next);
  const dev = devLoginEnabled();
  const error = sp.error ? messages[sp.error] ?? messages.invalid : sp.expired ? "Your session ended. Sign in again." : null;
  const signup = `/portal/signup${next !== "/portal" ? `?next=${encodeURIComponent(next)}` : ""}`;
  return (
    <main className="mx-auto flex min-h-screen max-w-sm flex-col justify-center px-5 py-10">
      <Wordmark />
      <h1 className="mt-8 font-display text-3xl font-semibold">Client sign in</h1>
      <p className="mt-2 text-sm text-mist/70">See your projects, progress and approvals.</p>
      {dev && <p role="note" className="mt-4 rounded-lg border border-warn/50 p-3 text-xs text-warn">Development sign-in: email only, no password. This is disabled in production.</p>}
      {error && <p role="alert" className="mt-4 text-sm text-danger">{error}</p>}
      <form action="/api/portal/login" method="post" className="mt-6 space-y-4">
        <input type="hidden" name="next" value={next} />
        <div className="text-sm"><label htmlFor="email">Email</label><input id="email" name="email" type="email" autoComplete="username" required className={inputCls} /></div>
        {!dev && <div className="text-sm"><label htmlFor="password">Password</label><input id="password" name="password" type="password" autoComplete="current-password" required className={inputCls} /></div>}
        <button className="w-full rounded-full bg-signal px-5 py-2.5 text-sm font-medium text-ink hover:bg-white">Sign in</button>
      </form>
      <p className="mt-6 text-sm text-mist/75">Invited to a project? <Link className="underline" href={signup}>Create your account</Link> first, then open your invitation link.</p>
      {!supabaseConfigured() && !dev && <p className="mt-4 text-xs text-mist/60">Sign-in is not configured here.</p>}
    </main>
  );
}

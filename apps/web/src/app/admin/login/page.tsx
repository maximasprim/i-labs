import { devLoginEnabled, supabaseConfigured } from "@/lib/admin/auth";
import { safeNext } from "@/lib/admin/session";
import { inputCls } from "@/components/admin/ui";

const messages: Record<string, string> = {
  invalid: "Email or password is incorrect.",
  rate: "Too many attempts. Wait a minute and try again.",
  unavailable: "We could not reach the sign-in service. Try again shortly.",
  config: "Sign-in is not configured for this environment.",
};

export default async function Login(
  props: { searchParams: Promise<{ error?: string; expired?: string; next?: string }> }
) {
  const searchParams = await props.searchParams;
  const needsPassword = supabaseConfigured();
  const dev = devLoginEnabled();
  const error = searchParams.error ? messages[searchParams.error] ?? messages.invalid : searchParams.expired ? "Your session ended. Sign in again." : null;
  return (
    <main className="mx-auto flex min-h-screen max-w-sm flex-col justify-center px-5">
      <h1 className="font-display text-3xl font-semibold">Staff sign in</h1>
      <p className="mt-2 text-sm text-mist/70">PriMus Solutions administration. Authorized staff only.</p>
      {dev && <p role="note" className="mt-4 rounded-lg border border-warn/50 p-3 text-xs text-warn">Development sign-in: email only, no password. This is disabled in production.</p>}
      {error && <p role="alert" className="mt-4 text-sm text-danger">{error}</p>}
      <form action="/api/admin/login" method="post" className="mt-6 space-y-4">
        <input type="hidden" name="next" value={safeNext(searchParams.next)} />
        <div className="text-sm"><label htmlFor="email">Email</label><input id="email" name="email" type="email" autoComplete="username" required className={inputCls} /></div>
        {needsPassword && <div className="text-sm"><label htmlFor="password">Password</label><input id="password" name="password" type="password" autoComplete="current-password" required className={inputCls} /></div>}
        <button className="w-full rounded-full bg-signal px-5 py-2.5 text-sm font-medium text-ink hover:bg-white">Sign in</button>
      </form>
    </main>
  );
}

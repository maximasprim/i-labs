import Link from "next/link";
import { devLoginEnabled } from "@/lib/admin/auth";
import { safePortalNext } from "@/lib/portal/session";
import { inputCls } from "@/components/admin/ui";
import { Wordmark } from "@/components/Nav";

const messages: Record<string, string> = {
  email: "Enter a valid email address.",
  password: "Use a password of at least 8 characters.",
  rate: "Too many attempts. Wait a minute and try again.",
  failed: "We could not create the account. Use a password of at least 8 characters, or sign in if you already have one.",
  unavailable: "We could not reach the sign-in service. Try again shortly.",
  config: "Sign-up is not configured for this environment.",
};

export default async function PortalSignup(props: { searchParams: Promise<{ error?: string; sent?: string; next?: string }> }) {
  const sp = await props.searchParams;
  const next = safePortalNext(sp.next);
  const dev = devLoginEnabled();
  const login = `/portal/login${next !== "/portal" ? `?next=${encodeURIComponent(next)}` : ""}`;
  if (sp.sent) {
    return (
      <main className="mx-auto flex min-h-screen max-w-sm flex-col justify-center px-5 py-10">
        <Wordmark />
        <h1 className="mt-8 font-display text-3xl font-semibold">Check your email</h1>
        <p role="status" className="mt-3 text-sm text-mist/80">We sent a message to confirm your email address. Open the link in it, then {next === "/portal/learning" ? "sign in here" : "come back to your invitation link and sign in"}. If you do not see it, check your spam folder.</p>
        <p className="mt-6 text-sm"><Link className="underline" href={login}>Go to sign in</Link></p>
      </main>
    );
  }
  const error = sp.error ? messages[sp.error] ?? messages.failed : null;
  return (
    <main className="mx-auto flex min-h-screen max-w-sm flex-col justify-center px-5 py-10">
      <Wordmark />
      <h1 className="mt-8 font-display text-3xl font-semibold">Create your account</h1>
      <p className="mt-2 text-sm text-mist/70">{next === "/portal/learning" ? "Use the email address you registered for training with." : "Use the email address your invitation was sent to."} You will confirm it by email.</p>
      {dev && <p role="note" className="mt-4 rounded-lg border border-warn/50 p-3 text-xs text-warn">Development sign-up: the account is created and confirmed at once, and the password is not stored. This is disabled in production.</p>}
      {error && <p role="alert" className="mt-4 text-sm text-danger">{error}</p>}
      <form action="/api/portal/signup" method="post" className="mt-6 space-y-4">
        <input type="hidden" name="next" value={next} />
        <div className="text-sm"><label htmlFor="email">Email</label><input id="email" name="email" type="email" autoComplete="username" required className={inputCls} /></div>
        <div className="text-sm"><label htmlFor="password">Password</label><input id="password" name="password" type="password" autoComplete="new-password" required minLength={8} aria-describedby="pw-help" className={inputCls} /><p id="pw-help" className="mt-1 text-xs text-mist/60">At least 8 characters.</p></div>
        <button className="w-full rounded-full bg-signal px-5 py-2.5 text-sm font-medium text-ink hover:bg-white">Create account</button>
      </form>
      <p className="mt-6 text-sm text-mist/75">Already have an account? <Link className="underline" href={login}>Sign in</Link></p>
    </main>
  );
}

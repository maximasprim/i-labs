import Link from "next/link";
import { cookies } from "next/headers";
import { AcceptInvitation } from "@/components/portal/AcceptInvitation";
import { Wordmark } from "@/components/Nav";
import { previewInvitation } from "@/lib/portal/api";
import { acceptPath, CLIENT_COOKIE } from "@/lib/portal/session";
import { roleLabel } from "@/lib/portal/format";
import type { Preview } from "@/lib/portal/types";

export const metadata = { title: "Accept your invitation" };
export const dynamic = "force-dynamic";

export default async function Accept(props: { searchParams: Promise<{ token?: string }> }) {
  const token = (await props.searchParams).token ?? "";
  const shell = (body: React.ReactNode) => <main className="mx-auto flex min-h-screen max-w-sm flex-col justify-center px-5 py-10"><Wordmark />{body}</main>;
  const p = token ? await previewInvitation<Preview>(token) : ({ status: "gone" } as const);

  if (p.status === "unavailable") return shell(<><h1 className="mt-8 font-display text-3xl font-semibold">Please try again</h1><p role="alert" className="mt-3 text-sm text-mist/80">We could not check your invitation just now. Reload this page in a moment.</p></>);
  if (p.status !== "ok") {
    return shell(<>
      <h1 className="mt-8 font-display text-3xl font-semibold">This invitation is not valid</h1>
      <p className="mt-3 text-sm text-mist/80">It may have expired, already been used, or been withdrawn. Ask your project team to send you a new one.</p>
      <p className="mt-6 text-sm"><Link className="underline" href="/portal/login">Go to sign in</Link></p>
    </>);
  }

  const signedIn = Boolean((await cookies()).get(CLIENT_COOKIE)?.value);
  const here = acceptPath(token);
  const q = `?next=${encodeURIComponent(here)}`;
  return shell(<>
    <h1 className="mt-8 font-display text-3xl font-semibold">Join {p.data.organizationName}</h1>
    <p className="mt-3 text-sm text-mist/80">You have been invited as <strong>{roleLabel[p.data.role].toLowerCase()}</strong>. The invitation was sent to <strong>{p.data.email}</strong>, so sign in or create your account with that address.</p>
    {signedIn ? <AcceptInvitation token={token} organizationName={p.data.organizationName} /> : (
      <div className="mt-6 space-y-3">
        <Link href={`/portal/login${q}`} className="block rounded-full bg-signal px-5 py-2.5 text-center text-sm font-medium text-ink hover:bg-white">Sign in</Link>
        <Link href={`/portal/signup${q}`} className="block rounded-full border border-edge px-5 py-2.5 text-center text-sm font-medium hover:border-signal">Create an account</Link>
      </div>
    )}
  </>);
}

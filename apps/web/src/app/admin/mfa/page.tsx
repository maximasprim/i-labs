import type { Metadata } from "next";
import { MfaForm } from "./MfaForm";

export const metadata: Metadata = { title: "Two-step sign-in", robots: { index: false } };

export default function Mfa() {
  return (
    <main className="mx-auto max-w-sm px-5 py-16">
      <h1 className="font-display text-2xl font-semibold">Two-step sign-in</h1>
      <p className="mt-3 text-sm text-mist/75">Staff accounts need a code from an authenticator app.</p>
      <MfaForm />
      <form action="/api/admin/logout" method="post" className="mt-8"><button className="text-sm underline">Sign out</button></form>
    </main>
  );
}

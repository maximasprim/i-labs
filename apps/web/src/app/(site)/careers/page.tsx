import { notFound } from "next/navigation";
import type { Metadata } from "next";
import { site } from "@/config/site";

export const metadata: Metadata = {
  title: "Careers",
  description: `Work with ${site.name}. Open roles and how to get in touch about working with us.`,
  alternates: { canonical: "/careers" },
};

// Roles saved in the admin area win; until then the configured list is shown.
async function openRoles() {
  try {
    const res = await fetch(`${process.env.API_BASE_URL ?? "http://localhost:8080"}/api/v1/site/careers`, { next: { revalidate: 60, tags: ["content"] }, signal: AbortSignal.timeout(5000) });
    const saved = res.ok ? (await res.json()).data?.roles : null;
    return Array.isArray(saved) ? (saved as typeof site.careers.roles) : site.careers.roles;
  } catch {
    return site.careers.roles;
  }
}

export default async function Careers() {
  const { enabled, email } = site.careers;
  if (!enabled) notFound(); // recruitment is switched off: the page does not exist, it is not a placeholder
  const roles = await openRoles();
  return (
    <article className="mx-auto max-w-3xl px-5 py-16">
      <h1 className="font-display text-4xl font-semibold">Careers at {site.name}</h1>
      <p className="mt-5 text-lg text-mist/75">We build software, AI and secure digital systems. If that is the work you want to do, we would like to hear from you.</p>

      <h2 className="mt-12 font-display text-2xl font-semibold">Open roles</h2>
      {roles.length > 0 ? (
        <ul className="mt-5 space-y-4">
          {roles.map((r) => (
            <li key={r.title} className="rounded-2xl border border-edge bg-navy/40 p-5">
              <h3 className="font-display font-semibold">{r.title}</h3>
              {(r.location || r.type) && <p className="text-sm text-mist/60">{[r.location, r.type].filter(Boolean).join(" · ")}</p>}
              {r.summary && <p className="mt-2 text-sm text-mist/75">{r.summary}</p>}
              {r.applyUrl ? (
                <a className="mt-3 inline-block text-signal underline underline-offset-2 hover:no-underline" href={r.applyUrl} rel="noopener noreferrer">Apply for {r.title}</a>
              ) : email ? (
                <a className="mt-3 inline-block text-signal underline underline-offset-2 hover:no-underline" href={`mailto:${email}?subject=${encodeURIComponent(`Application: ${r.title}`)}`}>Apply for {r.title} by email</a>
              ) : null}
            </li>
          ))}
        </ul>
      ) : (
        <p className="mt-4 text-mist/70">There are no open roles listed right now.</p>
      )}

      {email && (
        <>
          <h2 className="mt-12 font-display text-2xl font-semibold">Get in touch</h2>
          <p className="mt-3 text-mist/75">You can write to <a className="text-signal underline underline-offset-2 hover:no-underline" href={`mailto:${email}`}>{email}</a> with a short introduction and, if you like, a link to your work.</p>
          <p className="mt-3 text-sm text-mist/60">Anything you send is used only to consider you for work with us. See our Privacy Policy for how personal information is handled.</p>
        </>
      )}
    </article>
  );
}

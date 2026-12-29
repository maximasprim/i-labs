"use client";

export default function Error({ reset }: { error: Error; reset: () => void }) {
  return (
    <section className="mx-auto max-w-xl px-5 py-24 text-center">
      <h1 className="font-display text-3xl font-semibold">Something went wrong</h1>
      <p className="mt-3 text-mist/70">We could not load this page right now. Please try again.</p>
      <button onClick={reset} className="mt-6 rounded-full bg-signal px-6 py-3 font-medium text-ink hover:bg-white">Try again</button>
    </section>
  );
}

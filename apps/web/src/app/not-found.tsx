import Link from "next/link";
import { Nav } from "@/components/Nav";
import { Footer } from "@/components/Footer";

export default function NotFound() {
  return (
    <>
    <Nav />
    <main id="main">
    <section className="mx-auto max-w-xl px-5 py-24 text-center">
      <h1 className="font-display text-3xl font-semibold">Page not found</h1>
      <p className="mt-3 text-mist/70">That page does not exist or has moved.</p>
      <Link href="/" className="mt-6 inline-block text-signal hover:underline">Back to home</Link>
    </section>
    </main>
    <Footer />
    </>
  );
}

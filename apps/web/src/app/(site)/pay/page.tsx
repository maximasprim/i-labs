import type { Metadata } from "next";
import { PayForm } from "./PayForm";

export const metadata: Metadata = { title: "Pay for training", robots: { index: false } };

export default async function Pay(props: { searchParams: Promise<{ done?: string }> }) {
  const { done } = await props.searchParams;
  return (
    <div className="mx-auto max-w-md px-5 py-16">
      <h1 className="font-display text-3xl font-semibold">Pay for training</h1>
      {done ? <p role="status" className="mt-6">Thank you. We will email you once the card payment is confirmed.</p> : <PayForm />}
    </div>
  );
}

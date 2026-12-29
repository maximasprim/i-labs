"use client";
import Link from "next/link";
import { useEffect, useState } from "react";

/** A link to the booking page that only appears while booking is open. */
export function ConsultLink({ className, children }: { className?: string; children: React.ReactNode }) {
  const [open, setOpen] = useState(false);
  useEffect(() => {
    let live = true;
    fetch("/api/consultations/config").then((r) => r.json()).then((j) => { if (live) setOpen(j?.data?.enabled === true); }).catch(() => {});
    return () => { live = false; };
  }, []);
  return open ? <Link href="/book-a-consultation" className={className}>{children}</Link> : null;
}

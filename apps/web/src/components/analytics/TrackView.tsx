"use client";
import { useEffect } from "react";
import { track, type EventName } from "@/lib/analytics";

/** Reports that a service or article page was viewed, once, using only its slug. Does nothing unless the visitor has agreed. */
export function TrackView({ event, slug }: { event: Extract<EventName, "service_view" | "article_view">; slug: string }) {
  useEffect(() => { track(event, { slug }); }, [event, slug]);
  return null;
}

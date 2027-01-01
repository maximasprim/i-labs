"use client";
import { useEffect, useRef } from "react";

/** How fast the footer video plays: 1 is normal speed, 0.5 is half. */
const SPEED = 0.5;

/** Background video for the footer. It starts downloading well before the visitor reaches the footer, so it is ready on
 *  arrival, and pauses once out of view. Until the files exist, the footer keeps its plain background. */
export function FooterVideo() {
  const video = useRef<HTMLVideoElement>(null);

  useEffect(() => {
    const v = video.current;
    if (!v || !window.IntersectionObserver) return;
    if (window.matchMedia?.("(prefers-reduced-motion: reduce)").matches) return; // the still picture only
    v.defaultPlaybackRate = SPEED;
    const early = new IntersectionObserver(([entry]) => {
      if (!entry.isIntersecting) return;
      early.disconnect();
      v.preload = "auto";
      v.load();
    }, { rootMargin: "1500px" });
    const inView = new IntersectionObserver(([entry]) => {
      if (!entry.isIntersecting) return v.pause();
      v.playbackRate = SPEED;
      v.play()?.catch(() => {});
    }, { rootMargin: "100px" });
    early.observe(v);
    inView.observe(v);
    return () => { early.disconnect(); inView.disconnect(); };
  }, []);

  return (
    <>
      <video ref={video} aria-hidden="true" tabIndex={-1} muted loop playsInline preload="none" poster="/video/footer.jpg"
        onPlay={(e) => { e.currentTarget.playbackRate = SPEED; }}
        className="absolute inset-0 h-full w-full object-cover">
        <source src="/video/footer.mp4" type="video/mp4" media="(prefers-reduced-motion: no-preference)" />
      </video>
      {/* The overlay: raise or lower the /75 to darken or lighten it. */}
      <div aria-hidden="true" className="absolute inset-0 bg-ink/75" />
    </>
  );
}

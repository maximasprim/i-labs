"use client";
import { useEffect, useRef, useState } from "react";

/** How fast the background plays: 1 is normal speed, 0.5 is half. */
const SPEED = 0.5;

/** Background video for the home hero. Until public/video/hero.mp4 exists, the animated backdrop behind it shows instead. */
export function HeroVideo() {
  const video = useRef<HTMLVideoElement>(null);
  const [ready, setReady] = useState(false);

  useEffect(() => {
    const v = video.current;
    if (!v) return;
    v.defaultPlaybackRate = SPEED; // survives the browser reloading the video
    v.playbackRate = SPEED;
    if (v.readyState >= 2) setReady(true); // it may have loaded before React attached
    // Visitors who asked for less motion see a still frame.
    if (!window.matchMedia?.("(prefers-reduced-motion: reduce)").matches) v.play()?.catch(() => {});
  }, []);

  return (
    <>
      <div aria-hidden="true" className="hero-backdrop absolute inset-0" />
      <video ref={video} aria-hidden="true" tabIndex={-1} muted loop playsInline preload="auto" poster="/video/hero.jpg"
        onLoadedData={(e) => { e.currentTarget.playbackRate = SPEED; setReady(true); }}
        className={`absolute inset-0 h-full w-full object-cover transition-opacity duration-700 ${ready ? "opacity-100" : "opacity-0"}`}>
        <source src="/video/hero.mp4" type="video/mp4" />
      </video>
      <div aria-hidden="true" className="hero-scrim absolute inset-0" />
    </>
  );
}
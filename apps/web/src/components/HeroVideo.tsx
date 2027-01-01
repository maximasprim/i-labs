"use client";
import { useEffect, useRef } from "react";
import { preload } from "react-dom";

/** How fast the background plays: 1 is normal speed, 0.5 is half. */
const SPEED = 0.5;

/** Background video for the home hero. The still picture (hero.jpg) is on screen with the section, and the video starts over
 *  it as soon as enough has arrived, without waiting for the page's scripts. Visitors who asked for less motion are not sent
 *  the video at all. Until the files exist, the animated backdrop behind them shows instead. */
export function HeroVideo() {
  preload("/video/hero.jpg", { as: "image", fetchPriority: "high" });
  const video = useRef<HTMLVideoElement>(null);

  useEffect(() => {
    const v = video.current;
    if (!v) return;
    v.defaultPlaybackRate = SPEED;
    v.playbackRate = SPEED;
    if (window.matchMedia?.("(prefers-reduced-motion: reduce)").matches) v.pause(); // for browsers that ignore the source rule
    else v.play()?.catch(() => {});
  }, []);

  return (
    <>
      <div aria-hidden="true" className="hero-backdrop absolute inset-0" />
      <video ref={video} aria-hidden="true" tabIndex={-1} autoPlay muted loop playsInline preload="auto" poster="/video/hero.jpg"
        onPlay={(e) => { e.currentTarget.playbackRate = SPEED; }}
        className="absolute inset-0 h-full w-full object-cover">
        <source src="/video/hero.mp4" type="video/mp4" media="(prefers-reduced-motion: no-preference)" />
      </video>
      <div aria-hidden="true" className="hero-scrim absolute inset-0" />
    </>
  );
}

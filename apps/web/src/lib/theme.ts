// The visitor's colour theme. "light" or "dark" is an explicit choice; with no choice the site follows the system setting (in CSS).
export const THEME_KEY = "primus-theme";
export type Theme = "light" | "dark";

/** Runs in the page head before first paint, so a saved choice never flashes the wrong theme. Kept tiny and free of anything but storage and the root attribute. */
export const themeInitScript = `try{var t=localStorage.getItem("${THEME_KEY}");if(t==="light"||t==="dark")document.documentElement.dataset.theme=t}catch(e){}`;

export function effectiveTheme(): Theme {
  const set = document.documentElement.dataset.theme;
  if (set === "light" || set === "dark") return set;
  return window.matchMedia?.("(prefers-color-scheme: light)").matches ? "light" : "dark";
}

export function applyTheme(t: Theme) {
  document.documentElement.dataset.theme = t;
  try { localStorage.setItem(THEME_KEY, t); } catch { /* the choice just will not persist */ }
}

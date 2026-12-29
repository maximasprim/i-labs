import type { Config } from "tailwindcss";

const config: Config = {
  content: ["./src/**/*.{ts,tsx}"],
  theme: {
    extend: {
      // Every colour is a CSS variable (see globals.css) holding space-separated RGB channels, so the light and dark themes swap in one place
      // and opacity modifiers such as text-mist/70 keep working. Names describe the ROLE, not the shade: ink is the page background,
      // navy the raised surface, mist the text, edge the borders, signal the accent, and white the emphasis colour (white in the dark theme).
      colors: {
        ink: "rgb(var(--c-ink) / <alpha-value>)",
        navy: "rgb(var(--c-navy) / <alpha-value>)",
        edge: "rgb(var(--c-edge) / <alpha-value>)",
        signal: "rgb(var(--c-signal) / <alpha-value>)",
        volt: "rgb(var(--c-volt) / <alpha-value>)",
        mist: "rgb(var(--c-mist) / <alpha-value>)",
        white: "rgb(var(--c-white) / <alpha-value>)",
        // Status colours: light on dark in the dark theme, dark on light in the light theme, so each stays readable.
        danger: "rgb(var(--c-danger) / <alpha-value>)",
        success: "rgb(var(--c-success) / <alpha-value>)",
        warn: "rgb(var(--c-warn) / <alpha-value>)",
        paper: "#F5F7FC",
      },
      fontFamily: {
        display: ["'Avenir Next'", "'Segoe UI'", "system-ui", "sans-serif"],
        body: ["system-ui", "'Segoe UI'", "Roboto", "sans-serif"],
      },
    },
  },
  plugins: [],
};
export default config;

import { defineConfig, devices } from "@playwright/test";

const baseURL = process.env.E2E_BASE_URL ?? "http://localhost:3000";

// Normally Playwright uses the browser it installed itself (`npx playwright install chromium`).
// Where that download is not possible, point E2E_CHROMIUM_PATH at a Chromium binary instead.
const launchOptions = {
  executablePath: process.env.E2E_CHROMIUM_PATH || undefined,
  args: process.env.E2E_CHROMIUM_ARGS ? (JSON.parse(process.env.E2E_CHROMIUM_ARGS) as string[]) : [],
};

export default defineConfig({
  testDir: "./tests",
  timeout: 45_000,
  expect: { timeout: 8_000 },
  fullyParallel: false,
  workers: 1, // one shared database and one rate limiter, so run tests one at a time
  retries: process.env.CI ? 1 : 0,
  reporter: [["list"], ["html", { open: "never" }]],
  use: { baseURL, trace: "retain-on-failure", screenshot: "only-on-failure", launchOptions },
  projects: [
    { name: "desktop", use: { ...devices["Desktop Chrome"], launchOptions }, testIgnore: /\.mobile\.spec\.ts$/ },
    { name: "mobile", use: { ...devices["Pixel 5"], launchOptions }, testMatch: /(\.mobile|a11y)\.spec\.ts$/ },
  ],
});

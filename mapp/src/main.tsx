import { createRoot } from "react-dom/client";
import { flushSync } from "react-dom";
import { App } from "./App";
import { connectHost, findHost } from "./lib/sdk/host";
import "./styles/globals.css";

const container = document.getElementById("credit-app");
if (!container) throw new Error("Credit micro-app body fragment is missing #credit-app");
const sdk = findHost();
const root = createRoot(container);

const colors = window.matchMedia("(prefers-color-scheme: dark)");
const motion = window.matchMedia("(prefers-reduced-motion: reduce)");
const page = document.documentElement;
page.toggleAttribute("data-credit-embedded", Boolean(sdk));
let followsHost = false;
let preferredMode: "light" | "dark" | undefined;

function applyTheme(mode: "light" | "dark", reducedMotion: boolean) {
  const activeMode = preferredMode ?? mode;
  page.classList.toggle("dark", activeMode === "dark");
  page.style.colorScheme = activeMode;
  page.dataset.reducedMotion = String(reducedMotion);
}

function applySystemTheme() {
  if (!followsHost) applyTheme(colors.matches ? "dark" : "light", motion.matches);
}

applySystemTheme();
colors.addEventListener("change", applySystemTheme);
motion.addEventListener("change", applySystemTheme);

flushSync(() => root.render(<App sdk={sdk} toggleTheme={() => {
  preferredMode = page.classList.contains("dark") ? "light" : "dark";
  applyTheme(preferredMode, page.dataset.reducedMotion === "true");
}} />));

const disconnect = sdk && connectHost(sdk, theme => {
  followsHost = true;
  applyTheme(theme.mode, theme.reducedMotion);
});

window.addEventListener("pagehide", event => {
  if (event.persisted) return;
  disconnect?.();
  colors.removeEventListener("change", applySystemTheme);
  motion.removeEventListener("change", applySystemTheme);
});

import { fileURLToPath } from "node:url";
import { defineConfig } from "vite";
import react from "@vitejs/plugin-react";

const backend = process.env.CREDIT_PREVIEW_API || "http://localhost:8000";
const proxy = { "/api": backend, "/f": backend };

export default defineConfig(({ command }) => ({
  plugins: [react()],
  resolve: { alias: { "@": fileURLToPath(new URL("./src", import.meta.url)) } },
  // A library build does not replace process.env.NODE_ENV by default.
  define: { "process.env.NODE_ENV": JSON.stringify(command === "build" ? "production" : "development") },
  publicDir: false,
  server: { host: "127.0.0.1", port: 5194, strictPort: true, proxy },
  preview: { host: "127.0.0.1", port: 4194, strictPort: true, proxy },
  build: {
    outDir: "dist/web",
    emptyOutDir: true,
    target: "es2022",
    sourcemap: false,
    cssCodeSplit: false,
    lib: {
      entry: fileURLToPath(new URL("./src/main.tsx", import.meta.url)),
      name: "LinuxDoCredit",
      formats: ["iife"],
      fileName: () => "app.js",
      cssFileName: "app"
    }
  }
}));

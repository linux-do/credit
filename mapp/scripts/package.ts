import { readFile } from "node:fs/promises";
import { fileURLToPath, pathToFileURL } from "node:url";
import { pack, type MiniAppManifest } from "@discourse-mini-app/sdk/pack";

const root = new URL("../", import.meta.url);

export function resolveManifest(
  source: MiniAppManifest,
  id: string | undefined,
  version: string | undefined,
  apiOrigin?: string,
): MiniAppManifest {
  const resolvedId = id || source.id;
  if (!resolvedId) throw new Error("请使用 MINI_APP_ID 设置平台分配的应用 ID 后再打包。");
  const manifest = { ...source, id: resolvedId, version: version || source.version };
  if (apiOrigin && source.endpoints) {
    const origin = new URL(apiOrigin).origin;
    if (!origin.startsWith("https://") || (apiOrigin !== origin && apiOrigin !== `${origin}/`)) {
      throw new Error("MINI_APP_API_ORIGIN 必须为 HTTPS origin。");
    }
    manifest.endpoints = Object.fromEntries(Object.entries(source.endpoints).map(([name, endpoint]) => [
      name,
      { ...endpoint, url: new URL(new URL(endpoint.url).pathname, origin).href },
    ]));
  }
  return manifest;
}

export async function packageApp(options: {
  id?: string;
  version?: string;
  apiOrigin?: string;
  outputDirectory?: string;
} = {}) {
  const source = JSON.parse(await readFile(new URL("manifest.json", root), "utf8")) as MiniAppManifest;
  const manifest = resolveManifest(source, options.id, options.version, options.apiOrigin);
  const files = {
    "index.html": await readFile(new URL("src/template.html", root)),
    "app.js": await readFile(new URL("dist/web/app.js", root)),
    "app.css": await readFile(new URL("dist/web/app.css", root)),
    "strings.json": await readFile(new URL("src/strings.json", root))
  };
  return pack({
    manifest,
    files,
    outputDirectory: options.outputDirectory ?? fileURLToPath(new URL("dist/package", root))
  });
}

if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  const result = await packageApp({
    id: process.env.MINI_APP_ID,
    version: process.env.MINI_APP_VERSION,
    apiOrigin: process.env.MINI_APP_API_ORIGIN,
  });
  console.log(`Created ${result.file} (${result.size} bytes), SHA-256: ${result.zipSha256}`);
}

import { readFile, writeFile } from "node:fs/promises";
import { fileURLToPath } from "node:url";
import { build } from "vite";

const root = new URL("../", import.meta.url);
await build({ root: fileURLToPath(root) });

// The browser preview requires a document and script tag; the platform ZIP must
// contain only the body fragment. Never pass this generated HTML to SDK pack.
const index = await readFile(new URL("index.html", root), "utf8");
const html = index
  .replace("</head>", '  <link rel="stylesheet" href="./app.css" />\n  </head>')
  .replace('<script type="module" src="/src/main.tsx"></script>', '<script defer src="./app.js"></script>');
await writeFile(new URL("dist/web/index.html", root), html);

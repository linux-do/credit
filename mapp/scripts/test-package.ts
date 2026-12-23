import assert from "node:assert/strict";
import { mkdtemp, readFile, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { packageApp } from "./package.ts";

const directory = await mkdtemp(join(tmpdir(), "credit-mapp-built-"));
try {
  // Test-only UUIDv7, never writes an upload candidate into dist/package.
  const result = await packageApp({ id: "01900000-0000-7000-8000-000000000000", outputDirectory: directory });
  const zip = await readFile(result.file);
  const names: string[] = [];
  const eocd = zip.length - 22;
  assert.equal(zip.readUInt32LE(eocd), 0x06054b50);
  const entries = zip.readUInt16LE(eocd + 10);
  let offset = zip.readUInt32LE(eocd + 16);
  for (let i = 0; i < entries; i++) {
    assert.equal(zip.readUInt32LE(offset), 0x02014b50);
    const nameLength = zip.readUInt16LE(offset + 28);
    const extraLength = zip.readUInt16LE(offset + 30);
    const commentLength = zip.readUInt16LE(offset + 32);
    names.push(zip.toString("utf8", offset + 46, offset + 46 + nameLength));
    offset += 46 + nameLength + extraLength + commentLength;
  }
  assert.deepEqual(names.sort(), ["app.css", "app.js", "index.html", "manifest.json", "strings.json"]);
  console.log(`Built ZIP validated: ${result.size} bytes, ${names.join(", ")}`);
} finally {
  await rm(directory, { recursive: true, force: true });
}

import assert from "node:assert/strict";
import { readFile, mkdtemp, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { test } from "node:test";
import { pack, type MiniAppManifest } from "@discourse-mini-app/sdk/pack";
import { resolveManifest } from "../scripts/package.ts";

const fixtureId = "01900000-0000-7000-8000-000000000000"; // test-only; never upload
const template = JSON.parse(await readFile(new URL("../manifest.json", import.meta.url), "utf8")) as MiniAppManifest;

test("the default package uses the manifest ID, version and minimal permissions", () => {
  const manifest = resolveManifest(template, undefined, undefined);
  assert.equal(manifest.id, template.id);
  assert.equal(manifest.version, template.version);
  assert.deepEqual(manifest.permissions, ["theme.read", "launch.read", "user.read", "network.request"]);
  assert.equal(manifest.endpoints?.paymentOrder.auth, "platform");
  assert.equal(manifest.endpoints?.payOrder.headers?.["X-Requested-With"], "XMLHttpRequest");
});

test("package overrides do not change the original manifest ID or version", () => {
  const { id, version } = template;
  const manifest = resolveManifest(template, fixtureId, "1.2.3");
  assert.equal(manifest.id, fixtureId);
  assert.equal(manifest.version, "1.2.3");
  assert.equal(template.id, id);
  assert.equal(template.version, version);
});

test("an application ID is required when the manifest has none", () => {
  const withoutId = { ...template, id: "" };
  assert.throws(() => resolveManifest(withoutId, undefined, undefined), /MINI_APP_ID/);
  assert.equal(resolveManifest(withoutId, fixtureId, undefined).id, fixtureId);
});

test("the sandbox package uses its own API origin and the same authenticated paths", () => {
  const manifest = resolveManifest(template, fixtureId, undefined, "https://sandbox.example.com");
  assert.equal(manifest.endpoints?.paymentOrder.url, "https://sandbox.example.com/api/v1/mapp/payment/order");
  assert.equal(manifest.endpoints?.payOrder.url, "https://sandbox.example.com/api/v1/mapp/payment");
  assert.equal(manifest.endpoints?.payOrder.auth, "platform");
  assert.throws(() => resolveManifest(template, fixtureId, undefined, "http://sandbox.example.com"), /HTTPS/);
});

test("homepage endpoints use platform identity and the existing POST header", () => {
  const endpoints = resolveManifest(template, fixtureId, undefined, "https://sandbox.example.com").endpoints!;
  for (const [name, method, path] of [
    ["userInfo", "GET", "/user-info"],
    ["dailyStats", "GET", "/dashboard/stats/daily"],
    ["topCustomers", "GET", "/dashboard/stats/top-customers"],
    ["publicConfig", "GET", "/config/public"],
    ["transactions", "POST", "/order/transactions"],
    ["disputes", "POST", "/order/disputes"],
    ["merchantDisputes", "POST", "/order/disputes/merchant"],
    ["refundReview", "POST", "/order/refund-review"],
    ["closeDispute", "POST", "/order/dispute/close"],
  ]) {
    const endpoint = endpoints[name];
    assert.equal(endpoint.url, `https://sandbox.example.com/api/v1/mapp${path}`);
    assert.equal(endpoint.auth, "platform");
    assert.equal(endpoint.method, method);
    assert.ok(endpoint.query?.includes("username"));
    if (method === "POST") assert.equal(endpoint.headers?.["X-Requested-With"], "XMLHttpRequest");
  }
  assert.deepEqual(endpoints.dailyStats.query, ["days", "username"]);
  assert.deepEqual(endpoints.topCustomers.query, ["days", "limit", "username"]);
});

test("official SDK accepts the runtime manifest and a body-only package", async () => {
  const outputDirectory = await mkdtemp(join(tmpdir(), "credit-mapp-pack-"));
  try {
    const result = await pack({
      manifest: resolveManifest(template, undefined, undefined),
      files: {
        "index.html": await readFile(new URL("../src/template.html", import.meta.url)),
        "app.js": "(()=>{})();",
        "app.css": "#credit-app{color:inherit}",
        "strings.json": await readFile(new URL("../src/strings.json", import.meta.url))
      },
      outputDirectory
    });
    assert.ok(result.size > 0);
    assert.match(result.zipSha256, /^[a-f0-9]{64}$/);
    assert.equal((await readFile(result.file)).subarray(0, 4).toString("hex"), "504b0304");
  } finally {
    await rm(outputDirectory, { recursive: true, force: true });
  }
});

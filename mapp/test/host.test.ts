import assert from "node:assert/strict";
import { setImmediate } from "node:timers/promises";
import { test } from "node:test";
import type { MiniAppTheme, Permission } from "@discourse-mini-app/sdk";
import { connectHost, findHost, type HostSDK } from "../src/lib/sdk/host.ts";

const darkTheme: MiniAppTheme = {
  mode: "dark", background: "#111", text: "#fff", accent: "#aaf", border: "#333",
  locale: "zh_CN", reducedMotion: true, viewport: { width: 360, height: 720 }
};

function createHost(permissions: Permission[]) {
  let listener: ((theme: MiniAppTheme) => void) | undefined;
  let notified = 0;
  let themeReads = 0;
  const sdk: HostSDK = {
    ready: Promise.resolve(),
    permissions: { list: () => permissions, has: value => permissions.includes(value) },
    lifecycle: { ready: async () => { notified++; } },
    theme: {
      get: async () => { themeReads++; return darkTheme; },
      onChange: callback => { listener = callback; return () => { listener = undefined; }; }
    }
  };
  return {
    sdk,
    notifyTheme: (theme: MiniAppTheme) => listener?.(theme),
    counts: () => ({ notified, themeReads })
  };
}

test("browser preview can start without a host SDK", () => {
  assert.equal(findHost(), null);
});

test("the app reads granted themes, notifies ready, and releases its subscription", async () => {
  const host = createHost(["theme.read"]);
  const themes: MiniAppTheme[] = [];
  const disconnect = connectHost(host.sdk, theme => themes.push(theme));
  try {
    await setImmediate();
    assert.deepEqual(themes, [darkTheme]);
    assert.deepEqual(host.counts(), { notified: 1, themeReads: 1 });
    const lightTheme = { ...darkTheme, mode: "light" } as const;
    host.notifyTheme(lightTheme);
    assert.equal(themes.at(-1), lightTheme);
  } finally {
    disconnect();
  }
  host.notifyTheme(darkTheme);
  assert.equal(themes.length, 2);
});

test("the app signals ready when theme permission is absent", async () => {
  const host = createHost([]);
  const disconnect = connectHost(host.sdk, () => assert.fail("no theme should be applied"));
  try {
    await setImmediate();
    assert.deepEqual(host.counts(), { notified: 1, themeReads: 0 });
  } finally {
    disconnect();
  }
});

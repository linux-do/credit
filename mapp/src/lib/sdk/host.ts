import { getSDK, type MiniAppSDK, type MiniAppTheme } from "@discourse-mini-app/sdk";

export type HostSDK = Pick<MiniAppSDK, "ready" | "permissions" | "theme" | "lifecycle">;

export function findHost(): MiniAppSDK | null {
  try {
    return getSDK();
  } catch {
    return null;
  }
}

export function withTimeout<T>(operation: Promise<T>): Promise<T> {
  let timer: ReturnType<typeof setTimeout>;
  const timeout = new Promise<never>((_, reject) => {
    timer = setTimeout(() => reject(new Error("SDK timeout")), 5000);
  });
  return Promise.race([operation, timeout]).finally(() => clearTimeout(timer));
}

export function connectHost(sdk: HostSDK, applyTheme: (theme: MiniAppTheme) => void): () => void {
  let active = true;
  let unsubscribe: (() => void) | undefined;

  const report = (error: unknown) => {
    if (active) console.warn("[Credit] SDK:", error);
  };

  void (async () => {
    await withTimeout(sdk.ready);
    if (!active) return;

    void Promise.resolve().then(() => withTimeout(sdk.lifecycle.ready())).catch(report);
    if (!sdk.permissions.has("theme.read")) return;

    let themeChanged = false;
    unsubscribe = sdk.theme.onChange(theme => {
      themeChanged = true;
      if (active) applyTheme(theme);
    });
    const theme = await withTimeout(sdk.theme.get());
    if (active && !themeChanged) applyTheme(theme);
  })().catch(report);

  return () => {
    active = false;
    unsubscribe?.();
  };
}

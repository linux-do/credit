import type { MiniAppSDK } from "@discourse-mini-app/sdk";
import { useEffect, useState } from "react";
import { Toaster } from "@/components/ui/sonner";
import { Checkout } from "./Checkout";
import { HomeShell } from "@/components/layout/home-shell";
import { RiskBlockDialog } from "@/components/common/risk/risk-block-dialog";
import { UserProvider } from "@/contexts/user-context";
import type { User } from "@/lib/services/auth/types";
import { creditRequest, setPlatformSession } from "@/lib/services/client";
import { withTimeout } from "@/lib/sdk/host";
import { Button } from "@/components/ui/button";
import { Skeleton } from "@/components/ui/skeleton";

type Launch = {
  user: User;
  avatar?: string | null;
  orderNo?: string;
  returnAppId?: string;
};

export function App({ sdk, toggleTheme }: { sdk: MiniAppSDK | null; toggleTheme: () => void }) {
  const [launch, setLaunch] = useState<Launch>();
  const [error, setError] = useState("");
  const [attempt, setAttempt] = useState(0);

  useEffect(() => {
    const controller = new AbortController();
    const { signal } = controller;
    void (async () => {
      let orderNumbers: readonly string[] = [];
      let returnAppId: string | undefined;
      let avatar: string | null | undefined;

      if (sdk) {
        await withTimeout(sdk.ready);
        const [launchInfo, account] = await Promise.all([
          withTimeout(sdk.launch.getParameters()),
          sdk.user.getCurrent({ signal, timeoutMs: 5000 }),
        ]);
        if (!account?.username) throw new Error("请先登录 Linux DO");
        if (signal.aborted) return;
        orderNumbers = launchInfo.query.order_no ?? [];
        const returnIds = launchInfo.query.return_app_id;
        returnAppId = returnIds?.length === 1 ? returnIds[0] : undefined;
        avatar = account.avatarUrl;
        setPlatformSession(sdk, account.username);
      } else {
        orderNumbers = new URLSearchParams(window.location.search).getAll("order_no");
        setPlatformSession(null);
      }

      if (orderNumbers.length > 1 || (orderNumbers.length === 1 && !orderNumbers[0])) {
        throw new Error("订单链接无效");
      }
      const user = await creditRequest<User>("userInfo", { signal });
      if (!signal.aborted) setLaunch({ user, avatar, orderNo: orderNumbers[0], returnAppId });
    })().catch((reason: unknown) => {
      if (!signal.aborted) setError(reason instanceof Error ? reason.message : "暂时无法加载 Credit");
    });
    return () => controller.abort();
  }, [sdk, attempt]);

  return (
    <>
      {launch ? (
        <UserProvider initialUser={launch.user} avatar={launch.avatar}>
          {launch.orderNo
            ? <Checkout sdk={sdk} orderNo={launch.orderNo} returnAppId={launch.returnAppId} />
            : <HomeShell embedded={Boolean(sdk)} toggleTheme={toggleTheme} />}
        </UserProvider>
      ) : error ? (
        <main className="mx-auto max-w-md space-y-4 p-6">
          <h1 className="text-lg font-semibold">LINUX DO Credit</h1>
          <p role="alert" className="text-sm text-muted-foreground">{error}</p>
          <Button onClick={() => { setError(""); setAttempt(value => value + 1); }}>重试</Button>
        </main>
      ) : (
        <main className="mx-auto max-w-[1320px] space-y-6 p-6" aria-busy="true" aria-label="正在加载 Credit">
          <Skeleton className="h-8 w-48" />
          <Skeleton className="h-60 w-full" />
          <Skeleton className="h-40 w-full" />
        </main>
      )}
      <RiskBlockDialog />
      <Toaster position="top-center" />
    </>
  );
}

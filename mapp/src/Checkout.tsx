import { useEffect, useRef, useState } from "react";
import type { MiniAppSDK } from "@discourse-mini-app/sdk";
import { motion } from "motion/react";
import { toast } from "sonner";
import { Button } from "@/components/ui/button";
import { PayingInfo } from "@/components/common/pay/paying/paying-info";
import { PayingNow } from "@/components/common/pay/paying/paying-now";
import { CreditRequestError, creditRequest } from "@/lib/services/client";
import type { GetMerchantOrderResponse } from "@/lib/services";
import { cn } from "@/lib/utils";

type CheckoutResult = "paid" | "cancelled" | "unknown";

const paymentErrorMessages = {
  "订单不存在": "此积分流转服务不存在或已过期",
  "未登录": "请先登录后再进行认证",
  "余额不足": "您的积分余额不足",
  "安全密码": "安全密码错误",
  "不能认证自己的订单": "不能认证自己创建的积分流转服务",
  "每日限额": "已达到每日认证限额",
  "已完成": "认证完成",
};

function showServiceError(error: unknown, operation: string) {
  const message = error instanceof Error ? error.message : `${operation}失败`;
  const userMessage = Object.entries(paymentErrorMessages).find(([key]) => message.includes(key))?.[1] ?? message;
  toast.error(userMessage, { id: "payment-error" });
}

export function Checkout({ sdk, orderNo, returnAppId }: {
  sdk: MiniAppSDK | null;
  orderNo: string;
  returnAppId?: string;
}) {
  const [order, setOrder] = useState<GetMerchantOrderResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const [attempt, setAttempt] = useState(0);
  const [loadError, setLoadError] = useState(false);
  const [step, setStep] = useState<"method" | "pay">("method");
  const [isMethodOpen, setMethodOpen] = useState(false);
  const [payKey, setPayKey] = useState("");
  const [result, setResult] = useState<"paid" | "unknown">();
  const [busy, setBusy] = useState(false);
  const submitting = useRef(false);
  const checkoutHeight = sdk ? "min-h-[28rem]" : "min-h-dvh";

  useEffect(() => {
    const controller = new AbortController();
    const { signal } = controller;
    void creditRequest<GetMerchantOrderResponse>("paymentOrder", { query: { order_no: orderNo }, signal })
      .then(data => {
        if (signal.aborted) return;
        if (attempt > 0) toast.dismiss("payment-error");
        setOrder(data);
      })
      .catch((error: unknown) => {
        if (signal.aborted) return;
        showServiceError(error, "查询认证信息");
        setLoadError(true);
      })
      .finally(() => {
        if (!signal.aborted) setLoading(false);
      });
    return () => controller.abort();
  }, [orderNo, attempt]);

  useEffect(() => {
    if (sdk || result !== "paid" || !order) return;
    const timer = window.setTimeout(() => {
      window.location.assign(order.merchant.redirect_uri || "/");
    }, 5000);
    return () => window.clearTimeout(timer);
  }, [sdk, result, order]);

  async function returnToCaller(outcome: CheckoutResult) {
    if (!sdk || !returnAppId) return;
    try {
      await sdk.app.return(returnAppId, { order_no: orderNo, result: outcome }, { timeoutMs: 5000 });
    } catch {
      toast.error(outcome === "paid" ? "支付成功，暂时无法返回原应用。" : "暂时无法返回原应用。", { id: "payment-return-error" });
    }
  }

  async function pay() {
    if (submitting.current || result || order?.order.status !== "pending" || !/^\d{6}$/.test(payKey)) return;
    submitting.current = true;
    setBusy(true);
    setPayKey("");

    try {
      await creditRequest("payOrder", { json: { order_no: orderNo, pay_key: payKey } });
      toast.dismiss("payment-error");
      toast.success("积分流转服务认证成功！", { id: "payment-success" });
      setResult("paid");
      setOrder(current => current && ({ ...current, order: { ...current.order, status: "success" } }));
      await returnToCaller("paid");
    } catch (error) {
      if (!(error instanceof CreditRequestError) || error.status >= 500 || error.status === 404) {
        toast.dismiss("payment-error");
        setResult("unknown");
        await returnToCaller("unknown");
      } else {
        showServiceError(error, "认证");
      }
    } finally {
      submitting.current = false;
      setBusy(false);
    }
  }

  async function cancelOrReturn() {
    if (submitting.current) return;
    setBusy(true);
    await returnToCaller(result ?? "cancelled");
    setBusy(false);
  }

  const returnButton = returnAppId ? (
    <Button type="button" variant="ghost" className="mx-auto mt-4 block" disabled={busy} onClick={cancelOrReturn}>
      {result ? "返回原应用" : "取消并返回"}
    </Button>
  ) : null;
  if (loadError) {
    return (
      <main className={cn("flex w-full items-center justify-center bg-background p-4", checkoutHeight)}>
        <motion.section
          className="w-full max-w-lg rounded-3xl p-8 text-center"
          initial={{ opacity: 0, scale: 0.95, y: 20 }}
          animate={{ opacity: 1, scale: 1, y: 0 }}
        >
          <div aria-hidden="true" className="mx-auto mb-6 flex size-12 items-center justify-center rounded-full bg-red-500/10">
            <span className="flex size-8 items-center justify-center text-4xl font-bold text-red-500">!</span>
          </div>
          <h1 className="mb-4 text-2xl font-bold text-foreground">出了点问题</h1>
          <p className="text-sm text-muted-foreground">
            您访问的认证编号已经完成认证或不存在。请检查您的积分流转服务链接是否正确，对此如有疑问请联系社区技术支持。
          </p>
          <Button className="mt-4" onClick={() => {
            setLoadError(false);
            setLoading(true);
            setAttempt(value => value + 1);
          }}>重新查询</Button>
          {returnButton}
        </motion.section>
      </main>
    );
  }

  return (
    <main className={cn("flex items-center justify-center bg-background p-4", checkoutHeight)} aria-busy={loading || busy}>
      <motion.div
        initial={{ opacity: 0, y: 30, scale: 0.95 }}
        animate={{ opacity: 1, y: 0, scale: 1 }}
        transition={{ duration: 0.6, ease: "easeOut" }}
        className="flex w-full max-w-4xl flex-col overflow-hidden rounded-3xl border border-border/50 bg-card/70 shadow-2xl backdrop-blur-2xl md:flex-row"
      >
        <PayingInfo orderInfo={order} loading={loading} />
        {result === "unknown" ? (
          <div className="flex min-w-0 flex-1 flex-col justify-center p-6 text-center">
            <h1 className="text-lg font-semibold">支付结果待确认</h1>
            <p className="mt-2 text-sm text-muted-foreground">请在商户应用查看订单状态。</p>
            {returnButton}
          </div>
        ) : (
          <PayingNow
            orderInfo={order}
            paying={busy}
            payKey={payKey}
            currentStep={step}
            isOpen={isMethodOpen}
            loading={loading}
            onPayKeyChange={value => setPayKey(value.replace(/\D/g, "").slice(0, 6))}
            onCurrentStepChange={nextStep => { setPayKey(""); setStep(nextStep); }}
            onIsOpenChange={setMethodOpen}
            onPayOrder={pay}
            footerExtra={!loading && returnButton}
            autoRedirect={!sdk}
          />
        )}
      </motion.div>
    </main>
  );
}

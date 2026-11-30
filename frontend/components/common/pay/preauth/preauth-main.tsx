"use client"

import * as React from "react"
import { useSearchParams, useRouter } from "next/navigation"
import { toast } from "sonner"
import { motion } from "motion/react"
import services from "@/lib/services"
import type { GetPreAuthDetailResponse } from "@/lib/services"

function formatDuration(minutes: number): string {
  if (minutes >= 1440 && minutes % 1440 === 0) {
    return `${minutes / 1440} 天`
  }
  if (minutes >= 60 && minutes % 60 === 0) {
    return `${minutes / 60} 小时`
  }
  return `${minutes} 分钟`
}

export function PreAuthMain() {
  const searchParams = useSearchParams()
  const router = useRouter()
  const token = searchParams.get("token") || ""
  const preAuthNo = searchParams.get("preauth_no") || ""

  const [detail, setDetail] = React.useState<GetPreAuthDetailResponse | null>(null)
  const [loading, setLoading] = React.useState(true)
  const [errorMsg, setErrorMsg] = React.useState<string | null>(null)
  const [payKey, setPayKey] = React.useState("")
  const [submitting, setSubmitting] = React.useState(false)

  React.useEffect(() => {
    if (!token && !preAuthNo) {
      setLoading(false)
      setErrorMsg("缺少预授权凭证参数")
      return
    }

    let cancelled = false
    setLoading(true)
    setErrorMsg(null)

    services.preauth
      .getDetail(token ? { token } : { preauth_no: preAuthNo })
      .then((res) => {
        if (!cancelled) {
          setDetail(res)
        }
      })
      .catch((err: unknown) => {
        if (!cancelled) {
          const msg =
            err && typeof err === "object" && "message" in err
              ? String(err.message)
              : "无法获取预授权单信息"
          setErrorMsg(msg)
        }
      })
      .finally(() => {
        if (!cancelled) {
          setLoading(false)
        }
      })

    return () => {
      cancelled = true
    }
  }, [token, preAuthNo])

  const handleConfirm = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!detail) return

    if (payKey.trim().length !== 6) {
      toast.error("请输入 6 位安全密码")
      return
    }

    setSubmitting(true)
    try {
      const updated = await services.preauth.confirm({
        ...(token ? { token } : { preauth_no: preAuthNo }),
        pay_key: payKey.trim(),
      })
      toast.success("余额预授权冻结成功")
      setDetail({ ...detail, preauth: updated })

      setTimeout(() => {
        const redirectUri = detail.merchant.redirect_uri
        if (redirectUri && redirectUri.trim()) {
          window.location.href = redirectUri
          return
        }
        router.push("/balance")
      }, 3000)
    } catch (err: unknown) {
      const msg =
        err && typeof err === "object" && "message" in err
          ? String(err.message)
          : "预授权冻结失败"
      toast.error(msg)
    } finally {
      setSubmitting(false)
    }
  }

  if (loading) {
    return (
      <div className="min-h-screen w-full flex items-center justify-center bg-background p-4">
        <div className="text-sm text-muted-foreground">正在加载预授权详情...</div>
      </div>
    )
  }

  if (errorMsg || !detail) {
    return (
      <div className="min-h-screen w-full flex items-center justify-center bg-background p-4">
        <div className="w-full max-w-md rounded-2xl border border-border/60 bg-card p-8 text-center space-y-3 shadow-lg">
          <h1 className="text-xl font-bold text-foreground">无法处理预授权</h1>
          <p className="text-sm text-muted-foreground">{errorMsg || "预授权单不存在或已过期"}</p>
          <button
            type="button"
            onClick={() => router.push("/balance")}
            className="mt-2 inline-flex items-center justify-center rounded-md bg-primary px-4 py-2 text-sm font-medium text-primary-foreground"
          >
            返回余额页
          </button>
        </div>
      </div>
    )
  }

  const { preauth, merchant } = detail
  const isPending = preauth.status === "pending"
  const isFrozen = preauth.status === "frozen"

  return (
    <div className="min-h-screen w-full flex items-center justify-center bg-background p-4">
      <motion.div
        initial={{ opacity: 0, y: 20, scale: 0.97 }}
        animate={{ opacity: 1, y: 0, scale: 1 }}
        transition={{ duration: 0.35, ease: "easeOut" }}
        className="w-full max-w-xl rounded-3xl border border-border/60 bg-card/80 backdrop-blur-xl p-8 shadow-2xl space-y-6"
      >
        <div className="space-y-1">
          <div className="inline-flex items-center rounded-full bg-amber-500/15 px-3 py-1 text-xs font-medium text-amber-700 dark:text-amber-300">
            LDC 余额预授权（冻结）
          </div>
          <h1 className="text-2xl font-bold text-foreground pt-2">{preauth.order_name}</h1>
          <p className="text-xs text-muted-foreground">
            发起商户：{merchant.app_name || preauth.payee_username || preauth.client_id}
          </p>
        </div>

        <div className="rounded-2xl bg-muted/40 p-5 space-y-3 border border-border/50">
          <div className="flex items-baseline justify-between">
            <span className="text-sm text-muted-foreground">冻结金额</span>
            <span className="text-3xl font-bold text-foreground">
              {preauth.frozen_amount} <span className="text-base font-medium">LDC</span>
            </span>
          </div>
          <div className="flex items-center justify-between text-xs text-muted-foreground border-t border-border/60 pt-3">
            <span>冻结时长</span>
            <span className="font-medium text-foreground">{formatDuration(preauth.freeze_minutes)}</span>
          </div>
          <div className="flex items-center justify-between text-xs text-muted-foreground">
            <span>预授权单号</span>
            <span className="font-mono text-foreground">{preauth.preauth_no}</span>
          </div>
          {preauth.remark ? (
            <div className="flex items-start justify-between gap-4 text-xs text-muted-foreground">
              <span className="shrink-0">说明</span>
              <span className="text-right text-foreground">{preauth.remark}</span>
            </div>
          ) : null}
        </div>

        <div className="rounded-xl bg-amber-500/10 border border-amber-500/20 p-3.5 text-xs text-amber-800 dark:text-amber-200 leading-relaxed">
          确认后，上述 LDC 余额将被转入冻结余额并在冻结期内不可用于其他消费或转账。商户可在有效期内发起全额或部分核销（余款自动解冻）；若到期未核销，系统将自动全额解冻并退回您的可用余额。
        </div>

        {isPending ? (
          <form onSubmit={handleConfirm} className="space-y-4">
            <div className="space-y-1.5">
              <label htmlFor="preauth-pay-key" className="text-xs font-medium text-foreground">
                输入 6 位安全密码确认冻结
              </label>
              <input
                id="preauth-pay-key"
                type="password"
                inputMode="numeric"
                maxLength={6}
                value={payKey}
                onChange={(e) => setPayKey(e.target.value)}
                placeholder="请输入 6 位安全密码"
                className="w-full rounded-lg border border-border bg-background px-3.5 py-2.5 text-sm outline-none focus:ring-2 focus:ring-primary/40"
                disabled={submitting}
              />
            </div>

            <button
              type="submit"
              disabled={submitting}
              className="w-full rounded-xl bg-primary py-3 text-sm font-semibold text-primary-foreground hover:opacity-90 disabled:opacity-50 transition-opacity"
            >
              {submitting ? "正在冻结余额..." : `确认冻结 ${preauth.frozen_amount} LDC`}
            </button>
          </form>
        ) : isFrozen ? (
          <div className="rounded-xl bg-emerald-500/10 border border-emerald-500/20 p-4 text-center space-y-1">
            <div className="text-sm font-semibold text-emerald-700 dark:text-emerald-300">
              余额已冻结成功
            </div>
            {preauth.freeze_expires_at ? (
              <div className="text-xs text-muted-foreground">
                到期自动解冻时间：{new Date(preauth.freeze_expires_at).toLocaleString("zh-CN", { hour12: false })}
              </div>
            ) : null}
          </div>
        ) : (
          <div className="rounded-xl bg-muted p-4 text-center text-sm text-muted-foreground">
            当前预授权单状态：{preauth.status}
          </div>
        )}
      </motion.div>
    </div>
  )
}

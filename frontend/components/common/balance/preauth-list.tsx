"use client"

import * as React from "react"
import services from "@/lib/services"
import type { PreAuthOrder, PreAuthStatus } from "@/lib/services"

const STATUS_META: Record<PreAuthStatus, { label: string; className: string }> = {
  pending: { label: "待确认", className: "bg-zinc-500/15 text-zinc-600 dark:text-zinc-300" },
  frozen: { label: "冻结中", className: "bg-amber-500/15 text-amber-700 dark:text-amber-300" },
  captured: { label: "已核销", className: "bg-emerald-500/15 text-emerald-700 dark:text-emerald-300" },
  released: { label: "已解冻", className: "bg-sky-500/15 text-sky-700 dark:text-sky-300" },
  expired: { label: "已过期", className: "bg-muted text-muted-foreground" },
  cancelled: { label: "已取消", className: "bg-muted text-muted-foreground" },
}

function formatDuration(minutes: number): string {
  if (minutes >= 1440 && minutes % 1440 === 0) {
    return `${minutes / 1440} 天`
  }
  if (minutes >= 60 && minutes % 60 === 0) {
    return `${minutes / 60} 小时`
  }
  return `${minutes} 分钟`
}

function formatDateTime(value?: string | null): string {
  if (!value) return "-"
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return "-"
  return date.toLocaleString("zh-CN", { hour12: false })
}

export function PreAuthList() {
  const [items, setItems] = React.useState<PreAuthOrder[]>([])
  const [loading, setLoading] = React.useState(true)
  const [role, setRole] = React.useState<'all' | 'payer' | 'payee'>('all')

  const fetchList = React.useCallback(async () => {
    setLoading(true)
    try {
      const res = await services.preauth.list({ role, page: 1, page_size: 10 })
      setItems(res.items || [])
    } catch {
      setItems([])
    } finally {
      setLoading(false)
    }
  }, [role])

  React.useEffect(() => {
    fetchList()
  }, [fetchList])

  return (
    <div className="space-y-3">
      <div className="flex items-center justify-between gap-2">
        <div className="inline-flex rounded-md border border-border/80 p-0.5 text-xs">
          {([
            { key: 'all', label: '全部' },
            { key: 'payer', label: '我被冻结' },
            { key: 'payee', label: '我发起的' },
          ] as const).map((tab) => (
            <button
              key={tab.key}
              type="button"
              onClick={() => setRole(tab.key)}
              className={`px-2.5 py-1 rounded-sm transition-colors ${
                role === tab.key
                  ? "bg-primary text-primary-foreground font-medium"
                  : "text-muted-foreground hover:text-foreground"
              }`}
            >
              {tab.label}
            </button>
          ))}
        </div>
        <button
          type="button"
          onClick={fetchList}
          className="text-xs text-muted-foreground hover:text-foreground transition-colors"
        >
          刷新
        </button>
      </div>

      {loading ? (
        <div className="text-xs text-muted-foreground py-6 text-center border border-dashed border-border/80 rounded-md">
          正在加载预授权记录...
        </div>
      ) : items.length === 0 ? (
        <div className="text-xs text-muted-foreground py-6 text-center border border-dashed border-border/80 rounded-md">
          暂无预授权冻结记录
        </div>
      ) : (
        <div className="overflow-x-auto rounded-md border border-border/80">
          <table className="w-full text-left text-xs">
            <thead className="bg-muted/40 text-muted-foreground border-b border-border/80">
              <tr>
                <th className="py-2 px-3 font-medium">项目 / 单号</th>
                <th className="py-2 px-3 font-medium">冻结金额</th>
                <th className="py-2 px-3 font-medium">实扣 / 退回</th>
                <th className="py-2 px-3 font-medium">冻结时长</th>
                <th className="py-2 px-3 font-medium">状态</th>
                <th className="py-2 px-3 font-medium">到期解冻时间</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-border/60">
              {items.map((item) => {
                const statusMeta = STATUS_META[item.status] || {
                  label: item.status,
                  className: "bg-muted text-muted-foreground",
                }
                return (
                  <tr key={item.id} className="hover:bg-muted/20">
                    <td className="py-2.5 px-3">
                      <div className="font-medium text-foreground">{item.order_name}</div>
                      <div className="text-[11px] text-muted-foreground font-mono">{item.preauth_no}</div>
                    </td>
                    <td className="py-2.5 px-3 font-semibold">{item.frozen_amount} LDC</td>
                    <td className="py-2.5 px-3 text-muted-foreground">
                      {item.captured_amount} / {item.released_amount} LDC
                    </td>
                    <td className="py-2.5 px-3 text-muted-foreground">
                      {formatDuration(item.freeze_minutes)}
                    </td>
                    <td className="py-2.5 px-3">
                      <span className={`inline-flex items-center px-2 py-0.5 rounded-full text-[11px] font-medium ${statusMeta.className}`}>
                        {statusMeta.label}
                      </span>
                    </td>
                    <td className="py-2.5 px-3 text-muted-foreground">
                      {formatDateTime(item.freeze_expires_at)}
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
        </div>
      )}
    </div>
  )
}

"use client"

import { useCallback } from "react"
import { useAsyncData } from "@/hooks/use-async-data"
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "@/components/ui/dialog"
import { TransactionService } from "@/lib/services"
import type { Order } from "@/lib/services"
import { TransactionTableList } from "@/components/common/general/table-data"
import { AlertTriangle } from "lucide-react"
import { toast } from "sonner"

const DISPUTE_PAGE_SIZE = 20

/**
 * 服务争议对话框模式
 */
type DisputeDialogMode = 'pending' | 'my-disputes'

/**
 * 服务争议对话框属性
 */
interface DisputeDialogProps {
  /** 对话框模式 */
  mode: DisputeDialogMode
  /** 是否打开 */
  open: boolean
  /** 打开状态变化回调 */
  onOpenChange: (open: boolean) => void
}

/**
 * 争议对话框组件
 * 支持两种模式：待处理的服务争议（服务提供者）和我发起的服务争议（积分消费者）
 */
export function DisputeDialog({ mode, open, onOpenChange }: DisputeDialogProps) {
  const dialogTitle = mode === 'pending' ? '待处理的争议' : '我发起的争议'
  const dialogDescription = mode === 'pending'
    ? '您作为服务提供者，需要处理所有争议中的活动'
    : '您作为积分消费者发起的所有争议'

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>{dialogTitle}</DialogTitle>
          <DialogDescription>{dialogDescription}</DialogDescription>
        </DialogHeader>

        <div className="flex-1 overflow-y-auto">
          <DisputeList key={mode} mode={mode} />
        </div>
      </DialogContent>
    </Dialog>
  )
}

function DisputeList({ mode }: { mode: DisputeDialogMode }) {
  const request = useCallback(async () => {
    if (mode === "pending") {
      const { orders } = await TransactionService.getTransactions({
        page: 1, page_size: DISPUTE_PAGE_SIZE, types: ["receive"], statuses: ["disputing"]
      })
      return Array.from(new Map(orders.map(order => [order.id, order])).values())
    }

    const pageSize = Math.ceil(DISPUTE_PAGE_SIZE / 2)
    const payments = await TransactionService.getTransactions({ page: 1, page_size: pageSize, types: ["payment"] })
    const online = await TransactionService.getTransactions({ page: 1, page_size: pageSize, types: ["online"] })
    const unique = new Map<string, Order>()
    for (const order of [...payments.orders, ...online.orders]) unique.set(order.id, order)
    return Array.from(unique.values())
      .filter(order => order.status === "disputing" || order.status === "refused" || order.status === "refund")
      .sort((a, b) => new Date(b.created_at).getTime() - new Date(a.created_at).getTime())
      .slice(0, DISPUTE_PAGE_SIZE)
  }, [mode])

  const { data: disputes = [], loading, error, refresh } = useAsyncData(request, err => {
    toast.error("获取争议数据失败", { description: err.message || "无法加载争议列表" })
  })
  return (
    <TransactionTableList
      loading={loading}
      error={error}
      transactions={disputes}
      onRetry={refresh}
      emptyIcon={AlertTriangle}
      emptyDescription={mode === "pending" ? "暂无待处理的争议" : "暂无您发起的争议"}
    />
  )
}

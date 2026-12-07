import { clsx, type ClassValue } from "clsx"
import { twMerge } from "tailwind-merge"

export function cn(...inputs: ClassValue[]) {
  return twMerge(clsx(inputs))
}

export function formatDateTime(dateStr: string | Date) {
  try {
    const date = typeof dateStr === 'string' ? new Date(dateStr) : dateStr
    return new Intl.DateTimeFormat('zh-CN', {
      timeZone: 'Asia/Shanghai',
      year: 'numeric',
      month: '2-digit',
      day: '2-digit',
      hour: '2-digit',
      minute: '2-digit',
      hour12: false
    }).format(date)
  } catch {
    return String(dateStr)
  }
}

/**
 * 生成交易缓存的唯一键
 * @param params 交易查询参数
 * @returns 缓存键字符串
 */
export function generateTransactionCacheKey(params: {
  types?: string[]
  statuses?: string[]
  payee_transfer_status?: string
  client_id?: string
  page?: number
  page_size?: number
  startTime?: string
  endTime?: string
  id?: string
  order_name?: string
  payer_username?: string
  payee_username?: string
}): string {
  const typesKey = params.types?.length ? params.types.sort().join(',') : 'all'
  const statusesKey = params.statuses?.length ? params.statuses.sort().join(',') : 'all'
  const transferStatusKey = params.payee_transfer_status || 'all'
  const clientIdKey = params.client_id || 'all'
  const startTimeKey = params.startTime || 'no-start'
  const endTimeKey = params.endTime || 'no-end'
  const idKey = params.id || 'no-id'
  const orderNameKey = params.order_name || 'no-name'
  const payerKey = params.payer_username || 'no-payer'
  const payeeKey = params.payee_username || 'no-payee'

  return `${ typesKey }_${ statusesKey }_${ transferStatusKey }_${ clientIdKey }_${ params.page }_${ params.page_size }_${ startTimeKey }_${ endTimeKey }_${ idKey }_${ orderNameKey }_${ payerKey }_${ payeeKey }`
}

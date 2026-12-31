"use client"

import { useEffect, useEffectEvent, useReducer, useState } from "react"

type Request<T> = () => Promise<T>

interface Result<T> {
  request: Request<T>
  revision: number
  data?: T
  error: Error | null
}

/** 请求函数随查询条件变化。刷新保留上一次数据，过期的响应不能覆盖新的结果。 */
export function useAsyncData<T>(request: Request<T>, onError?: (error: Error) => void) {
  const reportError = useEffectEvent((error: Error) => onError?.(error))
  const [revision, refresh] = useReducer((n: number) => n + 1, 0)
  const [result, setResult] = useState<Result<T>>()

  useEffect(() => {
    let active = true
    request().then(
      data => {
        if (active) setResult({ request, revision, data, error: null })
      },
      cause => {
        if (!active) return
        const error = cause instanceof Error ? cause : new Error(String(cause))
        reportError(error)
        setResult(previous => ({ request, revision, error, data: previous?.data }))
      },
    )
    return () => { active = false }
  }, [request, revision])

  const current = result?.request === request && result.revision === revision
  return {
    data: result?.data,
    loading: !current,
    error: current ? result.error : null,
    refresh,
  }
}

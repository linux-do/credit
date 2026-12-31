import { useState, useEffect } from 'react'
import { ConfigService, type PublicConfigResponse } from '@/lib/services'

/* 全局缓存 */
let cachedConfig: PublicConfigResponse | null = null
let cachePromise: Promise<PublicConfigResponse> | null = null
let cacheTime = 0
const CACHE_DURATION = 5 * 60 * 1000

/** 主动刷新时也更新表格和争议弹窗使用的缓存，所有调用共用同一个在途请求。 */
function refreshPublicConfig() {
  if (!cachePromise) {
    cachePromise = ConfigService.getPublicConfig()
      .then(data => {
        cachedConfig = data
        cacheTime = Date.now()
        return data
      })
      .finally(() => { cachePromise = null })
  }
  return cachePromise
}

/**
 * 获取公共配置（带缓存）
 * 
 * @example
 * ```tsx
 * const { config, loading, error } = usePublicConfig()
 * ```
 */
export function usePublicConfig({ refreshOnMount = false } = {}) {
  const [config, setConfig] = useState<PublicConfigResponse | null>(refreshOnMount ? null : cachedConfig)
  const [loading, setLoading] = useState(refreshOnMount || !cachedConfig)
  const [error, setError] = useState<Error | null>(null)

  useEffect(() => {
    let mounted = true

    const fetchConfig = async () => {
      if (!refreshOnMount && !cachePromise && cachedConfig && Date.now() - cacheTime < CACHE_DURATION) {
        setConfig(cachedConfig)
        setLoading(false)
        return
      }

      try {
        const data = await refreshPublicConfig()
        if (mounted) {
          setConfig(data)
          setError(null)
        }
      } catch (err) {
        if (mounted) {
          setError(err instanceof Error ? err : new Error('获取配置失败'))
        }
      } finally {
        if (mounted) {
          setLoading(false)
        }
      }
    }

    fetchConfig()

    return () => {
      mounted = false
    }
  }, [refreshOnMount])

  return { config, loading, error }
}

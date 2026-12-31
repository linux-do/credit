"use client"

import { createContext, useContext, useState, useEffect, useRef, useCallback, ReactNode } from 'react'

import services from '@/lib/services'
import { User, TrustLevel, PayLevel } from '@/lib/services/auth/types'
import type { PublicAccountsResponse } from '@/lib/services/user/types'


/** 用户状态接口 */
interface UserState {
  user: User | null
  publicAccounts: PublicAccountsResponse | null
  loading: boolean
  error: string | null
}

/** 用户上下文接口 */
interface UserContextValue extends UserState {
  refetch: () => Promise<void>
  updatePayKey: (payKey: string) => Promise<void>
  switchPublicAccount: (publicUserId: string) => Promise<void>
  getTrustLevelLabel: (trustLevel: TrustLevel) => string
  getPayLevelLabel: (payLevel: PayLevel) => string
  logout: () => Promise<void>
}

/** 信任等级映射 */
const TRUST_LEVEL_LABELS: Record<TrustLevel, string> = {
  [TrustLevel.New]: '新用户',
  [TrustLevel.Basic]: '基本用户',
  [TrustLevel.Member]: '成员',
  [TrustLevel.Regular]: '活跃用户',
  [TrustLevel.Leader]: '领导者',
}

/** 支付等级映射 */
const PAY_LEVEL_LABELS: Record<PayLevel, string> = {
  [PayLevel.BlackGold]: '黑金',
  [PayLevel.WhiteGold]: '白金',
  [PayLevel.Gold]: '黄金',
  [PayLevel.Ordinary]: '普通',
}

/** 用户上下文 */
const UserContext = createContext<UserContextValue | undefined>(undefined)

/**
 * 用户Provider组件
 * 
 * @param {React.ReactNode} children - 用户 Provider 的子元素
 * @returns {React.ReactNode} 用户 Provider 组件
 * @example
 * ```tsx
 * <UserProvider>
 *   <UserContext.Provider value={{ user, loading, error, refetch, updatePayKey, getTrustLevelLabel, getPayLevelLabel, logout }}>
 *     {children}
 *   </UserContext.Provider>
 * </UserProvider>
 * ```
 */
export function UserProvider({ children }: { children: ReactNode }) {
  const [state, setState] = useState<UserState>({
    user: null,
    publicAccounts: null,
    loading: true,
    error: null,
  })

  const isMountedRef = useRef(true)

  /** 获取信任等级标签 */
  const getTrustLevelLabel = useCallback((trustLevel: TrustLevel): string => {
    return TRUST_LEVEL_LABELS[trustLevel] || '未知'
  }, [])

  /** 获取支付等级标签 */
  const getPayLevelLabel = useCallback((payLevel: PayLevel): string => {
    return PAY_LEVEL_LABELS[payLevel] || '未知'
  }, [])

  /** 只有最新请求可以更新会话，避免较慢的旧请求覆盖登出或刷新结果。 */
  const requestId = useRef<symbol | null>(null)
  const fetchUser = useCallback(() => {
    const id = Symbol()
    requestId.current = id
    return services.auth.getUserInfo().then(async user => {
      if (requestId.current !== id) return
      const publicAccounts = await services.user.getPublicAccounts().catch(() => null)
      if (requestId.current === id) {
        setState({ user, publicAccounts, loading: false, error: null })
      }
    }).catch(error => {
      if (requestId.current !== id) return
      setState({
        user: null,
        publicAccounts: null,
        loading: false,
        error: error instanceof Error ? error.message : '获取用户信息失败',
      })
    })
  }, [])

  /** 重新获取用户信息 */
  const refetch = useCallback(async () => {
    setState(prev => ({ ...prev, loading: true, error: null }))
    await fetchUser()
  }, [fetchUser])

  /** 更新支付密码 */
  const updatePayKey = useCallback(async (payKey: string) => {
    await services.user.updatePayKey(payKey)
    await refetch()
  }, [refetch])

  /** 切换到已绑定的公共账号身份 */
  const switchPublicAccount = useCallback(async (publicUserId: string) => {
    await services.user.switchPublicAccount(publicUserId)
    // 切换成功后重新加载页面，以公共账号身份重新加载数据
    window.location.reload()
  }, [])

  /** 用户登出 */
  const logout = useCallback(async () => {
    try {
      await services.auth.logout()

      if (!isMountedRef.current) return

      requestId.current = null
      setState({ user: null, publicAccounts: null, loading: false, error: null })
      window.location.assign(new URL('/login', window.location.origin))
    } catch (error) {
      if (!isMountedRef.current) {
        throw error
      }

      const errorMessage = error instanceof Error ? error.message : '登出失败'
      setState(prev => ({
        ...prev,
        error: errorMessage,
      }))
      throw new Error(errorMessage)
    }
  }, [])

  /** 组件挂载时获取用户信息 */
  useEffect(() => {
    isMountedRef.current = true
    fetchUser()

    return () => {
      isMountedRef.current = false
      requestId.current = null
    }
  }, [fetchUser])

  return (
    <UserContext.Provider
      value={{
        ...state,
        refetch,
        updatePayKey,
        switchPublicAccount,
        getTrustLevelLabel,
        getPayLevelLabel,
        logout,
      }}
    >
      {children}
    </UserContext.Provider>
  )
}

/**
 * 使用用户上下文的Hook
 * 
 * @returns {UserContextValue} 用户上下文值
 * @example
 * ```tsx
 * const { user, loading, error, refetch, updatePayKey, getTrustLevelLabel, getPayLevelLabel, logout } = useUser()
 * ```
 */
export function useUser(): UserContextValue {
  const context = useContext(UserContext)
  if (context === undefined) {
    throw new Error('useUser must be used within a UserProvider')
  }
  return context
}

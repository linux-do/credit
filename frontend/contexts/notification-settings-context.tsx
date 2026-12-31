"use client"

import { createContext, useContext, ReactNode, useMemo } from "react"
import { useHydrated } from "@/hooks/use-hydrated"
import { useLocalStorage } from "@/hooks/use-local-storage"

interface NotificationSettingsContextType {
  showBell: boolean
  isMounted: boolean
  setShowBell: (value: boolean) => void
}

const NotificationSettingsContext = createContext<NotificationSettingsContextType | undefined>(undefined)

const STORAGE_KEY = "notification-settings"

interface StoredSettings {
  showBell: boolean
}

export function NotificationSettingsProvider({ children }: { children: ReactNode }) {
  const [stored, write] = useLocalStorage(STORAGE_KEY)
  const mounted = useHydrated()
  const contextValue = useMemo<NotificationSettingsContextType>(() => {
    let showBell = true
    if (stored) {
      try {
        const settings: StoredSettings = JSON.parse(stored)
        if (typeof settings?.showBell === "boolean") showBell = settings.showBell
      } catch {
        // 旧设置无法解析时使用默认值。
      }
    }
    return {
      showBell,
      isMounted: mounted,
      setShowBell: (value) => write(JSON.stringify({ showBell: value })),
    }
  }, [stored, mounted, write])

  return (
    <NotificationSettingsContext.Provider value={contextValue}>
      {children}
    </NotificationSettingsContext.Provider>
  )
}

export function useNotificationSettings() {
  const context = useContext(NotificationSettingsContext)
  if (context === undefined) {
    throw new Error("useNotificationSettings must be used within a NotificationSettingsProvider")
  }
  return context
}

import { useCallback, useSyncExternalStore } from "react"

const changeEvent = "credit:storage-change"

function subscribe(notify: () => void) {
  window.addEventListener("storage", notify)
  window.addEventListener(changeEvent, notify)
  return () => {
    window.removeEventListener("storage", notify)
    window.removeEventListener(changeEvent, notify)
  }
}

/** 同步当前页面和其他标签页的设置，水合前不读取 localStorage。 */
export function useLocalStorage(key: string) {
  const value = useSyncExternalStore(subscribe, () => localStorage.getItem(key), () => null)
  const write = useCallback((next: string | null) => {
    if (next === null) localStorage.removeItem(key)
    else localStorage.setItem(key, next)
    window.dispatchEvent(new Event(changeEvent))
  }, [key])

  return [value, write] as const
}

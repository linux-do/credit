import { useSyncExternalStore } from "react"

const MOBILE_QUERY = "(max-width: 767px)"

function subscribe(notify: () => void) {
  const media = window.matchMedia(MOBILE_QUERY)
  media.addEventListener("change", notify)
  return () => media.removeEventListener("change", notify)
}

export function useIsMobile() {
  return useSyncExternalStore(subscribe, () => window.matchMedia(MOBILE_QUERY).matches, () => false)
}

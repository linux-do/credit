import { Suspense } from "react"
import { PreAuthMain } from "@/components/common/pay/preauth/preauth-main"

export default function PreAuthPage() {
  return (
    <Suspense>
      <PreAuthMain />
    </Suspense>
  )
}

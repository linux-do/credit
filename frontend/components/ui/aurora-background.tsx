"use client"

import { useEffect, useRef, type HTMLProps, type ReactNode } from "react"
import { useTheme } from "next-themes"
import { cn } from "@/lib/utils"
import { createAuroraFrame } from "./aurora-canvas"

interface AuroraBackgroundProps extends HTMLProps<HTMLDivElement> {
  children: ReactNode
  showRadialGradient?: boolean
}

export const AuroraBackground = ({
  className,
  children,
  showRadialGradient = true,
  ...props
}: AuroraBackgroundProps) => {
  const canvasRef = useRef<HTMLCanvasElement>(null)
  const startedAt = useRef<number | null>(null)
  const { resolvedTheme } = useTheme()

  useEffect(() => {
    const canvas = canvasRef.current
    const screen = canvas?.getContext("2d")
    if (!canvas || !screen || !("filter" in screen) || !window.ResizeObserver || !resolvedTheme) return

    startedAt.current ??= performance.now()
    const start = startedAt.current
    let frame: number
    const observer = new ResizeObserver(() => {
      cancelAnimationFrame(frame)
      const draw = createAuroraFrame(screen, resolvedTheme === "dark", showRadialGradient)
      if (!draw) {
        delete canvas.dataset.ready
        return
      }

      const tick = (now: number) => {
        if (!document.hidden) draw(Math.max(0, now - start))
        frame = requestAnimationFrame(tick)
      }
      tick(performance.now())
      canvas.dataset.ready = "true"
    })
    observer.observe(canvas)
    return () => {
      observer.disconnect()
      cancelAnimationFrame(frame)
    }
  }, [resolvedTheme, showRadialGradient])

  return (
    <main>
      <div
        className={cn(
          "transition-bg relative flex h-[100vh] flex-col items-center justify-center bg-zinc-50 text-slate-950 dark:bg-zinc-900",
          className,
        )}
        {...props}
      >
        <div aria-hidden="true" className="pointer-events-none absolute inset-0 overflow-hidden">
          <div className="absolute -inset-[10px] opacity-50">
            <canvas ref={canvasRef} className="peer absolute inset-0 size-full" />
            {/* 首帧以及不支持 Canvas 滤镜的浏览器保留原 CSS 动画。 */}
            <div
              className={cn(
                "absolute inset-0 peer-data-[ready]:hidden will-change-transform blur-[10px] invert dark:invert-0",
                "[--aurora:repeating-linear-gradient(100deg,#3b82f6_10%,#a5b4fc_15%,#93c5fd_20%,#ddd6fe_25%,#60a5fa_30%)]",
                "[--white-gradient:repeating-linear-gradient(100deg,#fff_0%,#fff_7%,transparent_10%,transparent_12%,#fff_16%)]",
                "[--dark-gradient:repeating-linear-gradient(100deg,#000_0%,#000_7%,transparent_10%,transparent_12%,#000_16%)]",
                "[background-image:var(--white-gradient),var(--aurora)] dark:[background-image:var(--dark-gradient),var(--aurora)]",
                "[background-size:300%,_200%] bg-center",
                "after:absolute after:inset-0 after:animate-aurora after:mix-blend-difference after:[background-image:var(--white-gradient),var(--aurora)] after:[background-size:200%,_100%]",
                showRadialGradient && "[mask-image:radial-gradient(ellipse_at_100%_0%,black_10%,transparent_70%)]",
              )}
            />
          </div>
        </div>
        {children}
      </div>
    </main>
  )
}

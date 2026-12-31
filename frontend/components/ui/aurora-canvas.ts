// 原背景在 120 秒内将 200% 宽的图层从 50% 移到 350%。
const PERIOD = 120_000
const BLUR = 10
const angle = 10 * Math.PI / 180 // CSS 的 100deg 从正上方顺时针计算
const dx = Math.cos(angle)
const dy = Math.sin(angle)

type Stop = readonly [number, string]

const colors: Stop[] = [
  [0, "#93c5fd"], [5, "#ddd6fe"], [10, "#60a5fa"],
  [10, "#3b82f6"], [15, "#a5b4fc"], [20, "#93c5fd"],
]

function stripes(dark: boolean): Stop[] {
  const solid = dark ? "#000" : "#fff"
  const clear = dark ? "#0000" : "#fff0"
  return [[0, solid], [7, solid], [10, clear], [12, clear], [16, solid]]
}

/** 只在尺寸或配色变化时生成渐变、底图和遮罩。 */
export function createAuroraFrame(
  screen: CanvasRenderingContext2D,
  dark: boolean,
  showRadialGradient: boolean,
) {
  const { canvas } = screen
  // 10px 模糊会消去高频细节。先在小画布上混色和模糊，再由浏览器放大。
  const scale = canvas.clientWidth < 768 ? 4 : 5
  const width = Math.max(1, Math.round(canvas.clientWidth / scale))
  const height = Math.max(1, Math.round(canvas.clientHeight / scale))
  canvas.width = width
  canvas.height = height

  function layer() {
    const buffer = document.createElement("canvas")
    buffer.width = width
    buffer.height = height
    return buffer.getContext("2d")
  }

  const base = layer()
  const overlay = layer()
  if (!base || !overlay) return

  // 按 CSS 渐变线的投影长度重复色标，保持不同宽高比下的倾角和条纹间距。
  function gradient(stops: Stop[], tileWidth: number, left = 0) {
    const period = stops[stops.length - 1][0]
    const repeats = Math.ceil(100 / period)
    const length = (tileWidth * dx + height * dy) * period * repeats / 100
    const result = screen.createLinearGradient(left, 0, left + dx * length, dy * length)
    for (let i = 0; i < repeats; i++) {
      for (const [offset, color] of stops) {
        result.addColorStop((i + offset / period) / repeats, color)
      }
    }
    return result
  }

  base.fillStyle = gradient(colors, 2 * width, -width / 2)
  base.fillRect(0, 0, width, height)
  base.fillStyle = gradient(stripes(dark), 3 * width, -width)
  base.fillRect(0, 0, width, height)

  // 原 ::after 在明暗两种模式下都是白色条纹，只有底图和反色滤镜随主题变化。
  const sky = gradient(colors, width)
  const bands = gradient(stripes(false), 2 * width)
  const mask = screen.createRadialGradient(1, 0, Math.SQRT2 * 0.1, 1, 0, Math.SQRT2 * 0.7)
  mask.addColorStop(0, "black")
  mask.addColorStop(1, "transparent")
  screen.filter = `blur(${BLUR / scale}px)${dark ? "" : " invert(1)"}`

  return (elapsed: number) => {
    const progress = (elapsed % PERIOD) / PERIOD
    const x = -width * ((0.5 + 3 * progress) % 2)
    overlay.globalCompositeOperation = "source-over"
    overlay.fillStyle = sky
    overlay.fillRect(0, 0, width, height)
    overlay.fillStyle = bands
    overlay.translate(x, 0)
    overlay.fillRect(0, 0, 2 * width, height)
    if (x < -width) {
      overlay.translate(2 * width, 0)
      overlay.fillRect(0, 0, 2 * width, height)
    }
    overlay.resetTransform()
    overlay.globalCompositeOperation = "difference"
    overlay.drawImage(base.canvas, 0, 0)

    screen.clearRect(0, 0, width, height)
    screen.drawImage(overlay.canvas, 0, 0)
    if (showRadialGradient) {
      screen.save()
      screen.filter = "none"
      screen.globalCompositeOperation = "destination-in"
      screen.scale(width, height)
      screen.fillStyle = mask
      screen.fillRect(0, 0, 1, 1)
      screen.restore()
    }
  }
}

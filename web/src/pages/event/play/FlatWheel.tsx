import { useLayoutEffect, useMemo, useRef, type CSSProperties } from 'react'
import type { Sector } from '@/api/types.gen'
import { WheelTicker } from '@/components/WheelTicker'
import { slices } from '@/lib/wheel'
import { useTheme } from '@/lib/displayPrefs'

const radians = (degrees: number) => (degrees - 90) * Math.PI / 180

export function FlatWheel({ sectors, name, target, spinning, seconds, icons, onStop }: {
  sectors: Sector[]; name: string; target?: number; spinning: boolean; seconds: number
  icons?: Record<string, string>; onStop: () => void
}) {
  const [theme] = useTheme()
  const canvas = useRef<HTMLCanvasElement>(null)
  const parts = useMemo(() => slices(sectors), [sectors])
  const part = target === undefined ? undefined : parts[target]
  const stop = part ? (360 - (part.start + part.end) / 2) % 360 : 0
  const angle = `${(seconds <= 1.4 ? 4 : 7) * 360 + stop}deg`
  useLayoutEffect(() => {
    const element = canvas.current
    const bounds = element?.parentElement
    if (!element || !bounds || typeof CanvasRenderingContext2D === 'undefined') return
    const ctx = element.getContext('2d')
    if (!ctx) return
    const draw = () => {
      const size = bounds.clientWidth
      if (!size) return
      const dark = theme === 'dark'
      const palette = dark ? ['#1E293B', '#2C3A4F', '#17323A'] : ['#E2E8F0', '#CBD5E1', '#D8ECEA']
      const dpr = window.devicePixelRatio || 1
      element.width = Math.round(size * dpr)
      element.height = element.width
      ctx.setTransform(element.width / size, 0, 0, element.width / size, 0, 0)
      const center = size / 2
      const radius = center - 8
      if (radius <= 0) return
      ctx.font = `600 ${size < 300 ? 11 : 12}px Inter, sans-serif`
      ctx.textBaseline = 'middle'
      const text = dark ? '#F1F5F9' : '#0F172A'
      if (!parts.length) {
        ctx.beginPath()
        ctx.arc(center, center, radius, 0, 2 * Math.PI)
        ctx.fillStyle = palette[0]!
        ctx.fill()
        ctx.fillStyle = text
        ctx.textAlign = 'center'
        ctx.fillText('Нет активных секторов', center, center)
      }
      parts.forEach(({ start, end, sector }, index) => {
        const span = end - start
        if (span <= 0) return
        const seam = index > 0 && index === parts.length - 1 && parts.length % 3 === 1
        ctx.beginPath()
        if (span < 360) ctx.moveTo(center, center)
        ctx.arc(center, center, radius, radians(start), radians(end))
        ctx.closePath()
        ctx.fillStyle = palette[seam ? 1 : index % 3]!
        ctx.fill()
        ctx.lineWidth = 2
        ctx.strokeStyle = dark ? '#0E1116' : '#FFFFFF'
        ctx.stroke()
        if (span * radius * Math.PI / 180 < 14 || radius < 44) return
        ctx.save()
        ctx.translate(center, center)
        ctx.rotate(radians((start + end) / 2))
        ctx.textAlign = 'right'
        ctx.fillStyle = text
        const label = sector.label.length > 18 ? `${sector.label.slice(0, 17)}…` : sector.label
        ctx.fillText(label, radius - 14, 0, radius - 37)
        ctx.restore()
      })
      ctx.beginPath()
      ctx.arc(center, center, radius, 0, 2 * Math.PI)
      ctx.strokeStyle = dark ? '#3A4659' : '#94A3B8'
      ctx.lineWidth = 2
      ctx.stroke()
    }
    let active = true
    draw()
    void document.fonts?.ready.then(() => { if (active) draw() })
    const observer = typeof ResizeObserver === 'undefined' ? undefined : new ResizeObserver(draw)
    observer?.observe(bounds)
    window.addEventListener('resize', draw)
    return () => {
      active = false
      observer?.disconnect()
      window.removeEventListener('resize', draw)
    }
  }, [parts, theme])

  const complete = useRef(onStop)
  const stopped = useRef(false)
  useLayoutEffect(() => { complete.current = onStop }, [onStop])
  const stopOnce = () => {
    if (stopped.current) return
    stopped.current = true
    complete.current()
  }
  useLayoutEffect(() => {
    if (!spinning) return
    stopped.current = false
    const reduced = window.matchMedia?.('(prefers-reduced-motion: reduce)').matches
    const timer = window.setTimeout(stopOnce, reduced ? 50 : seconds * 1000 + 100)
    return () => window.clearTimeout(timer)
  }, [spinning, seconds])

  return <div className="relative mx-auto w-[calc(100%-1rem)] max-w-[420px] min-w-[min(100%,260px)] py-2">
    {spinning && <WheelTicker rotor={canvas} parts={parts} turning={spinning} icons={icons} />}
    <div role="img" aria-label={`${name}, ${sectors.length} секторов`} className="relative aspect-square">
      <canvas ref={canvas} data-testid="wheel-rotor" className={`block size-full ${spinning ? 'wheel-spin' : ''}`}
        style={spinning ? { '--wheel-to': angle, '--wheel-duration': `${seconds}s` } as CSSProperties : { transform: `rotate(${stop}deg)` }}
        onAnimationEnd={() => { if (spinning) stopOnce() }} />
      {sectors.length > 0 && <span className="surface absolute top-1/2 left-1/2 size-10 -translate-1/2 rounded-full border-2 border-[var(--border-strong)]" />}
      <span className="absolute -top-2 left-1/2 -translate-x-1/2 border-x-[10px] border-t-[16px] border-x-transparent border-t-[var(--accent-primary)]" />
    </div>
  </div>
}

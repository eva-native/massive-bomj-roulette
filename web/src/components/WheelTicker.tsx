import { memo, useEffect, useState, type RefObject } from 'react'
import { angleOf, sectorAt, type Slice } from '@/lib/wheel'
import { ItemIcon } from './ItemIcon'

/** Read the rotor's actual rotation without redrawing the wheel on every frame. */
export const WheelTicker = memo(function WheelTicker({ rotor, parts, turning, icons }: {
  rotor: RefObject<Element | null>
  parts: Slice[]
  turning: boolean
  icons?: Record<string, string>
}) {
  const [pointed, setPointed] = useState<number | null>(null)

  useEffect(() => {
    const el = rotor.current
    if (!turning || !el) return
    let frame = 0
    const read = () => {
      const angle = angleOf(getComputedStyle(el).transform)
      setPointed(sectorAt(parts, angle ?? 0))
      frame = requestAnimationFrame(read)
    }
    frame = requestAnimationFrame(read)
    return () => {
      cancelAnimationFrame(frame)
      setPointed(null)
    }
  }, [rotor, parts, turning])

  const sector = turning && pointed !== null ? parts[pointed]?.sector : undefined
  // Only announce the final result; the sector can change many times a second.
  return (
    <div aria-hidden data-testid="wheel-ticker" className="mb-1 flex h-8 items-center justify-center gap-2 text-lg font-semibold">
      {sector && (
        <>
          {sector.defId && <ItemIcon defId={sector.defId} kind={sector.kind} icons={icons} size="sm" />}
          <span className="truncate">{sector.label}</span>
        </>
      )}
    </div>
  )
})

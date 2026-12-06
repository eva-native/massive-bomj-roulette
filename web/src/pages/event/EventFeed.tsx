import { useLayoutEffect, useRef, useState } from 'react'
import { useActivity } from '@/api/play'
import type { Member } from '@/api/types.gen'
import { ActivityTime } from '@/components/ActivityTime'
import { ErrorText, Loading } from '@/components/ui'
import { activityDisplay, eventFilters, type FeedType } from '@/mocks/mbrUiMocks'

const tones: Record<FeedType, string> = {
  Все: 'surface-2', Ивент: 'surface-2', Прохождения: 'log-success', Дропы: 'log-danger',
  Колесо: 'log-wheel', Предметы: 'log-item', Судья: 'log-judge',
}

export function EventFeed({ slug, members, judge = false, onPlayer, hasBoard }: {
  slug: string; members: Member[]; judge?: boolean; onPlayer?: (id: number) => void; hasBoard?: (id: number) => boolean
}) {
  const feed = useActivity(slug)
  const [filter, setFilter] = useState<FeedType>('Все')
  const aside = useRef<HTMLElement>(null)
  const filters = useRef<HTMLDivElement>(null)
  const byName = [...members].sort((a, b) => b.name.length - a.name.length)
  const rows = (feed.data ?? []).map((row) => ({
    ...activityDisplay(row, byName), id: row.id, at: row.createdAt,
  }))
  const shown = rows.filter((row) => judge ? row.type === 'Судья' : filter === 'Все' || row.type === filter)

  useLayoutEffect(() => {
    const panel = aside.current
    const tabs = filters.current
    if (judge || !panel || !tabs) return
    const fit = () => {
      panel.style.maxHeight = window.innerWidth >= 1024 && window.innerHeight >= 520
        ? `${Math.max(0, Math.floor(window.innerHeight - Math.max(80, panel.getBoundingClientRect().top) - 24))}px` : ''
    }
    const scrollTabs = (event: WheelEvent) => {
      if (Math.abs(event.deltaY) <= Math.abs(event.deltaX)) return
      const before = tabs.scrollLeft
      tabs.scrollLeft += event.deltaY * (event.deltaMode === 1 ? 16 : 1)
      if (tabs.scrollLeft !== before) event.preventDefault()
    }
    fit()
    const observer = typeof ResizeObserver === 'undefined' ? undefined : new ResizeObserver(fit)
    if (panel.parentElement) observer?.observe(panel.parentElement)
    window.addEventListener('resize', fit)
    window.addEventListener('scroll', fit, { passive: true })
    tabs.addEventListener('wheel', scrollTabs, { passive: false })
    return () => {
      observer?.disconnect()
      window.removeEventListener('resize', fit)
      window.removeEventListener('scroll', fit)
      tabs.removeEventListener('wheel', scrollTabs)
    }
  }, [judge])

  return <aside ref={aside} className={`surface flex min-w-0 flex-col overflow-hidden rounded-lg ${judge ? '' : 'event-feed'}`}>
    <header className="flex shrink-0 items-center justify-between gap-2 border-b border-base p-3.5 sm:p-4">
      <div className="flex items-center gap-2">
        <h2 className="text-xs font-bold uppercase tracking-wider">{judge ? 'Журнал действий судьи' : 'Event Log'}</h2>
        {!judge && <span className="surface-2 rounded px-1.5 font-mono text-[11px] text-sub">{rows.length}</span>}
      </div>
      {!judge && <span className="text-[11px] text-dim">Лента событий</span>}
    </header>
    {!judge && <div ref={filters} className="themed-scroll flex shrink-0 gap-1.5 overflow-x-auto border-b border-base px-3 py-2.5">
      {eventFilters.map((value) => <button key={value} type="button" className="filter-pill shrink-0" aria-pressed={filter === value} onClick={() => setFilter(value)}>{value}</button>)}
    </div>}
    <ul aria-label="Лента событий" tabIndex={0} className={`themed-scroll min-h-0 flex-1 divide-y divide-[var(--border-base)] overflow-y-auto overscroll-contain ${judge ? 'max-h-64' : 'event-feed-list'}`}>
      {feed.isPending && <li><Loading /></li>}
      {feed.error && <li className="p-3"><ErrorText error={feed.error} /></li>}
      {!feed.isPending && !shown.length && <li className="p-5 text-center text-xs text-sub">Событий этого типа пока нет.</li>}
      {shown.map((row) => {
        const player = row.playerId
        return <li key={row.id} className="space-y-1.5 p-3 text-xs hover:bg-[var(--bg-hover)]">
          <div className="flex items-center gap-1.5">
            <ActivityTime at={row.at} clock />
            <span className={`rounded px-1.5 py-0.5 text-[10px] font-semibold ${tones[row.type]}`}>{row.type}</span>
          </div>
          <div className="text-sub">
            {row.actor && <>{player !== undefined && onPlayer && hasBoard?.(player)
              ? <button type="button" className="text-left font-semibold text-main hover:underline" onClick={() => onPlayer(player)}>{row.actor}</button>
              : <strong className="text-main">{row.actor}</strong>} · </>}
            {row.text}
          </div>
        </li>
      })}
    </ul>
  </aside>
}

import { useEffect, useState } from 'react'
import { DefaultJournalTimeZone as timeZone } from '@/api/types.gen'

const full = new Intl.DateTimeFormat('ru', { timeZone, dateStyle: 'medium', timeStyle: 'short' })
const day = new Intl.DateTimeFormat('en', { timeZone, year: 'numeric', month: 'numeric', day: 'numeric' })
const clockTime = new Intl.DateTimeFormat('ru', { timeZone, hour: '2-digit', minute: '2-digit' })
const relative = new Intl.RelativeTimeFormat('ru', { numeric: 'always' })

function civilDay(date: Date) {
  const parts = day.formatToParts(date)
  const value = (type: 'year' | 'month' | 'day') => Number(parts.find((part) => part.type === type)?.value)
  return Date.UTC(value('year'), value('month') - 1, value('day'))
}

export function ActivityTime({ at, clock = false, clockNow }: {
  at: string; clock?: boolean; clockNow?: number
}) {
  const [now, setNow] = useState(() => Date.now())
  useEffect(() => {
    if (clockNow !== undefined) return
    const id = setInterval(() => setNow(Date.now()), 60_000)
    return () => clearInterval(id)
  }, [clockNow])
  const date = new Date(at)
  if (!Number.isFinite(date.getTime())) return <span className="text-xs text-muted">Дата неизвестна</span>
  const age = Math.max(0, now - date.getTime())
  if (clock) {
    const daysAgo = (civilDay(new Date(clockNow ?? now)) - civilDay(date)) / 86_400_000
    const time = clockTime.format(date)
    const label = daysAgo === 0 ? time : daysAgo === 1 ? `Вчера ${time}` : full.format(date)
    return <time dateTime={date.toISOString()} title={full.format(date)} className="shrink-0 font-mono text-[10px] text-dim">{label}</time>
  }
  const text = age < 60_000 ? 'только что' : age < 3600_000 ? relative.format(-Math.floor(age / 60_000), 'minute') : age < 86400_000 ? relative.format(-Math.floor(age / 3600_000), 'hour') : full.format(date)
  return <time dateTime={date.toISOString()} title={full.format(date)} className="text-xs text-muted">{text}</time>
}

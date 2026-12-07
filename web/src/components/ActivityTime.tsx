import { useEffect, useState } from 'react'

const full = new Intl.DateTimeFormat('ru', { dateStyle: 'medium', timeStyle: 'short' })
const relative = new Intl.RelativeTimeFormat('ru', { numeric: 'always' })
const clocks = new Map<string | undefined, {
  date: Intl.DateTimeFormat
  time: Intl.DateTimeFormat
  full: Intl.DateTimeFormat
}>()

function clockFormats(timeZone: string | undefined) {
  const saved = clocks.get(timeZone)
  if (saved) return saved
  try {
    const formats = {
      date: new Intl.DateTimeFormat('en', { timeZone, year: 'numeric', month: 'numeric', day: 'numeric' }),
      time: new Intl.DateTimeFormat('ru', { timeZone, hour: '2-digit', minute: '2-digit' }),
      full: new Intl.DateTimeFormat('ru', { timeZone, dateStyle: 'medium', timeStyle: 'short' }),
    }
    clocks.set(timeZone, formats)
    return formats
  } catch (error) {
    if (!(error instanceof RangeError)) throw error
  }
}

function civilDay(date: Date, format: Intl.DateTimeFormat) {
  const parts = format.formatToParts(date)
  const value = (type: 'year' | 'month' | 'day') => Number(parts.find((part) => part.type === type)?.value)
  return Date.UTC(value('year'), value('month') - 1, value('day'))
}

export function ActivityTime({ at, clock = false, timeZone, clockNow }: {
  at: string; clock?: boolean; timeZone?: string; clockNow?: number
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
    const format = clockFormats(timeZone)
    if (!format) {
      return <time dateTime={date.toISOString()} title={`Браузер не поддерживает пояс ${timeZone}`} className="shrink-0 font-mono text-[10px] text-dim">
        {date.toISOString().slice(0, 16).replace('T', ' ')} UTC
      </time>
    }
    const daysAgo = (civilDay(new Date(clockNow ?? now), format.date) - civilDay(date, format.date)) / 86_400_000
    const time = format.time.format(date)
    const label = daysAgo === 0 ? time : daysAgo === 1 ? `Вчера ${time}` : format.full.format(date)
    return <time dateTime={date.toISOString()} title={format.full.format(date)} className="shrink-0 font-mono text-[10px] text-dim">{label}</time>
  }
  const text = age < 60_000 ? 'только что' : age < 3600_000 ? relative.format(-Math.floor(age / 60_000), 'minute') : age < 86400_000 ? relative.format(-Math.floor(age / 3600_000), 'hour') : full.format(date)
  return <time dateTime={date.toISOString()} title={full.format(date)} className="text-xs text-muted">{text}</time>
}

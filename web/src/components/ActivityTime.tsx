import { useEffect, useState } from 'react'

const full = new Intl.DateTimeFormat('ru', { dateStyle: 'medium', timeStyle: 'short' })
const relative = new Intl.RelativeTimeFormat('ru', { numeric: 'always' })

export function ActivityTime({ at, clock = false }: { at: string; clock?: boolean }) {
  const [now, setNow] = useState(() => Date.now())
  useEffect(() => {
    if (clock) return
    const id = setInterval(() => setNow(Date.now()), 60_000)
    return () => clearInterval(id)
  }, [clock])
  const date = new Date(at)
  if (!Number.isFinite(date.getTime())) return <span className="text-xs text-muted">Дата неизвестна</span>
  const age = Math.max(0, now - date.getTime())
  if (clock) {
    const sameDay = date.toDateString() === new Date().toDateString()
    const yesterday = new Date()
    yesterday.setDate(yesterday.getDate() - 1)
    const time = date.toLocaleTimeString('ru', { hour: '2-digit', minute: '2-digit' })
    const label = sameDay ? time : yesterday.toDateString() === date.toDateString() ? `Вчера ${time}` : full.format(date)
    return <time dateTime={date.toISOString()} title={full.format(date)} className="shrink-0 font-mono text-[10px] text-dim">{label}</time>
  }
  const text = age < 60_000 ? 'только что' : age < 3600_000 ? relative.format(-Math.floor(age / 60_000), 'minute') : age < 86400_000 ? relative.format(-Math.floor(age / 3600_000), 'hour') : full.format(date)
  return <time dateTime={date.toISOString()} title={full.format(date)} className="text-xs text-muted">{text}</time>
}

import { useSyncExternalStore } from 'react'
import type { ActivityEntry, Member } from '@/api/types.gen'

const changed = 'mbr:ui-change'
const fallback = new Map<string, string>()

function read(key: string) {
  try { return fallback.get(key) ?? localStorage.getItem(key) } catch { return fallback.get(key) }
}

function write(key: string, value: string) {
  try {
    localStorage.setItem(key, value)
    fallback.delete(key)
  } catch { fallback.set(key, value) }
  window.dispatchEvent(new Event(changed))
}

function subscribe(notify: () => void) {
  window.addEventListener(changed, notify)
  window.addEventListener('storage', notify)
  return () => {
    window.removeEventListener(changed, notify)
    window.removeEventListener('storage', notify)
  }
}

export function useUiMock<T>(key: string, initial: T) {
  const scoped = `mbr:ui:${key}`
  const raw = useSyncExternalStore(subscribe, () => read(scoped))
  const decode = (value: string | null | undefined): T => {
    try { return value == null ? initial : (JSON.parse(value) as T | null) ?? initial } catch { return initial }
  }
  return [decode(raw), (update: (previous: T) => T) => {
    write(scoped, JSON.stringify(update(decode(read(scoped)))))
  }] as const
}

// TODO [MBR-MOCK]: Тема и настройки отображения хранятся в браузере; для синхронизации нужен PATCH /api/me/preferences.
export function useTheme() {
  const theme = useSyncExternalStore(subscribe, () => document.documentElement.dataset.theme === 'light' ? 'light' : 'dark')
  return [theme, (next: 'dark' | 'light') => {
    document.documentElement.dataset.theme = next
    write('mbr:theme', next)
  }] as const
}

if (typeof window !== 'undefined') {
  window.addEventListener('storage', (event) => {
    if (event.key === 'mbr:theme' || event.key === null) {
      document.documentElement.dataset.theme = read('mbr:theme') === 'light' ? 'light' : 'dark'
      window.dispatchEvent(new Event(changed))
    }
  })
}

// TODO [MBR-MOCK]: Никнейм меняется только в интерфейсе; нужен PATCH /api/me либо профиль участника ивента.
export function useDisplayName(slug: string, userId: number | undefined) {
  return useUiMock(`nickname:${slug}:${userId}`, '')
}

export const ratingLabels = ['Ужасно', 'Очень плохо', 'Плохо', 'Слабо', 'Средне', 'Неплохо', 'Хорошо', 'Отлично', 'Великолепно', 'Шедевр']
type ReportMeta = { rating: number; effects: string[] }

// TODO [MBR-MOCK]: Оценка 1–10 и снимок эффектов сохраняются после реальной отправки; нужны поля в finish, PlayerView, QueueEntry и LeaderboardRow.
export function useReportMeta(slug: string) {
  return useUiMock<Record<string, ReportMeta>>(`reports:${slug}`, {})
}

// TODO [MBR-MOCK]: Форма больше не запрашивает proof; finish принимает пустую строку. Нужен контракт без proof; старые ссылки остаются доступны судьям.
export function finishProof(legacy: string) {
  return /^https?:\/\//.test(legacy.trim()) ? legacy.trim() : ''
}

// TODO [MBR-MOCK]: Год и рейтинг сохраняются по ID фильма после POST/PATCH; нужны поля year и rating в MovieInput и Movie.
export function useMovieMeta(slug: string) {
  return useUiMock<Record<number, { year: number; rating: number }>>(`movies:${slug}`, {})
}

export const eventFilters = ['Все', 'Прохождения', 'Дропы', 'Колесо', 'Предметы', 'Судья'] as const
export type FeedType = typeof eventFilters[number] | 'Ивент'

function activityType(row: ActivityEntry, text: string): FeedType {
  switch (row.kind) {
    case 'finish': return /(?:^| )прошёл «/.test(text) ? 'Прохождения' : 'Дропы'
    case 'review': return 'Прохождения'
    case 'spin':
    case 'choose': return 'Колесо'
    case 'use':
    case 'input': return row.message.startsWith('Судья ') ? 'Судья' : 'Предметы'
    case 'confirm':
    case 'reject':
    case 'confirm_item':
    case 'edit':
    case 'undo':
    case 'finish_event': return 'Судья'
    default: return 'Ивент'
  }
}

// TODO [MBR-MOCK]: Старый журнал отдаёт kind и текст; нужны outcome, targetUserId, pointsDelta и отдельный счётчик событий за день.
export function activityDisplay(row: ActivityEntry, membersByNameLength: Member[]) {
  const starter = membersByNameLength.find(({ name }) => row.message.startsWith(`${name} `))
  const actor = row.spin?.player || starter?.name || row.actorName
  const target = row.message.startsWith('Судья ') ? membersByNameLength.find(({ name }) =>
    row.message.includes(`: ${name} — «`) || row.message.includes(` у ${name}:`) || row.message.endsWith(` у ${name}`)) : undefined
  const text = !target && actor && row.message.startsWith(`${actor} `) ? row.message.slice(actor.length + 1) : row.message
  const participant = target ?? membersByNameLength.find((member) => member.name === actor)
  return { actor: target?.name ?? actor, playerId: participant?.userId, text, type: activityType(row, text) }
}

export function averageRating(reports: Record<string, ReportMeta>, playerId: number) {
  const entries = Object.entries(reports).filter(([key]) => key.startsWith(`${playerId}:`))
  return entries.length ? entries.reduce((sum, [, report]) => sum + report.rating, 0) / entries.length : null
}

export function isToday(at: string) {
  return new Date(at).toDateString() === new Date().toDateString()
}

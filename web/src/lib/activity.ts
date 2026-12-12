import type { ActivityEntry, Member } from '@/api/types.gen'

export const eventFilters = ['Все', 'Прохождения', 'Дропы', 'Колесо', 'Предметы', 'Судья'] as const
export type FeedType = typeof eventFilters[number] | 'Ивент'

function activityType(row: ActivityEntry): FeedType {
  switch (row.kind) {
    case 'finish':
      return (row.outcome === 'completed' || (row.outcome == null && /(?:^| )прошёл «/.test(row.message))) ? 'Прохождения' : 'Дропы'
    case 'review': return 'Прохождения'
    case 'spin':
    case 'choose': return 'Колесо'
    case 'use': return 'Предметы'
    case 'input':
      return (row.targetUserId == null ? row.message.startsWith('Судья ') : row.actorUserId !== row.targetUserId) ? 'Судья' : 'Предметы'
    case 'confirm':
    case 'reject':
    case 'confirm_item':
    case 'grant_item':
    case 'grant_points':
    case 'settings':
    case 'edit':
    case 'undo':
    case 'finish_event': return 'Судья'
    default: return 'Ивент'
  }
}

export function activityDisplay(row: ActivityEntry, membersByNameLength: Member[]) {
  const byID = (id: number) => membersByNameLength.find((member) => member.userId === id)
  if (row.targetUserId != null) {
    const target = byID(row.targetUserId)
    const name = target ? target.displayName ?? target.name : row.spin?.player ?? (row.actorUserId === row.targetUserId ? row.actorName : '')
    return { actor: name, playerId: row.targetUserId, text: row.message, type: activityType(row) }
  }
  // Old judge actions did not record the affected player's ID.
  const starter = membersByNameLength.find(({ name }) => row.message.startsWith(`${name} `))
  const actor = row.spin?.player || starter?.name || row.actorName
  const target = row.message.startsWith('Судья ') ? membersByNameLength.find(({ name }) =>
    row.message.includes(`: ${name} — «`) || row.message.includes(` у ${name}:`) || row.message.endsWith(` у ${name}`)) : undefined
  const text = !target && actor && row.message.startsWith(`${actor} `) ? row.message.slice(actor.length + 1) : row.message
  const participant = target ?? (row.actorUserId != null ? byID(row.actorUserId) : membersByNameLength.find((member) => member.name === actor))
  const playerId = participant?.userId ?? (row.spin ? row.actorUserId ?? undefined : undefined)
  return { actor: target?.name ?? actor, playerId, text, type: activityType(row) }
}

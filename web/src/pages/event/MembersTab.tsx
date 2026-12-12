import { Link } from 'react-router'
import { useMe } from '@/api/hooks'
import { useRemoveMember, useUpdateMember } from '@/api/events'
import { useLeaderboard } from '@/api/play'
import type { Member } from '@/api/types.gen'
import { Avatar, Badge, ErrorText } from '@/components/ui'
import { playerPath } from '@/lib/paths'
import { plural } from '@/lib/plural'
import { useEventContext } from './context'

export function MembersTab() {
  const { event } = useEventContext()
  const { data: me } = useMe()
  const board = useLeaderboard(event.slug)
  const players = new Map(board.data?.map((r) => [r.player.id, r]))
  const update = useUpdateMember(event.slug)
  const remove = useRemoveMember(event.slug)
  const canManage = Boolean(event.me?.isJudge && event.status === 'active')
  const judgeCount = event.members.filter((member) => member.isJudge).length
  const count = event.members.filter((member) => member.isParticipant).length

  return (
    <div className="flex flex-col gap-3">
      <ErrorText error={update.error ?? remove.error} />
      <header className="flex items-center justify-between gap-2">
        <h2 className="font-bold">Участники {event.title}</h2>
        <span className="shrink-0 font-mono text-xs text-dim">{count} {plural(count, 'игрок', 'игрока', 'игроков')}</span>
      </header>
      <ul className="catalog-grid">
        {event.members.map((m) => (
          <li key={m.userId} className="flat-panel flex flex-col gap-3">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <span className="flex items-center gap-2 text-sm font-bold">
                <Avatar name={m.displayName ?? m.name} url={m.avatarUrl} size="sm" />
                {/* Whoever is on the leaderboard has a board: participants,
                    former players with turns, the frozen list of a finished event. */}
                {players.has(m.userId) ? (
                  <Link to={playerPath(event.slug, m.userId)} className="touch-target inline-flex items-center hover:underline">
                    {m.displayName ?? m.name}
                  </Link>
                ) : (
                  m.displayName ?? m.name
                )}
                {m.userId === me?.id && <span className="text-muted"> (вы)</span>}
              </span>
              {players.has(m.userId) && <strong className="font-mono text-xs accent-primary">{players.get(m.userId)?.points} очк.</strong>}
            </div>
            <div className="flex flex-wrap gap-1">
              {m.isJudge && <Badge tone="amber">Судья</Badge>}
              {m.isParticipant ? <Badge>Участник</Badge> : <Badge>не играет</Badge>}
            </div>
            {players.has(m.userId) && <div className="space-y-1 border-t border-base pt-2 text-xs text-sub">
              <p>Играет: <strong className="text-main">{players.get(m.userId)?.playing || '—'}</strong></p>
              <p className="font-mono text-[11px] text-dim">Игр: {players.get(m.userId)?.completed} · ★ {players.get(m.userId)?.averageRating?.toFixed(1) ?? '—'}</p>
            </div>}
            {canManage && (
              <RoleControls
                member={m}
                lastJudge={m.isJudge && judgeCount === 1}
                busy={update.isPending || remove.isPending}
                onChange={(req) => update.mutate({ userId: m.userId, ...req })}
                onRemove={() => {
                  if (confirm(`Убрать ${m.displayName ?? m.name} из ивента?`)) remove.mutate(m.userId)
                }}
              />
            )}
          </li>
        ))}
      </ul>
    </div>
  )
}

function RoleControls({
  member,
  lastJudge,
  busy,
  onChange,
  onRemove,
}: {
  member: Member
  lastJudge: boolean
  busy: boolean
  onChange: (req: { isParticipant?: boolean; isJudge?: boolean }) => void
  onRemove: () => void
}) {
  return (
    <div className="flex flex-wrap items-center gap-x-3 border-t border-base pt-2 text-xs">
      <label className="touch-target flex min-h-6 items-center gap-1 py-1">
        <input
          type="checkbox"
          checked={member.isParticipant}
          disabled={busy}
          onChange={(e) => onChange({ isParticipant: e.target.checked })}
        />
        Участник
      </label>
      <label className="touch-target flex min-h-6 items-center gap-1 py-1">
        <input type="checkbox" checked={member.isJudge} disabled={busy || lastJudge} onChange={(e) => onChange({ isJudge: e.target.checked })} />
        Судья
      </label>
      <button type="button" className="min-h-6 py-1 text-danger hover:underline disabled:opacity-50" disabled={busy || lastJudge} onClick={onRemove}>
        Убрать
      </button>
      {lastJudge && <span className="text-muted">В ивенте должен остаться хотя бы один судья.</span>}
    </div>
  )
}

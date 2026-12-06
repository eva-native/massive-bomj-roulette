import { Navigate } from 'react-router'
import { useQueue } from '@/api/play'
import type { QueueEntry } from '@/api/types.gen'
import { ErrorText, Loading } from '@/components/ui'
import { plural } from '@/lib/plural'
import { useEventContext } from './context'
import { JudgeDecision } from './play/JudgeDecision'
import { EventFeed } from './EventFeed'

export function JudgeTab() {
  const { event } = useEventContext()
  const isJudge = event.me?.isJudge ?? false
  const active = event.status === 'active'
  const queue = useQueue(event.slug, isJudge && active)
  if (!isJudge) return <Navigate to=".." replace />
  if (active && queue.isPending) return <Loading />
  if (active && queue.isError) return <ErrorText error={queue.error} />
  const pending = active ? queue.data ?? [] : []
  const groups = new Map<number, QueueEntry[]>()
  for (const entry of pending) groups.set(entry.player.id, [...(groups.get(entry.player.id) ?? []), entry])
  return <div className="grid items-start gap-6 lg:grid-cols-12">
    <section className="surface min-w-0 overflow-hidden rounded-lg lg:col-span-8">
      <header className="flex flex-wrap items-center justify-between gap-2 border-b border-base p-4">
        <h2 className="text-sm font-bold uppercase tracking-wider">Очередь заявок на проверку</h2>
        <span className="font-mono text-xs text-sub">{pending.length} {plural(pending.length, 'заявка', 'заявки', 'заявок')}</span>
      </header>
      {!pending.length && <p className="p-6 text-center text-xs text-sub">Очередь заявок пуста.</p>}
      <div className="divide-y divide-[var(--border-base)]">{[...groups].map(([id, entries]) => <section key={id}>
        <h3 className="sr-only">{entries[0]?.player.name} · {entries.length} {plural(entries.length, 'заявка', 'заявки', 'заявок')}</h3>
        <ul className="divide-y divide-[var(--border-base)]">{[...entries].sort((a, b) => Number(b.kind === 'playthrough') - Number(a.kind === 'playthrough')).map((entry) => (
          <li key={`${entry.kind}-${entry.id}`}><JudgeDecision entry={entry} /></li>
        ))}</ul>
      </section>)}</div>
    </section>
    <div className="min-w-0 space-y-6 lg:col-span-4">
      {/* TODO [MBR-MOCK]: Вернуть выдачу предмета, когда API сможет записать её в серверный инвентарь. */}
      <EventFeed slug={event.slug} members={event.members} judge />
    </div>
  </div>
}

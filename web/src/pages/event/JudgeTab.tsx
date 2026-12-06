import { useRef, useState, type FormEvent } from 'react'
import { Navigate } from 'react-router'
import { useItems } from '@/api/events'
import { useGrantItem, useQueue } from '@/api/play'
import type { GrantItemRequest, QueueEntry } from '@/api/types.gen'
import { Button } from '@/components/Button'
import { Card, ErrorText, Field, Loading, Select, Textarea } from '@/components/ui'
import { showNotice } from '@/lib/notice'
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
      {active && <GrantBonus key={event.slug} />}
      <EventFeed slug={event.slug} members={event.members} judge />
    </div>
  </div>
}

function requestID() {
  const bytes = crypto.getRandomValues(new Uint8Array(16))
  bytes[6] = (bytes[6]! & 0x0f) | 0x40
  bytes[8] = (bytes[8]! & 0x3f) | 0x80
  const hex = Array.from(bytes, (byte) => byte.toString(16).padStart(2, '0')).join('')
  return [hex.slice(0, 8), hex.slice(8, 12), hex.slice(12, 16), hex.slice(16, 20), hex.slice(20)].join('-')
}

function GrantBonus() {
  const { event } = useEventContext()
  const items = useItems(event.slug)
  const grant = useGrantItem(event.slug)
  const [recipient, setRecipient] = useState('')
  const [defId, setDefId] = useState('')
  const [reason, setReason] = useState('')
  const last = useRef<GrantItemRequest>(undefined)
  const players = event.members.filter((member) => member.isParticipant)
  const bonuses = items.data?.filter((item) => item.grantable) ?? []
  const valid = players.some((player) => String(player.userId) === recipient) && bonuses.some((item) => item.id === defId) &&
    reason.trim() !== '' && [...reason.trim()].length <= 500

  const submit = (e: FormEvent) => {
    e.preventDefault()
    if (!valid || grant.isPending) return
    const targetUserId = Number(recipient)
    if (last.current?.targetUserId !== targetUserId || last.current.defId !== defId || last.current.reason !== reason.trim()) {
      last.current = { requestId: requestID(), targetUserId, defId, reason: reason.trim() }
    }
    grant.mutate(last.current, { onSuccess: ({ item }) => {
      last.current = undefined
      setReason('')
      showNotice(`Выдан бонус «${item.name}»`, 'success')
    } })
  }
  return <Card className="space-y-3">
    <h2 className="text-sm font-bold">Выдать бонус</h2>
    <form onSubmit={submit} className="space-y-2">
      <Field label="Получатель">
        <Select value={recipient} onChange={(e) => setRecipient(e.target.value)} disabled={grant.isPending}>
          <option value="">Выберите участника</option>
          {players.map((player) => <option key={player.userId} value={player.userId}>{player.displayName ?? player.name}</option>)}
        </Select>
      </Field>
      <Field label="Бонус">
        <Select value={defId} onChange={(e) => setDefId(e.target.value)} disabled={grant.isPending}>
          <option value="">Выберите бонус</option>
          {bonuses.map((bonus) => <option key={bonus.id} value={bonus.id}>{bonus.name}</option>)}
        </Select>
      </Field>
      <Field label="Причина выдачи" hint="До 500 символов, доступна в судейском экспорте">
        <Textarea value={reason} onChange={(e) => setReason(e.target.value)} disabled={grant.isPending} />
      </Field>
      <Button type="submit" disabled={!valid || grant.isPending}>Выдать в Карман</Button>
      <ErrorText error={items.error ?? grant.error} />
    </form>
  </Card>
}

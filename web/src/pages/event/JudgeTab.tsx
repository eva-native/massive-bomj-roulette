import { useState, type FormEvent } from 'react'
import { Navigate } from 'react-router'
import { ApiError } from '@/api/client'
import { useItems } from '@/api/events'
import { useMe } from '@/api/hooks'
import { useGrantItem, useQueue } from '@/api/play'
import { DefaultJournalTimeZone, type GrantItemRequest, type QueueEntry } from '@/api/types.gen'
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
  const { data: me } = useMe()
  if (!isJudge) return <Navigate to=".." replace />
  const pending = active ? queue.data ?? [] : []
  const groups = new Map<number, QueueEntry[]>()
  for (const entry of pending) groups.set(entry.player.id, [...(groups.get(entry.player.id) ?? []), entry])
  return <div className="grid items-start gap-6 lg:grid-cols-12">
    <section className="surface min-w-0 overflow-hidden rounded-lg lg:col-span-8">
      <header className="flex flex-wrap items-center justify-between gap-2 border-b border-base p-4">
        <h2 className="text-sm font-bold uppercase tracking-wider">Очередь заявок на проверку</h2>
        <span className="font-mono text-xs text-sub">{pending.length} {plural(pending.length, 'заявка', 'заявки', 'заявок')}</span>
      </header>
      {active && queue.isPending && <Loading />}
      {active && queue.error && <div className="p-4"><ErrorText error={queue.error} /></div>}
      {!pending.length && (!active || queue.isSuccess) && <p className="p-6 text-center text-xs text-sub">Очередь заявок пуста.</p>}
      <div className="divide-y divide-[var(--border-base)]">{[...groups].map(([id, entries]) => <section key={id}>
        <h3 className="sr-only">{entries[0]?.player.name} · {entries.length} {plural(entries.length, 'заявка', 'заявки', 'заявок')}</h3>
        <ul className="divide-y divide-[var(--border-base)]">{[...entries].sort((a, b) => Number(b.kind === 'playthrough') - Number(a.kind === 'playthrough')).map((entry) => (
          <li key={`${entry.kind}-${entry.id}`}><JudgeDecision entry={entry} /></li>
        ))}</ul>
      </section>)}</div>
    </section>
    <div className="min-w-0 space-y-6 lg:col-span-4">
      {me && <GrantBonus key={`${event.slug}:${me.id}`} userId={me.id} active={active} />}
      <EventFeed slug={event.slug} timeZone={event.settings.journalTimeZone ?? DefaultJournalTimeZone} members={event.members} judge />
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

function pendingGrant(key: string): GrantItemRequest | undefined {
  try {
    const raw = sessionStorage.getItem(key)
    if (raw === null) return undefined
    const req = JSON.parse(raw) as Partial<GrantItemRequest> | null
    if (req && typeof req.requestId === 'string' && typeof req.targetUserId === 'number' &&
      typeof req.defId === 'string' && typeof req.reason === 'string') {
      return { requestId: req.requestId, targetUserId: req.targetUserId, defId: req.defId, reason: req.reason }
    }
  } catch { /* No readable saved request. */ }
}

function GrantBonus({ userId, active }: { userId: number; active: boolean }) {
  const { event } = useEventContext()
  const items = useItems(event.slug, active)
  const grant = useGrantItem(event.slug)
  const [recipient, setRecipient] = useState('')
  const [defId, setDefId] = useState('')
  const [reason, setReason] = useState('')
  const key = `mbr:pending-grant:${userId}:${event.slug}`
  const [unresolved, setUnresolved] = useState(() => pendingGrant(key))
  const [storageError, setStorageError] = useState<Error | null>(null)
  const players = event.members.filter((member) => member.isParticipant)
  const bonuses = items.data?.filter((item) => item.grantable) ?? []
  const valid = players.some((player) => String(player.userId) === recipient) && bonuses.some((item) => item.id === defId) &&
    reason.trim() !== '' && [...reason.trim()].length <= 500

  const clearPending = () => {
    try { sessionStorage.removeItem(key) } catch { /* A later repeat is still safe. */ }
    setUnresolved(undefined)
  }
  const send = (req: GrantItemRequest) => grant.mutate(req, {
    onSuccess: ({ item }) => {
      clearPending()
      setReason('')
      showNotice(`Выдан бонус «${item.name}»`, 'success')
    },
    onError: (error) => {
      // These responses rule out a committed grant with this payload.
      if (error instanceof ApiError && [400, 404, 409].includes(error.status)) clearPending()
    },
  })

  const submit = (e: FormEvent) => {
    e.preventDefault()
    if (!active || !valid || grant.isPending || unresolved) return
    const req = { requestId: requestID(), targetUserId: Number(recipient), defId, reason: reason.trim() }
    try {
      sessionStorage.setItem(key, JSON.stringify(req))
    } catch {
      setStorageError(new Error('Браузер не смог сохранить запрос для безопасного повтора. Бонус не отправлен.'))
      return
    }
    setStorageError(null)
    setUnresolved(req)
    send(req)
  }

  if (unresolved) {
    const player = players.find((p) => p.userId === unresolved.targetUserId)
    const bonus = items.data?.find((item) => item.id === unresolved.defId)
    return <Card className="space-y-3">
      <h2 className="text-sm font-bold">Незавершённая выдача</h2>
      <p className="text-sm text-sub">{bonus?.name ?? unresolved.defId} → {player?.displayName ?? player?.name ?? `Игрок #${unresolved.targetUserId}`}</p>
      <p className="whitespace-pre-wrap text-sm text-sub">{unresolved.reason}</p>
      <Button disabled={grant.isPending} onClick={() => send(unresolved)}>Повторить отправку</Button>
      <ErrorText error={grant.error} />
    </Card>
  }
  if (!active) return null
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
      <ErrorText error={storageError ?? items.error ?? grant.error} />
    </form>
  </Card>
}

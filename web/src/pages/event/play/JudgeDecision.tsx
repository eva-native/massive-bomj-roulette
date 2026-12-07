import { useState } from 'react'
import { Link } from 'react-router'
import { useConfirmGame, useConfirmItem } from '@/api/play'
import type { QueueEntry } from '@/api/types.gen'
import { MaxPointsOverride } from '@/api/types.gen'
import { InlineEdit } from '@/components/InlineEdit'
import { Button } from '@/components/Button'
import { ReviewText } from '@/components/Review'
import { ErrorText, Field, Input, Textarea } from '@/components/ui'
import { formatHours } from '@/lib/hours'
import { showNotice } from '@/lib/notice'
import { useEventContext } from '../context'
import { ItemCard } from './ItemCard'

const outcomeNames: Record<string, string> = { completed: 'прошёл', dropped: 'дропнул', tech: 'просит тех. дроп' }

export function JudgeDecision({ entry }: { entry: QueueEntry }) {
  const { event } = useEventContext()
  // Drafts, errors and item edits belong to one decision, including across cached routes.
  return <JudgeDecisionForm key={`${event.slug}:${entry.kind}:${entry.id}:${entry.revision ?? ''}`} entry={entry} />
}

function JudgeDecisionForm({ entry }: { entry: QueueEntry }) {
  const { event } = useEventContext()
  const game = useConfirmGame(event.slug)
  const item = useConfirmItem(event.slug)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState<Error | null>(null)
  const [rejecting, setRejecting] = useState(false)
  const [reason, setReason] = useState('')
  const [override, setOverride] = useState('')
  const [overrideReason, setOverrideReason] = useState('')
  const pt = entry.playthrough
  const preview = entry.scorePreview
  const canAdjust = pt && pt.outcome !== 'tech' && entry.revision !== undefined
  const pointsOverride = canAdjust && override !== '' ? Number(override) : undefined
  const adjustmentInvalid = pointsOverride !== undefined && (
    !Number.isInteger(pointsOverride) || Math.abs(pointsOverride) > MaxPointsOverride ||
    !overrideReason.trim() || [...overrideReason.trim()].length > 500
  )
  const decide = async (accept: boolean, save?: () => Promise<void>) => {
    setBusy(true)
    setError(null)
    try {
      if (accept) await save?.()
      const decision = { id: entry.id, accept, ...(!accept && reason.trim() ? { reason: reason.trim() } : {}) }
      if (entry.kind === 'playthrough') {
        await game.mutateAsync({
          ...decision, revision: entry.revision,
          ...(accept && pointsOverride !== undefined ? { pointsOverride, reason: overrideReason.trim() } : {}),
        })
      } else {
        await item.mutateAsync(decision)
      }
      setRejecting(false)
      setReason('')
      showNotice(`${accept ? 'Подтверждено' : 'Отклонено'}: ${entry.player.name} · ${entry.title}`, accept ? 'success' : 'danger')
    } catch (err) {
      setError(err instanceof Error ? err : new Error(String(err)))
    } finally {
      setBusy(false)
    }
  }
  const actions = (save?: () => Promise<void>) => (
    <InlineEdit active={rejecting} onCancel={() => { if (!busy) setRejecting(false) }} className="flex flex-col gap-2">
      {rejecting ? (
        <>
          <Field label="Причина отклонения" hint="Необязательно, до 500 символов">
            <Textarea value={reason} onChange={(e) => setReason(e.target.value)} disabled={busy} />
          </Field>
          <div className="flex flex-wrap gap-2">
            <Button variant="danger" disabled={busy || [...reason.trim()].length > 500} onClick={() => void decide(false)}>Отклонить</Button>
            <Button variant="secondary" disabled={busy} onClick={() => setRejecting(false)}>Отмена</Button>
          </div>
        </>
      ) : (
        <div className="flex flex-wrap items-center gap-2">
          <Button variant="success" className="ml-auto text-xs" disabled={busy || adjustmentInvalid} onClick={() => void decide(true, save)}>{busy ? 'Отправка…' : 'Подтвердить'}</Button>
          <Button data-edit-trigger variant="danger" className="text-xs" disabled={busy} onClick={() => setRejecting(true)}>Отклонить…</Button>
        </div>
      )}
      <ErrorText error={error} />
    </InlineEdit>
  )
  const timer = pt ? pt.timerMs / 3600000 : 0
  const difference = pt ? Math.abs(pt.hours - timer) : 0
  return (
    <article className="flex flex-col gap-3 p-4">
      <header className="flex flex-wrap items-center justify-between gap-2">
        <div className="text-sm font-bold"><Link to={`/e/${event.slug}/players/${entry.player.id}`} className="touch-target inline-flex items-center hover:underline">{entry.player.name}</Link> <span className="text-dim">·</span> {entry.game || entry.title}</div>
        <span className="surface-2 rounded px-2 py-0.5 font-mono text-xs text-sub">{pt ? `${outcomeNames[pt.outcome]} · ${formatHours(pt.hours)}` : 'Предмет'}</span>
      </header>
      {pt ? (
        <>
          <p className="font-mono text-xs text-sub">Заявлено {formatHours(pt.hours)} · {timer > 0 ? <>таймер {formatHours(timer)}</> : 'таймера нет'}
            {timer > 0 && <> · <span className={pt.hours > 0 && difference / pt.hours > 0.15 ? 'font-medium text-danger' : ''}>разница {formatHours(difference)}</span></>}
          </p>
          <p className="font-mono text-xs text-sub">HLTB {pt.hltbHours} ч{pt.rating != null && ` · ★ ${pt.rating}/10`}</p>
          {!!pt.effects?.length && <ul aria-label="Предметы на игре" className="flex flex-wrap gap-1 text-xs text-sub">
            {pt.effects.map((effect) => <li key={effect.itemId} className="surface-2 rounded px-2 py-1">{effect.name}{effect.blocked && ' (заблокирован)'}</li>)}
          </ul>}
          {pt.review && <div><p className="text-sm font-medium">Обзор</p><ReviewText text={pt.review} className="text-sm" /></div>}
          {preview && <p className="text-xs text-sub">Прогноз: за игру {preview.playthroughPoints} очк. · изменение общего счёта {preview.playerPointsDelta > 0 ? '+' : ''}{preview.playerPointsDelta}</p>}
          {canAdjust && !rejecting && <div className="space-y-2">
            <Field label="Очки за игру по решению судьи" hint={`Необязательно, от −${MaxPointsOverride} до +${MaxPointsOverride}.`}>
              <Input type="number" step={1} min={-MaxPointsOverride} max={MaxPointsOverride} value={override} onChange={(e) => setOverride(e.target.value)} disabled={busy} />
            </Field>
            {override !== '' && <Field label="Причина поправки" hint="Обязательно, до 500 символов">
              <Textarea value={overrideReason} onChange={(e) => setOverrideReason(e.target.value)} disabled={busy} />
            </Field>}
          </div>}
          {actions()}
        </>
      ) : entry.item && (
        <fieldset disabled={busy} className="min-w-0">
          <ItemCard slug={event.slug} item={entry.item} members={event.members} editAs="judge" canUse={false} decision={entry.item.needsConfirm ? actions : undefined} />
        </fieldset>
      )}
    </article>
  )
}

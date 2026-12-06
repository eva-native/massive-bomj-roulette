import { useState, type FormEvent } from 'react'
import { useEditPlaythrough, useUndoStep } from '@/api/play'
import type { PlaythroughView, TurnView } from '@/api/types.gen'
import { InlineEdit } from '@/components/InlineEdit'
import { Button } from '@/components/Button'
import { DurationInput } from '@/components/DurationInput'
import { ReviewCounter } from '@/components/Review'
import { ErrorText, Textarea } from '@/components/ui'
import { hmsToHours, hoursToHMS, type HMS } from '@/lib/hours'
import { reviewTooLong } from '@/lib/review'

/** A judge's controls for a player's turn: take back the last step. */
export function UndoStep({ slug, playerId, turn, disabled }: { slug: string; playerId: number; turn: TurnView; disabled?: boolean }) {
  const undo = useUndoStep(slug)
  const done = turn.steps.some((s) => s.done)
  return (
    <div className="surface flex flex-wrap items-center justify-between gap-2 rounded-lg px-4 py-3">
      <p className="text-xs font-semibold uppercase tracking-wider text-sub">Действия судьи</p>
      <Button
        variant="secondary"
        className="text-xs"
        disabled={disabled || !done || undo.isPending}
        onClick={() => {
          if (confirm('Отменить последний шаг игрока? Выпавшее на этой крутке тоже отменится.')) undo.mutate(playerId)
        }}
      >
        Отменить последний шаг
      </Button>
      <ErrorText error={undo.error} />
    </div>
  )
}

/** A judge's inline form to correct the time and review of a finished game. */
export function EditPlaythrough({ slug, pt }: { slug: string; pt: PlaythroughView }) {
  const edit = useEditPlaythrough(slug)
  const [open, setOpen] = useState(false)
  const [time, setTime] = useState<HMS>(() => hoursToHMS(pt.hours))
  const [review, setReview] = useState(pt.review)
  const hours = hmsToHours(time)

  if (!open) {
    return (
      <InlineEdit active={false} onCancel={() => setOpen(false)}>
        <button data-edit-trigger type="button" className="min-h-6 py-1 text-xs text-link hover:underline" onClick={() => setOpen(true)}>
          Исправить
        </button>
      </InlineEdit>
    )
  }
  const submit = (e: FormEvent) => {
    e.preventDefault()
    if (edit.isPending || hours === null) return
    // TODO [MBR-MOCK]: EditPlaythroughRequest всё ещё включает proof; при правке времени и обзора сохраняем старую ссылку.
    edit.mutate({ id: pt.id, hours, proof: pt.proof, review }, { onSuccess: () => setOpen(false) })
  }
  return (
    <InlineEdit active onCancel={() => { if (!edit.isPending) setOpen(false) }}>
      <form onSubmit={submit} className="flex w-full flex-col gap-2">
        <DurationInput disabled={edit.isPending} label="Время" value={time} onChange={setTime} />
        {pt.proof && <a className="touch-target text-xs text-link underline" href={pt.proof} target="_blank" rel="noreferrer">Ссылка из старого итога</a>}
        <Textarea disabled={edit.isPending} aria-label="Обзор" value={review} onChange={(e) => setReview(e.target.value)} />
        <ReviewCounter text={review} />
        <div className="flex gap-2">
          <Button type="submit" variant="secondary" disabled={edit.isPending || hours === null || reviewTooLong(review)}>
            Сохранить
          </Button>
          <Button variant="secondary" disabled={edit.isPending} onClick={() => setOpen(false)}>
            Отмена
          </Button>
        </div>
        <ErrorText error={edit.error} />
      </form>
    </InlineEdit>
  )
}

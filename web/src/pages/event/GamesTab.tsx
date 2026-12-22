import { useState, type FormEvent } from 'react'
import { useGameMutations, useGames, useItems, usePrivateGames } from '@/api/events'
import { useMe } from '@/api/hooks'
import { DefaultJournalTimeZone, type Game, type GameInput, type Member, type SpecialGame } from '@/api/types.gen'
import { Button } from '@/components/Button'
import { InlineEdit } from '@/components/InlineEdit'
import { CatalogArt } from '@/components/CatalogArt'
import { durationCategory } from '@/lib/hours'
import { Badge, Card, ErrorText, Field, Input, Loading, Select, Textarea } from '@/components/ui'
import { useEventContext } from './context'
import { useGameSubmissionAccess } from './poolAccess'

const moscowYear = new Intl.DateTimeFormat('ru', { timeZone: DefaultJournalTimeZone, year: 'numeric' })
const emptyGame = (): GameInput => ({
  title: '', hltbHours: 0, rating: 0, year: Number(moscowYear.format(new Date())), specialKey: '', coverUrl: '',
})
const lengths = [
  { label: 'Все' },
  { label: 'Короткие', interval: '<10ч' },
  { label: 'Средние', interval: '10–20ч' },
  { label: 'Длинные', interval: '>20ч' },
]

export function GamesTab() {
  const { event } = useEventContext()
  const { data: me } = useMe()
  const games = useGames(event.slug)
  const items = useItems(event.slug)
  const { add, update, remove } = useGameMutations(event.slug)
  const [editing, setEditing] = useState<number | null>(null)
  const [query, setQuery] = useState('')
  const [length, setLength] = useState(0)
  const [submittedBy, setSubmittedBy] = useState('')
  const [selectedPool, setSelectedPool] = useState('')
  const { isJudge, judgeOnly, canWrite, canManage, deadline, closed, limit, mine, atLimit } = useGameSubmissionAccess(event, me?.id, games.data)
  const privateGames = usePrivateGames(event.slug, isJudge ? me?.id : undefined)
  const isMember = isJudge || Boolean(event.me?.isParticipant)
  const canEdit = (g: Game) => canManage(g) && (isJudge || !closed)
  const specialGames: SpecialGame[] = items.data?.flatMap((it) => it.specialGames) ?? []
  const pool = isJudge ? selectedPool : ''
  const catalog = pool ? privateGames : games
  const entries = pool ? catalog.data?.filter((g) => g.specialKey === pool) : catalog.data
  const submitters = [...new Map(games.data?.map((g) => [g.addedBy, g.addedByName])).entries()]
    .sort(([, a], [, b]) => a.localeCompare(b, 'ru'))
  const author = submitters.find(([id]) => String(id) === submittedBy)?.[0]
  const search = query.trim().toLocaleLowerCase('ru')
  const shown = entries?.filter((g) => (g.title.toLocaleLowerCase('ru').includes(search) || g.description?.toLocaleLowerCase('ru').includes(search)) &&
    (length === 0 || length === durationCategory(g.hltbHours)) && (pool || author === undefined || g.addedBy === author))

  return (
    <div className="flex flex-col gap-4">
      {isJudge && <nav aria-label="Пулы игр" className="flex flex-wrap gap-2">
        {[{ key: '', title: 'Общий пул' }, ...specialGames].map(({ key, title }) =>
          <button key={key} type="button" className="filter-pill" aria-pressed={pool === key}
            onClick={() => { setSelectedPool(key); setEditing(null) }}>{title}</button>
        )}
      </nav>}
      <div className="flat-panel flex flex-wrap items-center justify-between gap-3">
        <Input type="search" className="text-xs sm:max-w-64" aria-label="Поиск игры" placeholder="Поиск игры..." value={query} onChange={(e) => setQuery(e.target.value)} />
        {!pool && <Select className="text-xs sm:max-w-64" aria-label="Фильтр по участнику" value={author ?? ''} onChange={(e) => setSubmittedBy(e.target.value)}>
          <option value="">Все участники</option>
          {submitters.map(([id, name]) => <option key={id} value={id}>{name}</option>)}
        </Select>}
        <div className="flex flex-wrap gap-1.5">
          {lengths.map(({ label, interval }, index) => <button key={label} className="filter-pill" type="button" aria-pressed={index === length} onClick={() => setLength(index)}>
            {label}{interval && <> <span className="font-mono">({interval})</span></>}
          </button>)}
        </div>
      </div>
      {!pool && event.status === 'active' && deadline && <p className="text-sm text-sub">Приём игр до <span className="font-mono">{deadline.split('-').reverse().join('.')}</span> включительно (МСК).{closed && ' Срок истёк.'}</p>}
      {event.status === 'active' && judgeOnly && !isJudge && <p>Игры в пул вносит судья от имени участников.</p>}
      {canWrite && (isJudge || !closed) && (
        <Card className="order-last">
          <h2 className="mb-3 font-semibold">Добавить игру</h2>
          {limit > 0 && !isJudge && (
            <p className="mb-3 text-sm text-muted">
              Вы добавили {mine} из {limit}.
            </p>
          )}
          {atLimit && <p className="mb-3 text-sm text-muted">Лимит: {mine} из {limit}. Удалите свою игру, чтобы добавить другую.</p>}
          <GameForm
            key={pool}
            participants={judgeOnly && isJudge ? event.members.filter((m) => m.isParticipant) : undefined}
            disabled={catalog.isPending || catalog.isError || atLimit}
            initial={{ ...emptyGame(), specialKey: pool }}
            submitLabel="Добавить"
            pending={add.isPending}
            error={add.error}
            onSubmit={(input, reset) => add.mutate(input, { onSuccess: reset })}
          />
        </Card>
      )}

      {!isMember && !judgeOnly && !closed && event.status === 'active' && <p className="text-muted">Вступите в ивент, чтобы добавлять игры.</p>}
      {catalog.isPending && <Loading />}
      <ErrorText error={catalog.error ?? remove.error} />
      {entries?.length === 0 && <p className="text-muted">В пуле пока нет игр.</p>}

      {!!entries?.length && !shown?.length && <p className="text-muted">Игры не найдены.</p>}
      <ul className="catalog-grid">
        {shown?.map((g) => (
          <li key={g.id} className={editing === g.id ? 'col-span-full' : undefined}>
            <InlineEdit active={editing === g.id && canEdit(g)} onCancel={() => { if (!update.isPending) setEditing(null) }} className={editing === g.id && canEdit(g) ? 'contents' : 'surface h-full overflow-hidden rounded-lg'}>
          {editing === g.id && canEdit(g) ? (
              <Card>
                <GameForm
                  initial={g}
                  submitLabel="Сохранить"
                  pending={update.isPending}
                  error={update.error}
                  onSubmit={(input) => update.mutate({ id: g.id, input }, { onSuccess: () => setEditing(null) })}
                  onCancel={() => setEditing(null)}
                />
              </Card>
          ) : (
            <>
              <div className="border-b border-base"><CatalogArt cover={g.coverUrl} title={g.title} subtitle={`${g.hltbHours} ч HLTB`} /></div>
              <div className="space-y-1.5 p-3.5">
                <header className="flex items-start justify-between gap-2">
                  <h3 className="text-sm font-bold">{g.title}</h3>
                  <span className="shrink-0 font-mono text-xs font-semibold accent-warn">★ {(g.rating / 10).toFixed(1)}</span>
                </header>
                <p className="font-mono text-[11px] text-sub"><span title="Базовые очки">База: +{g.basePoints}</span> · {g.hltbHours} ч HLTB</p>
                <p className="text-xs text-dim"><span className="font-mono">{g.year}</span> · от участника {g.addedByName}</p>
                {g.description && <p className="whitespace-pre-wrap break-words text-xs text-sub">{g.description}</p>}
                {isJudge && g.rating >= 1 && g.rating <= 10 && <Badge tone="amber">Проверьте шкалу рейтинга</Badge>}
              </div>
              {canManage(g) && (
                  <div className="flex items-center gap-3 border-t border-base px-3.5">
                    {canEdit(g) && <button data-edit-trigger type="button" className="min-h-6 py-1 text-sm text-link hover:underline" onClick={() => setEditing(g.id)}>
                      Изменить
                    </button>}
                    <button
                      type="button"
                      className="min-h-6 py-1 text-sm text-danger hover:underline"
                      onClick={() => {
                        if (confirm(`Удалить «${g.title}»?`)) remove.mutate(g.id)
                      }}
                    >
                      Удалить
                    </button>
                  </div>
                )}
            </>
          )}
            </InlineEdit>
          </li>
        ))}
      </ul>
    </div>
  )
}

function GameForm({
  initial,
  participants,
  submitLabel,
  pending,
  error,
  onSubmit,
  onCancel,
  disabled = false,
}: {
  disabled?: boolean
  initial: GameInput
  participants?: Member[]
  submitLabel: string
  pending: boolean
  error: Error | null
  onSubmit: (input: GameInput, reset: () => void) => void
  onCancel?: () => void
}) {
  const [form, setForm] = useState<GameInput>({
    title: initial.title,
    hltbHours: initial.hltbHours,
    rating: initial.rating,
    year: initial.year,
    specialKey: initial.specialKey,
    coverUrl: initial.coverUrl,
    description: initial.description,
  })
  const [originalDescription] = useState(() => initial.description?.trim() || null)
  const set = <K extends keyof GameInput>(key: K, value: GameInput[K]) => setForm((f) => ({ ...f, [key]: value }))
  const num = (v: string) => (v === '' ? 0 : Number(v))

  const submit = (e: FormEvent) => {
    e.preventDefault()
    if (disabled || pending) return
    const description = form.description?.trim() || null
    onSubmit({
      ...form, submittedBy: participants && !form.specialKey ? form.submittedBy : undefined,
      title: form.title.trim(), description: description === originalDescription ? undefined : description,
    }, () => setForm({ ...emptyGame(), specialKey: initial.specialKey }))
  }

  return (
    <form onSubmit={submit}>
      <fieldset disabled={disabled || pending} className="grid grid-cols-2 gap-3 sm:grid-cols-4">
        {participants && !form.specialKey && <Field label="От какого участника" className="col-span-full">
          <Select required value={form.submittedBy ?? ''} onChange={(e) => set('submittedBy', Number(e.target.value) || undefined)}>
            <option value="">Выберите участника</option>
            {participants.map((m) => <option key={m.userId} value={m.userId}>{m.displayName ?? m.name}</option>)}
          </Select>
        </Field>}
        <Field label="Название" className="col-span-2 sm:col-span-4">
          <Input value={form.title} maxLength={200} onChange={(e) => set('title', e.target.value)} />
        </Field>
        <Field label="Описание игры" hint="Необязательно, до 1000 символов" className="col-span-2 sm:col-span-4">
          <Textarea rows={2} maxLength={1000} value={form.description ?? ''} onChange={(e) => set('description', e.target.value)} />
        </Field>
        <Field label="Часы HLTB">
          <Input type="number" min={0} max={999} value={form.hltbHours} onChange={(e) => set('hltbHours', num(e.target.value))} />
        </Field>
        <Field label="Рейтинг (из 100)" hint="Чем ниже, тем больше очков: меньше 45 — +10, от 90 — +1.">
          <Input type="number" min={0} max={100} value={form.rating} onChange={(e) => set('rating', num(e.target.value))} />
        </Field>
        {form.rating >= 1 && form.rating <= 10 && <p className="col-span-full text-sm text-muted">Похоже на оценку из 5 или 10 — переведите в шкалу из 100.</p>}
        <Field label="Год">
          <Input type="number" min={1950} max={2100} value={form.year} onChange={(e) => set('year', num(e.target.value))} />
        </Field>
        <Field label="Обложка (ссылка на картинку)" hint="Необязательно, можно попросить судью" className="col-span-2 sm:col-span-4">
          <Input type="url" value={form.coverUrl} placeholder="https://…" onChange={(e) => set('coverUrl', e.target.value)} />
        </Field>
        <div className="col-span-2 flex flex-col gap-2 sm:col-span-4">
          <ErrorText error={error} />
          <div className="flex gap-2">
            <Button type="submit" disabled={!form.title.trim() || pending || Boolean(participants && !form.specialKey && !form.submittedBy)}>
              {submitLabel}
            </Button>
            {onCancel && (
              <Button variant="secondary" disabled={pending} onClick={onCancel}>
                Отмена
              </Button>
            )}
          </div>
        </div>
      </fieldset>
    </form>
  )
}

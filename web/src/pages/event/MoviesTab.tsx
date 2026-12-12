import { useState, type FormEvent } from 'react'
import { useMovieMutations, useMovies } from '@/api/events'
import { useMe } from '@/api/hooks'
import type { Movie } from '@/api/types.gen'
import { InlineEdit } from '@/components/InlineEdit'
import { CatalogArt } from '@/components/CatalogArt'
import { Button } from '@/components/Button'
import { Card, ErrorText, Input, Loading } from '@/components/ui'
import { showNotice } from '@/lib/notice'
import { useEventContext } from './context'
import { poolAccess } from './poolAccess'

export function MoviesTab() {
  const { event } = useEventContext()
  const { data: me } = useMe()
  const movies = useMovies(event.slug)
  const { add, update, remove } = useMovieMutations(event.slug)
  const [title, setTitle] = useState('')
  const [year, setYear] = useState('')
  const [rating, setRating] = useState('')
  const [poster, setPoster] = useState('')
  const [editing, setEditing] = useState<{ original: Movie; title: string; year: string; rating: string; poster: string } | null>(null)
  const { isJudge, judgeOnly, canWrite, canManage } = poolAccess(event, me?.id)

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    if (!canWrite || !title.trim() || !year || !rating || add.isPending) return
    try {
      const movie = await add.mutateAsync({ title: title.trim(), year: Number(year), rating: Number(rating), posterUrl: poster.trim() || undefined })
      setTitle((previous) => previous === title ? '' : previous)
      setYear((previous) => previous === year ? '' : previous)
      setRating((previous) => previous === rating ? '' : previous)
      setPoster((previous) => previous === poster ? '' : previous)
      showNotice(`Фильм «${movie.title}» добавлен`, 'success')
    } catch { /* The mutation error is rendered below the form. */ }
  }

  return (
    <div className="flex flex-col gap-4">
      {event.status === 'active' && judgeOnly && !isJudge && <p className="text-sm text-sub">Фильмы в пул вносит судья.</p>}
      {canWrite && (
        <Card>
          <h2 className="mb-3 text-xs font-bold uppercase tracking-wider text-sub">Добавить фильм в каталог</h2>
          <form onSubmit={submit} className="grid gap-3 sm:grid-cols-4">
            <Input required className="text-xs" value={title} maxLength={200} placeholder="Название фильма" aria-label="Название фильма" onChange={(e) => setTitle(e.target.value)} />
            <MovieFields required year={year} rating={rating} onYear={setYear} onRating={setRating} />
            <Input type="url" maxLength={500} placeholder="Постер (ссылка HTTPS)" aria-label="Ссылка на постер" value={poster} onChange={(e) => setPoster(e.target.value)} />
            <Button type="submit" disabled={!title.trim() || !year || !rating || add.isPending}>
              Добавить фильм
            </Button>
          </form>
          <p className="mt-2 text-xs text-muted">Название фильма, не ссылка.</p>
          {/^http/i.test(title.trim()) && <p className="text-sm text-muted">Вставьте название фильма вместо ссылки.</p>}
          <div className="mt-2">
            <ErrorText error={add.error} />
          </div>
        </Card>
      )}

      {movies.isPending && <Loading />}
      <ErrorText error={movies.error ?? update.error ?? remove.error} />
      {movies.data?.length === 0 && <p className="text-muted">Фильмов пока нет.</p>}

      <ul className="catalog-grid">
        {movies.data?.slice().sort((a, b) => b.id - a.id).map((m) => (
          <li key={m.id}>
            <InlineEdit active={editing?.original.id === m.id && canManage(m)} onCancel={() => { if (!update.isPending) setEditing(null) }} className="surface h-full overflow-hidden rounded-lg">
              {editing?.original.id === m.id && canManage(m) ? (
                <form
                  className="flex w-full flex-wrap gap-2 p-3"
                  onSubmit={(e) => {
                    e.preventDefault()
                    const year = editing.year === '' ? null : Number(editing.year)
                    const rating = editing.rating === '' ? null : Number(editing.rating)
                    update.mutate({ id: m.id, input: {
                      title: editing.title.trim(),
                      year: year === (editing.original.year ?? null) ? undefined : year,
                       rating: rating === (editing.original.rating ?? null) ? undefined : rating,
                       posterUrl: editing.poster.trim() === (editing.original.posterUrl ?? '') ? undefined : editing.poster.trim(),
                    } }, { onSuccess: () => setEditing(null) })
                  }}
                >
                  <Input disabled={update.isPending} value={editing.title} maxLength={200} aria-label="Название фильма" onChange={(e) => setEditing({ ...editing, title: e.target.value })} />
                  <MovieFields year={editing.year} rating={editing.rating} onYear={(year) => setEditing({ ...editing, year })} onRating={(rating) => setEditing({ ...editing, rating })} />
                  <Input type="url" maxLength={500} placeholder="Постер (ссылка HTTPS)" aria-label="Ссылка на постер" value={editing.poster} disabled={update.isPending} onChange={(e) => setEditing({ ...editing, poster: e.target.value })} />
                  <Button type="submit" disabled={!editing.title.trim() || update.isPending}>
                    Сохранить
                  </Button>
                  <Button variant="secondary" disabled={update.isPending} onClick={() => setEditing(null)}>
                    Отмена
                  </Button>
                </form>
              ) : (
                <>
                  <div className="border-b border-base"><CatalogArt cover={m.posterUrl} title={m.title} subtitle={m.year?.toString() ?? 'Фильм'} movie /></div>
                  <div className="flex items-center justify-between gap-2 p-3.5">
                    <div className="min-w-0">
                      <p className="text-sm font-bold">{safeMovieURL(m.title) ? <a href={m.title.trim()} target="_blank" rel="noreferrer" className="text-link underline">{m.title}</a> : m.title}</p>
                      <p className="font-mono text-xs text-dim">{m.year ?? '—'}</p>
                    </div>
                    <span className="surface-2 shrink-0 rounded px-2 py-1 font-mono text-xs font-bold accent-warn">★ {m.rating?.toFixed(1) ?? '—'}</span>
                  </div>
              {canManage(m) && (
                    <div className="flex gap-3 border-t border-base px-3.5">
                      <button data-edit-trigger type="button" className="min-h-6 py-1 text-sm text-link hover:underline" onClick={() => setEditing({ original: m, title: m.title, year: m.year?.toString() ?? '', rating: m.rating?.toString() ?? '', poster: m.posterUrl ?? '' })}>
                        Изменить
                      </button>
                      <button
                        type="button"
                        className="min-h-6 py-1 text-sm text-danger hover:underline"
                        onClick={() => {
                          if (confirm(`Удалить «${m.title}»?`)) remove.mutate(m.id)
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

function MovieFields({ required, year, rating, onYear, onRating }: { required?: boolean; year: string; rating: string; onYear: (value: string) => void; onRating: (value: string) => void }) {
  return <>
    <Input type="number" min={1888} max={2100} required={required} placeholder="Год (напр. 2024)" aria-label="Год фильма" value={year} onChange={(e) => onYear(e.target.value)} className="text-xs" />
    <Input type="number" min={1} max={10} step={0.1} required={required} placeholder="Оценка (1–10)" aria-label="Оценка фильма" value={rating} onChange={(e) => onRating(e.target.value)} className="text-xs" />
  </>
}

function safeMovieURL(title: string) {
  try { return ['http:', 'https:'].includes(new URL(title.trim()).protocol) } catch { return false }
}

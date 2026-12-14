import { useState } from 'react'
import { useWatchMovie } from '@/api/play'
import { MaxReview, type Movie, type MovieReview } from '@/api/types.gen'
import { Button } from '@/components/Button'
import { CatalogArt } from '@/components/CatalogArt'
import { ReviewCounter, ReviewText } from '@/components/Review'
import { ErrorText, Field, Textarea } from '@/components/ui'
import { reviewTooLong } from '@/lib/review'
import { ratingLabels } from '@/lib/rating'

export function RatingChoice({ label, rating, onChange }: { label: string; rating?: number; onChange: (rating: number) => void }) {
  return <fieldset className="min-w-0 space-y-2">
    <legend className="sr-only">{label}</legend>
    <div className="flex flex-wrap items-center justify-between gap-2">
      <span className="text-xs font-semibold uppercase tracking-wider text-sub"><span className="accent-warn">★</span> {label}</span>
      <span className="accent-tag rounded px-2 py-0.5 font-mono text-xs font-semibold" aria-live="polite">
        {rating === undefined ? 'Без оценки' : `${rating} / 10 — ${ratingLabels[rating - 1]}`}
      </span>
    </div>
    <div className="grid grid-cols-5 gap-1.5 sm:grid-cols-10">
      {ratingLabels.map((description, index) => <button key={description} type="button" className="rating-btn surface-2 rounded-md py-2 font-mono text-xs text-sub hover:border-[var(--border-strong)]"
        onClick={() => onChange(index + 1)} aria-pressed={rating === index + 1} aria-label={`${index + 1} — ${description}`}>{index + 1}</button>)}
    </div>
  </fieldset>
}

export function MovieStep({ slug, stepId, movie, canAct }: { slug: string; stepId: number; movie: Movie; canAct: boolean }) {
  return <section className="surface grid items-start gap-5 rounded-lg p-5 sm:grid-cols-[12rem_minmax(0,1fr)]" aria-label="Просмотр фильма">
    <div className="overflow-hidden rounded-md border border-base"><CatalogArt cover={movie.posterUrl} title={movie.title} movie /></div>
    <div className="min-w-0 space-y-4">
      <header className="space-y-2">
        <h2 className="text-xl font-bold">{movie.title}</h2>
        <div className="flex flex-wrap gap-2 font-mono text-xs">
          <span className="surface-2 rounded px-2 py-1">Год: {movie.year ?? '—'}</span>
          <span className="surface-2 rounded px-2 py-1 accent-warn">Рейтинг: {movie.rating?.toFixed(1) ?? '—'}</span>
        </div>
      </header>
      {canAct ? <MovieReportForm slug={slug} stepId={stepId} /> : <p className="text-sm text-muted">Игрок смотрит фильм.</p>}
    </div>
  </section>
}

function MovieReportForm({ slug, stepId, initial }: { slug: string; stepId: number; initial?: MovieReview }) {
  const watch = useWatchMovie(slug)
  const [rating, setRating] = useState(initial?.rating)
  const [review, setReview] = useState(initial?.review ?? '')
  const tooLong = reviewTooLong(review)
  return <form className="space-y-3" onSubmit={(e) => {
    e.preventDefault()
    if (rating !== undefined && review.trim() && !tooLong && !watch.isPending) {
      watch.mutate({ stepId, rating, review })
    }
  }}>
    <RatingChoice label="Оценка фильма" rating={rating} onChange={setRating} />
    <Field label="Отзыв о фильме" required after={<ReviewCounter text={review} />}>
      <Textarea rows={4} value={review} required onChange={(e) => setReview(e.target.value)} />
    </Field>
    {tooLong && <p className="text-xs text-danger">Сократите отзыв до {MaxReview.toLocaleString('ru-RU')} символов.</p>}
    <ErrorText error={watch.error} />
    <Button type="submit" disabled={watch.isPending || rating === undefined || !review.trim() || tooLong}>Просмотрено</Button>
  </form>
}

export function MovieReviewBlock({ report, editSlug }: { report: MovieReview; editSlug?: string }) {
  return <div className="surface-2 mt-2 space-y-2 rounded-md p-3">
    <p className="text-sm font-semibold">Фильм: {report.movie.title} · ★ {report.rating}/10</p>
    {report.rejected && <p className="text-sm text-danger">Отзыв отклонён{report.rejectReason ? `: ${report.rejectReason}` : ''}.</p>}
    {report.rejected && editSlug
      ? <MovieReportForm slug={editSlug} stepId={report.stepId} initial={report} />
      : <ReviewText className="text-sm text-sub" text={report.review} />}
  </div>
}

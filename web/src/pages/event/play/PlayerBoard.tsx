import { useIsMutating, useQueryClient } from '@tanstack/react-query'
import { Fragment, useEffect, useId, useLayoutEffect, useRef, useState, type FormEvent, type ReactNode } from 'react'
import { Link } from 'react-router'
import { useGames, useItems } from '@/api/events'
import { useMe } from '@/api/hooks'
import { playKeys, useAcknowledgeSpin, useQueue, useChoose, useFinish, usePlayTime, useSpin, useUpdatePlayTime } from '@/api/play'
import { MaxReview, type EventDetail, type Game, type ItemReceipt, type ItemView, type OutcomePreview, type PlayerView, type PlaythroughView, type PlayTime as SavedPlayTime, type ReportEffect, type StepView, type TurnView } from '@/api/types.gen'
import { Button } from '@/components/Button'
import { DurationInput } from '@/components/DurationInput'
import { CatalogArt } from '@/components/CatalogArt'
import { ItemIcon } from '@/components/ItemIcon'
import { ReviewCounter, ReviewText } from '@/components/Review'
import { RuleText } from '@/components/RuleText'
import { Avatar, Badge, Card, ErrorText, Field, Textarea } from '@/components/ui'
import { cn } from '@/lib/cn'
import { useDisplayPref } from '@/lib/displayPrefs'
import { dropFinishDraft, finishKey, useFinishDraft, type Outcome } from '@/lib/finishDraft'
import { durationCategory, formatHours, hmsToHours, hoursToHMS, type HMS } from '@/lib/hours'
import { kindLabels } from '@/lib/items'
import { plural } from '@/lib/plural'
import { blankValue, waitingFirst } from '@/lib/itemState'
import { timerKey, useLocalTimer } from '@/lib/localTimer'
import { reviewTooLong } from '@/lib/review'
import { showNotice } from '@/lib/notice'
import { useGameSubmissionAccess } from '../poolAccess'
import { ItemCard } from './ItemCard'
import { EditPlaythrough, UndoStep } from './JudgeTools'
import { JudgeDecision } from './JudgeDecision'
import { PlayTime } from './PlayTime'
import { EditReview } from './EditReview'
import { MovieReviewBlock, MovieStep, RatingChoice } from './MovieStep'
import { TurnWheel, type RealRoll } from './TurnWheel'

const stepNames: Record<string, string> = {
  spin_items: 'Колесо предметов',
  spin_drop: 'Колесо дебаффов',
  choose_player: 'Выбор участника',
  spin_game: 'Колесо игр',
  choose_item: 'Выбор предмета',
  choose_game: 'Выбор игры',
  spin_movie: 'Киноколесо',
  choose_deal: 'Решение по сделке',
  watch_movie: 'Просмотр фильма',
  play: 'Игра',
}

const reasonNames: Record<string, string> = {
  start: 'начало ивента',
  completed: 'после пройденной игры',
  dropped: 'после дропа',
  tech: 'после тех. дропа',
}

/** One player's game: the turn, items, pocket, history and points. */
export function PlayerBoard({ event, view: live }: { event: EventDetail; view: PlayerView }) {
  const qc = useQueryClient()
  const spin = useSpin(event.slug)
  // While the wheel turns we show the spin's snapshot, not the live data,
  // so a refetch in the middle does not cut the animation. The board stays
  // as it was before the spin, so the result shows only once the wheel stops.
  const [spinning, setSpinning] = useState<(RealRoll & { done: boolean }) | null>(null)
  const [beforeSpin, setBeforeSpin] = useState<PlayerView>()
  const roll = spinning && !spinning.done ? spinning : null
  const view = roll?.before ?? beforeSpin ?? live
  const rolling = spin.isPending || Boolean(roll)
  const { data: me } = useMe()
  const turn = view.turn
  const isJudge = event.me?.isJudge ?? false
  const active = event.status === 'active'
  const own = me?.id === view.player.id
  const ownParticipant = own && Boolean(event.me?.isParticipant)
  // Judges may fill any field; the owner fills player fields; others only look.
  const queue = useQueue(event.slug, isJudge && active)
  const decision = isJudge && active && turn?.waiting
    ? queue.data?.find((e) => e.kind === 'playthrough' && e.id === turn.playthrough?.id) : undefined
  const editAs = !active || rolling ? null : isJudge ? 'judge' : ownParticipant && !turn?.receipt ? 'player' : null
  const canUse = active && ownParticipant && Boolean(turn) && !turn?.receipt && !rolling
  const { data: games } = useGames(event.slug)
  const items = useItems(event.slug).data ?? []
  const doSpin = (stepId: number) => {
    setSpinning(null)
    setBeforeSpin(live)
    spin.mutate(stepId, {
      onSuccess: (result) => setSpinning({ result, done: false, before: live }),
      onSettled: () => setBeforeSpin(undefined),
    })
  }
  const finishSpin = () => {
    if (!roll) return
    setSpinning({ ...roll, done: true })
    qc.setQueryData<PlayerView>(playKeys.player(event.slug, view.player.id), (current) =>
      !current || sameTurnStep(current.turn, roll.before.turn) ? roll.result.view : current)
    void qc.invalidateQueries({ queryKey: ['events', event.slug] })
  }

  const reviewSlug = ownParticipant && active ? event.slug : null
  const onGame = waitingFirst(turn?.items ?? [], { own: active && ownParticipant, canAct: canUse })

  // Once the judge confirms a game, the outcome form kept for it in this browser is done with.
  useEffect(() => {
    if (!own) return
    for (const pt of live.history) if (pt.confirmed) dropFinishDraft(finishKey(event.slug, pt.id))
  }, [own, live.history, event.slug])
  const actionArea = useRef<HTMLDivElement>(null)
  const finishSubmitted = useRef(false)
  useLayoutEffect(() => {
    if (!turn?.waiting || !finishSubmitted.current) return
    finishSubmitted.current = false
    if (document.activeElement === document.body) actionArea.current?.querySelector<HTMLElement>('[data-turn-waiting]')?.focus()
  }, [turn?.waiting])
  const groups = turn ? stepGroups(turn) : []
  const sharedHint = canUse ? sharedPocketHint(view.pocket) : null
  const currentGame = turn?.playthrough
  // Older frozen boards may only have a rating in the public catalogue.
  const catalogRating = currentGame?.catalogRating ?? games?.find((game) => game.id === currentGame?.gameId)?.rating
  const watching = turn?.current?.kind === 'watch_movie'
  const hasMoviePhase = turn?.steps.some((step) => step.kind === 'watch_movie')
  const playing = Boolean(currentGame && !turn?.receipt && (!turn?.current || turn.current.kind === 'play'))
  const activePlay = active && turn?.current?.kind === 'play' && currentGame && !turn.waiting && view.canAct
  const result = !turn?.receipt && spinning?.done && sameTurnStep(turn, spinning.result.view.turn) ? spinning.result.label : null
  const resultRef = useRef<HTMLParagraphElement>(null)
  useLayoutEffect(() => {
    if (result && (document.activeElement === document.body || document.activeElement?.hasAttribute('data-spin-trigger'))) {
      resultRef.current?.focus()
    }
  }, [result])
  const effects = (
    <section className="order-2 space-y-3 border-t border-base bg-[var(--bg-surface-2)] p-5">
      <header className="flex items-center justify-between gap-2">
        <h3 className="text-xs font-semibold uppercase tracking-wider text-sub">{currentGame ? 'Действующие на игру эффекты' : 'Выпало в этом ходу'}</h3>
        <span className="font-mono text-xs text-dim">{onGame.length} предм.</span>
      </header>
      {onGame.length === 0 && <p className="text-xs text-sub">Нет действующих эффектов.</p>}
      <div className="catalog-grid empty:hidden">{byKind(onGame).map(({ kind, items: group }, _, groups) => (
        <Fragment key={kind}>
          {groups.length > 1 && <h4 className="sr-only">{kindLabels[kind] ?? kind}</h4>}
          {group.map(({ item, waits }) => (
            <ItemCard key={item.id} slug={event.slug} item={item} definition={items.find(({ id }) => id === item.defId)}
              members={event.members} editAs={editAs} canUse={canUse} compact waits={waits} movieEditSlug={reviewSlug ?? undefined} />
          ))}
        </Fragment>
      ))}</div>
    </section>
  )

  return (
    <div ref={actionArea} onSubmitCapture={(e) => {
      if (e.target instanceof HTMLFormElement && e.target.hasAttribute('data-finish-form')) finishSubmitted.current = true
    }} className="flex flex-col gap-5 sm:gap-6">
      {!own && <div className="flex items-baseline justify-between gap-3">
        <h2 className="flex items-center gap-2 text-xl font-semibold"><Avatar name={view.player.name} url={view.player.avatarUrl} />{view.player.name}</h2>
        <span className="font-mono text-2xl font-bold" title="Очки">
          {view.points} {plural(view.points, 'очко', 'очка', 'очков')}
        </span>
      </div>}
      <div className="surface flex flex-col justify-between gap-2 rounded-lg p-1.5 sm:flex-row sm:items-center sm:p-2">
        <ol aria-label="Фазы хода" className="flex min-w-0 flex-wrap gap-1.5 text-xs">
          <li aria-current={turn && !playing && !watching ? 'step' : undefined} className={cn('rounded-md border border-transparent px-3 py-2 text-sub', turn && !playing && !watching && 'accent-tag border-current')}>1. Крутка колеса</li>
          {hasMoviePhase && <li aria-current={watching ? 'step' : undefined} className={cn('rounded-md border border-transparent px-3 py-2 text-sub', watching && 'accent-tag border-current')}>2. Просмотр фильма</li>}
          <li aria-current={playing ? 'step' : undefined} className={cn('flex min-w-0 items-center gap-2 rounded-md border border-transparent px-3 py-2 text-sub', playing && 'accent-tag border-current')}>
            <span className="shrink-0">{hasMoviePhase ? 3 : 2}. Прохождение</span>
            {currentGame && <span className="surface-2 hidden min-w-0 truncate rounded px-1.5 py-0.5 font-mono text-[11px] text-sub sm:inline" aria-hidden>{currentGame.game}</span>}
          </li>
        </ol>
        {turn && <span className="hidden px-2 font-mono text-xs text-dim md:block">Ход игрока: #{turn.number} · {reasonNames[turn.reason]}</span>}
      </div>
      {result && <p ref={resultRef} tabIndex={-1} role="status" className="surface-2 rounded-md px-4 py-3 text-sm font-semibold">Выпало: {result}</p>}
      {!turn && <Card className="text-sm text-sub">Текущего хода нет.</Card>}
      {watching && turn?.current?.movie ? <MovieStep key={turn.current.id} slug={event.slug} stepId={turn.current.id}
        movie={turn.current.movie} canAct={active && view.canAct} /> : !playing ? <>
        {turn && <StepList turn={turn} groups={groups} />}
        {!rolling && turn?.waiting && <TurnWaiting>
          {active && turn.current?.kind === 'spin_game' && !turn.wheel && !turn.privateGamePool
            ? <EmptyGameWheel event={event} games={games} viewerId={me?.id} ownParticipant={ownParticipant} />
            : turn.waiting}
        </TurnWaiting>}
        {!rolling && turn?.receipt && <Receipt key={turn.receipt.spinId} receipt={turn.receipt} event={event} canAct={active && ownParticipant} />}
        {!rolling && turn?.current?.kind.startsWith('choose_') && <ChoiceStep slug={event.slug} step={turn.current} game={currentGame?.game} canAct={active && view.canAct} />}
        {(roll || (turn?.wheel && !turn.receipt)) && <TurnWheel slug={event.slug} settings={event.settings} view={view} active={active} games={games ?? []}
          roll={roll} pending={spin.isPending} error={spin.error} onSpin={doSpin} onStop={finishSpin} />}
        {!!onGame.length && effects}
      </> : <>
        {currentGame?.rejected && <p role="status" className="text-sm text-danger">Судья отклонил итог{currentGame.rejectReason ? `: ${currentGame.rejectReason}` : ''}.{activePlay && ' Исправьте и отправьте снова.'}</p>}
        {activePlay && turn?.current ? <PlayStep event={event} view={view} playthrough={currentGame} rating={catalogRating} stepId={turn.current.id} effects={effects} /> : <>
          {currentGame && <PlayingPanel playthrough={currentGame} rating={catalogRating} timer={<OtherPlayTime slug={event.slug} playerId={view.player.id} active={active} />} effects={effects} />}
          {turn?.waiting && <TurnWaiting>{turn.waiting}</TurnWaiting>}
          {decision && <Card className="p-0"><JudgeDecision entry={decision} /></Card>}
        </>}
      </>}
      {turn && isJudge && active && <UndoStep slug={event.slug} playerId={view.player.id} turn={turn} disabled={rolling} />}
      {!watching && <section className="flat-panel order-4 flex flex-col gap-2">
        <header className="flex items-center justify-between gap-2 border-b border-base pb-3">
          <div>
            <h3 className="text-sm font-bold uppercase tracking-wider">Карман (Инвентарь игрока)</h3>
            <p className="text-xs text-dim">Бонусы для игр и круток</p>
          </div>
          <span className="shrink-0 font-mono text-xs text-sub">{view.pocket.length} предм.</span>
        </header>
        {sharedHint && <p className="text-xs text-muted">Применить бонусы из кармана {sharedHint}</p>}
        {!view.pocket.length && <p className="text-sm text-muted">Карман пуст.</p>}
        <div className="catalog-grid items-start">{groupPocket(view.pocket).map(({ item, count }) => (
          <ItemCard key={item.id} slug={event.slug} item={item} definition={items.find(({ id }) => id === item.defId)} members={event.members} editAs={null}
            canUse={canUse} compact inventory count={count} hideHint={sharedHint !== null} />
        ))}</div>
      </section>}
      <History className="order-5" view={view} icons={event.settings.icons} judgeSlug={isJudge && active ? event.slug : null} reviewSlug={reviewSlug} />
    </div>
  )
}

function sameTurnStep(first: TurnView | null, second: TurnView | null) {
  return first?.id === second?.id && first?.current?.id === second?.current?.id &&
    first?.current?.kind === second?.current?.kind && first?.playthrough?.id === second?.playthrough?.id &&
    first?.playthrough?.outcome === second?.playthrough?.outcome && first?.waiting === second?.waiting &&
    first?.receipt?.spinId === second?.receipt?.spinId &&
    first?.steps.length === second?.steps.length &&
    (first?.steps.every((step, index) => {
      const other = second?.steps[index]
      return other?.id === step.id && other.done === step.done && other.result === step.result
    }) ?? true)
}

function Receipt({ event, receipt, canAct }: { event: EventDetail; receipt: ItemReceipt; canAct: boolean }) {
  const acknowledge = useAcknowledgeSpin(event.slug)
  const title = useId()
  const heading = useRef<HTMLHeadingElement>(null)
  useLayoutEffect(() => {
    if (canAct) heading.current?.focus()
  }, [canAct])
  return <section className="surface space-y-3 rounded-lg p-5" aria-labelledby={title}>
    <h3 id={title} ref={heading} tabIndex={-1} className="text-sm font-bold uppercase tracking-wider">Подтверждение получения</h3>
    <div className="flex items-center gap-3">
      <ItemIcon defId={receipt.item.defId} kind={receipt.item.kind} icons={event.settings.icons} size="lg" />
      <p className="font-semibold">{receipt.item.label}</p>
    </div>
    <RuleText text={receipt.concept} />
    {canAct ? <Button disabled={acknowledge.isPending} onClick={() => acknowledge.mutate(receipt.spinId)}>Получено</Button>
      : <p className="text-sm text-muted">Ожидает подтверждения игрока.</p>}
    <ErrorText error={acknowledge.error} />
  </section>
}

/** The items on the game by kind, in the order effects, drop debuffs, bonuses; each keeps its order (waiting first). */
function byKind<T extends { item: ItemView }>(items: T[]) {
  const order = ['effect', 'drop', 'bonus']
  const kinds = [...new Set(items.map((m) => m.item.kind))].sort((a, b) => (order.indexOf(a) + 1 || 9) - (order.indexOf(b) + 1 || 9))
  return kinds.map((kind) => ({ kind, items: items.filter((m) => m.item.kind === kind) }))
}

/**
 * The pocket with identical bonuses shown once, «Парашют ×3»: the same item,
 * nothing filled in or noted, the same use state. They are interchangeable,
 * so the card's button uses the first one. Anything else keeps its own card.
 */
function groupPocket(pocket: ItemView[]): { item: ItemView; count: number }[] {
  const groups = new Map<string, { item: ItemView; count: number }>()
  for (const it of pocket) {
    const plain = !it.note && !it.status && it.fields.every((f) => blankValue(f.value))
    const key = plain ? JSON.stringify([it.defId, it.blocked, it.useLabel, it.canUse, it.useHint]) : `item ${it.id}`
    const group = groups.get(key)
    if (group) group.count++
    else groups.set(key, { item: it, count: 1 })
  }
  return [...groups.values()]
}

/**
 * Why nothing in the pocket can be used now, when every usable bonus there is
 * blocked for the same reason (a drop debuff that forbids bonuses): said once
 * above the pocket instead of under each card.
 */
function sharedPocketHint(pocket: ItemView[]): string | null {
  const usable = pocket.filter((it) => it.useLabel)
  const hint = usable[0]?.useHint
  if (usable.length < 2 || !hint || usable.some((it) => it.canUse || it.useHint !== hint)) return null
  return hint
}

function PlayingPanel({ playthrough, rating, timer, effects }: {
  playthrough: Pick<PlaythroughView, 'game' | 'coverUrl' | 'basePoints' | 'hltbHours'>
  rating?: number; timer: ReactNode; effects: ReactNode
}) {
  return (
    <section className="surface overflow-hidden rounded-lg">
      <div className="order-1 grid items-center gap-6 p-5 lg:grid-cols-12">
        <div className="flex flex-col items-start gap-4 sm:flex-row sm:items-center lg:col-span-7">
          <div className="w-full shrink-0 overflow-hidden rounded-md border border-base sm:w-48"><CatalogArt cover={playthrough.coverUrl} title={playthrough.game} /></div>
          <div className="min-w-0 space-y-2">
            <p className="accent-tag inline-block rounded border border-current px-2 py-0.5 font-mono text-[11px] uppercase tracking-wider">Текущая игра</p>
            <h2 className="text-xl leading-tight font-bold">{playthrough.game}</h2>
            <div className="flex flex-wrap gap-2 font-mono text-xs">
              <span className="surface-2 rounded px-2 py-0.5">База: {playthrough.basePoints} {plural(playthrough.basePoints, 'очко', 'очка', 'очков')}</span>
              <span className="surface-2 rounded px-2 py-0.5 text-sub">{playthrough.hltbHours} ч HLTB</span>
              <span className="surface-2 rounded px-2 py-0.5 accent-warn">★ {rating === undefined ? '—' : (rating / 10).toFixed(1)}</span>
            </div>
          </div>
        </div>
        <div className="min-w-0 lg:col-span-5">{timer}</div>
      </div>
      {effects}
    </section>
  )
}

/** Where the chips' names are shorter than stepNames (the full ones, over the wheel); the rest are the same. */
const chipShort: Record<string, string> = {
  spin_items: 'Предметы',
  spin_drop: 'Дебаффы',
  play: 'Прохождение',
}

/**
 * Consecutive steps of one kind (and from one item) make one group: three
 * item spins are one chip. Each group knows how far it got, apart from where
 * the current step is: a group can be started with no current step in it (the
 * turn waits for the judge).
 */
type StepGroup = { steps: StepView[]; done: number; current: number }

function stepGroups(turn: TurnView): StepGroup[] {
  const groups: StepView[][] = []
  for (const st of turn.steps) {
    const last = groups.at(-1)
    if (last && last[0]!.kind === st.kind && last[0]!.addedBy === st.addedBy) last.push(st)
    else groups.push([st])
  }
  return groups.map((steps) => ({ steps, done: steps.filter((st) => st.done).length, current: steps.findIndex((st) => st.id === turn.current?.id) }))
}

/** «2 из 3» for a group of several steps: the current one's place, or how many are done. */
function groupCount(g: StepGroup): string {
  const n = g.steps.length
  if (n < 2) return ''
  if (g.current >= 0) return ` · ${g.current + 1} из ${n}`
  return g.done > 0 ? ` · ${g.done} из ${n}` : ` ×${n}`
}

function StepList({ turn, groups }: { turn: TurnView; groups: StepGroup[] }) {
  const results = turn.steps.filter((st) => st.done && st.result).map((st) => st.result)
  const current = groups.find((group) => group.current >= 0)
  return (
    <div className="flex flex-col gap-2">
      {current && current.steps.length > 1 && turn.current?.kind.startsWith('spin_') &&
        <p className="text-xs text-sub">Крутка {current.current + 1} из {current.steps.length} · {stepNames[turn.current.kind]?.toLowerCase()}</p>}
      <ol aria-label="Шаги хода" className="flex flex-wrap gap-2 text-xs">
        {groups.map((g) => {
          const first = g.steps[0]!
          const state = g.current >= 0 ? 'current' : g.done > 0 ? 'started' : 'ahead'
          return (
            <li
              key={first.id}
              className={cn(
                'rounded-md border px-2 py-1',
                state === 'started' && 'surface-2 text-sub',
                state === 'current' && 'accent-tag border-[var(--accent-primary)] font-medium',
                state === 'ahead' && 'border-dashed border-base text-sub',
              )}
            >
              {chipShort[first.kind] ?? stepNames[first.kind] ?? first.kind}
                <span className="font-mono">{groupCount(g)}</span>
              {/* Who added the step, readable on a phone too (a tooltip is not). */}
              {first.addedBy && <span className="font-normal"> · от «{first.addedBy}»</span>}
            </li>
          )
        })}
      </ol>
      {results.length > 0 && <p className="text-sm text-muted">Уже выпало: {results.join(' · ')}</p>}
    </div>
  )
}

function TurnWaiting({ children }: { children: ReactNode }) {
  return <p data-turn-waiting tabIndex={-1} role="status" className="surface-2 rounded-lg px-3 py-2 text-center text-sm">
    {children}
  </p>
}

function EmptyGameWheel({ event, games, viewerId, ownParticipant }: {
  event: EventDetail; games: Game[] | undefined; viewerId: number | undefined; ownParticipant: boolean
}) {
  const { isJudge, judgeOnly, closed, atLimit, canWrite } = useGameSubmissionAccess(event, viewerId, games)
  let hint: string | undefined
  if (ownParticipant) {
    if (isJudge && judgeOnly) hint = 'Вы можете внести игру от имени участника.'
    else if (isJudge) hint = 'Вы можете добавить подходящую игру в пул.'
    else if (judgeOnly) hint = 'Игры в пул вносит судья от имени участников.'
    else if (closed) hint = 'Срок приёма игр истёк. Пополнить пул может судья.'
    else if (atLimit) hint = 'Вы достигли лимита добавленных игр.'
    else if (canWrite && games) hint = 'Вы можете добавить подходящую игру в пул.'
  }
  return <>
    В колесе пока нет подходящих игр. {hint && `${hint} `}
    <Link to={`/e/${encodeURIComponent(event.slug)}/games`} className="text-link underline">Открыть пул игр</Link>
  </>
}

const nothingSaved: SavedPlayTime = { playthrough: 0, totalMs: 0, canEdit: false }

function OtherPlayTime({ slug, playerId, active }: { slug: string; playerId: number; active: boolean }) {
  const saved = usePlayTime(slug, playerId).data ?? nothingSaved
  return <PlayTime slug={slug} playerId={playerId} saved={active ? saved : { ...saved, canEdit: false }} timer={null} />
}

function PlayStep({ event, view, playthrough, rating, stepId, effects }: {
  event: EventDetail; view: PlayerView; playthrough: PlaythroughView; rating?: number; stepId: number; effects: ReactNode
}) {
  const saved = usePlayTime(event.slug, view.player.id).data ?? nothingSaved
  return <OwnPlay key={`${event.slug}:${playthrough.id}`} slug={event.slug} playerId={view.player.id} playthrough={playthrough} rating={rating} stepId={stepId} saved={saved} effects={effects} />
}

/** The player's own game: the timer, the sessions and the outcome form. */
function OwnPlay({
  slug,
  playerId,
  playthrough,
  rating,
  stepId,
  saved,
  effects,
}: {
  slug: string
  playerId: number
  playthrough: PlaythroughView
  rating?: number
  stepId: number
  saved: SavedPlayTime
  effects: ReactNode
}) {
  const timer = useLocalTimer(timerKey(slug, playthrough.id))
  const update = useUpdatePlayTime(slug, playerId)
  const finish = useFinish(slug)
  const saving = useIsMutating({ mutationKey: playKeys.playTime(slug, playerId), exact: true }) > 0
  const [reporting, setReporting] = useState(false)
  const key = finishKey(slug, playthrough.id)
  const draft = useFinishDraft(key, playthrough.rejected ? playthrough.review : undefined)
  // Time still on the timer is saved before the outcome goes to the judge.
  const saveTimer = async () => {
    const ms = timer.pause()
    if (ms >= 1000) await update.mutateAsync({ addMs: ms })
    timer.clearSaved(ms)
  }
  return (
    <>
      <PlayingPanel playthrough={playthrough} rating={rating} effects={effects} timer={
        <PlayTime slug={slug} playerId={playerId} saved={saved} timer={timer} sharedUpdate={update} reporting={reporting}
          onTime={(ms) => draft[1]({ time: hoursToHMS(ms / 3600000) })}
          onPause={(ms) => { if (!Object.values(draft[0].time).some(Boolean)) draft[1]({ time: hoursToHMS(ms / 3600000) }) }} />
      } />
      <FinishForm draft={draft} totalMs={saved.totalMs + timer.ms} preview={playthrough.preview} error={finish.error ?? update.error} busy={saving || reporting}
        onSubmit={async ({ outcome, hours, review, rating }) => {
          setReporting(true)
          try {
            await saveTimer()
            await finish.mutateAsync({ stepId, playthroughId: playthrough.id, outcome, hours, review, rating })
            showNotice(`Отчёт по «${playthrough.game}» отправлен судье`, 'success')
          } finally { setReporting(false) }
        }} />
    </>
  )
}

function ChoiceStep({ slug, step, game, canAct }: { slug: string; step: StepView; game?: string; canAct: boolean }) {
  const choose = useChoose(slug)
  return (
    <div className="flex flex-col gap-2">
      <p className="font-medium">
        {stepNames[step.kind]}
        {step.addedBy && <span className="font-normal text-muted"> · {step.addedBy}</span>}
      </p>
      {step.kind === 'choose_deal' && game && <p className="text-sm text-sub">Выпавшая игра: <strong>{game}</strong></p>}
      {!step.options.length && <p className="text-sm text-sub">Пока нет доступных вариантов.</p>}
      <div className="flex flex-wrap gap-2">
        {step.options.map((o) => (
          <Button key={o.id} variant="secondary" disabled={!canAct || choose.isPending} onClick={() => choose.mutate({ stepId: step.id, choice: o.id })}>
            {o.label}
          </Button>
        ))}
      </div>
      <ErrorText error={choose.error} />
    </div>
  )
}

/** The outcomes with what each leads to, in the words of docs/rules («Подсчёт очков»). */
const outcomeChoices: { value: Outcome; label: string; leads: string }[] = [
  { value: 'completed', label: 'Прошёл', leads: 'База, скорость, возможный рекорд и очки предметов. После подтверждения — общее колесо предметов.' },
  { value: 'dropped', label: 'Дропнул', leads: 'Обычно минус половина базы; предметы могут изменить итог. После подтверждения — от 1 до 3 круток дебаффов по времени игры.' },
  { value: 'tech', label: 'Тех. дроп', leads: 'Игра не запускается или сломана. Без очков и штрафа; после подтверждения — колесо игр, предметы переносятся.' },
]

/** Points with their sign, a real minus included: «+43», «−15», «0». */
const signed = (n: number) => (n > 0 ? `+${n}` : n < 0 ? `−${-n}` : '0')

/**
 * What each outcome brings, from the server's preview (the engine scores a
 * copy of the event, items included). A completion is counted at HLTB hours:
 * each hour faster adds a point of speed.
 */
function outcomePoints(o: Outcome, preview: OutcomePreview | undefined): string | null {
  if (o === 'tech') return '0 очков'
  if (!preview) return null
  if (o === 'dropped') return `${signed(preview.dropped)} ${plural(Math.abs(preview.dropped), 'очко', 'очка', 'очков')}`
  return `${signed(preview.completedAtHltb)} ${plural(Math.abs(preview.completedAtHltb), 'очко', 'очка', 'очков')} при прохождении за HLTB`
}

/** The outcome as a group of cards, each saying what it leads to, so the stakes are seen before the choice. */
function OutcomeChoice({ value, onChange, preview }: { value: Outcome; onChange: (v: Outcome) => void; preview: OutcomePreview | undefined }) {
  const id = useId()
  return (
    <fieldset role="radiogroup" className="flex flex-col gap-2 text-sm">
      <legend className="sr-only">Итог</legend>
      <div className="grid gap-2 sm:grid-cols-3">
        {outcomeChoices.map((o) => {
          const points = outcomePoints(o.value, preview)
          return (
            <label
              key={o.value}
              className={cn(
                'outcome-card flex cursor-pointer flex-col gap-1 rounded-md p-3.5 focus-within:outline-2 focus-within:outline-[var(--accent-primary)]',
              )}
            >
              <span className="flex flex-wrap items-center justify-between gap-1 font-semibold text-main">
                <input
                  type="radio"
                  className="sr-only"
                  name={`${id}-outcome`}
                  checked={value === o.value}
                  onChange={() => onChange(o.value)}
                  aria-labelledby={`${id}-${o.value}`}
                  aria-describedby={`${points ? `${id}-${o.value}-points ` : ''}${id}-${o.value}-leads`}
                />
                <span id={`${id}-${o.value}`}>{o.label}</span>
                {points && <span id={`${id}-${o.value}-points`} className={cn('font-mono text-xs font-semibold', o.value === 'completed' ? 'text-success' : o.value === 'dropped' ? 'text-danger' : 'text-sub')}>{points}</span>}
              </span>
              <span id={`${id}-${o.value}-leads`} className="text-xs text-muted">
                {o.leads}
              </span>
            </label>
          )
        })}
      </div>
    </fieldset>
  )
}

/** `totalMs` is «Итого по игре» from the time block: saved plus the running session. */
function FinishForm({
  draft,
  totalMs,
  preview,
  busy,
  error,
  onSubmit,
}: {
  draft: ReturnType<typeof useFinishDraft>
  totalMs: number
  preview: OutcomePreview | undefined
  busy?: boolean
  error?: Error | null
  onSubmit: (outcome: { outcome: Outcome; hours: number; review: string; rating?: number }) => void | Promise<void>
}) {
  const [{ outcome, time, review, rating }, setDraft] = draft
  const setOutcome = (outcome: Outcome) => setDraft({ outcome })
  const setTime = (time: HMS) => setDraft({ time })
  const [sending, setSending] = useState(false)
  const [timerHint] = useDisplayPref('timerHint')
  const hours = hmsToHours(time)
  const hoursRequired = outcome === 'completed'
  const reviewRequired = outcome !== 'tech'
  // What keeps the button off, said under it: a disabled button alone does not say why.
  const missing = [
    hours === null ? 'исправьте время прохождения' : hoursRequired && !hours ? 'укажите время прохождения' : null,
    reviewRequired && rating === undefined ? 'поставьте оценку игре' : null,
    reviewRequired && !review.trim() ? 'напишите обзор' : null,
    reviewTooLong(review) ? `сократите обзор до ${MaxReview.toLocaleString('ru-RU')} символов` : null,
  ].filter((m) => m !== null)

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    if (hours === null || missing.length || sending || busy) return
    // Let the player review the preview before submitting a drop to the judge.
    if (outcome === 'dropped') {
      const points = preview ? `Дроп: ${outcomePoints(outcome, preview)}. ` : ''
      const spins = durationCategory(hours)
      if (!confirm(`${points}После подтверждения судьёй — ${spins} ${plural(spins, 'крутка', 'крутки', 'круток')} дебаффов. Отправить итог?`)) return
    }
    setSending(true)
    try {
      await onSubmit({ outcome, hours, review, rating: outcome === 'tech' ? undefined : rating })
    } catch {
      // The mutation error stays visible and the draft is kept for another attempt.
    } finally {
      setSending(false)
    }
  }

  return (
    <form data-finish-form="" onSubmit={submit} className="surface order-3 space-y-5 rounded-lg p-5">
      <header className="flex flex-wrap items-center justify-between gap-2 border-b border-base pb-3">
        <h3 className="text-sm font-bold uppercase tracking-wider">Итог прохождения</h3>
        <span className="text-xs text-dim">Отправка на проверку судье</span>
      </header>
      <OutcomeChoice value={outcome} onChange={setOutcome} preview={preview} />
      {outcome === 'tech' && (
        <p className="text-xs text-muted">
           Можно описать техническую проблему в обзоре. Судья проверит итог.
        </p>
      )}
      <div className="grid gap-5 lg:grid-cols-12">
        <div className="space-y-2 lg:col-span-4">
          <DurationInput stacked label="Время прохождения" required={hoursRequired} value={time} onChange={setTime} />
          {timerHint && totalMs >= 1000 && (
            <Button variant="secondary" className="font-mono text-xs" onClick={() => setTime(hoursToHMS(totalMs / 3600000))}>
              Подставить итого: {formatHours(totalMs / 3600000)}
            </Button>
          )}
        </div>
        {outcome !== 'tech' && <div className="lg:col-span-8">
          <RatingChoice label="Оценка игры" rating={rating} onChange={(value) => setDraft({ rating: value })} />
        </div>}
      </div>
      {hours === null && <p className="text-xs text-danger">Минуты и секунды — от 0 до 59.</p>}
      <Field
        label="Обзор"
        required={reviewRequired}
        hint="Пара слов об игре: что понравилось, что нет. Увидят все."
        after={<ReviewCounter text={review} />}
      >
        <Textarea rows={3} placeholder="Напишите пару слов о впечатлениях от игры..." value={review} required={reviewRequired} onChange={(e) => setDraft({ review: e.target.value })} />
      </Field>
      <ErrorText error={error} />
      <div className="flex justify-end border-t border-base pt-2">
        <Button type="submit" className="px-6" disabled={sending || busy || missing.length > 0} aria-describedby={missing.length > 0 ? 'finish-missing' : undefined}>
          {sending ? 'Отправка…' : 'Отправить судье'}
        </Button>
      </div>
      {missing.length > 0 && (
        <p id="finish-missing" className="text-xs text-muted">
          Чтобы отправить: {missing.join(' · ')}
        </p>
      )}
    </form>
  )
}

const outcomeNames: Record<string, string> = { completed: 'Прошёл', dropped: 'Дропнул', tech: 'Тех. дроп' }

function History({ view, icons, judgeSlug, reviewSlug, className }: {
  view: PlayerView; icons: Record<string, string>; judgeSlug: string | null; reviewSlug: string | null; className?: string
}) {
  // The API keeps the current game outside history until the judge closes its turn.
  // Keep its submitted review in this list so it remains editable while waiting.
  const current = view.turn?.playthrough
  const history = current?.outcome ? [current, ...view.history] : view.history
  const [filter, setFilter] = useState('')
  const shown = history.filter((pt) => !filter || pt.outcome === filter)
  return (
    <section className={cn('flat-panel space-y-4 sm:p-5', className)}>
      <header className="flex flex-col justify-between gap-3 border-b border-base pb-3 sm:flex-row sm:items-center">
        <h3 className="text-sm font-bold uppercase tracking-wider">История пройденных игр</h3>
        <div className="no-scrollbar flex gap-1.5 overflow-x-auto">{Object.entries({ '': 'Все', ...outcomeNames }).map(([value, name]) =>
          <button key={value} type="button" className="filter-pill shrink-0" aria-pressed={filter === value} onClick={() => setFilter(value)}>{name}</button>)}</div>
      </header>
      {!shown.length && <p className="py-4 text-center text-xs text-sub">Записей с таким статусом пока нет.</p>}
      <ul className="space-y-3">
        {shown.map((pt) => {
          return <HistoryRow key={pt.id} title={pt.game} cover={pt.coverUrl} outcome={pt.outcome} hours={pt.hours} points={pt.confirmed ? pt.points : undefined}
            rating={pt.rating ?? undefined} effects={pt.effects} icons={icons} review={pt.review}>
            {!pt.confirmed && <Badge>ждёт судью</Badge>}
            {judgeSlug && <EditPlaythrough slug={judgeSlug} pt={pt} />}
            {reviewSlug && <EditReview slug={reviewSlug} pt={pt} />}
            {pt.movieReviews?.map((report) => <div key={report.stepId} className="basis-full">
              <MovieReviewBlock report={report} editSlug={reviewSlug ?? undefined} />
            </div>)}
          </HistoryRow>
        })}
      </ul>
      {view.entries.length > 0 && (
        <details className="text-sm">
          <summary className="cursor-pointer text-muted">Откуда очки</summary>
          <ul className="mt-2 flex flex-col gap-1">
            {view.entries.map((e, i) => (
              <li key={i} className="flex justify-between gap-3">
                <span>
                  {e.game && `${e.game}: `}{e.label}
                  {e.from && <span className="text-muted"> (от {e.from})</span>}
                </span>
                <span>{e.points > 0 ? `+${e.points}` : e.points}</span>
              </li>
            ))}
          </ul>
        </details>
      )}
    </section>
  )
}

function HistoryRow({ title, cover, outcome, hours, points, rating, effects, icons, review, children }: {
  title: string; cover: string; outcome: string; hours: number; points?: number; rating?: number; effects: ReportEffect[] | null
  icons: Record<string, string>; review: string; children: ReactNode
}) {
  return <li className="surface-2 flex flex-col gap-4 rounded-md p-4 sm:flex-row sm:items-start">
    <div className="w-full shrink-0 overflow-hidden rounded border border-base sm:w-32"><CatalogArt title={title} cover={cover} subtitle={outcomeNames[outcome]} /></div>
    <div className="min-w-0 flex-1 space-y-2">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h4 className="text-sm font-bold">{title}</h4>
        <div className="flex flex-wrap items-center gap-2 font-mono text-xs">
          <span className="surface rounded px-2 py-0.5 text-sub">{formatHours(hours)}</span>
          <span className="surface rounded px-2 py-0.5 accent-warn">★ {rating === undefined ? '—' : `${rating}/10`}</span>
          <span className={`surface rounded px-2 py-0.5 ${points === undefined ? 'text-sub' : points < 0 ? 'text-danger' : 'text-success'}`}>{points === undefined ? '—' : signed(points)}</span>
        </div>
      </div>
      <div className="flex flex-wrap gap-1.5">
        <span className="surface rounded px-2 py-0.5 text-[11px]">{outcomeNames[outcome]}</span>
      </div>
      {effects?.length ? <ul className="grid items-start gap-1.5 sm:grid-cols-2 lg:grid-cols-3">
        {effects.map((item) => <HistoryItem key={item.itemId} item={item} icons={icons} />)}
      </ul> : <p className="text-xs text-sub">{effects ? 'Без эффектов' : 'Эффекты не записаны'}</p>}
      {review && <ReviewText className="text-xs leading-relaxed text-sub" text={review} />}
      <div className="flex flex-wrap items-center gap-2 empty:hidden">{children}</div>
    </div>
  </li>
}

function HistoryItem({ item, icons }: { item: ReportEffect; icons: Record<string, string> }) {
  const [preview, setPreview] = useState(false)
  const [open, setOpen] = useState(false)
  const descriptionId = useId()
  const name = item.blocked ? `${item.name} (заблокирован)` : item.name
  const show = Boolean(item.concept) && (preview || open)
  return <li className={cn('surface min-w-0 rounded p-1.5 motion-safe:transition-transform', show && 'relative z-10 shadow-md motion-safe:scale-[1.02]')}
    onPointerEnter={(e) => { if (e.pointerType === 'mouse') setPreview(true) }}
    onPointerLeave={(e) => { if (!e.currentTarget.matches(':focus-within')) setPreview(false) }}
    onBlur={(e) => { if (!e.currentTarget.contains(e.relatedTarget) && !e.currentTarget.matches(':hover')) setPreview(false) }}>
    {item.concept ? <>
      <button type="button" className="text-left text-xs font-medium" aria-controls={descriptionId} aria-expanded={show}
        onFocus={(e) => { if (e.currentTarget.matches(':focus-visible')) setPreview(true) }}
        onClick={() => {
          if (open) setPreview(false)
          setOpen(!open)
        }}
        onKeyDown={(e) => { if (e.key === 'Escape') { setPreview(false); setOpen(false) } }}>{name}</button>
      <div id={descriptionId} hidden={!show} className="mt-2">
        <ItemIcon defId={item.defId} kind={item.kind} icons={icons} size="lg" />
        <RuleText text={item.concept} className="mt-2" />
      </div>
    </> : <span className="text-xs">{name}</span>}
  </li>
}

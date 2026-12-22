import type { EventSettings, Game, PlayerView, SpinResult } from '@/api/types.gen'
import { useActivity } from '@/api/play'
import { ActivityTime } from '@/components/ActivityTime'
import { Button } from '@/components/Button'
import { ItemIcon } from '@/components/ItemIcon'
import { ErrorText } from '@/components/ui'
import { wheelNames, wheelSeconds } from '@/lib/wheel'
import { FlatWheel } from './FlatWheel'

export type RealRoll = { result: SpinResult; before: PlayerView }

const wheelByStep: Record<string, string> = { spin_game: 'games', spin_items: 'items', spin_drop: 'drops', spin_movie: 'movies' }

export function TurnWheel({ slug, settings, view, active, games, roll, pending, error, onSpin, onStop }: {
  slug: string; settings: EventSettings; view: PlayerView; active: boolean; games: Game[]
  roll: RealRoll | null; pending: boolean; error: Error | null
  onSpin: (stepId: number) => void; onStop: () => void
}) {
  const feed = useActivity(slug)
  const step = view.turn?.current
  const wheel = roll?.result.wheel ?? view.turn?.wheel
  if (!wheel) return null

  const { kind, sectors } = wheel
  const title = wheelNames[kind] ?? kind
  const busy = pending || Boolean(roll)
  const weight = sectors.reduce((sum, sector) => sum + sector.weight, 0)
  const canSpin = active && view.canAct && step && wheelByStep[step.kind] === kind && !view.turn?.waiting
  const ratings = new Map(games.map((game) => [game.title, game.rating]))
  const history = feed.data?.filter((row) => row.spin &&
    (row.actorUserId != null ? row.actorUserId === view.player.id : row.spin.player === view.player.name)) ?? []
  const doneSteps = view.turn?.steps.filter((entry) => entry.done && wheelByStep[entry.kind]).slice().reverse() ?? []

  return <div className="space-y-5">
    <section className="surface min-w-0 space-y-5 rounded-lg p-4 sm:p-6">
      <header className="flex flex-wrap items-center justify-between gap-2 border-b border-base pb-3">
        <h3 className="font-semibold">{title}</h3>
        <span className="font-mono text-xs text-sub">Секторов: {sectors.length}</span>
      </header>
      <FlatWheel sectors={sectors} name={title} target={roll?.result.result}
        spinning={Boolean(roll)} seconds={wheelSeconds(settings, kind)} icons={settings.icons} onStop={onStop} />
      {canSpin && <div className="flex justify-center border-t border-base pt-3">
        <Button data-spin-trigger disabled={busy || weight <= 0} onClick={() => onSpin(step.id)}>{pending ? 'Крутим…' : 'Крутить колесо'}</Button>
      </div>}
      {roll && <p role="status" className="text-center text-xs text-sub">Крутится…</p>}
      <ErrorText error={error} />
    </section>
    <div className="grid items-start gap-5 md:grid-cols-2">
      <section className="surface overflow-hidden rounded-lg">
        <h3 className="border-b border-base px-4 py-3 text-xs font-semibold uppercase tracking-wider text-sub">Пул секторов</h3>
        <ul className="themed-scroll max-h-60 divide-y divide-[var(--border-base)] overflow-y-auto text-xs">
          {!sectors.length && <li className="p-3 text-sub">В пуле пока пусто.</li>}
          {sectors.map((sector, index) => {
            const odds = weight > 0 ? sector.weight / weight * 100 : 0
            const probability = odds > 0 && odds < .05 ? '<0,1%' : `${odds.toLocaleString('ru', { maximumFractionDigits: 1 })}%`
            const rating = kind === 'games' ? ratings.get(sector.label) : undefined
            return <li key={index} className="flex items-center gap-2 px-4 py-2.5">
              {sector.defId && <ItemIcon defId={sector.defId} kind={sector.kind} icons={settings.icons} size="sm" />}
              <span className="min-w-0 flex-1 truncate font-medium" title={sector.label}>{sector.label}</span>
              <span className="flex shrink-0 items-center gap-2 font-mono">
                {rating !== undefined && <span className="accent-warn">★ {(rating / 10).toFixed(1)}</span>}
                <span className="text-dim">{probability}</span>
              </span>
            </li>
          })}
        </ul>
      </section>
      <section className="surface overflow-hidden rounded-lg">
        <h3 className="border-b border-base px-4 py-3 text-xs font-semibold uppercase tracking-wider text-sub">История круток</h3>
        <ul className="themed-scroll max-h-60 divide-y divide-[var(--border-base)] overflow-y-auto text-xs">
          {!history.length && !doneSteps.length && <li className="p-3 text-sub">Круток пока не было.</li>}
          {/* During the animation the event stream can already contain the result. */}
          {!busy && history.length > 0 ? history.map(({ id, createdAt, spin }) => spin && <li key={id} className="flex items-center gap-2 px-4 py-2">
            <ActivityTime at={createdAt} clock /><span className="min-w-0 flex-1 truncate" title={spin.label}>{spin.label}</span>
            <span className="text-sub">{wheelNames[spin.wheel.kind]}</span>
          </li>) : doneSteps.map((entry) => <li key={entry.id} className="flex justify-between gap-2 px-4 py-2">
            <span>{entry.result}</span><span className="text-sub">{wheelNames[wheelByStep[entry.kind]!]}</span>
          </li>)}
        </ul>
      </section>
    </div>
  </div>
}

import { useState } from 'react'
import { useIsMutating } from '@tanstack/react-query'
import { playKeys, useUpdatePlayTime } from '@/api/play'
import type { PlayTime as Saved } from '@/api/types.gen'
import { InlineEdit } from '@/components/InlineEdit'
import { Button } from '@/components/Button'
import { DurationInput } from '@/components/DurationInput'
import { ErrorText } from '@/components/ui'
import { formatClock, formatHours, hmsToHours, hoursToHMS, type HMS } from '@/lib/hours'
import type { LocalTimer } from '@/lib/localTimer'
import { useDisplayPref } from '@/lib/displayPrefs'
import { showNotice } from '@/lib/notice'

const msOf = (hours: number) => Math.round(hours * 3600 * 1000)
const hoursOf = (ms: number) => ms / 3600000

/**
 * Time spent on the game: the running session (kept in this browser) and
 * the saved total (kept on the server, so it adds up across days). `timer`
 * is set for the player; the player and judges may correct the total.
 * Each number has one name, used in the outcome form too: «Текущая сессия»,
 * «Сохранено», «Итого по игре» (the two added up).
 */
export function PlayTime({ slug, playerId, saved, timer, onTime, onPause, sharedUpdate, reporting }: {
  slug: string; playerId: number; saved: Saved; timer: LocalTimer | null
  onTime?: (ms: number) => void; onPause?: (ms: number) => void; sharedUpdate?: ReturnType<typeof useUpdatePlayTime>
  reporting?: boolean
}) {
  const savedUpdate = useUpdatePlayTime(slug, playerId)
  const update = sharedUpdate ?? savedUpdate
  const saving = useIsMutating({ mutationKey: playKeys.playTime(slug, playerId), exact: true }) > 0
  if (!timer && saved.totalMs === 0 && !saved.canEdit) return null
  const total = saved.totalMs + (timer?.ms ?? 0)

  return (
    <section
      className="surface-2 space-y-3 rounded-lg p-4 text-sm"
      aria-labelledby="play-time-title"
    >
      <header className="flex items-center justify-between gap-2">
        <h4 id="play-time-title" className="text-xs font-semibold uppercase tracking-wider text-sub">Таймер сессии</h4>
        {timer && <span className={`font-mono text-[11px] ${timer.running ? 'text-success' : 'text-dim'}`}>{timer.running ? 'Идёт запись' : 'На паузе'}</span>}
      </header>
      {timer && (
        <CurrentSession
          timer={timer}
          saving={saving || Boolean(reporting)}
          onSave={() => {
            const ms = timer.pause()
            void update.mutateAsync({ addMs: ms }).then(() => timer.clearSaved(ms), () => {})
          }}
          onTime={onTime}
          onPause={onPause}
          savedMs={saved.totalMs}
        />
      )}
      <div className="space-y-1 border-t border-base pt-2 text-xs">
        <SavedTotal saved={saved} pending={saving || Boolean(reporting)} onSet={(ms) => update.mutate({ setMs: ms })} />
        {timer && <p><span className="text-sub">Итого по игре:</span> <span className="font-mono font-semibold">{formatHours(hoursOf(total))}</span></p>}
      </div>
      <ErrorText error={update.error} />
    </section>
  )
}

function CurrentSession({ timer, saving, onSave, onTime, onPause, savedMs }: {
  timer: LocalTimer; saving: boolean; onSave?: () => void; onTime?: (ms: number) => void; onPause?: (ms: number) => void; savedMs: number
}) {
  const [editing, setEditing] = useState<HMS | null>(null)
  const edited = editing && hmsToHours(editing)
  const [hint] = useDisplayPref('timerHint')
  return (
    <InlineEdit active={editing !== null} onCancel={() => setEditing(null)}>
      <div className="space-y-3">
        <div className="font-mono text-3xl font-bold tracking-wider sm:text-4xl" role="timer" aria-label="Текущая сессия">
          {formatClock(timer.ms).padStart(8, '0')}
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <Button className="flex-1 text-xs" disabled={saving} onClick={() => {
            if (timer.running) {
              const ms = timer.pause()
              if (hint && ms >= 1000) onPause?.(savedMs + ms)
            } else timer.start()
          }}>{timer.running ? 'Пауза' : 'Старт'}</Button>
          <Button variant="secondary" className="text-xs" disabled={saving} onClick={() => { timer.reset(); setEditing(null) }}>Сброс</Button>
          <Button variant="secondary" className="text-xs" disabled={saving} onClick={() => {
             onTime?.(timer.readElapsed())
             showNotice('Текущая сессия перенесена в итог', 'success')
          }}>В итог</Button>
          <Button data-edit-trigger variant="secondary" className="text-xs" disabled={saving} aria-expanded={editing !== null}
            onClick={() => setEditing(editing ? null : hoursToHMS(hoursOf(timer.readElapsed())))}>Изменить сессию</Button>
        </div>
        {editing && <div className="flex flex-wrap items-end gap-2 border-t border-base pt-3">
          <DurationInput clock disabled={saving} label="Текущая сессия" value={editing} onChange={setEditing} />
          <Button
            variant="success"
            className="text-xs"
            disabled={edited === null || saving}
            onClick={() => {
              if (edited === null) return
              timer.set(msOf(edited))
              setEditing(null)
              showNotice('Время сессии обновлено', 'success')
            }}
          >
            Ок
          </Button>
          <Button variant="secondary" onClick={() => setEditing(null)}>
            Отмена
          </Button>
        </div>}
        {onSave && <Button variant="secondary" className="text-xs" disabled={saving || timer.ms < 1000} onClick={() => { setEditing(null); onSave() }}>Сохранить сессию</Button>}
        {!timer.persistent && <p className="text-xs text-muted">Браузер не даёт сохранять таймер: не перезагружайте страницу.</p>}
      </div>
    </InlineEdit>
  )
}

/** The saved total with a way to correct it (forgot the timer, left it running). */
function SavedTotal({ saved, pending, onSet }: { saved: Saved; pending: boolean; onSet: (ms: number) => void }) {
  const [editing, setEditing] = useState<HMS | null>(null)
  const edited = editing && hmsToHours(editing)
  if (editing) {
    return (
      <InlineEdit active onCancel={() => setEditing(null)}>
        <div className="flex flex-wrap items-end gap-2">
          <DurationInput label="Сохранено" value={editing} onChange={setEditing} />
          <Button
            variant="secondary"
            disabled={pending || edited === null}
            onClick={() => {
              if (edited === null) return
              onSet(msOf(edited))
              setEditing(null)
            }}
          >
            Сохранить
          </Button>
          <Button variant="secondary" onClick={() => setEditing(null)}>
            Отмена
          </Button>
        </div>
      </InlineEdit>
    )
  }
  return (
    <InlineEdit active={false} onCancel={() => setEditing(null)}>
      <div className="flex flex-wrap items-center gap-3">
        <span>
          <span className="text-muted">Сохранено:</span> <span className="font-mono font-medium">{formatHours(hoursOf(saved.totalMs))}</span>
        </span>
        {saved.canEdit && (
          <button data-edit-trigger type="button" className="min-h-6 py-1 text-xs text-link hover:underline" onClick={() => setEditing(hoursToHMS(hoursOf(saved.totalMs)))}>
            Изменить сохранённое
          </button>
        )}
      </div>
    </InlineEdit>
  )
}

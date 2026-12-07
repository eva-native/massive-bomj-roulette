import { useEffect } from 'react'
import { createPortal } from 'react-dom'
import { useOutletContext } from 'react-router'
import { Link, Outlet, useLocation, useMatch, useNavigate, useParams, useSearchParams } from 'react-router'
import { ApiError } from '@/api/client'
import { useEvent, useJoinEvent } from '@/api/events'
import { useLogout, useMe } from '@/api/hooks'
import { useEventStream, usePlayer, useQueue } from '@/api/play'
import { Button } from '@/components/Button'
import { buttonClass } from '@/components/buttonClass'
import { ErrorText, Loading } from '@/components/ui'
import { ProfileInitials, ProfileRoles } from '@/components/AppShell'
import { RULES_URL } from '@/lib/links'
import { needsAction } from '@/lib/itemState'
import { useDisplayPref } from '@/lib/displayPrefs'
import { timerKey, useTimerRunning } from '@/lib/localTimer'
import { EventTabs } from './EventTabs'
import type { EventContext } from './context'

const pageLabels: Record<string, string> = {
  '': 'Таблица', play: 'Мой ход', judge: 'Судья', members: 'Участники',
  games: 'Игры', movies: 'Фильмы', rules: 'Предметы', settings: 'Настройки',
}

export function EventLayout() {
  const navSlot = useOutletContext<HTMLDivElement | null>()
  const { slug = '' } = useParams()
  const event = useEvent(slug)
  const join = useJoinEvent(slug)
  const navigate = useNavigate()
  const logout = useLogout()
  const { data: me } = useMe()
  const [params] = useSearchParams()
  const invite = params.get('invite') ?? ''
  const stream = useEventStream(slug).status
  const [showBadge] = useDisplayPref('judgeBadge')
  const nickname = event.data?.members.find((member) => member.userId === me?.id)?.displayName

  const queue = useQueue(slug, Boolean(event.data?.me?.isJudge && event.data.status === 'active'))
  const own = usePlayer(slug, event.data?.me?.isParticipant ? me?.id : undefined)
  const turn = own.data?.turn
  const playing = turn?.playthrough
  const running = useTimerRunning(playing && !playing.outcome && event.data?.status === 'active' ? timerKey(slug, playing.id) : undefined)
  const canAct = own.data?.canAct === true
  const current = turn?.current
  const stepReady = canAct && !turn?.waiting && (current?.kind === 'play' ||
    Boolean(current?.options.length) || Boolean(turn?.wheel?.sectors.some((sector) => sector.weight > 0)))
  const waits = event.data?.status === 'active' && (
    stepReady || turn?.items.some((item) => needsAction(item, { own: true, canAct })) === true
  )
  const base = `/e/${encodeURIComponent(slug)}`
  const location = useLocation()
  const board = useMatch('/e/:slug/players/:id')
  const active = board
    ? (Number(board.params.id) === me?.id && event.data?.me?.isParticipant ? 'play' : '')
    : location.pathname.slice(base.length).replace(/^\/|\/$/g, '')
  const boardMember = event.data?.members.find((m) => m.userId === Number(board?.params.id))
  const pageName = board
    ? boardMember?.displayName ?? boardMember?.name ?? 'Доска игрока'
    : pageLabels[active] ?? 'Ивент'
  const judgeCount = event.data?.status === 'active' ? queue.data?.length : undefined
  const title = `${pageName}${active === 'judge' && judgeCount ? ` (${judgeCount})` : ''} · ${event.data?.title ?? slug} · MBR`
  useEffect(() => {
    const previous = document.title
    document.title = title
    return () => { document.title = previous }
  }, [title])

  if (event.isPending) return <Loading />
  if (event.isError && !event.data) return (
    <main className="flex flex-col gap-3">
      <h1 className="text-2xl font-bold">{event.error instanceof ApiError && event.error.status === 404 ? 'Ивент не найден' : 'Не удалось загрузить ивент'}</h1>
      <ErrorText error={event.error} />
      <Link to="/" className="text-link underline">К ивентам</Link>
    </main>
  )

  const ev = event.data
  const isJudge = ev.me?.isJudge ?? false
  // Invite-only events need the code from the link, unless you are already in the list.
  const canJoin = !ev.settings.inviteOnly || invite !== '' || Boolean(me?.isAdmin) || ev.members.some((m) => m.userId === me?.id)
  const tabs = [
    { to: '', label: 'Таблица' },
    {
      to: 'play', label: 'Мой ход',
      unavailable: !ev.me?.isParticipant,
      action: !ev.me?.isParticipant && ev.status === 'active' ? () => {
        const entry = document.getElementById('event-entry')
        entry?.scrollIntoView?.({ block: 'center' })
        entry?.focus({ preventScroll: true })
      } : undefined,
      accessibleLabel: running ? 'Мой ход — таймер идёт' : waits ? 'Мой ход — ждёт вас' : undefined,
      mark: running ? 'timer' as const : waits ? 'action' as const : undefined,
    },
    ...(isJudge ? [{ to: 'judge', label: 'Судья', count: showBadge ? judgeCount : undefined }] : []),
    { to: 'members', label: 'Участники' },
    { to: 'games', label: 'Игры' },
    { to: 'movies', label: 'Фильмы' },
    { to: 'rules', label: 'Предметы' },
    { to: 'settings', label: 'Настройки' },
  ]

  return (
    <main className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center justify-between gap-3 has-[.sr-only:only-child]:-mb-4">
        <h1 className="sr-only">{ev.title}</h1>
        {!ev.me?.isParticipant &&
          ev.status === 'active' &&
          (me ? (
            canJoin ? (
              <Button id="event-entry" onClick={() => join.mutate(invite, { onSuccess: () => navigate(`/e/${encodeURIComponent(slug)}/play`) })} disabled={join.isPending}>
                Участвовать
              </Button>
            ) : (
              <span id="event-entry" tabIndex={-1} className="text-sm text-muted">Вступление по ссылке-приглашению</span>
            )
          ) : (
            <Link id="event-entry" to={`/login?next=${encodeURIComponent(`/e/${ev.slug}${invite ? `?invite=${invite}` : ''}`)}`} className={buttonClass('primary')}>
              Войти, чтобы участвовать
            </Link>
          ))}
      </div>
      <ErrorText error={event.error ?? join.error} />
      {ev.status === 'finished' && (
        <p className="rounded-lg bg-stone-100 px-3 py-2 text-sm dark:bg-stone-800">Ивент завершён — итоги заморожены.</p>
      )}
      {/* The live region stays in the page, so screen readers announce the notice when it appears.
          While empty, the negative margin takes back the column's gap. */}
      <div role="status" className="empty:-mt-4">
        {stream !== 'live' && (
          <p className="log-wheel rounded-md border border-current px-3 py-2 text-sm">
            {stream === 'closed'
              ? 'Нет связи с сервером уже больше минуты. Пробуем снова; если не помогает, обновите страницу.'
              : 'Нет связи с сервером, переподключаемся… Пока связи нет, изменения на странице не появляются.'}
          </p>
        )}
      </div>

      {navSlot && createPortal(<EventTabs base={base} tabs={tabs} active={active} chip={me && <><span className="min-w-0 max-w-19 truncate font-semibold">{nickname || me.name}</span>{own.data && <span className="shrink-0 font-mono whitespace-nowrap accent-primary">· {own.data.points}</span>}</>} profile={
        <div className="flex min-w-0 items-center gap-3">
          <ProfileInitials name={nickname || me?.name || 'Зритель'} />
          <div className="min-w-0">
            <strong>{nickname || me?.name || 'Зритель'}</strong>
            {own.data && <div className="font-mono text-xs accent-primary">{own.data.points} очк.</div>}
            <ProfileRoles judge={isJudge} participant={ev.me?.isParticipant} />
          </div>
        </div>
      } accountAction={me && <>
        <button type="button" className="drawer-link min-h-11 text-left disabled:opacity-60" disabled={logout.isPending}
          onClick={() => logout.mutate(undefined, { onSuccess: () => navigate('/', { replace: true }) })}>Выйти из аккаунта</button>
        <ErrorText error={logout.error} />
      </>} />, navSlot)}

      <Outlet context={{ event: ev } satisfies EventContext} />
      <footer aria-label="Информация об ивенте" className="border-t border-stone-200 pt-4 text-sm dark:border-stone-800">
        <a href={RULES_URL} target="_blank" rel="noreferrer" className="touch-target inline-flex items-center text-link underline">
          Правила ивента ↗
        </a>
      </footer>
    </main>
  )
}

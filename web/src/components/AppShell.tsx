import { useState, type ReactNode } from 'react'
import { Link, Outlet, useLocation, useMatch } from 'react-router'
import { useEvent } from '@/api/events'
import { usePlayer } from '@/api/play'
import { useLogout, useMe } from '@/api/hooks'
import { cn } from '@/lib/cn'
import { useDisplayName } from '@/mocks/mbrUiMocks'
import { plural } from '@/lib/plural'
import { Button } from './Button'
import { buttonClass } from './buttonClass'
import { ScrollToBottom, ScrollToTop } from './ScrollToBottom'
import { Avatar } from './ui'
import { ThemeToggle } from './ThemeToggle'
import { ActionToast } from './ActionToast'

/** The page frame: header with the user and logout, or a login link. */
export function AppShell() {
  const { data: me, isPending, isError } = useMe()
  const logout = useLogout()
  const location = useLocation()
  const slug = useMatch('/e/:slug/*')?.params.slug
  const { data: event } = useEvent(slug ?? '', Boolean(slug))
  const { data: own } = usePlayer(slug ?? '', event?.me?.isParticipant ? me?.id : undefined)
  const [nickname] = useDisplayName(slug ?? '', me?.id)
  const [navSlot, setNavSlot] = useState<HTMLDivElement | null>(null)

  return (
    <div className={cn(slug && 'event-shell')}>
      <header className="app-bar">
        <div className={cn('mx-auto flex h-14 items-center justify-between gap-2 px-3 sm:px-4 md:h-16 md:gap-4', slug ? 'max-w-7xl' : 'max-w-4xl')}>
          <Link to={event ? `/e/${event.slug}${event.me?.isParticipant ? '/play' : ''}` : '/'} className="touch-target flex min-w-0 items-center gap-2 md:shrink-0">
            <span className="brand text-xs md:size-9 md:text-sm">MBR</span>
            {event && <span className="app-bar-title min-w-0 max-w-29 truncate text-xs leading-tight sm:max-w-44 sm:text-sm">
              <strong className="block truncate">{event.title}</strong>
              <span className="hidden font-mono text-[11px] text-dim sm:block">{event.slug}</span>
            </span>}
          </Link>
          <div ref={setNavSlot} className={cn('flex min-w-0 items-center gap-2 self-stretch max-md:order-last md:flex-1', slug && 'max-md:min-w-11')} />
          <div className="flex min-w-0 items-center gap-2 max-md:ml-auto md:gap-3">
            <ThemeToggle />
            {me ? (
              <div className={cn('flex min-w-0 items-center gap-3', event && 'hidden border-l border-base pl-3 md:flex')}>
                <ProfileLink playPath={event?.me?.isParticipant ? `/e/${event.slug}/play` : undefined}>
                  {event ? <ProfileInitials name={nickname || me.name} /> : <Avatar name={me.name} url={me.avatarUrl} size="sm" />}
                  <span className="min-w-0 leading-tight">
                    <span className="flex items-center gap-1.5 whitespace-nowrap text-xs">
                      <strong className="max-w-24 truncate">{nickname || me.name}</strong>
                      {own && <span className="font-mono font-semibold accent-primary">· {own.points} {plural(own.points, 'очко', 'очка', 'очков')}</span>}
                    </span>
                    <ProfileRoles judge={event?.me?.isJudge} participant={event?.me?.isParticipant} />
                  </span>
                </ProfileLink>
                {!slug && <Button variant="secondary" onClick={() => logout.mutate()} disabled={logout.isPending}>Выйти из аккаунта</Button>}
              </div>
            ) : isError ? (
              <span className="text-sm text-muted">Сервер недоступен</span>
            ) : !isPending && (
              <Link to={`/login?next=${encodeURIComponent(location.pathname)}`} className={buttonClass('secondary')}>
                Войти
              </Link>
            )}
          </div>
        </div>
      </header>
      <div className={cn('mx-auto px-3 py-4 sm:px-4 sm:py-6', slug ? 'max-w-7xl' : 'max-w-4xl')}>
        <Outlet context={navSlot} />
      </div>
      <ScrollToBottom />
      <ScrollToTop />
      {event && <ActionToast />}
    </div>
  )
}

export function ProfileInitials({ name }: { name: string }) {
  const words = name.trim().split(/\s+/)
  const initials = words.length > 1 ? words.slice(0, 2).map((word) => word[0]).join('') : name.slice(0, 2)
  return <span aria-hidden className="surface-2 grid size-8 shrink-0 place-items-center rounded-md font-mono text-xs font-bold">{initials.toLocaleUpperCase('ru')}</span>
}

export function ProfileRoles({ judge, participant }: { judge?: boolean; participant?: boolean }) {
  return <span className="flex gap-1 empty:hidden mt-0.5">
    {judge && <span className="role-tag role-judge">Судья</span>}
    {participant && <span className="role-tag role-player">Участник</span>}
  </span>
}

/** Inside an event where the user plays, the name leads to their own board. */
function ProfileLink({ children, playPath }: { children: ReactNode; playPath?: string }) {
  const className = 'flex min-w-0 items-center gap-3'
  if (!playPath) return <span className={className}>{children}</span>
  return (
    <Link to={playPath} className={`${className} hover:underline`} title="Мой ход">
      {children}
    </Link>
  )
}

import { useRef, useState } from 'react'
import { Link } from 'react-router'
import { useActivityStats, useLeaderboard } from '@/api/play'
import { Avatar, ErrorText, Input, Loading } from '@/components/ui'
import { playerPath } from '@/lib/paths'
import { useDisplayPref } from '@/lib/displayPrefs'
import { useEventContext } from './context'
import { EventFeed } from './EventFeed'

export function BoardTab() {
  const { event } = useEventContext()
  const board = useLeaderboard(event.slug)
  const activity = useActivityStats(event.slug)
  const [query, setQuery] = useState('')
  const [sort, setSort] = useState<'points' | 'completed' | 'averageRating'>('points')
  const [player, setPlayer] = useState<number>()
  const dialog = useRef<HTMLDialogElement>(null)
  const rows = board.data ?? []
  const [compact] = useDisplayPref('compact')
  const selected = rows.find((row) => row.player.id === player)
  const member = event.members.find((member) => member.userId === player)
  const leaders = rows.some((row) => row.points !== 0) ? rows.filter((row) => row.points === Math.max(...rows.map((entry) => entry.points))) : []
  const search = query.trim().toLocaleLowerCase('ru')
  const shown = rows.filter((row) => `${row.player.name} ${row.playing}`.toLocaleLowerCase('ru').includes(search))
    .sort((a, b) => (b[sort] ?? -Infinity) - (a[sort] ?? -Infinity))
  const openPlayer = (id: number) => {
    if (!rows.some((row) => row.player.id === id)) return
    setPlayer(id)
    dialog.current?.showModal()
  }
  const stats = [
    ['Участников', event.members.filter((member) => member.isParticipant).length],
    ['Пройдено игр', board.data && rows.reduce((n, row) => n + row.completed, 0)],
    ['Лидер по очкам', leaders.map((row) => row.player.name).join(', ') || '—'],
    ['Событий сегодня в ленте', activity.data?.count],
  ]
  return <div className="space-y-5">
    <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
      {stats.map(([label, value], i) => <div key={label} className="stat min-w-0">
        <span className="text-[11px] uppercase text-dim sm:text-xs">{label}</span>
        <strong className={i === 2 ? 'truncate text-base accent-primary sm:text-lg' : `font-mono text-xl sm:text-2xl ${i === 3 ? 'text-[var(--accent-info)]' : ''}`}>{value ?? '—'}</strong>
      </div>)}
    </div>
    <div className="grid items-start gap-5 lg:grid-cols-12">
      <section className="surface min-w-0 overflow-hidden rounded-lg lg:col-span-8">
        <h2 className="sr-only">Очки</h2>
        <div className="flex flex-col gap-3 border-b border-base p-3.5 sm:flex-row sm:items-center sm:justify-between sm:p-4">
          <Input type="search" className="text-xs sm:max-w-64" aria-label="Поиск участника" placeholder="Поиск участника..." value={query} onChange={(e) => setQuery(e.target.value)} />
          <div className="no-scrollbar flex shrink-0 items-center gap-1.5 overflow-x-auto text-xs">
            <span className="text-dim">Сортировка:</span>
            {([['points', 'Очки'], ['completed', 'Игры'], ['averageRating', 'Оценка']] as const).map(([key, title]) =>
              <button type="button" className="filter-pill" key={key} aria-pressed={key === sort} onClick={() => setSort(key)}>{title}</button>)}
          </div>
        </div>
        {board.isPending && <Loading />}
        <ErrorText error={board.error} />
        {board.data && !shown.length && <p className="p-4 text-muted">{rows.length ? 'Никого не найдено.' : 'Пока никто не играет.'}</p>}
        {shown.length > 0 && <>
          <div className="hidden overflow-x-auto md:block">
            <table data-compact={compact} className="board-table w-full text-left text-sm">
              <thead className="bg-[var(--bg-surface-2)] text-xs wrap-normal uppercase text-dim"><tr>
                {['#', 'Участник', 'Текущая игра', 'Игр', 'Ср. оценка', 'Очки'].map((title, index) => <th className={index > 2 ? 'text-right' : undefined} key={title}>{title}</th>)}
              </tr></thead>
              <tbody>{shown.map((row, index) => <tr key={row.player.id} onClick={() => openPlayer(row.player.id)} className="cursor-pointer border-t border-base hover:bg-[var(--bg-hover)]">
                <td className="font-mono text-xs whitespace-nowrap text-dim">{index + 1}</td>
                <td className="font-semibold"><button type="button" className="inline-flex items-center gap-2" onClick={(event) => { event.stopPropagation(); openPlayer(row.player.id) }}><Avatar name={row.player.name} url={row.player.avatarUrl} size="sm" />{row.player.name}</button></td>
                <td className="text-xs text-sub">{row.playing || '—'}</td>
                <td className="text-right font-mono text-xs">{row.completed}</td>
                <td className="text-right font-mono text-xs whitespace-nowrap accent-warn">{ratingText(row.averageRating)}</td>
                <td className="text-right font-mono text-xs font-bold accent-primary">{row.points}</td>
              </tr>)}</tbody>
            </table>
          </div>
          <div className="divide-y divide-[var(--border-base)] md:hidden">
            {shown.map((row, index) => <button key={row.player.id} type="button" className="flex w-full items-center justify-between gap-3 p-3.5 text-left hover:bg-[var(--bg-hover)]" onClick={() => openPlayer(row.player.id)}>
              <span className="flex min-w-0 items-center gap-3">
                <span className="min-w-[3ch] shrink-0 font-mono text-xs whitespace-nowrap text-dim">#{index + 1}</span>
                <Avatar name={row.player.name} url={row.player.avatarUrl} size="sm" />
                <span className="min-w-0"><strong className="block truncate text-sm">{row.player.name}</strong><span className="block truncate text-xs text-sub">{row.playing || '—'}</span></span>
              </span>
              <span className="shrink-0 text-right font-mono">
                <strong className="block text-sm accent-primary">{row.points} очк.</strong>
                <span className="text-[11px] text-dim">{row.completed} игр · <span className="accent-warn">{ratingText(row.averageRating)}</span></span>
              </span>
            </button>)}
          </div>
        </>}
      </section>
      <div className="contents lg:col-span-4 lg:block lg:self-stretch">
        <EventFeed slug={event.slug} members={event.members} onPlayer={openPlayer} hasBoard={(id) => rows.some((row) => row.player.id === id)} />
      </div>
    </div>
    <dialog ref={dialog} className="player-sheet space-y-4" aria-label="Сводка участника" onClick={(e) => {
      const bounds = e.currentTarget.getBoundingClientRect()
      if (e.target === e.currentTarget && (e.clientX < bounds.left || e.clientX > bounds.right || e.clientY < bounds.top || e.clientY > bounds.bottom)) e.currentTarget.close()
    }}>
      <div className="mx-auto h-1 w-10 rounded-full bg-[var(--border-strong)] md:hidden" />
      {selected && <>
        <header className="flex items-center justify-between gap-2 border-b border-base pb-3">
          <div className="flex min-w-0 items-center gap-2">
            <Avatar name={selected.player.name} url={selected.player.avatarUrl} />
            <div>
              <h2 className="font-bold">{selected.player.name}</h2>
              <div className="flex flex-wrap gap-1">
                {member?.isJudge && <span className="role-tag role-judge">Судья</span>}
                {member?.isParticipant && <span className="role-tag role-player">Участник</span>}
              </div>
            </div>
          </div>
          <form method="dialog"><button className="theme-toggle">Закрыть</button></form>
        </header>
        <div className="grid gap-3 text-xs sm:grid-cols-3">
          <div className="surface-2 rounded p-3"><span className="text-dim">Текущая игра</span><strong className="mt-1 block">{selected.playing || '—'}</strong></div>
          <div className="surface-2 rounded p-3"><span className="text-dim">Пройдено / Ср. оценка</span><strong className="mt-1 block font-mono">{selected.completed} игр · {ratingText(selected.averageRating)}</strong></div>
          <div className="surface-2 rounded p-3"><span className="text-dim">Очки в сезоне</span><strong className="mt-1 block font-mono accent-primary">{selected.points}</strong></div>
        </div>
        <Link to={playerPath(event.slug, selected.player.id)} onClick={() => dialog.current?.close()} className="touch-target inline-flex items-center text-xs text-link underline">Доска игрока</Link>
      </>}
    </dialog>
  </div>
}

function ratingText(rating: number | null) {
  return rating == null ? '—' : `★ ${rating.toFixed(1)}`
}

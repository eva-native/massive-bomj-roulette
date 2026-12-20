import { act, cleanup, fireEvent, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'
import { eventKeys } from '@/api/events'
import { playKeys } from '@/api/play'
import type { EventDetail, EventSettings, FieldView, ItemView, Me, PlayTime, PlayTimeRequest, PlayerView, QueueEntry, SpinResult, StepView, TurnView } from '@/api/types.gen'
import { fakeBackend } from '@/test/fakeBackend'
import { renderApp } from '@/test/renderApp'

const judge: Me = { id: 1, name: 'Судья', avatarUrl: '', isAdmin: true }
const alice: Me = { id: 2, name: 'Алиса', avatarUrl: '', isAdmin: false }

const step = (id: number, kind: string, extra: Partial<StepView> = {}): StepView => ({
  id,
  kind,
  done: false,
  result: '',
  addedBy: '',
  options: [],
  ...extra,
})

function turn(steps: StepView[], extra: Partial<TurnView> = {}): TurnView {
  return {
    id: 10,
    number: 1,
    reason: 'start',
    steps,
    current: steps.find((s) => !s.done) ?? null,
    wheel: null,
    playthrough: null,
    items: [],
    waiting: '',
    ...extra,
  }
}

function view(t: TurnView | null, extra: Partial<PlayerView> = {}): PlayerView {
  return { player: { id: alice.id, name: alice.name, avatarUrl: '' }, canAct: true, turn: t, pocket: [], history: [], points: 0, entries: [], ...extra }
}

const opaaa: ItemView = {
  id: 50,
  defId: 'opaaa',
  name: 'Зарплата',
  concept: 'Получи плюс 4 очка.',
  kind: 'effect',
  placement: 'pending',
  blocked: false,
  status: '',
  note: '',
  fields: [],
  needsConfirm: false,
  confirmed: false,
  rejected: false,
  locked: false,
  useLabel: '',
  canUse: false,
  useHint: '',
}

/** An event where Alice plays and the judge judges. */
function setup(me: Me) {
  const backend = fakeBackend({ me })
  backend.addEvent('lbr', 'ЛБР', judge)
  backend.setMe(alice)
  return backend
}

async function joinAs(backend: ReturnType<typeof setup>, me: Me) {
  // Alice joins through the fake API, then the test switches to `me`.
  await backend.fetch('/api/events/lbr/join', { method: 'POST' })
  backend.setMe(me)
}

describe('new turn steps', () => {
  it('uses the game step supplied by the server after empty item steps were skipped', async () => {
    const backend = setup(alice)
    await joinAs(backend, alice)
    const current = view(turn([step(14, 'spin_game'), step(15, 'play')], {
      wheel: { kind: 'games', sectors: [{ label: 'Portal', weight: 1, defId: '', kind: '' }] },
    }))
    backend.on('GET', /\/players\/2$/, () => current)
    vi.stubGlobal('fetch', backend.fetch)
    renderApp('/e/lbr/play')
    const steps = await screen.findByRole('list', { name: 'Шаги хода' })
    expect(steps).toHaveTextContent('Колесо игр')
    expect(steps).not.toHaveTextContent(/Предметы|Дебаффы|Выбор предмета/)
    await userEvent.setup().click(screen.getByRole('button', { name: 'Крутить колесо' }))
    expect(backend.requests.some(({ url }) => url.endsWith('/steps/14/spin'))).toBe(true)
  })

  it('shows a saved item receipt in place of the next wheel', async () => {
    const backend = setup(alice)
    await joinAs(backend, alice)
    const sector = { label: 'Зарплата', weight: 1, defId: 'opaaa', kind: 'effect' }
    const steps = [step(11, 'spin_items', { done: true, result: sector.label }), step(12, 'spin_items')]
    let current = view(turn(steps, {
      current: null,
      receipt: { spinId: 55, item: sector, concept: 'Получи плюс 4 очка.' },
    }), { canAct: false })
    backend.on('GET', /\/players\/2$/, () => current)
    backend.on('POST', /\/spins\/55\/acknowledge$/, () => (current = view(turn(steps, {
      wheel: { kind: 'items', sectors: [sector] },
    }))))
    vi.stubGlobal('fetch', backend.fetch)
    const user = userEvent.setup()
    renderApp('/e/lbr/play')
    const receipt = await screen.findByRole('region', { name: 'Подтверждение получения' })
    expect(within(receipt).getByText('Зарплата')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: 'Крутить колесо' })).not.toBeInTheDocument()
    await user.click(within(receipt).getByRole('button', { name: 'Получено' }))
    expect(await screen.findByRole('button', { name: 'Крутить колесо' })).toBeEnabled()
    expect(screen.queryByRole('region', { name: 'Подтверждение получения' })).not.toBeInTheDocument()
  })

  it('requires a decision on the Deal and a movie review before gameplay', async () => {
    const backend = setup(alice)
    await joinAs(backend, alice)
    const playthrough = {
      id: 70, gameId: 5, game: 'Portal', hltbHours: 3, basePoints: 8, coverUrl: '', outcome: '', hours: 0,
      rating: null, effects: null, review: '', confirmed: false, points: 0, timerMs: 0,
    }
    const deal = step(13, 'choose_deal', {
      addedBy: 'Сделка с пиксельным дьяволом',
      options: [{ id: 1, label: 'Применить' }, { id: 2, label: 'Отказаться' }],
    })
    const watch = step(14, 'watch_movie', { movie: { id: 2, title: 'Шрек', year: 2001, rating: 8.2, addedBy: 2, addedByName: 'Алиса' } })
    const play = step(15, 'play')
    let current = view(turn([deal, watch, play], { playthrough }))
    backend.on('GET', /\/players\/2$/, () => current)
    backend.on('POST', /\/steps\/13\/choose$/, () => (current = view(turn([{ ...deal, done: true }, watch, play], { playthrough }))))
    backend.on('POST', /\/steps\/14\/watch$/, () => (current = view(turn([{ ...deal, done: true }, { ...watch, done: true }, play], { playthrough }))))
    vi.stubGlobal('fetch', backend.fetch)
    const user = userEvent.setup()
    renderApp('/e/lbr/play')
    expect(await screen.findByText('Portal', { selector: 'strong' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Применить' })).toBeEnabled()
    expect(screen.queryByRole('button', { name: 'Отправить судье' })).not.toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Отказаться' }))

    const movie = await screen.findByRole('region', { name: 'Просмотр фильма' })
    expect(within(movie).getByText('Год: 2001')).toBeInTheDocument()
    expect(within(movie).getByText('Рейтинг: 8.2')).toBeInTheDocument()
    expect(screen.queryByRole('timer')).not.toBeInTheDocument()
    expect(screen.queryByRole('heading', { name: /Карман/ })).not.toBeInTheDocument()
    const submit = within(movie).getByRole('button', { name: 'Просмотрено' })
    expect(submit).toBeDisabled()
    await user.click(within(movie).getByRole('button', { name: '9 — Великолепно' }))
    await user.type(within(movie).getByRole('textbox', { name: 'Отзыв о фильме' }), 'Хороший фильм')
    await user.click(submit)
    expect(await screen.findByRole('timer')).toBeInTheDocument()
    expect(backend.requests.find((r) => r.url.endsWith('/watch'))?.body).toEqual({ rating: 9, review: 'Хороший фильм' })
  })
})

describe('editing own reviews', () => {
  const history = (): PlayerView['history'] => [{ id: 70, gameId: 5, game: 'GTA', hltbHours: 30, basePoints: 39, coverUrl: '', outcome: 'completed', hours: 25, rating: null, effects: null, review: 'Первый обзор', confirmed: true, points: 44, timerMs: 0 }]

  const reviewBoard = (state: 'history' | 'waiting', review = 'Первый обзор'): PlayerView => {
    const pt = { ...history()[0]!, review, confirmed: state === 'history' }
    return state === 'history'
      ? view(null, { history: [pt] })
      : view(turn([step(13, 'play', { done: true })], { playthrough: pt, waiting: 'Итог ждёт подтверждения судьи' }), { canAct: false })
  }

  it('edits the submitted current review while waiting for the judge', async () => {
    const backend = setup(alice)
    await joinAs(backend, alice)
    const current = reviewBoard('waiting')
    backend.on('GET', /\/players\/2$/, () => current)
    backend.on('PATCH', /\/playthroughs\/70\/review$/, (body) => { current.turn!.playthrough!.review = (body as { review: string }).review })
    vi.stubGlobal('fetch', backend.fetch)
    const user = userEvent.setup()
    renderApp('/e/lbr/play')
    expect(within(await screen.findByText('Итог ждёт подтверждения судьи')).queryByRole('link')).not.toBeInTheDocument()
    await screen.findByText('Итог ждёт подтверждения судьи')
    await user.click(screen.getByRole('button', { name: 'Редактировать обзор' }))
    const field = screen.getByRole('textbox', { name: 'Обзор' })
    expect(field).toHaveFocus()
    await user.clear(field)
    await user.type(field, 'Исправлено до подтверждения')
    await user.click(screen.getByRole('button', { name: 'Сохранить' }))
    expect(await screen.findByText('Исправлено до подтверждения')).toBeInTheDocument()
    expect(screen.getByText('Итог ждёт подтверждения судьи')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Редактировать обзор' })).toHaveFocus()
    expect(backend.requests.find((r) => r.method === 'PATCH')?.body).toEqual({ review: 'Исправлено до подтверждения' })
  })

  it('keeps an open review draft when judge confirmation moves the game into history', async () => {
    const backend = setup(alice)
    await joinAs(backend, alice)
    let current = reviewBoard('waiting')
    backend.on('GET', /\/players\/2$/, () => current)
    vi.stubGlobal('fetch', backend.fetch)
    const user = userEvent.setup()
    const { queryClient } = renderApp('/e/lbr/play')
    await user.click(await screen.findByRole('button', { name: 'Редактировать обзор' }))
    const field = screen.getByRole('textbox', { name: 'Обзор' })
    await user.clear(field)
    await user.type(field, 'Продолжаю писать после подтверждения')
    current = reviewBoard('history')
    await act(() => queryClient.setQueryData(playKeys.player('lbr', alice.id), current))
    expect(screen.getByRole('textbox', { name: 'Обзор' })).toBe(field)
    expect(field).toHaveValue('Продолжаю писать после подтверждения')
    expect(field).toHaveFocus()
    expect(screen.getAllByRole('textbox', { name: 'Обзор' })).toHaveLength(1)
  })

  it.each(['this browser', 'another browser'])('keeps the review saved in %s through rejection and a later draft reload', async (editor) => {
    const backend = setup(alice)
    await joinAs(backend, alice)
    let current = reviewBoard('waiting')
    backend.on('GET', /\/players\/2$/, () => current)
    backend.on('PATCH', /\/playthroughs\/70\/review$/, (body) => { current.turn!.playthrough!.review = (body as { review: string }).review })
    backend.on('POST', /\/steps\/13\/finish$/, (body) => {
      current = reviewBoard('waiting', (body as { review: string }).review)
      return current
    })
    localStorage.setItem('mbr:finish:lbr:70', JSON.stringify({ outcome: 'completed', time: { h: '25', m: '', s: '' }, proof: 'https://proof.test', review: 'Первый обзор' }))
    vi.stubGlobal('fetch', backend.fetch)
    const user = userEvent.setup()
    const { router, queryClient } = renderApp('/e/lbr/play')
    await screen.findByRole('button', { name: 'Редактировать обзор' })
    if (editor === 'this browser') {
      await user.click(screen.getByRole('button', { name: 'Редактировать обзор' }))
      await user.clear(screen.getByRole('textbox', { name: 'Обзор' }))
      await user.type(screen.getByRole('textbox', { name: 'Обзор' }), 'Сохранённая правка')
      await user.click(screen.getByRole('button', { name: 'Сохранить' }))
      await screen.findByText('Сохранённая правка')
    }
    const pt = { ...current.turn!.playthrough!, outcome: '', hours: 0, review: 'Сохранённая правка', rejected: true }
    current = view(turn([step(13, 'play')], { playthrough: pt }))
    await act(() => queryClient.invalidateQueries({ queryKey: playKeys.player('lbr', alice.id) }))
    const field = await screen.findByRole('textbox', { name: 'Обзор' })
    expect(field).toHaveValue('Сохранённая правка')
    expect(screen.getByLabelText('Время прохождения: часы')).toHaveValue('25')
    expect(screen.queryByLabelText(/Доказательство/)).not.toBeInTheDocument()
    await user.type(field, ' и новый черновик')
    await act(() => router.navigate('/e/lbr/games'))
    await act(() => router.navigate('/e/lbr/play'))
    expect(await screen.findByRole('textbox', { name: 'Обзор' })).toHaveValue('Сохранённая правка и новый черновик')
    await user.click(screen.getByRole('button', { name: '9 — Великолепно' }))
    await user.click(screen.getByRole('button', { name: 'Отправить судье' }))
    await screen.findByText('Итог ждёт подтверждения судьи')
    expect(backend.requests.find((r) => r.url.endsWith('/finish'))?.body).toEqual({ outcome: 'completed', hours: 25, review: 'Сохранённая правка и новый черновик', rating: 9 })
    // A second rejection can return to the same review used as the first baseline.
    current = view(turn([step(13, 'play')], { playthrough: pt }))
    await act(() => queryClient.invalidateQueries({ queryKey: playKeys.player('lbr', alice.id) }))
    expect(await screen.findByRole('textbox', { name: 'Обзор' })).toHaveValue('Сохранённая правка')
  })

  it.each(['history', 'waiting'] as const)('resets the %s review editor when cached events share a playthrough ID', async (state) => {
    const backend = setup(alice)
    await joinAs(backend, alice)
    backend.addEvent('other', 'Другой ивент', judge)
    await backend.fetch('/api/events/other/join', { method: 'POST' })
    const first = reviewBoard(state, 'Обзор первого ивента')
    const second = reviewBoard(state, 'Обзор второго ивента')
    backend.on('GET', /\/lbr\/players\/2$/, () => first)
    backend.on('GET', /\/other\/players\/2$/, () => second)
    backend.on('PATCH', /\/other\/playthroughs\/70\/review$/, (body) => {
      const pt = second.turn?.playthrough ?? second.history[0]!
      pt.review = (body as { review: string }).review
    })
    vi.stubGlobal('fetch', backend.fetch)
    const user = userEvent.setup()
    const { router, queryClient } = renderApp('/e/lbr/play')
    await user.click(await screen.findByRole('button', { name: 'Редактировать обзор' }))
    await user.clear(screen.getByRole('textbox', { name: 'Обзор' }))
    await user.type(screen.getByRole('textbox', { name: 'Обзор' }), 'Черновик только для первого ивента')
    // Cached data keeps the board and its event-local history IDs mounted.
    queryClient.setQueryData(eventKeys.detail('other'), await (await backend.fetch('/api/events/other')).json())
    queryClient.setQueryData(playKeys.player('other', alice.id), structuredClone(second))
    await act(() => router.navigate('/e/other/play'))
    expect(screen.queryByRole('textbox', { name: 'Обзор' })).not.toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Редактировать обзор' }))
    const field = screen.getByRole('textbox', { name: 'Обзор' })
    expect(field).toHaveValue('Обзор второго ивента')
    await user.clear(field)
    await user.type(field, 'Исправленный обзор второго ивента')
    await user.click(screen.getByRole('button', { name: 'Сохранить' }))
    expect(await screen.findByText('Исправленный обзор второго ивента', { selector: 'p' })).toBeInTheDocument()
    const patches = backend.requests.filter((r) => r.method === 'PATCH')
    expect(patches).toEqual([{ method: 'PATCH', url: '/api/events/other/playthroughs/70/review', body: { review: 'Исправленный обзор второго ивента' } }])
    expect((first.turn?.playthrough ?? first.history[0]!).review).toBe('Обзор первого ивента')
  })

  it('edits only the review, refreshes the history and returns focus to the trigger', async () => {
    const backend = setup(alice)
    await joinAs(backend, alice)
    const past = history()
    backend.on('GET', /\/players\/2$/, () => view(null, { history: past }))
    backend.on('PATCH', /\/playthroughs\/70\/review$/, (body) => { past[0]!.review = (body as { review: string }).review })
    vi.stubGlobal('fetch', backend.fetch)
    const user = userEvent.setup()
    renderApp('/e/lbr/play')
    await user.click(await screen.findByRole('button', { name: 'Редактировать обзор' }))
    const field = screen.getByRole('textbox', { name: 'Обзор' })
    expect(field).toHaveFocus()
    await user.clear(field)
    expect(screen.getByRole('button', { name: 'Сохранить' })).toBeDisabled()
    await user.type(field, 'Новый обзор')
    await user.click(screen.getByRole('button', { name: 'Сохранить' }))
    expect(await screen.findByText('Новый обзор')).toBeInTheDocument()
    expect(backend.requests.find((r) => r.method === 'PATCH')?.body).toEqual({ review: 'Новый обзор' })
    expect(screen.getByRole('button', { name: 'Редактировать обзор' })).toHaveFocus()
    await user.click(screen.getByRole('button', { name: 'Редактировать обзор' }))
    await user.type(screen.getByRole('textbox', { name: 'Обзор' }), ' не сохранять')
    await user.keyboard('{Escape}')
    await user.click(screen.getByRole('button', { name: 'Редактировать обзор' }))
    expect(screen.getByRole('textbox', { name: 'Обзор' })).toHaveValue('Новый обзор')
  })

  it('keeps the draft after a failed save', async () => {
    const backend = setup(alice)
    await joinAs(backend, alice)
    backend.on('GET', /\/players\/2$/, () => view(null, { history: history() }))
    vi.stubGlobal('fetch', async (input: RequestInfo | URL, init?: RequestInit) => {
      if (init?.method === 'PATCH') return new Response(JSON.stringify({ error: 'Попробуйте снова' }), { status: 500 })
      return backend.fetch(input, init)
    })
    const user = userEvent.setup()
    renderApp('/e/lbr/play')
    await user.click(await screen.findByRole('button', { name: 'Редактировать обзор' }))
    await user.clear(screen.getByRole('textbox', { name: 'Обзор' }))
    await user.type(screen.getByRole('textbox', { name: 'Обзор' }), 'Черновик')
    await user.click(screen.getByRole('button', { name: 'Сохранить' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('Попробуйте снова')
    expect(screen.getByRole('textbox', { name: 'Обзор' })).toHaveValue('Черновик')
  })

  it.each(['history', 'waiting'] as const)('does not offer %s review editing on another player’s board or after the event ends', async (state) => {
    const backend = setup(alice)
    await joinAs(backend, alice)
    backend.on('GET', /\/players\/3$/, () => ({ ...reviewBoard(state), player: { id: 3, name: 'Боб', avatarUrl: '' } }))
    backend.on('GET', /\/players\/2$/, () => reviewBoard(state))
    vi.stubGlobal('fetch', backend.fetch)
    const { router, queryClient } = renderApp('/e/lbr/players/3')
    await screen.findByText('Первый обзор')
    expect(screen.queryByRole('button', { name: 'Редактировать обзор' })).not.toBeInTheDocument()
    queryClient.setQueryData(eventKeys.detail('lbr'), (ev: { status: string } | undefined) => ({ ...ev, status: 'finished' }))
    await act(() => router.navigate('/e/lbr/play'))
    await screen.findByText('Ивент завершён — итоги заморожены.')
    expect(screen.queryByRole('button', { name: 'Редактировать обзор' })).not.toBeInTheDocument()
  })
})

it.each<{ settings: Partial<EventSettings>; hint: string }>([
  { settings: {}, hint: 'Вы можете добавить подходящую игру в пул.' },
  { settings: { judgeGameSubmissions: true }, hint: 'Игры в пул вносит судья от имени участников.' },
  { settings: { gameSubmissionDeadline: '2020-01-01' }, hint: 'Срок приёма игр истёк.' },
  { settings: { maxGamesPerMember: 1 }, hint: 'Вы достигли лимита добавленных игр.' },
])('links an empty game wheel to the pool and explains submission access: $hint', async ({ settings, hint }) => {
  const backend = setup(alice)
  await joinAs(backend, alice)
  const event: EventDetail = await (await backend.fetch('/api/events/lbr')).json()
  await backend.fetch('/api/events/lbr/games', { method: 'POST', body: JSON.stringify({ title: 'Portal', hltbHours: 3, rating: 90, year: 2007, specialKey: '', coverUrl: '' }) })
  await backend.fetch('/api/events/lbr', { method: 'PATCH', body: JSON.stringify({ settings: { ...event.settings, ...settings } }) })
  backend.on('GET', /\/players\/2$/, () => view(turn([step(11, 'spin_game')], { waiting: 'Колесо игр пустое: добавьте игры в пул' })))
  vi.stubGlobal('fetch', backend.fetch)
  renderApp('/e/lbr/play')

  const link = await screen.findByRole('link', { name: 'Открыть пул игр' })
  expect(link).toHaveAttribute('href', '/e/lbr/games')
  await vi.waitFor(() => expect(link.closest('[role="status"]')).toHaveTextContent(hint))
})

describe('my turn', () => {
  it('shows the catalogue rating of the game drawn from a private pool', async () => {
    const backend = setup(alice)
    await joinAs(backend, alice)
    backend.on('GET', /\/games$/, () => [])
    backend.on('GET', /\/players\/2$/, () => view(turn([step(13, 'play')], {
      playthrough: {
        id: 70, gameId: 5, game: 'Выпавшая игра', hltbHours: 9, basePoints: 11,
        coverUrl: '', catalogRating: 90, outcome: '', hours: 0, rating: null,
        effects: null, review: '', confirmed: false, points: 0, timerMs: 0,
      },
    })))
    vi.stubGlobal('fetch', backend.fetch)
    renderApp('/e/lbr/play')

    const game = (await screen.findByRole('heading', { name: 'Выпавшая игра' })).closest('section')!
    expect(within(game).getByText('★ 9.0')).toBeInTheDocument()
  })

  it('submits the selected item from the wheel choices', async () => {
    const backend = setup(alice)
    await joinAs(backend, alice)
    const current = view(turn([step(11, 'choose_item', { options: [{ id: 7, label: 'Хайскор' }] })]))
    const choose = vi.fn(() => view(turn([step(12, 'spin_game')])))
    backend.on('GET', /\/players\/2$/, () => current)
    backend.on('POST', /\/steps\/11\/choose$/, (body) => {
      expect(body).toEqual({ choice: 7 })
      return choose()
    })
    vi.stubGlobal('fetch', backend.fetch)
    const user = userEvent.setup()
    renderApp('/e/lbr/play')
    await user.click(await screen.findByRole('button', { name: 'Хайскор' }))
    expect(choose).toHaveBeenCalledOnce()
  })

  it('spins the wheel, animates to the server result and shows the next step', async () => {
    const backend = setup(alice)
    await joinAs(backend, alice)
    const wheel = { kind: 'items', sectors: [{ label: 'Зарплата', weight: 1, kind: 'effect', defId: 'opaaa' }, { label: 'Парашют', weight: 3, kind: 'bonus', defId: 'parachute' }] }
    let current = view(turn([step(11, 'spin_items'), step(12, 'spin_game'), step(13, 'play')], {
      wheel: { ...wheel, sectors: wheel.sectors.map((sector) => ({ ...sector, label: 'Старый снимок' })) },
    }))
    const after = view(turn([step(11, 'spin_items', { done: true, result: 'Зарплата' }), step(12, 'spin_game'), step(13, 'play')], { items: [opaaa] }))
    backend.on('GET', /\/players\/2$/, () => current)
    backend.on('POST', /\/steps\/11\/spin$/, () => {
      current = after
      return { wheel, result: 0, label: 'Зарплата', view: after } satisfies SpinResult
    })
    vi.stubGlobal('fetch', backend.fetch)
    const user = userEvent.setup()
    const { queryClient } = renderApp('/e/lbr/play')

    await user.click(await screen.findByRole('button', { name: 'Крутить колесо' }))
    expect(await screen.findByText('Крутится…')).toBeInTheDocument()
    const rotor = screen.getByTestId('wheel-rotor')
    const ticker = screen.getByTestId('wheel-ticker')
    rotor.style.transform = 'matrix(0.5, -0.866, 0.866, 0.5, 0, 0)' // 60° under the pointer
    await vi.waitFor(() => expect(ticker).toHaveTextContent('Зарплата'))
    rotor.style.transform = 'matrix(-0.5, -0.866, 0.866, -0.5, 0, 0)' // 120°, inside the heavier sector
    await vi.waitFor(() => expect(ticker).toHaveTextContent('Парашют'))
    // A live refetch in the middle of the spin does not give the result away.
    await act(() => queryClient.invalidateQueries())
    await act(() => new Promise((r) => setTimeout(r, 50))) // let the new data render
    expect(screen.queryByText('Уже выпало: Зарплата')).not.toBeInTheDocument()
    // jsdom has no CSS animations: end the spin by hand.
    fireEvent.animationEnd(screen.getByTestId('wheel-rotor'))

    expect(await screen.findByText('Выпало: Зарплата')).toHaveFocus()
    expect(screen.queryByTestId('wheel-ticker')).not.toBeInTheDocument()
    expect(screen.getByText('Выпало: Зарплата')).toHaveRole('status') // the page has another status region: the connection notice
    expect(screen.getByText('Уже выпало: Зарплата')).toBeInTheDocument()
    expect(screen.getByRole('heading', { name: 'Зарплата' })).toBeInTheDocument() // the item on the game
  })

  it('puts the spin button right under the wheel and says the spin is on its way', async () => {
    const backend = setup(alice)
    await joinAs(backend, alice)
    const wheel = { kind: 'items', sectors: [{ label: 'Зарплата', weight: 1, kind: 'effect', defId: 'opaaa' }, { label: 'Парашют', weight: 1, kind: 'bonus', defId: 'parachute' }] }
    const current = view(turn([step(11, 'spin_items'), step(12, 'spin_game'), step(13, 'play')], { wheel }))
    backend.on('GET', /\/players\/2$/, () => current)
    backend.on('POST', /\/steps\/11\/spin$/, () => ({ wheel, result: 0, label: 'Зарплата', view: current }) satisfies SpinResult)
    let answer = () => {}
    const answered = new Promise<void>((r) => (answer = r))
    vi.stubGlobal('fetch', async (input: RequestInfo | URL, init?: RequestInit) => {
      if (String(input).endsWith('/spin')) await answered // the server is slow to answer
      return backend.fetch(input, init)
    })
    const user = userEvent.setup()
    renderApp('/e/lbr/play')

    const button = await screen.findByRole('button', { name: 'Крутить колесо' })
    expect(screen.getByTestId('wheel-rotor').compareDocumentPosition(button) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy()
    // The board's wheel is the big one (the overlay keeps 320 px, see overlay.test.tsx).
    expect(screen.getByRole('img', { name: /^Колесо предметов/ }).parentElement).toHaveClass('max-w-[420px]')
    await user.click(button)
    expect(screen.getByRole('button', { name: 'Крутим…' })).toBeDisabled()

    answer()
    expect(await screen.findByText('Крутится…')).toBeInTheDocument()
  })

  it('shows server weights without letting a player change the pool', async () => {
    const backend = setup(alice)
    await joinAs(backend, alice)
    const wheel = { kind: 'items', sectors: [
      { label: 'Зарплата', weight: 3, kind: 'effect', defId: 'opaaa' },
      { label: 'Парашют', weight: 1, kind: 'bonus', defId: 'parachute' },
    ] }
    const current = view(turn([step(11, 'spin_items')], { wheel }))
    backend.on('GET', /\/players\/2$/, () => current)
    backend.on('POST', /\/steps\/11\/spin$/, () => ({ wheel, result: 0, label: 'Зарплата', view: current }))
    vi.stubGlobal('fetch', backend.fetch)
    const user = userEvent.setup()
    renderApp('/e/lbr/play')

    expect((await screen.findByText('75%')).closest('li')).toHaveTextContent('Зарплата')
    expect(screen.getByText('25%').closest('li')).toHaveTextContent('Парашют')
    expect(screen.queryByRole('button', { name: /бан|перемешать|реролл/i })).not.toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Крутить колесо' }))
    await screen.findByText('Крутится…')
    expect(backend.requests.filter(({ url }) => url.endsWith('/steps/11/spin'))).toHaveLength(1)
  })

  it('places active effects before the outcome and the pocket below it', async () => {
    const backend = setup(alice)
    await joinAs(backend, alice)
    const playing = turn([step(11, 'spin_items', { done: true }), step(12, 'spin_game', { done: true }), step(13, 'play')], {
      playthrough: { id: 70, gameId: 5, game: 'GTA San Andreas', hltbHours: 30, basePoints: 39, coverUrl: '', outcome: '', hours: 0, rating: null, effects: null, review: '', confirmed: false, points: 0, timerMs: 0 },
      items: [opaaa],
    })
    backend.on('GET', /\/players\/2$/, () => view(playing, { pocket: [{ ...opaaa, id: 51, name: 'Парашют', kind: 'bonus', placement: 'pocket' }] }))
    vi.stubGlobal('fetch', backend.fetch)
    renderApp('/e/lbr/play')

    const game = await screen.findByRole('heading', { name: 'GTA San Andreas' })
    // The nearest ancestor with an order-N class (not "border-…", which contains "order-").
    const block = (el: Element) => {
      let at: Element | null = el
      while (at && ![...at.classList].some((c) => /^order-\d$/.test(c))) at = at.parentElement
      return at!
    }
    // One column below 1024 px: game, the items on it, the form, the pocket.
    expect(block(game)).toHaveClass('order-1')
    const effects = screen.getByRole('heading', { name: 'Действующие на игру эффекты' })
    expect(block(effects)).toHaveClass('order-2')
    expect(block(effects).parentElement).toBe(block(game).parentElement)
    expect(block(screen.getByRole('button', { name: 'Отправить судье' }))).toHaveClass('order-3')
    expect(block(screen.getByRole('heading', { name: /Карман/ }))).toHaveClass('order-4')
    expect(block(screen.getByRole('heading', { name: 'История пройденных игр' }))).toHaveClass('order-5')
  })

  it('moves to play after a real game spin and only rerolls from the pocket', async () => {
    const backend = setup(alice)
    await joinAs(backend, alice)
    localStorage.setItem('mbr:ui:practice:lbr:2', JSON.stringify({
      game: { id: 'preview', title: 'Пробная игра', hltbHours: 4, basePoints: 5, rating: 90, coverUrl: '' }, history: [],
    }))
    const wheel = { kind: 'games', sectors: [{ label: 'Зачётная игра', weight: 1, defId: '', kind: '' }] }
    const before = view(turn([step(12, 'spin_game'), step(13, 'play')], { wheel }))
    let current = before
    backend.on('GET', /\/players\/2$/, () => current)
    const after = view(turn([step(12, 'spin_game', { done: true, result: 'Зачётная игра' }), step(13, 'play')], {
      playthrough: { id: 70, gameId: 5, game: 'Зачётная игра', hltbHours: 6, basePoints: 10, coverUrl: '', outcome: '', hours: 0, rating: null, effects: null, review: '', confirmed: false, points: 0, timerMs: 0 },
    }), { pocket: [{ ...opaaa, id: 51, defId: 'reroll', name: 'Реролл', kind: 'bonus', placement: 'pocket', useLabel: 'Перекрутить', canUse: true }] })
    backend.on('POST', /\/steps\/12\/spin$/, () => ({ wheel, result: 0, label: 'Зачётная игра', view: current = after }))
    backend.on('POST', /\/items\/51\/use$/, () => (current = before))
    vi.stubGlobal('fetch', backend.fetch)
    const user = userEvent.setup()
    renderApp('/e/lbr/play')

    const phases = await screen.findByRole('list', { name: 'Фазы хода' })
    expect(within(phases).getByText('1. Крутка колеса')).toHaveAttribute('aria-current', 'step')
    expect(within(phases).queryByRole('button')).not.toBeInTheDocument()
    expect(screen.queryByText('Пробная игра')).not.toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Крутить колесо' }))
    await screen.findByText('Крутится…')
    expect(within(phases).getByText('1. Крутка колеса')).toHaveAttribute('aria-current', 'step')
    fireEvent.animationEnd(screen.getByTestId('wheel-rotor'))
    expect(await screen.findByRole('heading', { name: 'Зачётная игра' })).toBeVisible()
    expect(within(phases).getByText('2. Прохождение').closest('li')).toHaveAttribute('aria-current', 'step')
    expect(screen.getByRole('button', { name: 'Отправить судье' })).toBeInTheDocument()
    const pocket = screen.getByRole('heading', { name: /Карман/ }).closest('section')!
    await user.click(within(pocket).getByRole('button', { name: 'Перекрутить' }))
    expect(await screen.findByRole('button', { name: 'Крутить колесо' })).toBeEnabled()
    expect(screen.queryByRole('button', { name: 'Перекрутить' })).not.toBeInTheDocument()
    expect(backend.requests.filter(({ url }) => url.endsWith('/spin'))).toHaveLength(1)
  })

  it('sends the outcome of the game to the judge', async () => {
    const backend = setup(alice)
    await joinAs(backend, alice)
    const playing = turn([step(11, 'spin_items', { done: true }), step(12, 'spin_game', { done: true }), step(13, 'play')], {
      playthrough: { id: 70, gameId: 5, game: 'GTA San Andreas', hltbHours: 30, basePoints: 39, coverUrl: '', outcome: '', hours: 0, rating: null, effects: null, review: '', confirmed: false, points: 0, timerMs: 0, preview: { dropped: -19, completedAtHltb: 44 } },
    })
    let current = view(playing)
    backend.on('GET', /\/players\/2$/, () => current)
    backend.on('POST', /\/steps\/13\/finish$/, () => {
      current = view({ ...playing, current: null, waiting: 'Итог ждёт подтверждения судьи' })
      return current
    })
    vi.stubGlobal('fetch', backend.fetch)
    const user = userEvent.setup()
    renderApp('/e/lbr/play')

    expect(await screen.findByRole('heading', { name: 'GTA San Andreas' })).toBeInTheDocument()
    const send = screen.getByRole('button', { name: 'Отправить судье' })
    expect(send).toBeDisabled() // hours are required for a completed game
    // The form says why, and marks what is required.
    expect(send).toHaveAccessibleDescription('Чтобы отправить: укажите время прохождения · поставьте оценку игре · напишите обзор')
    expect(screen.getByRole('group', { name: 'Время прохождения' })).toHaveTextContent('обязательно')
    // Only digits can be typed in (issue #3).
    await user.type(screen.getByLabelText('Время прохождения: часы'), 'abc25ч')
    expect(screen.getByLabelText('Время прохождения: часы')).toHaveValue('25')
    await user.type(screen.getByLabelText('Время прохождения: минуты'), '30')
    expect(screen.queryByLabelText(/Доказательство/)).not.toBeInTheDocument()
    expect(send).toBeDisabled() // a review is required for a completed or dropped game
    expect(send).toHaveAccessibleDescription('Чтобы отправить: поставьте оценку игре · напишите обзор')
    const review = screen.getByRole('textbox', { name: 'Обзор' })
    expect(review).toBeRequired()
    const outcome = screen.getByRole('radiogroup', { name: 'Итог' })
    // Each outcome says what it leads to before it is chosen.
    // With the points the server scored for each (the engine on a copy of the event, items included).
    expect(within(outcome).getByRole('radio', { name: 'Дропнул' })).toHaveAccessibleDescription(/^−19 очков .+ от 1 до 3 круток дебаффов/)
    expect(within(outcome).getByRole('radio', { name: 'Прошёл' })).toHaveAccessibleDescription(/^\+44 очка при прохождении за HLTB База, скорость, возможный рекорд/)
    expect(within(outcome).getByRole('radio', { name: 'Тех. дроп' })).toHaveAccessibleDescription(/^0 очков /)
    await user.click(within(outcome).getByRole('radio', { name: 'Тех. дроп' }))
    expect(review).not.toBeRequired() // but not for a technical drop
    expect(send).toBeEnabled()
    await user.click(within(outcome).getByText('Прошёл')) // the whole card is the choice
    await user.click(screen.getByRole('button', { name: '9 — Великолепно' }))
    expect(screen.getByText('9 / 10 — Великолепно')).toBeInTheDocument()
    await user.type(review, 'Классика')
    expect(screen.queryByText(/^Чтобы отправить/)).not.toBeInTheDocument()
    await user.click(send)

    expect(await screen.findByText('Итог ждёт подтверждения судьи')).toHaveFocus()
    const post = backend.requests.find((r) => r.url.endsWith('/finish'))
    expect(post?.body).toEqual({ outcome: 'completed', hours: 25.5, review: 'Классика', rating: 9 })
  })

  it('keeps the outcome form through a rejection, until the judge confirms', async () => {
    const backend = setup(alice)
    await joinAs(backend, alice)
    const pt = { id: 70, gameId: 5, game: 'GTA San Andreas', hltbHours: 30, basePoints: 39, coverUrl: '', outcome: '', hours: 0, rating: null, effects: null, review: '', confirmed: false, points: 0, timerMs: 0 }
    const playing = turn([step(11, 'spin_items', { done: true }), step(12, 'spin_game', { done: true }), step(13, 'play')], { playthrough: pt })
    let current = view(playing)
    backend.on('GET', /\/players\/2$/, () => current)
    backend.on('POST', /\/steps\/13\/finish$/, () => (current = view({ ...playing, current: null, waiting: 'Итог ждёт подтверждения судьи' })))
    vi.stubGlobal('fetch', backend.fetch)
    const user = userEvent.setup()
    const { queryClient } = renderApp('/e/lbr/play')

    await user.type(await screen.findByLabelText('Время прохождения: часы'), '25')
    await user.click(screen.getByRole('button', { name: '10 — Шедевр' }))
    await user.type(screen.getByRole('textbox', { name: 'Обзор' }), 'Классика')
    await user.click(screen.getByRole('button', { name: 'Отправить судье' }))
    expect(await screen.findByText('Итог ждёт подтверждения судьи')).toBeInTheDocument()

    // The judge rejects: the game is played again, and the form has what was sent.
    current = view(playing)
    await act(() => queryClient.invalidateQueries())
    expect(await screen.findByRole('textbox', { name: 'Обзор' })).toHaveValue('Классика')
    expect(screen.getByLabelText('Время прохождения: часы')).toHaveValue('25')
    expect(screen.getByRole('button', { name: '10 — Шедевр' })).toHaveAttribute('aria-pressed', 'true')
    expect(localStorage.getItem('mbr:finish:lbr:70')).not.toBeNull()

    // The judge confirms: the game goes to the history, and the draft is gone.
    current = view(turn([step(21, 'spin_items')], { id: 20, number: 2 }), { history: [{ ...pt, outcome: 'completed', hours: 25, confirmed: true }] })
    await act(() => queryClient.invalidateQueries())
    await vi.waitFor(() => expect(localStorage.getItem('mbr:finish:lbr:70')).toBeNull())
  })

  it('keeps drafts and timers separate when cached events share a playthrough ID', async () => {
    const backend = setup(alice)
    await joinAs(backend, alice)
    backend.addEvent('other', 'Другой ивент', judge)
    await backend.fetch('/api/events/other/join', { method: 'POST' })
    const playing = turn([step(13, 'play')], {
      playthrough: { id: 70, gameId: 5, game: 'GTA San Andreas', hltbHours: 30, basePoints: 39, coverUrl: '', outcome: '', hours: 0, rating: null, effects: null, review: '', confirmed: false, points: 0, timerMs: 0 },
    })
    backend.on('GET', /\/players\/2$/, () => view(playing))
    vi.stubGlobal('fetch', backend.fetch)
    const drafts = {
      lbr: { outcome: 'completed', time: { h: '25', m: '', s: '' }, proof: 'https://example.com/a', review: 'Обзор А' },
      other: { outcome: 'dropped', time: { h: '10', m: '30', s: '' }, proof: 'https://example.com/b', review: 'Обзор Б' },
    }
    for (const [slug, draft] of Object.entries(drafts)) {
      localStorage.setItem(`mbr:finish:${slug}:70`, JSON.stringify(draft))
      localStorage.setItem(`mbr:timer:${slug}:70`, JSON.stringify({ elapsedMs: slug === 'lbr' ? 3600000 : 7200000, startedAt: null }))
    }
    const { router, queryClient } = renderApp('/e/lbr/play')
    expect(await screen.findByRole('textbox', { name: 'Обзор' })).toHaveValue('Обзор А')
    // Populate the destination's cache so navigation keeps the board mounted.
    queryClient.setQueryData(eventKeys.detail('other'), await (await backend.fetch('/api/events/other')).json())
    queryClient.setQueryData(playKeys.player('other', alice.id), view(playing))
    await act(() => router.navigate('/e/other/play'))
    expect(await screen.findByRole('textbox', { name: 'Обзор' })).toHaveValue('Обзор Б')
    expect(screen.getByLabelText('Время прохождения: часы')).toHaveValue('10')
    expect(screen.getByLabelText('Время прохождения: минуты')).toHaveValue('30')
    expect(screen.queryByLabelText(/Доказательство/)).not.toBeInTheDocument()
    expect(screen.getByRole('radio', { name: 'Дропнул' })).toBeChecked()
    expect(screen.getByRole('timer')).toHaveTextContent('2:00:00')
    for (const [slug, { outcome, time, review }] of Object.entries(drafts)) {
      expect(JSON.parse(localStorage.getItem(`mbr:finish:${slug}:70`)!)).toEqual({ outcome, time, review })
    }
    await act(() => router.navigate('/e/lbr/play'))
    expect(await screen.findByRole('textbox', { name: 'Обзор' })).toHaveValue('Обзор А')
    expect(screen.getByRole('timer')).toHaveTextContent('1:00:00')
  })

  it('asks before sending a drop, with what it costs', async () => {
    const backend = setup(alice)
    await joinAs(backend, alice)
    const playing = turn([step(11, 'spin_items', { done: true }), step(12, 'spin_game', { done: true }), step(13, 'play')], {
      playthrough: { id: 70, gameId: 5, game: 'GTA San Andreas', hltbHours: 30, basePoints: 39, coverUrl: '', outcome: '', hours: 0, rating: null, effects: null, review: '', confirmed: false, points: 0, timerMs: 0, preview: { dropped: -19, completedAtHltb: 44 } },
    })
    let current = view(playing)
    backend.on('GET', /\/players\/2$/, () => current)
    backend.on('POST', /\/steps\/13\/finish$/, () => (current = view({ ...playing, current: null, waiting: 'Итог ждёт подтверждения судьи' })))
    const ask = vi.fn(() => false)
    vi.stubGlobal('confirm', ask)
    let answer = () => {}
    const answered = new Promise<void>((r) => (answer = r))
    vi.stubGlobal('fetch', async (input: RequestInfo | URL, init?: RequestInit) => {
      if (String(input).endsWith('/finish')) await answered // the server is slow to answer
      return backend.fetch(input, init)
    })
    const user = userEvent.setup()
    renderApp('/e/lbr/play')

    await user.click(await screen.findByRole('radio', { name: 'Дропнул' }))
    await user.type(screen.getByLabelText('Время прохождения: часы'), '10')
    await user.type(screen.getByRole('textbox', { name: 'Обзор' }), 'Не моё')
    await user.click(screen.getByRole('button', { name: '9 — Великолепно' }))
    await user.click(screen.getByRole('button', { name: 'Отправить судье' }))
    expect(ask).toHaveBeenCalledWith('Дроп: −19 очков. После подтверждения судьёй — 2 крутки дебаффов. Отправить итог?')
    expect(backend.requests.some((r) => r.url.endsWith('/finish'))).toBe(false) // declined: nothing sent

    ask.mockReturnValue(true)
    await user.click(screen.getByRole('button', { name: 'Отправить судье' }))
    expect(await screen.findByRole('button', { name: 'Отправка…' })).toBeDisabled() // the click is seen at once
    answer()
    expect(await screen.findByText('Итог ждёт подтверждения судьи')).toBeInTheDocument()
  })

  it('keeps the running session in the browser and adds it to the saved time', async () => {
    const backend = setup(alice)
    await joinAs(backend, alice)
    const playing = turn([step(11, 'spin_items', { done: true }), step(12, 'spin_game', { done: true }), step(13, 'play')], {
      playthrough: { id: 70, gameId: 5, game: 'GTA San Andreas', hltbHours: 30, basePoints: 39, coverUrl: '', outcome: '', hours: 0, rating: null, effects: null, review: '', confirmed: false, points: 0, timerMs: 0 },
    })
    backend.on('GET', /\/players\/2$/, () => view(playing))
    let saved: PlayTime = { playthrough: 70, totalMs: 3600_000, canEdit: true }
    backend.on('GET', /\/players\/2\/playtime$/, () => saved)
    backend.on('POST', /\/players\/2\/playtime$/, (body) => {
      const req = body as PlayTimeRequest
      saved = { ...saved, totalMs: req.setMs ?? saved.totalMs + req.addMs }
      return saved
    })
    // A paused session from an earlier visit.
    localStorage.setItem('mbr:timer:lbr:70', JSON.stringify({ elapsedMs: (90 * 60 + 5) * 1000, startedAt: null }))
    vi.stubGlobal('fetch', backend.fetch)
    const user = userEvent.setup()
    renderApp('/e/lbr/play')

    expect(await screen.findByRole('timer')).toHaveTextContent('1:30:05')
    const panel = screen.getByRole('region', { name: 'Таймер сессии' })
    // One name per number: the session over the clock, the saved time, and the two added up.
    expect(within(panel).getByRole('timer', { name: 'Текущая сессия' })).toBeInTheDocument()
    expect(await within(panel).findByText('Итого по игре:')).toBeInTheDocument()
    expect(within(panel).getByText('Итого по игре:').parentElement).toHaveTextContent('2 ч 30 мин 5 с') // saved hour + current session

    await user.click(within(panel).getByRole('button', { name: 'В итог' }))
    expect(screen.getByLabelText('Время прохождения: часы')).toHaveValue('1')
    await user.click(screen.getByRole('button', { name: 'Подставить итого: 2 ч 30 мин 5 с' }))
    expect(screen.getByLabelText('Время прохождения: часы')).toHaveValue('2')
    expect(screen.getByLabelText('Время прохождения: минуты')).toHaveValue('30')
    expect(screen.getByLabelText('Время прохождения: секунды')).toHaveValue('5')

    await user.click(screen.getByRole('button', { name: 'Сохранить сессию' }))
    expect(await screen.findByRole('timer')).toHaveTextContent('0:00:00')
    expect(backend.requests.find((r) => r.method === 'POST' && r.url.endsWith('/playtime'))?.body).toEqual({ addMs: 5405_000, setMs: null })
    expect(localStorage.getItem('mbr:timer:lbr:70')).toBeNull()
    expect(within(panel).getByText('Сохранено:').parentElement).toHaveTextContent('2 ч 30 мин 5 с')

    // The saved total can be corrected.
    await user.click(within(panel).getByRole('button', { name: 'Изменить сохранённое' }))
    const hours = within(panel).getByLabelText('Сохранено: часы')
    await user.clear(hours)
    await user.type(hours, '3')
    await user.click(within(panel).getByRole('button', { name: 'Сохранить' }))
    await vi.waitFor(() => expect(within(panel).getByText('Сохранено:').parentElement).toHaveTextContent('3 ч 30 мин 5 с'))
    expect(backend.requests.filter((r) => r.url.endsWith('/playtime') && r.method === 'POST').at(-1)?.body).toEqual({ addMs: 0, setMs: 12605_000 })
  })



  it('locks item fields once they are sent to the judge', async () => {
    const backend = setup(alice)
    await joinAs(backend, alice)
    const wonField: FieldView = { name: 'won', label: 'Победа', type: 'bool', by: 'player', optional: false, value: null }
    const duel: ItemView = {
      ...opaaa,
      id: 51,
      defId: 'sto_k_odnomu',
      name: 'Ставка на слово',
      concept: 'Вызови человека на поединок.',
      needsConfirm: true,
      fields: [wonField],
    }
    const playing = (it: ItemView) =>
      view(turn([step(11, 'spin_items', { done: true }), step(12, 'spin_game', { done: true }), step(13, 'play')], { items: [it] }))
    let current = playing(duel)
    backend.on('GET', /\/players\/2$/, () => current)
    backend.on('POST', /\/items\/51\/input$/, () => {
      current = playing({ ...duel, locked: true, fields: [{ ...wonField, value: true }] })
      return undefined
    })
    vi.stubGlobal('fetch', backend.fetch)
    const user = userEvent.setup()
    renderApp('/e/lbr/play')

    const card = (await screen.findByRole('heading', { name: 'Ставка на слово' })).closest('article')!
    await user.click(within(card).getByRole('checkbox', { name: 'Победа' }))
    await user.click(within(card).getByRole('button', { name: 'Отправить результат' }))

    expect(await within(card).findByText(/Отправлено судье/)).toBeInTheDocument()
    // Sent: the answer is shown as text, not as a box that cannot be ticked.
    expect(within(card).queryByRole('checkbox')).not.toBeInTheDocument()
    expect(card).toHaveTextContent('Победа: да')
    expect(within(card).queryByRole('button', { name: 'Отправить результат' })).not.toBeInTheDocument()
  })

  it.each([alice, judge])('locks the Vampirism target on $name’s own board through reload and confirmation', async (owner) => {
    const backend = setup(owner)
    await joinAs(backend, owner)
    await backend.fetch('/api/events/lbr/join', { method: 'POST' })
    const target = owner.id === alice.id ? judge : alice
    if (target.id === judge.id) {
      backend.setMe(judge)
      await backend.fetch('/api/events/lbr/join', { method: 'POST' })
      backend.setMe(owner)
    }
    const opponent: FieldView = { name: 'opponent', label: 'Цель', type: 'player', by: 'player', optional: false, value: null }
    const vampirism: ItemView = { ...opaaa, id: 61, defId: 'vampirism', kind: 'bonus', name: 'Вампиризм', needsConfirm: true, fields: [opponent] }
    const playing = (item: ItemView) => view(turn([step(13, 'play')], { items: [item] }), { player: owner })
    let current = playing(vampirism)
    backend.on('GET', /\/players\/[12]$/, () => current)
    backend.on('POST', /\/items\/61\/input$/, () => {
      current = playing({ ...vampirism, locked: true, fields: [{ ...opponent, value: target.id }] })
    })
    vi.stubGlobal('fetch', backend.fetch)
    const user = userEvent.setup()
    const open = () => renderApp('/e/lbr/play')
    const card = async () => (await screen.findByRole('heading', { name: 'Вампиризм' })).closest('article')!
    open()
    const active = await card()
    await user.selectOptions(within(active).getByRole('combobox', { name: 'Цель' }), String(target.id))
    await user.click(within(active).getByRole('button', { name: /Отправить результат|Сохранить/ }))
    await vi.waitFor(() => expect(within(active).queryByRole('combobox')).not.toBeInTheDocument())
    expect(active).toHaveTextContent(`Цель: ${target.name}`)
    expect(backend.requests.find((r) => r.url.endsWith('/items/61/input'))).toMatchObject({
      method: 'POST', body: { values: { opponent: target.id } },
    })

    cleanup()
    current = playing({ ...current.turn!.items[0]!, confirmed: true })
    const { queryClient } = open()
    const reloaded = await card()
    expect(reloaded).toHaveTextContent(`Цель: ${target.name}`)
    expect(within(reloaded).queryByRole('combobox')).not.toBeInTheDocument()
    current = playing({ ...current.turn!.items[0]!, locked: false, confirmed: false, rejected: true })
    await act(() => queryClient.invalidateQueries())
    expect(await within(reloaded).findByRole('combobox', { name: 'Цель' })).toHaveValue(String(target.id))
  })

  // The server reads the owner's unticked box as «no»; the form must not send
  // it, or a judge's save would answer for the player (issue #11).
  it('does not send an untouched yes/no field', async () => {
    const backend = setup(alice)
    await joinAs(backend, alice)
    const rps: ItemView = {
      ...opaaa,
      id: 52,
      defId: 'rps',
      name: 'Решим это по-мужски',
      concept: 'Камень, ножницы, бумага.',
      needsConfirm: true,
      fields: [{ name: 'won', label: 'Победа', type: 'bool', by: 'player', optional: false, value: null }],
    }
    backend.on('GET', /\/players\/2$/, () =>
      view(turn([step(11, 'spin_items', { done: true }), step(12, 'spin_game', { done: true }), step(13, 'play')], { items: [rps] })),
    )
    backend.on('POST', /\/items\/52\/input$/, () => undefined)
    vi.stubGlobal('fetch', backend.fetch)
    const user = userEvent.setup()
    renderApp('/e/lbr/play')

    const card = (await screen.findByRole('heading', { name: 'Решим это по-мужски' })).closest('article')!
    await user.click(within(card).getByRole('button', { name: 'Отправить результат' }))

    await vi.waitFor(() => expect(backend.requests.find((r) => r.url.endsWith('/items/52/input'))?.body).toEqual({ values: {} }))
  })
})

describe('judge queue', () => {
  it('grants points from a separate form', async () => {
    const backend = setup(judge)
    await joinAs(backend, judge)
    backend.on('GET', /\/queue$/, () => [])
    backend.on('POST', /\/point-grants$/, () => undefined)
    vi.stubGlobal('fetch', backend.fetch)
    const user = userEvent.setup()
    renderApp('/e/lbr/judge')

    await user.selectOptions(await screen.findByLabelText('Получатель очков'), '2')
    await user.type(screen.getByLabelText('Количество очков'), '10')
    await user.type(screen.getByLabelText('Причина начисления'), 'Победа в покере')
    await user.click(screen.getByRole('button', { name: 'Начислить' }))
    await screen.findByText('Начислено: +10 очк.')
    expect(backend.requests.find((r) => r.url.endsWith('/point-grants'))?.body).toEqual({
      requestId: expect.any(String), targetUserId: 2, points: 10, reason: 'Победа в покере',
    })
  })

  it('confirms a finished game with a server preview and no manual override field', async () => {
    const backend = setup(judge)
    backend.setMe(judge)
    const entry: QueueEntry = {
      kind: 'playthrough',
      id: 70,
      player: { id: 2, name: 'Алиса', avatarUrl: '' },
      title: 'GTA San Andreas',
      playthrough: { id: 70, gameId: 5, game: 'GTA San Andreas', hltbHours: 30, basePoints: 39, coverUrl: '', outcome: 'completed', hours: 25, rating: 9, effects: [], review: '', confirmed: false, points: 0, timerMs: 0 },
      item: null,
      game: 'GTA San Andreas',
      scorePreview: { playthroughPoints: 49, playerPointsDelta: 45 },
      revision: 12,
    }
    let queue = [entry]
    backend.on('GET', /\/queue$/, () => queue)
    backend.on('POST', /\/playthroughs\/70\/confirm$/, () => {
      queue = []
      return undefined
    })
    vi.stubGlobal('fetch', backend.fetch)
    const user = userEvent.setup()
    renderApp('/e/lbr/judge')

    const card = (await screen.findByText(/прошёл · 25 ч/)).closest('article')!
    expect(within(card).getByText(/★ 9\/10/)).toBeInTheDocument()
    expect(within(card).getByText(/за игру 49 очк. · изменение общего счёта \+45/)).toBeInTheDocument()
    expect(within(card).queryByLabelText('Очки за игру по решению судьи')).not.toBeInTheDocument()
    await user.click(within(card).getByRole('button', { name: 'Подтвердить' }))

    expect(await screen.findByText('Очередь заявок пуста.')).toBeInTheDocument()
    expect(backend.requests.find((r) => r.url.endsWith('/confirm'))?.body).toEqual({ accept: true, revision: 12 })
  })
})

describe('pocket', () => {
  const parachute = (id: number, extra: Partial<ItemView> = {}): ItemView => ({
    ...opaaa,
    id,
    defId: 'parachute',
    name: 'Парашют',
    kind: 'bonus',
    placement: 'pocket',
    useLabel: 'Применить к игре',
    canUse: true,
    ...extra,
  })

  async function openPocket(pocket: ItemView[]) {
    const backend = setup(alice)
    await joinAs(backend, alice)
    backend.on('GET', /\/players\/2$/, () => view(turn([step(11, 'spin_items')]), { pocket }))
    backend.on('POST', /\/items\/\d+\/use$/, () => view(turn([step(11, 'spin_items')]), { pocket }))
    vi.stubGlobal('fetch', backend.fetch)
    renderApp('/e/lbr/play')
    await screen.findByRole('heading', { name: /Карман/ })
    return backend
  }

  it('shows identical bonuses once, ×3, and uses the first of them', async () => {
    const backend = await openPocket([parachute(61), parachute(62), parachute(63)])
    expect(screen.getAllByRole('heading', { name: 'Парашют' })).toHaveLength(1)
    expect(screen.getByText('×3')).toBeInTheDocument()

    await userEvent.setup().click(screen.getByRole('button', { name: 'Применить к игре' }))
    await vi.waitFor(() => expect(backend.requests.some((r) => r.url.endsWith('/items/61/use'))).toBe(true))
  })

  it('keeps apart bonuses that differ: another item, or one with something filled in', async () => {
    const helper: FieldView = { name: 'helper', label: 'Помощник', type: 'player', by: 'player', optional: false, value: 3 }
    await openPocket([parachute(61), parachute(62, { fields: [helper] }), { ...parachute(63), defId: 'reroll', name: 'Реролл' }])
    expect(screen.getAllByRole('heading', { name: 'Парашют' })).toHaveLength(2)
    expect(screen.queryByText(/^×/)).not.toBeInTheDocument()
  })

  it('says once why nothing in the pocket can be used now', async () => {
    const hint = 'сейчас нельзя: на этой игре бонусы запрещены («Самодостаточный»)'
    await openPocket([parachute(61, { canUse: false, useHint: hint }), { ...parachute(62, { canUse: false, useHint: hint }), defId: 'reroll', name: 'Реролл', useLabel: 'Перекрутить' }])
    expect(screen.getByText(`Применить бонусы из кармана ${hint}`)).toBeInTheDocument()
    expect(screen.getAllByText(new RegExp(hint.replace(/[()«»]/g, '.')))).toHaveLength(1) // not repeated under each card
  })
})

describe('item fields', () => {
  const bob: Me = { id: 3, name: 'Боб', avatarUrl: '', isAdmin: false }
  const whose: FieldView = { name: 'target', label: 'Чью игру судим', type: 'player', by: 'player', optional: false, value: 2 }
  const verdict: FieldView = { name: 'verdict', label: 'Решение судьи', type: 'text', by: 'judge', optional: false, value: null }
  const lawsuit: ItemView = { ...opaaa, id: 54, defId: 'lawsuit', name: 'Геймерский Иск', kind: 'bonus', placement: 'used', fields: [whose, verdict] }
  const helper: FieldView = { name: 'helper', label: 'Помощник', type: 'player', by: 'player', optional: false, value: null }
  const friend: ItemView = { ...opaaa, id: 55, defId: 'friend_assist', name: 'Командный игрок', kind: 'bonus', placement: 'pocket', fields: [helper] }

  async function openBoard(viewer: Me) {
    const backend = setup(viewer)
    await joinAs(backend, viewer)
    backend.on('GET', /\/players\/2$/, () => view(turn([step(11, 'spin_items')], { items: [lawsuit] }), { pocket: [friend], canAct: false }))
    vi.stubGlobal('fetch', backend.fetch)
    renderApp('/e/lbr/players/2')
    return (await screen.findByRole('heading', { name: 'Геймерский Иск' })).closest('article')!
  }

  it('shows another player what was filled in as text, not as a form', async () => {
    const card = await openBoard(bob)
    expect(card).toHaveTextContent('Чью игру судим: Алиса')
    expect(card).toHaveTextContent('Решение судьи: заполнит судья')
    expect(within(card).queryByRole('combobox')).not.toBeInTheDocument()
    expect(within(card).queryByRole('textbox')).not.toBeInTheDocument()
  })

  it('leaves out an empty field of a bonus in the pocket', async () => {
    await openBoard(bob)
    const pocketCard = screen.getByRole('heading', { name: 'Командный игрок' }).closest('article')!
    expect(pocketCard).not.toHaveTextContent('Помощник')
  })

  it('shows what the player fills in meanwhile, keeping what the judge is typing', async () => {
    const levels: FieldView = { name: 'levels', label: 'Пройдено уровней', type: 'int', by: 'player', optional: false, value: 5 }
    const dendy: ItemView = { ...opaaa, id: 56, defId: 'dendy', name: 'А вы помните денди?', fields: [levels, verdict] }
    const backend = setup(judge)
    await joinAs(backend, judge)
    let current = dendy
    backend.on('GET', /\/players\/2$/, () => view(turn([step(11, 'spin_items')], { items: [current] }), { canAct: false }))
    vi.stubGlobal('fetch', backend.fetch)
    const user = userEvent.setup()
    const { queryClient } = renderApp('/e/lbr/players/2')

    const card = (await screen.findByRole('heading', { name: 'А вы помните денди?' })).closest('article')!
    expect(within(card).getByRole('spinbutton')).toHaveValue(5)
    await user.type(within(card).getByRole('textbox'), 'Засчитано')

    current = { ...dendy, fields: [{ ...levels, value: 7 }, verdict] } // the player changed the levels
    await act(() => queryClient.invalidateQueries())
    await vi.waitFor(() => expect(within(card).getByRole('spinbutton')).toHaveValue(7))
    expect(within(card).getByRole('textbox')).toHaveValue('Засчитано')
  })

  it('keeps what the judge types while a save is on its way', async () => {
    const levels: FieldView = { name: 'levels', label: 'Пройдено уровней', type: 'int', by: 'player', optional: false, value: 5 }
    const dendy: ItemView = { ...opaaa, id: 56, defId: 'dendy', name: 'А вы помните денди?', fields: [levels, verdict] }
    const backend = setup(judge)
    await joinAs(backend, judge)
    let current = dendy
    backend.on('GET', /\/players\/2$/, () => view(turn([step(11, 'spin_items')], { items: [current] }), { canAct: false }))
    backend.on('PATCH', /\/items\/56\/input$/, () => {
      current = { ...dendy, fields: [levels, { ...verdict, value: 'Засчитано' }] }
      return undefined
    })
    let answer = () => {}
    const answered = new Promise<void>((r) => (answer = r))
    vi.stubGlobal('fetch', async (input: RequestInfo | URL, init?: RequestInit) => {
      if (String(input).endsWith('/input')) await answered // a slow save
      return backend.fetch(input, init)
    })
    const user = userEvent.setup()
    renderApp('/e/lbr/players/2')

    const card = (await screen.findByRole('heading', { name: 'А вы помните денди?' })).closest('article')!
    await user.type(within(card).getByRole('textbox'), 'Засчитано')
    await user.click(within(card).getByRole('button', { name: 'Сохранить' }))
    await user.clear(within(card).getByRole('spinbutton'))
    await user.type(within(card).getByRole('spinbutton'), '9') // typed while the save runs
    answer()

    await vi.waitFor(() => expect(backend.requests.some((r) => r.url.endsWith('/items/56/input'))).toBe(true))
    await act(() => new Promise((r) => setTimeout(r, 50)))
    expect(within(card).getByRole('spinbutton')).toHaveValue(9)
    expect(within(card).getByRole('textbox')).toHaveValue('Засчитано') // from the server now
  })

  it('marks what waits on the board of a judge who plays', async () => {
    const backend = setup(judge)
    await joinAs(backend, judge)
    await backend.fetch('/api/events/lbr/join', { method: 'POST' })
    const dendy: ItemView = { ...opaaa, id: 59, defId: 'dendy', name: 'А вы помните денди?', needsConfirm: true, fields: [{ name: 'levels', label: 'Пройдено уровней', type: 'int', by: 'player', optional: false, value: null }] }
    backend.on('GET', /\/players\/1$/, () => view(turn([step(11, 'spin_items')], { items: [dendy] }), { player: { id: judge.id, name: judge.name, avatarUrl: '' } }))
    vi.stubGlobal('fetch', backend.fetch)
    renderApp('/e/lbr/players/1')

    const card = (await screen.findByRole('heading', { name: 'А вы помните денди?' })).closest('article')!
    expect(within(card).getByText('Нужно действие')).toBeInTheDocument()
  })

  it("marks the judge's field for the judge, without «(судья)» after its name", async () => {
    const card = await openBoard(judge)
    expect(within(card).getByRole('textbox', { name: /^Решение судьи\W+заполняет судья$/ })).toBeInTheDocument()
    expect(card).not.toHaveTextContent('(судья)')
  })
})

describe('steps of the turn', () => {
  it('show spins in a row as one chip with the count, the results under them', async () => {
    const backend = setup(alice)
    await joinAs(backend, alice)
    const wheel = { kind: 'items', sectors: [{ label: 'Зарплата', weight: 1, kind: 'effect', defId: 'opaaa' }] }
    const steps = [
      step(11, 'spin_items', { done: true, result: 'Зарплата' }),
      step(12, 'spin_items'),
      step(13, 'spin_items'),
      step(14, 'spin_game', { addedBy: 'Преисподняя' }),
      step(15, 'play'),
    ]
    backend.on('GET', /\/players\/2$/, () => view(turn(steps, { wheel })))
    vi.stubGlobal('fetch', backend.fetch)
    renderApp('/e/lbr/play')

    const chips = within(await screen.findByRole('list', { name: 'Шаги хода' })).getAllByRole('listitem').map((li) => li.textContent)
    expect(chips).toEqual(['Предметы · 2 из 3', 'Колесо игр · от «Преисподняя»', 'Прохождение'])
    expect(screen.getByText('Уже выпало: Зарплата')).toBeInTheDocument()
    expect(screen.getByText('Крутка 2 из 3 · колесо предметов')).toBeInTheDocument()
  })

  it('show a started group as started while the turn waits for the judge, not as one ahead', async () => {
    const backend = setup(alice)
    await joinAs(backend, alice)
    const steps = [step(11, 'spin_items', { done: true, result: 'Зарплата' }), step(12, 'spin_items'), step(13, 'spin_items'), step(14, 'play')]
    // An item waits for the judge in the middle of the spins: no current step.
    backend.on('GET', /\/players\/2$/, () => view(turn(steps, { current: null, waiting: 'Ждём решения судьи' })))
    vi.stubGlobal('fetch', backend.fetch)
    renderApp('/e/lbr/play')

    const [started, ahead] = within(await screen.findByRole('list', { name: 'Шаги хода' })).getAllByRole('listitem')
    expect(started).toHaveTextContent('Предметы · 1 из 3')
    expect(started).not.toHaveClass('border-dashed')
    expect(ahead).toHaveTextContent('Прохождение')
    expect(ahead).toHaveClass('border-dashed')
  })
})

describe('items on the game', () => {
  it('put the one waiting for the player first, marked, and show drop debuffs in red', async () => {
    const backend = setup(alice)
    await joinAs(backend, alice)
    const dendy: ItemView = {
      ...opaaa,
      id: 57,
      defId: 'dendy',
      name: 'А вы помните денди?',
      needsConfirm: true,
      fields: [{ name: 'levels', label: 'Пройдено уровней', type: 'int', by: 'player', optional: false, value: null }],
    }
    const scary: ItemView = { ...opaaa, id: 58, defId: 'scary', name: 'Очень страшная игра', kind: 'drop', placement: 'attached' }
    backend.on('GET', /\/players\/2$/, () => view(turn([step(11, 'spin_items')], { items: [opaaa, scary, dendy] })))
    vi.stubGlobal('fetch', backend.fetch)
    renderApp('/e/lbr/play')

    // No game chosen yet: the section says what was spun, not what works on a game.
    const activeItems = (await screen.findByRole('heading', { name: 'Выпало в этом ходу' })).closest('section')!
    // By kind (effects, then drop debuffs), the waiting one first among the effects.
    expect(within(activeItems).getAllByRole('heading', { level: 4 }).map((h) => h.textContent)).toEqual([
      'Эффекты',
      'А вы помните денди?',
      'Зарплата',
      'Дебаффы',
      'Очень страшная игра',
    ])
    const waiting = screen.getByRole('heading', { name: 'А вы помните денди?' }).closest('article')!
    expect(within(waiting).getByText('Нужно действие')).toBeInTheDocument()
    expect(screen.getAllByText('Нужно действие')).toHaveLength(1)
    expect(screen.getByText('дебафф')).toHaveClass('log-danger')
  })
})

describe('blocked items', () => {
  it('stay readable: a badge and a dashed border mark them, not transparency', async () => {
    const backend = setup(alice)
    await joinAs(backend, alice)
    const blocked = { ...opaaa, blocked: true }
    backend.on('GET', /\/players\/2$/, () => view(turn([step(11, 'spin_items', { done: true }), step(12, 'spin_game')], { items: [blocked] })))
    vi.stubGlobal('fetch', backend.fetch)
    renderApp('/e/lbr/play')

    const card = (await screen.findByRole('heading', { name: 'Зарплата' })).closest('article')!
    expect(within(card).getByText('заблокирован')).toBeInTheDocument()
    expect(card).toHaveClass('border-dashed')
    expect(card.className).not.toMatch(/opacity-/)
  })
})

describe('rule text', () => {
  it.each([
    ['current item', 'Описание: Зарплата'],
    ['history item', 'Зарплата'],
  ])('collapses the %s on a second click even while hovered and focused', async (_, label) => {
    const backend = setup(alice)
    await joinAs(backend, alice)
    backend.on('GET', /\/players\/2$/, () => view(turn([step(11, 'spin_game')], { items: [opaaa] }), {
      history: [{
        id: 70, gameId: 5, game: 'Portal', hltbHours: 9, basePoints: 11, coverUrl: '',
        outcome: 'completed', hours: 9, rating: null, review: '', confirmed: true, points: 11, timerMs: 0,
        effects: [{ itemId: 51, defId: opaaa.defId, name: opaaa.name, kind: opaaa.kind, concept: opaaa.concept, blocked: false }],
      }],
    }))
    vi.stubGlobal('fetch', backend.fetch)
    const user = userEvent.setup()
    renderApp('/e/lbr/play')

    const button = await screen.findByRole('button', { name: label })
    expect(button).toHaveAttribute('aria-expanded', 'false')
    await user.hover(button)
    expect(button).toHaveAttribute('aria-expanded', 'true')
    await user.click(button)
    expect(button).toHaveAttribute('aria-expanded', 'true')
    await user.click(button)
    expect(button).toHaveFocus()
    expect(button).toHaveAttribute('aria-expanded', 'false')
    await user.unhover(button)
    expect(button).toHaveAttribute('aria-expanded', 'false')

    await user.hover(button)
    expect(button).toHaveAttribute('aria-expanded', 'true')
    await user.keyboard('{Escape}')
    expect(button).toHaveAttribute('aria-expanded', 'false')
    await user.unhover(button)
    await user.tab()
    await user.tab({ shift: true })
    expect(button).toHaveFocus()
    expect(button).toHaveAttribute('aria-expanded', 'true')
  })

  it('turns markdown links into links and keeps the rest as text', async () => {
    const { render } = await import('@testing-library/react')
    const { RuleText } = await import('@/components/RuleText')
    render(<RuleText text={'Во время игры слушай [полный плейлист](https://youtube.com/x).\nВторая строка'} />)
    expect(screen.getByRole('link', { name: 'полный плейлист' })).toHaveAttribute('href', 'https://youtube.com/x')
    expect(screen.getByText(/Вторая строка/)).toBeInTheDocument()
  })
})

describe('judge decisions', () => {
  const gameEntry = (): QueueEntry => ({
    kind: 'playthrough', id: 70, player: { id: 2, name: 'Алиса', avatarUrl: '' }, title: 'GTA San Andreas', game: 'GTA San Andreas', item: null,
    playthrough: { id: 70, gameId: 5, game: 'GTA San Andreas', hltbHours: 30, basePoints: 39, coverUrl: '', outcome: 'completed', hours: 25, rating: null, effects: null, review: 'Хорошая игра', confirmed: false, points: 0, timerMs: 20 * 3600000 },
  })

  it('resets the inline rejection draft when switching player boards', async () => {
    const backend = setup(judge)
    await joinAs(backend, judge)
    const aliceEntry = gameEntry()
    const bobEntry = { ...gameEntry(), id: 71, player: { id: 3, name: 'Боб', avatarUrl: '' }, playthrough: { ...gameEntry().playthrough!, id: 71 } }
    const boardView = (entry: QueueEntry) => view(turn([step(13, 'play', { done: true })], { playthrough: entry.playthrough, waiting: 'Итог ждёт подтверждения судьи' }), { player: entry.player, canAct: false })
    backend.on('GET', /\/queue$/, () => [aliceEntry, bobEntry])
    backend.on('GET', /\/players\/2$/, () => boardView(aliceEntry))
    backend.on('GET', /\/players\/3$/, () => boardView(bobEntry))
    vi.stubGlobal('fetch', backend.fetch)
    const user = userEvent.setup()
    const { router, queryClient } = renderApp('/e/lbr/players/2')
    await user.click(await screen.findByRole('button', { name: 'Отклонить…' }))
    await user.type(screen.getByRole('textbox', { name: 'Причина отклонения' }), 'Причина только для Алисы')
    queryClient.setQueryData(playKeys.player('lbr', 3), boardView(bobEntry))
    await act(() => router.navigate('/e/lbr/players/3'))
    expect(screen.getByRole('heading', { name: 'Боб' })).toBeInTheDocument()
    expect(screen.queryByRole('textbox', { name: 'Причина отклонения' })).not.toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Отклонить…' }))
    expect(screen.getByRole('textbox', { name: 'Причина отклонения' })).toHaveValue('')
  })

  it('locks item fields throughout a slow save and confirmation', async () => {
    const backend = setup(judge)
    backend.setMe(judge)
    const entry: QueueEntry = { ...gameEntry(), kind: 'item', id: 50, playthrough: null, item: { ...opaaa, needsConfirm: true, fields: [{ name: 'levels', label: 'Уровни', type: 'int', by: 'player', optional: false, value: 1 }] } }
    let queue = [entry]
    backend.on('GET', /\/queue$/, () => queue)
    backend.on('PATCH', /\/items\/50\/input$/, (body) => {
      entry.item!.fields[0]!.value = (body as { values: { levels: number } }).values.levels
    })
    backend.on('POST', /\/items\/50\/confirm$/, () => { queue = []; return undefined })
    let release = () => {}
    const gate = new Promise<void>((resolve) => { release = resolve })
    let confirmStarted = () => {}
    const confirming = new Promise<void>((resolve) => { confirmStarted = resolve })
    let releaseConfirm = () => {}
    const confirmGate = new Promise<void>((resolve) => { releaseConfirm = resolve })
    vi.stubGlobal('fetch', async (input: RequestInfo | URL, init?: RequestInit) => {
      if (String(input).endsWith('/input')) await gate
      if (String(input).endsWith('/confirm')) {
        confirmStarted()
        await confirmGate
      }
      return backend.fetch(input, init)
    })
    const user = userEvent.setup()
    renderApp('/e/lbr/judge')
    const field = await screen.findByRole('spinbutton', { name: /Уровни/ })
    await user.clear(field)
    await user.type(field, '7')
    await user.click(screen.getByRole('button', { name: 'Подтвердить' }))
    await screen.findByRole('button', { name: 'Отправка…' })
    expect(field).toBeDisabled()
    await user.type(field, '9')
    expect(field).toHaveValue(7)
    release()
    await act(() => confirming)
    expect(field).toBeDisabled() // saving succeeded, but confirmation is still in flight
    await vi.waitFor(() => expect(field).toHaveValue(7))
    releaseConfirm()
    await screen.findByText('Очередь заявок пуста.')
    expect(entry.item!.fields[0]!.value).toBe(7)
  })

  it('unlocks saved item fields after confirmation fails so the judge can retry', async () => {
    const backend = setup(judge)
    backend.setMe(judge)
    const entry: QueueEntry = { ...gameEntry(), kind: 'item', id: 50, playthrough: null, item: { ...opaaa, needsConfirm: true, fields: [{ name: 'levels', label: 'Уровни', type: 'int', by: 'player', optional: false, value: 1 }] } }
    let queue = [entry]
    let failConfirm = true
    backend.on('GET', /\/queue$/, () => queue)
    backend.on('PATCH', /\/items\/50\/input$/, (body) => {
      entry.item!.fields[0]!.value = (body as { values: { levels: number } }).values.levels
    })
    backend.on('POST', /\/items\/50\/confirm$/, () => { queue = []; return undefined })
    vi.stubGlobal('fetch', async (input: RequestInfo | URL, init?: RequestInit) => {
      if (String(input).endsWith('/confirm') && failConfirm) {
        return new Response(JSON.stringify({ error: 'Попробуйте снова' }), { status: 500 })
      }
      return backend.fetch(input, init)
    })
    const user = userEvent.setup()
    renderApp('/e/lbr/judge')
    const field = await screen.findByRole('spinbutton', { name: /Уровни/ })
    await user.clear(field)
    await user.type(field, '7')
    await user.click(screen.getByRole('button', { name: 'Подтвердить' }))
    expect(await screen.findByRole('alert')).toHaveTextContent('Попробуйте снова')
    expect(field).toBeEnabled()
    expect(field).toHaveValue(7)
    await user.clear(field)
    await user.type(field, '9')
    failConfirm = false
    await user.click(screen.getByRole('button', { name: 'Подтвердить' }))
    await screen.findByText('Очередь заявок пуста.')
    expect(entry.item!.fields[0]!.value).toBe(9)
  })

  it('shows the count and asks for an optional reason before rejecting', async () => {
    const backend = setup(judge)
    backend.setMe(judge)
    let queue = [gameEntry()]
    backend.on('GET', /\/queue$/, () => queue)
    backend.on('POST', /\/playthroughs\/70\/confirm$/, () => { queue = []; return undefined })
    vi.stubGlobal('fetch', backend.fetch)
    const user = userEvent.setup()
    renderApp('/e/lbr/judge')
    expect(await screen.findByRole('link', { name: 'Судья (1)' })).toBeInTheDocument()
    expect(screen.queryByText('Доказательства нет')).not.toBeInTheDocument()
    expect(screen.getByText('разница 5 ч')).toHaveClass('text-danger')
    await user.click(screen.getByRole('button', { name: 'Отклонить…' }))
    expect(backend.requests.some((r) => r.url.endsWith('/confirm'))).toBe(false)
    await user.type(screen.getByRole('textbox', { name: 'Причина отклонения' }), 'Уточните время')
    await user.click(screen.getByRole('button', { name: 'Отклонить' }))
    expect(await screen.findByText('Очередь заявок пуста.')).toBeInTheDocument()
    expect(backend.requests.find((r) => r.url.endsWith('/confirm'))?.body).toEqual({ accept: false, reason: 'Уточните время' })
  })

  it('saves item edits before confirmation', async () => {
    const backend = setup(judge)
    backend.setMe(judge)
    const entry: QueueEntry = { ...gameEntry(), kind: 'item', id: 50, playthrough: null, item: { ...opaaa, needsConfirm: true, fields: [{ name: 'stake', label: 'Ставка', type: 'int', by: 'judge', optional: false, value: 1 }] } }
    let queue = [entry]
    backend.on('GET', /\/queue$/, () => queue)
    backend.on('PATCH', /\/items\/50\/input$/, () => undefined)
    backend.on('POST', /\/items\/50\/confirm$/, () => { queue = []; return undefined })
    vi.stubGlobal('fetch', backend.fetch)
    const user = userEvent.setup()
    renderApp('/e/lbr/judge')
    const field = await screen.findByRole('spinbutton', { name: /Ставка/ })
    await user.clear(field)
    await user.type(field, '7')
    expect(screen.queryByRole('button', { name: 'Сохранить' })).not.toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Подтвердить' }))
    expect(await screen.findByText('Очередь заявок пуста.')).toBeInTheDocument()
    const requests = backend.requests.filter((r) => r.url.includes('/items/50/'))
    expect(requests.map((r) => `${r.method} ${r.url.split('/').pop()}`)).toEqual(['PATCH input', 'POST confirm'])
    expect(requests[0]?.body).toEqual({ values: { stake: 7 } })
  })

  it('keeps item edits and prevents confirmation when saving fails', async () => {
    const backend = setup(judge)
    backend.setMe(judge)
    const entry: QueueEntry = { ...gameEntry(), kind: 'item', id: 50, playthrough: null, item: { ...opaaa, needsConfirm: true, fields: [{ name: 'stake', label: 'Ставка', type: 'int', by: 'judge', optional: false, value: 1 }] } }
    backend.on('GET', /\/queue$/, () => [entry])
    backend.on('PATCH', /\/items\/50\/input$/, () => { throw new TypeError('Failed to fetch') })
    vi.stubGlobal('fetch', backend.fetch)
    const user = userEvent.setup()
    renderApp('/e/lbr/judge')
    const field = await screen.findByRole('spinbutton', { name: /Ставка/ })
    await user.clear(field)
    await user.type(field, '7')
    await user.click(screen.getByRole('button', { name: 'Подтвердить' }))
    expect((await screen.findAllByRole('alert')).length).toBeGreaterThan(0)
    expect(field).toHaveValue(7)
    expect(backend.requests.some((r) => r.url.endsWith('/confirm'))).toBe(false)
  })

  it('groups entries by player and puts games before items', async () => {
    const backend = setup(judge)
    backend.setMe(judge)
    const game = gameEntry()
    const item: QueueEntry = { ...game, kind: 'item', id: 50, playthrough: null, item: opaaa }
    backend.on('GET', /\/queue$/, () => [item, { ...game, id: 71, player: { id: 3, name: 'Боб', avatarUrl: '' } }, game])
    vi.stubGlobal('fetch', backend.fetch)
    renderApp('/e/lbr/judge')
    const header = await screen.findByRole('heading', { name: 'Алиса · 2 заявки' })
    const group = header.closest('section')!
    const entries = within(group).getAllByRole('listitem')
    expect(within(entries[0]!).getByText(/прошёл/)).toBeInTheDocument()
    expect(within(entries[1]!).getByText('Зарплата')).toBeInTheDocument()
    expect(screen.getAllByRole('heading', { name: / · \d заяв/ }).map((e) => e.textContent)).toEqual(['Алиса · 2 заявки', 'Боб · 1 заявка'])
  })

  it('confirms the waiting game on the player board', async () => {
    const backend = setup(judge)
    await joinAs(backend, judge)
    const entry = gameEntry()
    let queue = [entry]
    backend.on('GET', /\/queue$/, () => queue)
    backend.on('GET', /\/players\/2$/, () => view(turn([step(13, 'play', { done: true })], { playthrough: entry.playthrough, waiting: 'Итог ждёт подтверждения судьи' }), { canAct: false }))
    backend.on('POST', /\/playthroughs\/70\/confirm$/, () => { queue = []; return undefined })
    vi.stubGlobal('fetch', backend.fetch)
    const user = userEvent.setup()
    renderApp('/e/lbr/players/2')
    await user.click(await screen.findByRole('button', { name: 'Подтвердить' }))
    expect(backend.requests.find((r) => r.url.endsWith('/confirm'))?.body).toEqual({ accept: true })
  })
})


it('focuses the time editor and returns to its trigger on Escape', async () => {
  const backend = setup(alice)
  await joinAs(backend, alice)
  backend.on('GET', /\/players\/2$/, () => view(turn([step(13, 'play')], {
    playthrough: { id: 70, gameId: 5, game: 'GTA', hltbHours: 30, basePoints: 39, coverUrl: '', outcome: '', hours: 0, rating: null, effects: null, review: '', confirmed: false, points: 0, timerMs: 0 },
  })))
  vi.stubGlobal('fetch', backend.fetch)
  const user = userEvent.setup()
  renderApp('/e/lbr/play')
  await user.click(await screen.findByRole('button', { name: 'Изменить сессию' }))
  expect(screen.getByLabelText('Текущая сессия: часы')).toHaveFocus()
  await user.keyboard('{Escape}')
  expect(screen.getByRole('button', { name: 'Изменить сессию' })).toHaveFocus()
})

it('does not steal focus when a player moved elsewhere during the spin', async () => {
  const backend = setup(alice)
  await joinAs(backend, alice)
  const wheel = { kind: 'items', sectors: [{ label: 'Зарплата', weight: 1, kind: 'effect', defId: 'opaaa' }] }
  const current = view(turn([step(11, 'spin_items')], { wheel }))
  backend.on('GET', /\/players\/2$/, () => current)
  backend.on('POST', /\/steps\/11\/spin$/, () => ({ wheel, result: 0, label: 'Зарплата', view: current } satisfies SpinResult))
  vi.stubGlobal('fetch', backend.fetch)
  const user = userEvent.setup()
  renderApp('/e/lbr/play')
  await user.click(await screen.findByRole('button', { name: 'Крутить колесо' }))
  await screen.findByText('Крутится…')
  const elsewhere = screen.getByRole('link', { name: 'Игры' })
  elsewhere.focus()
  fireEvent.animationEnd(screen.getByTestId('wheel-rotor'))
  await screen.findByText('Выпало: Зарплата')
  expect(elsewhere).toHaveFocus()
})

it('warns about blocked timer storage on the board', async () => {
  const backend = setup(alice)
  await joinAs(backend, alice)
  backend.on('GET', /\/players\/2$/, () => view(turn([step(13, 'play')], {
    playthrough: { id: 70, gameId: 5, game: 'GTA', hltbHours: 30, basePoints: 39, coverUrl: '', outcome: '', hours: 0, rating: null, effects: null, review: '', confirmed: false, points: 0, timerMs: 0 },
  })))
  vi.stubGlobal('fetch', backend.fetch)
  const write = vi.spyOn(Storage.prototype, 'setItem').mockImplementation(() => { throw new DOMException('blocked') })
  const remove = vi.spyOn(Storage.prototype, 'removeItem').mockImplementation(() => { throw new DOMException('blocked') })
  try {
    renderApp('/e/lbr/play')
    expect(await screen.findByText(/Браузер не даёт сохранять таймер/)).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Старт' })).toBeEnabled()
  } finally {
    write.mockRestore()
    remove.mockRestore()
  }
})

it('keeps focus on the waiting notice when a playing judge receives their own decision card', async () => {
  const backend = setup(judge)
  await joinAs(backend, judge)
  await backend.fetch('/api/events/lbr/join', { method: 'POST' })
  const pt = { id: 70, gameId: 5, game: 'GTA', hltbHours: 30, basePoints: 39, coverUrl: '', outcome: '', hours: 0, rating: null, effects: null, review: '', confirmed: false, points: 0, timerMs: 0 }
  const playing = turn([step(13, 'play')], { playthrough: pt })
  const player = { id: 1, name: 'Судья', avatarUrl: '' }
  let current = view(playing, { player })
  let queue: QueueEntry[] = []
  backend.on('GET', /\/players\/1$/, () => current)
  backend.on('GET', /\/queue$/, () => queue)
  backend.on('POST', /\/steps\/13\/finish$/, () => (current = view({ ...playing, current: null, waiting: 'Итог ждёт подтверждения судьи' }, { player, canAct: false })))
  vi.stubGlobal('fetch', backend.fetch)
  const user = userEvent.setup()
  const { queryClient } = renderApp('/e/lbr/play')
  await user.click(await screen.findByRole('radio', { name: 'Тех. дроп' }))
  await user.click(screen.getByRole('button', { name: 'Отправить судье' }))
  const notice = await screen.findByText('Итог ждёт подтверждения судьи')
  expect(notice).toHaveFocus()
  queue = [{ kind: 'playthrough', id: 70, player, title: 'GTA', game: 'GTA', playthrough: { ...pt, outcome: 'tech' }, item: null }]
  await act(() => queryClient.invalidateQueries({ queryKey: playKeys.queue('lbr') }))
  await screen.findByRole('button', { name: 'Подтвердить' })
  expect(notice).toHaveFocus()
})

import { fireEvent, screen, waitFor, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { expect, it, vi } from 'vitest'
import type { EventDetail, ItemDef, Me } from '@/api/types.gen'
import { fakeBackend } from '@/test/fakeBackend'
import { renderApp } from '@/test/renderApp'

const judge: Me = { id: 1, name: 'Судья', avatarUrl: '', isAdmin: true }
const alice: Me = { id: 2, name: 'Алиса', avatarUrl: '', isAdmin: false }
const item = (id: string, kind: string, weight: number): ItemDef => ({ id, name: id, kind, concept: `Правило ${id}`, weight, defaultWeight: weight, enabled: true, grantable: false, params: [], specialGames: [] })

it('searches rules without changing their probability denominator; disabled items stay last', async () => {
  const backend = fakeBackend({ items: [item('off', 'effect', 100), item('effect', 'effect', 1), item('bonus', 'bonus', 3), item('drop', 'drop', 1)] })
  backend.addEvent('lbr', 'ЛБР', judge)
  const ev = await (await backend.fetch('/api/events/lbr')).json() as EventDetail
  await backend.fetch('/api/events/lbr', { method: 'PATCH', body: JSON.stringify({ settings: { ...ev.settings, disabled: ['off'] } }) })
  vi.stubGlobal('fetch', backend.fetch)
  renderApp('/e/lbr/rules')
  const heading = await screen.findByRole('heading', { name: 'effect' })
  expect(within(heading.closest('article')!).getByText('шанс 20 %')).toBeInTheDocument()
  expect(within(screen.getByRole('heading', { name: 'drop' }).closest('article')!).getByText('шанс 20 %')).toBeInTheDocument()
  screen.getAllByRole('article').forEach((el, i) => expect(within(el).getByRole('heading')).toHaveAccessibleName(['effect', 'off', 'bonus', 'drop'][i]))
  fireEvent.change(screen.getByRole('searchbox'), { target: { value: 'ПРАВИЛО EFFECT' } })
  expect(screen.getAllByRole('article')).toHaveLength(1)
  expect(screen.getByText('шанс 20 %')).toBeInTheDocument()
  fireEvent.change(screen.getByRole('searchbox'), { target: { value: 'нет такого' } })
  expect(screen.getByText('Ничего не найдено.')).toHaveAttribute('role', 'status')
})

it('prevents adding at the limit while allowing an existing game to be edited', async () => {
  const backend = fakeBackend({ me: alice })
  backend.addEvent('lbr', 'ЛБР', judge, { games: [{ id: 7, title: 'Игра', hltbHours: 10, rating: 8, year: 2015, specialKey: '', basePoints: 17, addedBy: 2, addedByName: 'Алиса', coverUrl: '', description: null }] })
  await backend.fetch('/api/events/lbr/join', { method: 'POST' })
  const ev = await (await backend.fetch('/api/events/lbr')).json() as EventDetail
  await backend.fetch('/api/events/lbr', { method: 'PATCH', body: JSON.stringify({ settings: { ...ev.settings, maxGamesPerMember: 1 } }) })
  vi.stubGlobal('fetch', backend.fetch)
  renderApp('/e/lbr/games')
  await screen.findByText('Лимит: 1 из 1. Удалите свою игру, чтобы добавить другую.')
  expect(screen.getByRole('button', { name: 'Добавить' })).toBeDisabled()
  expect(screen.getByText('База: +17')).toBeInTheDocument()
  const user = userEvent.setup()
  await user.click(screen.getByRole('button', { name: 'Изменить' }))
  const form = screen.getByRole('button', { name: 'Сохранить' }).closest('form')!
  expect(within(form).getByLabelText('Название')).toBeEnabled()
  expect(within(form).getByLabelText('Название')).toHaveFocus()
  expect(within(form).getByLabelText('Рейтинг (из 100)')).toHaveValue(8)
  expect(screen.getByText(/Похоже на оценку из 5 или 10/)).toBeInTheDocument()
  await user.keyboard('{Escape}')
  expect(screen.getByRole('button', { name: 'Изменить' })).toHaveFocus()
  await user.click(screen.getByRole('button', { name: 'Изменить' }))
  await user.click(screen.getByRole('button', { name: 'Отмена' }))
  expect(screen.getByRole('button', { name: 'Изменить' })).toHaveFocus()
})

it('filters the common pool by credited participant, search and duration together', async () => {
  const backend = fakeBackend({ me: alice })
  const common = { rating: 80, year: 2015, specialKey: '', basePoints: 17, coverUrl: '', description: null }
  backend.addEvent('lbr', 'ЛБР', judge, { games: [
    { ...common, id: 7, title: 'Portal', hltbHours: 3, addedBy: 3, addedByName: 'Боб' },
    { ...common, id: 8, title: 'Portal 2', hltbHours: 12, addedBy: 3, addedByName: 'Боб' },
    { ...common, id: 9, title: 'Portal Stories', hltbHours: 12, addedBy: 4, addedByName: 'Боб' },
    { ...common, id: 10, title: 'Half-Life', hltbHours: 12, addedBy: 3, addedByName: 'Боб' },
    { ...common, id: 11, title: 'Смута', specialKey: 'smuta', hltbHours: 12, addedBy: judge.id, addedByName: judge.name },
  ] })
  await backend.fetch('/api/events/lbr/join', { method: 'POST' })
  const event = await (await backend.fetch('/api/events/lbr')).json() as EventDetail
  await backend.fetch('/api/events/lbr', { method: 'PATCH', body: JSON.stringify({ settings: { ...event.settings, judgeGameSubmissions: true } }) })
  vi.stubGlobal('fetch', backend.fetch)
  const user = userEvent.setup()
  renderApp('/e/lbr/games')

  await screen.findByRole('heading', { name: 'Portal 2' })
  const author = screen.getByRole('combobox', { name: 'Фильтр по участнику' })
  expect(author).toHaveDisplayValue('Все участники')
  expect(within(author).getAllByRole('option', { name: 'Боб' })).toHaveLength(2)
  await user.selectOptions(author, '3')
  await user.type(screen.getByRole('searchbox'), 'PORTAL')
  await user.click(screen.getByRole('button', { name: /Средние/ }))
  expect(screen.getByRole('heading', { name: 'Portal 2' })).toBeInTheDocument()
  for (const name of ['Portal', 'Half-Life', 'Portal Stories', 'Смута']) {
    expect(screen.queryByRole('heading', { name })).not.toBeInTheDocument()
  }
  await user.selectOptions(author, '')
  expect(screen.getByRole('heading', { name: 'Portal Stories' })).toBeInTheDocument()
  expect(backend.requests.some(({ url }) => url.endsWith('?private=1'))).toBe(false)
})

it('only turns HTTP movie titles into links', async () => {
  const backend = fakeBackend()
  backend.addEvent('lbr', 'ЛБР', judge, { movies: ['https://example.com/movie', 'javascript:alert(1)'].map((title, id) => ({ id, title, addedBy: 1, addedByName: 'Судья', year: null, rating: null })) })
  vi.stubGlobal('fetch', backend.fetch)
  renderApp('/e/lbr/movies')
  expect(await screen.findByRole('link', { name: 'https://example.com/movie' })).toHaveAttribute('target', '_blank')
  expect(screen.getByText('javascript:alert(1)')).toBeInTheDocument()
  expect(screen.queryByRole('link', { name: 'javascript:alert(1)' })).not.toBeInTheDocument()
})

it('sends movie metadata and a poster URL and renders the shared server record', async () => {
  const backend = fakeBackend({ me: judge })
  backend.addEvent('lbr', 'ЛБР', judge)
  vi.stubGlobal('fetch', backend.fetch)
  renderApp('/e/lbr/movies')
  const user = userEvent.setup()
  await user.type(await screen.findByLabelText('Название фильма'), 'Интерстеллар')
  await user.type(screen.getByLabelText('Год фильма'), '2014')
  await user.type(screen.getByLabelText('Оценка фильма'), '8.7')
  await user.type(screen.getByLabelText('Ссылка на постер'), 'https://img.example/movie.jpg')
  await user.click(screen.getByRole('button', { name: 'Добавить фильм' }))
  expect(await screen.findByText('★ 8.7')).toBeInTheDocument()
  expect(backend.requests.find((r) => r.method === 'POST' && r.url.endsWith('/movies'))?.body)
    .toEqual({ title: 'Интерстеллар', year: 2014, rating: 8.7, posterUrl: 'https://img.example/movie.jpg' })
  expect(screen.getByAltText('Обложка «Интерстеллар»')).toHaveAttribute('src', 'https://img.example/movie.jpg')
})

it('omits untouched movie metadata and sends null for an explicit clear', async () => {
  const backend = fakeBackend({ me: judge })
  const movie = { id: 7, title: 'Фильм', addedBy: 1, addedByName: 'Судья', year: 2014, rating: 8.7 }
  backend.addEvent('lbr', 'ЛБР', judge)
  let current = movie
  backend.on('GET', /\/movies$/, () => [current])
  const patch = vi.fn((body) => (current = { ...current, ...body }))
  backend.on('PATCH', /\/movies\/7$/, patch)
  vi.stubGlobal('fetch', backend.fetch)
  renderApp('/e/lbr/movies')
  fireEvent.click(await screen.findByRole('button', { name: 'Изменить' }))
  current = { ...movie, rating: 9.1 }
  fireEvent.change(screen.getByDisplayValue('Фильм'), { target: { value: 'Новое название' } })
  fireEvent.change(screen.getByDisplayValue('2014'), { target: { value: '' } })
  fireEvent.click(screen.getByRole('button', { name: 'Сохранить' }))
  expect(await screen.findByText('★ 9.1')).toBeInTheDocument()
  expect(patch).toHaveBeenCalledWith({ title: 'Новое название', year: null })
})

it('does not overwrite a game description added while an editor was open', async () => {
  const backend = fakeBackend({ me: judge })
  backend.addEvent('lbr', 'ЛБР', judge)
  let current = { id: 7, title: 'Portal', hltbHours: 3, rating: 90, year: 2007, specialKey: '', basePoints: 6, addedBy: judge.id, addedByName: judge.name, coverUrl: '', description: null as string | null }
  backend.on('GET', /\/games$/, () => [current])
  const patch = vi.fn((body) => (current = { ...current, ...body }))
  backend.on('PATCH', /\/games\/7$/, patch)
  vi.stubGlobal('fetch', backend.fetch)
  renderApp('/e/lbr/games')
  fireEvent.click(await screen.findByRole('button', { name: 'Изменить' }))
  current = { ...current, description: 'Описание из другой вкладки' }
  fireEvent.change(screen.getByDisplayValue('Portal'), { target: { value: 'Portal 2' } })
  fireEvent.click(screen.getByRole('button', { name: 'Сохранить' }))
  expect(await screen.findByText('Portal 2')).toBeInTheDocument()
  expect(patch.mock.calls[0]?.[0]).not.toHaveProperty('description')
  expect(current.description).toBe('Описание из другой вкладки')

  fireEvent.click(screen.getByRole('button', { name: 'Изменить' }))
  fireEvent.change(screen.getByDisplayValue('Описание из другой вкладки'), { target: { value: '' } })
  fireEvent.click(screen.getByRole('button', { name: 'Сохранить' }))
  await waitFor(() => expect(patch.mock.calls[1]?.[0]).toHaveProperty('description', null))
})

it('focuses a movie title on edit and restores the trigger on Escape', async () => {
  const backend = fakeBackend({ me: judge })
  backend.addEvent('lbr', 'ЛБР', judge, { movies: [{ id: 7, title: 'Фильм', addedBy: 1, addedByName: 'Судья', year: null, rating: null }] })
  vi.stubGlobal('fetch', backend.fetch)
  const user = userEvent.setup()
  renderApp('/e/lbr/movies')
  await user.click(await screen.findByRole('button', { name: 'Изменить' }))
  expect(screen.getByDisplayValue('Фильм')).toHaveFocus()
  await user.keyboard('{Escape}')
  expect(screen.getByRole('button', { name: 'Изменить' })).toHaveFocus()
})

it('omits movie writes and judge navigation for a participant in judge-only mode', async () => {
  const backend = fakeBackend({ me: alice })
  backend.addEvent('lbr', 'ЛБР', judge, { movies: [{ id: 7, title: 'Фильм', addedBy: alice.id, addedByName: alice.name, year: null, rating: null }] })
  await backend.fetch('/api/events/lbr/join', { method: 'POST' })
  const ev = await (await backend.fetch('/api/events/lbr')).json() as EventDetail
  await backend.fetch('/api/events/lbr', { method: 'PATCH', body: JSON.stringify({ settings: { ...ev.settings, judgeGameSubmissions: true } }) })
  vi.stubGlobal('fetch', backend.fetch)
  renderApp('/e/lbr/movies')

  expect(await screen.findByText('Фильм', { selector: 'p' })).toBeInTheDocument()
  expect(screen.queryByRole('button', { name: /Добавить фильм|Изменить|Удалить/ })).not.toBeInTheDocument()
  expect(document.querySelector('[data-tab="judge"], .nav-drawer [href$="/judge"]')).toBeNull()
  expect(document.querySelector('.nav-drawer [href="/"]')).toHaveTextContent('К списку ивентов')
})

it('keeps focus in the newly opened game editor when switching rows', async () => {
  const backend = fakeBackend({ me: judge })
  backend.addEvent('lbr', 'ЛБР', judge, { games: ['Первая', 'Вторая'].map((title, id) => ({ id, title, hltbHours: 10, rating: 80, year: 2015, specialKey: '', basePoints: 17, addedBy: 1, addedByName: 'Судья', coverUrl: '', description: null })) })
  vi.stubGlobal('fetch', backend.fetch)
  const user = userEvent.setup()
  renderApp('/e/lbr/games')
  const second = (await screen.findByText('Вторая')).closest('li')!
  await user.click(within(second).getByRole('button', { name: 'Изменить' }))
  const first = screen.getByText('Первая').closest('li')!
  await user.click(within(first).getByRole('button', { name: 'Изменить' }))
  expect(screen.getByDisplayValue('Первая')).toHaveFocus()
})

it('requires the judge to choose the participant when submitting an ordinary game', async () => {
  const backend = fakeBackend({ me: alice })
  backend.addEvent('lbr', 'ЛБР', judge)
  await backend.fetch('/api/events/lbr/join', { method: 'POST' })
  backend.setMe(judge)
  const ev = await (await backend.fetch('/api/events/lbr')).json() as EventDetail
  await backend.fetch('/api/events/lbr', { method: 'PATCH', body: JSON.stringify({ settings: { ...ev.settings, judgeGameSubmissions: true } }) })
  const add = vi.fn()
  backend.on('POST', /\/games$/, (body) => { add(body); return {} })
  vi.stubGlobal('fetch', backend.fetch)
  renderApp('/e/lbr/games')
  const user = userEvent.setup()
  await user.type(await screen.findByLabelText('Название'), 'Portal')
  const button = screen.getByRole('button', { name: 'Добавить' })
  expect(button).toBeDisabled()
  await user.selectOptions(screen.getByLabelText('От какого участника'), String(alice.id))
  await user.click(button)
  expect(add).toHaveBeenCalledWith(expect.objectContaining({ submittedBy: alice.id, title: 'Portal' }))
})

it('hides the author edit button after submissions close', async () => {
  const backend = fakeBackend({ me: alice })
  backend.addEvent('lbr', 'ЛБР', judge, { games: [{ id: 7, title: 'Portal', hltbHours: 3, rating: 90, year: 2007, specialKey: '', basePoints: 6, addedBy: alice.id, addedByName: alice.name, coverUrl: '', description: null }] })
  await backend.fetch('/api/events/lbr/join', { method: 'POST' })
  const event = await (await backend.fetch('/api/events/lbr')).json() as EventDetail
  await backend.fetch('/api/events/lbr', { method: 'PATCH', body: JSON.stringify({ settings: { ...event.settings, gameSubmissionDeadline: '2020-01-01' } }) })
  vi.stubGlobal('fetch', backend.fetch)
  renderApp('/e/lbr/games')
  await screen.findByText('Portal')
  expect(screen.queryByRole('button', { name: 'Изменить' })).not.toBeInTheDocument()
  expect(screen.getByRole('button', { name: 'Удалить' })).toBeEnabled()
})

it('keeps private games outside the ordinary pool and saves them in the selected judge-only pool', async () => {
  const effect = { ...item('smuta', 'effect', 1), specialGames: [{ key: 'smuta', title: 'Преисподняя' }] }
  const backend = fakeBackend({ me: judge, items: [effect] })
  backend.addEvent('lbr', 'ЛБР', judge, { games: [{ id: 7, title: 'Смута', hltbHours: 12, rating: 40, year: 2024, specialKey: 'smuta', basePoints: 12, addedBy: judge.id, addedByName: judge.name, coverUrl: '', description: null }] })
  const event = await (await backend.fetch('/api/events/lbr')).json() as EventDetail
  await backend.fetch('/api/events/lbr', { method: 'PATCH', body: JSON.stringify({ settings: { ...event.settings, judgeGameSubmissions: true } }) })
  vi.stubGlobal('fetch', backend.fetch)
  const user = userEvent.setup()
  renderApp('/e/lbr/games')
  expect(screen.queryByText('Смута')).not.toBeInTheDocument()
  await user.click(await screen.findByRole('button', { name: 'Преисподняя' }))
  await user.click(await screen.findByRole('button', { name: 'Изменить' }))
  const form = screen.getByRole('button', { name: 'Сохранить' }).closest('form')!
  await user.type(within(form).getByLabelText('Название'), ' 2')
  await user.click(within(form).getByRole('button', { name: 'Сохранить' }))
  expect(await screen.findByText('Смута 2')).toBeInTheDocument()
  expect(backend.requests.find((r) => r.method === 'PATCH' && r.url.endsWith('/games/7'))?.body).toMatchObject({ specialKey: 'smuta' })
})

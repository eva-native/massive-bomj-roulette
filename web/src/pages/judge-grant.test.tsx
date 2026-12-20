import { cleanup, fireEvent, screen, within } from '@testing-library/react'
import { expect, it, vi } from 'vitest'
import type { GrantItemRequest, Me } from '@/api/types.gen'
import { fakeBackend } from '@/test/fakeBackend'
import { renderApp } from '@/test/renderApp'

it('repeats a committed grant with the same UUID after a lost response and reload', async () => {
  const judge: Me = { id: 1, name: 'Судья', avatarUrl: '', isAdmin: true }
  const backend = fakeBackend({ me: judge, items: [
    { id: 'parachute', name: 'Парашют', kind: 'bonus' },
    { id: 'borrow_game', name: 'Чужая игра', kind: 'effect' },
    { id: 'retro_vibe', name: 'Ретро', kind: 'drop' },
  ].map((it) => ({ ...it, concept: '', defaultWeight: 1, weight: 1, enabled: true, grantable: true, params: [], specialGames: [] })) })
  backend.addEvent('lbr', 'ЛБР', judge)
  await backend.fetch('/api/events/lbr/join', { method: 'POST' })
  const event = await (await backend.fetch('/api/events/lbr')).json()
  await backend.fetch('/api/events/lbr', { method: 'PATCH', body: JSON.stringify({
    settings: { ...event.settings, weights: { borrow_game: 0 }, disabled: ['retro_vibe'] },
  }) })
  backend.on('GET', /\/queue$/, () => [])
  const committed = new Map<string, GrantItemRequest>()
  const requests: GrantItemRequest[] = []
  backend.on('POST', /\/grants$/, (body) => {
    const request = body as GrantItemRequest
    requests.push(request)
    if (!committed.has(request.requestId)) committed.set(request.requestId, request)
    return { item: { id: 10, name: 'Чужая игра' }, activityId: 20 }
  })
  vi.stubGlobal('fetch', async (input: string, init?: RequestInit) => {
    const response = await backend.fetch(input, init)
    if (input.endsWith('/grants') && requests.length === 1) throw new TypeError('Failed to fetch')
    return response
  })
  const open = () => renderApp('/e/lbr/judge')
  const submit = async () => {
    const select = await screen.findByLabelText('Предмет')
    const effect = await within(select).findByRole('option', { name: 'Чужая игра' })
    expect(effect).toBeEnabled()
    expect(within(select).getByRole('option', { name: 'Парашют' })).toBeEnabled()
    expect(within(select).getByRole('option', { name: 'Ретро' })).toBeEnabled()
    fireEvent.change(select, { target: { value: effect.getAttribute('value') } })
    fireEvent.change(screen.getByLabelText('Получатель'), { target: { value: '1' } })
    fireEvent.change(screen.getByLabelText('Причина выдачи'), { target: { value: 'По решению судьи' } })
    fireEvent.click(screen.getByRole('button', { name: 'Выдать' }))
  }

  open()
  await submit()
  await screen.findByText(/Нет связи с сервером/)
  expect(committed.size).toBe(1)

  cleanup()
  open()
  expect(await screen.findByText('По решению судьи')).toBeInTheDocument()
  expect(requests).toHaveLength(1)
  fireEvent.click(screen.getByRole('button', { name: 'Повторить отправку' }))
  await screen.findByRole('heading', { name: 'Выдать предмет' })
  expect(requests).toHaveLength(2)
  expect(requests[1]).toEqual(requests[0])
  expect(committed.size).toBe(1)

  await submit()
  await screen.findByRole('heading', { name: 'Выдать предмет' })
  expect(requests).toHaveLength(3)
  expect(requests[2]?.requestId).not.toBe(requests[0]?.requestId)
  expect(committed.size).toBe(2)
})

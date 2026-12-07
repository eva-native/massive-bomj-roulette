import { cleanup, fireEvent, screen, within } from '@testing-library/react'
import { expect, it, vi } from 'vitest'
import type { GrantItemRequest, Me } from '@/api/types.gen'
import { fakeBackend } from '@/test/fakeBackend'
import { renderApp } from '@/test/renderApp'

it('repeats a committed grant with the same UUID after a lost response and reload', async () => {
  const judge: Me = { id: 1, name: 'Судья', avatarUrl: '', isAdmin: true }
  const backend = fakeBackend({ me: judge, items: [{
    id: 'parachute', name: 'Парашют', kind: 'bonus', concept: '', defaultWeight: 1,
    weight: 1, enabled: true, grantable: true, params: [], specialGames: [],
  }] })
  backend.addEvent('lbr', 'ЛБР', judge)
  await backend.fetch('/api/events/lbr/join', { method: 'POST' })
  backend.on('GET', /\/queue$/, () => [])
  backend.on('GET', /\/activity\?/, () => [])
  const committed = new Map<string, GrantItemRequest>()
  const requests: GrantItemRequest[] = []
  backend.on('POST', /\/grants$/, (body) => {
    const request = body as GrantItemRequest
    requests.push(request)
    if (!committed.has(request.requestId)) committed.set(request.requestId, request)
    return { item: { id: 10, name: 'Парашют' }, activityId: 20 }
  })
  vi.stubGlobal('fetch', async (input: string, init?: RequestInit) => {
    const response = await backend.fetch(input, init)
    if (input.endsWith('/grants') && requests.length === 1) throw new TypeError('Failed to fetch')
    return response
  })
  const open = () => renderApp('/e/lbr/judge')
  const submit = async () => {
    const bonus = await screen.findByLabelText('Бонус')
    await within(bonus).findByRole('option', { name: 'Парашют' })
    fireEvent.change(bonus, { target: { value: 'parachute' } })
    fireEvent.change(screen.getByLabelText('Получатель'), { target: { value: '1' } })
    fireEvent.change(screen.getByLabelText('Причина выдачи'), { target: { value: 'По решению судьи' } })
    fireEvent.click(screen.getByRole('button', { name: 'Выдать в Карман' }))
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
  await screen.findByRole('heading', { name: 'Выдать бонус' })
  expect(requests).toHaveLength(2)
  expect(requests[1]).toEqual(requests[0])
  expect(committed.size).toBe(1)

  await submit()
  await screen.findByRole('heading', { name: 'Выдать бонус' })
  expect(requests).toHaveLength(3)
  expect(requests[2]?.requestId).not.toBe(requests[0]?.requestId)
  expect(committed.size).toBe(2)
})

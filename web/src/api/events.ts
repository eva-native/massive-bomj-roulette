import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from './client'
import type {
  CreateEventRequest,
  EventDetail,
  EventSummary,
  Game,
  GameInput,
  ItemDef,
  Member,
  Movie,
  MovieInput,
  UpdateEventRequest,
  UpdateMemberRequest,
  UpdateMemberProfileRequest,
} from './types.gen'

export const eventKeys = {
  list: ['events'] as const,
  detail: (slug: string) => ['events', slug] as const,
  items: (slug: string) => ['events', slug, 'items'] as const,
  games: (slug: string) => ['events', slug, 'games'] as const,
  movies: (slug: string) => ['events', slug, 'movies'] as const,
}

const base = (slug: string) => `/api/events/${encodeURIComponent(slug)}`

export function useEvents() {
  return useQuery({ queryKey: eventKeys.list, queryFn: () => api<EventSummary[]>('/api/events') })
}

export function useEvent(slug: string, enabled = true) {
  return useQuery({ queryKey: eventKeys.detail(slug), queryFn: () => api<EventDetail>(base(slug)), enabled })
}

export function useItems(slug: string, enabled = true) {
  return useQuery({ queryKey: eventKeys.items(slug), queryFn: () => api<ItemDef[]>(`${base(slug)}/items`), enabled })
}

export function useGames(slug: string) {
  return useQuery({ queryKey: eventKeys.games(slug), queryFn: () => api<Game[]>(`${base(slug)}/games`) })
}

export function usePrivateGames(slug: string, judgeId: number | undefined) {
  return useQuery({
    queryKey: [...eventKeys.games(slug), 'private', judgeId],
    queryFn: () => api<Game[]>(`${base(slug)}/games?private=1`),
    enabled: judgeId !== undefined,
  })
}

export function useMovies(slug: string) {
  return useQuery({ queryKey: eventKeys.movies(slug), queryFn: () => api<Movie[]>(`${base(slug)}/movies`) })
}

export function useCreateEvent() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (req: CreateEventRequest) => api<EventDetail>('/api/events', { method: 'POST', json: req }),
    onSuccess: (ev) => {
      qc.setQueryData(eventKeys.detail(ev.slug), ev)
      void qc.invalidateQueries({ queryKey: eventKeys.list, exact: true })
    },
  })
}

/**
 * Mutations that return the updated event detail. A change of members
 * changes who plays, so it also refreshes the boards and the leaderboard.
 */
function useEventMutation<V>(slug: string, fn: (v: V) => Promise<EventDetail>, opts: { members?: boolean } = {}) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: fn,
    onSuccess: (ev) => {
      const detail = eventKeys.detail(slug)
      qc.setQueryData(detail, ev)
      void qc.invalidateQueries({ queryKey: eventKeys.list, exact: true })
      if (opts.members) {
        void qc.invalidateQueries({ queryKey: detail, predicate: (q) => q.queryKey.length > detail.length })
      } else {
        void qc.invalidateQueries({ queryKey: eventKeys.items(slug) })
      }
    },
  })
}

export function useUpdateEvent(slug: string) {
  return useEventMutation(slug, (req: UpdateEventRequest) => api<EventDetail>(base(slug), { method: 'PATCH', json: req }), { members: true })
}

export function useJoinEvent(slug: string) {
  return useEventMutation(
    slug,
    (invite: string) => api<EventDetail>(`${base(slug)}/join${invite ? `?invite=${encodeURIComponent(invite)}` : ''}`, { method: 'POST' }),
    { members: true },
  )
}

/** A new invite code; the old link stops working. Judges only. */
export function useNewInvite(slug: string) {
  return useEventMutation(slug, () => api<EventDetail>(`${base(slug)}/invite`, { method: 'POST' }))
}

/** The link that lets people join an invite-only event. */
export function inviteLink(slug: string, code: string) {
  return `${window.location.origin}/e/${encodeURIComponent(slug)}?invite=${encodeURIComponent(code)}`
}

export function useUpdateMember(slug: string) {
  return useEventMutation(
    slug,
    ({ userId, ...req }: UpdateMemberRequest & { userId: number }) => api<EventDetail>(`${base(slug)}/members/${userId}`, { method: 'PATCH', json: req }),
    { members: true },
  )
}

export function useRemoveMember(slug: string) {
  return useEventMutation(slug, (userId: number) => api<EventDetail>(`${base(slug)}/members/${userId}`, { method: 'DELETE' }), { members: true })
}

export function useUpdateMemberProfile(slug: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (req: UpdateMemberProfileRequest) => api<Member>(`${base(slug)}/members/me/profile`, { method: 'PATCH', json: req }),
    onSuccess: () => qc.invalidateQueries({ queryKey: eventKeys.detail(slug) }),
  })
}

/** Create, update and delete mutations for a pool list (games or movies). */
function usePoolMutations<Input, Result>(slug: string, kind: 'games' | 'movies') {
  const qc = useQueryClient()
  const key = kind === 'games' ? eventKeys.games(slug) : eventKeys.movies(slug)
  const url = `${base(slug)}/${kind}`
  const onSuccess = () => qc.invalidateQueries({ queryKey: key })
  return {
    add: useMutation({ mutationFn: (input: Input) => api<Result>(url, { method: 'POST', json: input }), onSuccess }),
    update: useMutation({
      mutationFn: ({ id, input }: { id: number; input: Input }) => api<Result>(`${url}/${id}`, { method: 'PATCH', json: input }),
      onSuccess,
    }),
    remove: useMutation({ mutationFn: (id: number) => api<void>(`${url}/${id}`, { method: 'DELETE' }), onSuccess }),
  }
}

export const useGameMutations = (slug: string) => usePoolMutations<GameInput, Game>(slug, 'games')
export const useMovieMutations = (slug: string) => usePoolMutations<MovieInput, Movie>(slug, 'movies')

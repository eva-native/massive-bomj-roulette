import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { useEffect, useState } from 'react'
import { finishKey, rememberSubmittedReview } from '@/lib/finishDraft'
import { api, ApiError } from './client'
import { eventKeys } from './events'
import type {
  ActivityEntry,
  ActivityStats,
  ConfirmPlaythroughRequest,
  ConfirmRequest,
  EditPlaythroughRequest,
  EditReviewRequest,
  FinishRequest,
  GrantItemRequest,
  GrantPointsRequest,
  GrantItemResponse,
  LeaderboardRow,
  PlayTime,
  PlayTimeRequest,
  PlayerView,
  QueueEntry,
  SpinResult,
  WatchMovieRequest,
} from './types.gen'

export const playKeys = {
  player: (slug: string, id: number) => ['events', slug, 'players', id] as const,
  leaderboard: (slug: string) => ['events', slug, 'leaderboard'] as const,
  queue: (slug: string) => ['events', slug, 'queue'] as const,
  activity: (slug: string) => ['events', slug, 'activity'] as const,
  activityStats: (slug: string) => ['events', slug, 'activity-stats'] as const,
  playTime: (slug: string, id: number) => ['events', slug, 'playtime', id] as const,
}

const base = (slug: string) => `/api/events/${encodeURIComponent(slug)}`

export function usePlayer(slug: string, id: number | undefined) {
  return useQuery({
    queryKey: playKeys.player(slug, id ?? 0),
    queryFn: () => api<PlayerView>(`${base(slug)}/players/${id}`),
    enabled: id !== undefined,
  })
}

export function useLeaderboard(slug: string) {
  return useQuery({ queryKey: playKeys.leaderboard(slug), queryFn: () => api<LeaderboardRow[]>(`${base(slug)}/leaderboard`) })
}

export function useQueue(slug: string, enabled: boolean) {
  return useQuery({ queryKey: playKeys.queue(slug), queryFn: () => api<QueueEntry[]>(`${base(slug)}/queue`), enabled })
}

export function useActivity(slug: string) {
  return useQuery({ queryKey: playKeys.activity(slug), queryFn: () => api<ActivityEntry[]>(`${base(slug)}/activity?limit=50`) })
}

const activityPageSize = 50

type ActivityHead = { entries: ActivityEntry[]; hasOlder: boolean }

function activityPage(slug: string, beforeId: number | undefined, signal: AbortSignal) {
  return api<ActivityEntry[]>(
    `${base(slug)}/activity?limit=${activityPageSize}${beforeId === undefined ? '' : `&beforeId=${beforeId}`}`,
    { signal },
  )
}

export function useActivityFeed(slug: string) {
  const qc = useQueryClient()
  const queryKey = ['events', slug, 'activity-head'] as const
  const head = useQuery({
    queryKey,
    queryFn: async ({ signal }): Promise<ActivityHead> => {
      let page = await activityPage(slug, undefined, signal)
      const current = qc.getQueryData<ActivityHead>(queryKey)
      if (current === undefined) return { entries: page, hasOlder: page.length === activityPageSize }
      const newest = current.entries[0]?.id

      // Fetch only the gap after the cached head, including after reconnects.
      // Saved older pages remain anchored to the oldest entry in the head.
      const added: ActivityEntry[] = []
      for (;;) {
        added.push(...page.filter((row) => newest === undefined || row.id > newest))
        const oldest = page.at(-1)?.id
        if (page.length < activityPageSize || oldest === undefined || (newest !== undefined && oldest <= newest)) break
        page = await activityPage(slug, oldest, signal)
      }
      return added.length ? { ...current, entries: [...added, ...current.entries] } : current
    },
  })
  const anchor = head.data?.entries.at(-1)?.id
  const history = useInfiniteQuery({
    queryKey: ['events', slug, 'activity-history', anchor],
    // History is immutable and is fetched only by the earlier-events button.
    enabled: false,
    initialPageParam: anchor,
    queryFn: ({ pageParam, signal }) => activityPage(slug, pageParam, signal),
    getNextPageParam: (lastPage) => lastPage.length === activityPageSize ? lastPage.at(-1)?.id : undefined,
  })
  return {
    entries: [...(head.data?.entries ?? []), ...(history.data?.pages.flat() ?? [])],
    error: head.error ?? history.error,
    isPending: head.isPending,
    hasOlder: history.data ? history.hasNextPage : head.data?.hasOlder,
    isFetchingOlder: history.isFetchingNextPage,
    loadOlder: () => history.fetchNextPage({ cancelRefetch: false }),
  }
}

export function useActivityStats(slug: string) {
  return useQuery({
    queryKey: playKeys.activityStats(slug),
    queryFn: () => api<ActivityStats>(`${base(slug)}/activity/stats`),
    refetchInterval: 60_000,
  })
}

/** After any game action everything about the event may have changed. */
function useRefreshEvent(slug: string) {
  const qc = useQueryClient()
  return () => qc.invalidateQueries({ queryKey: eventKeys.detail(slug) })
}

/** Spinning returns the wheel snapshot and result; the caller animates it and then applies the new view. */
export function useSpin(slug: string) {
  return useMutation({
    mutationFn: (stepId: number) => api<SpinResult>(`${base(slug)}/steps/${stepId}/spin`, { method: 'POST' }),
  })
}

/** Actions that return the acting player's new view. */
function usePlayerAction<V>(slug: string, fn: (v: V) => Promise<PlayerView>) {
  const qc = useQueryClient()
  const refresh = useRefreshEvent(slug)
  return useMutation({
    mutationFn: fn,
    onSuccess: (view) => {
      qc.setQueryData(playKeys.player(slug, view.player.id), view)
      void refresh()
    },
  })
}

export function useChoose(slug: string) {
  return usePlayerAction(slug, ({ stepId, choice }: { stepId: number; choice: number }) =>
    api<PlayerView>(`${base(slug)}/steps/${stepId}/choose`, { method: 'POST', json: { choice } }),
  )
}

export function useAcknowledgeSpin(slug: string) {
  return usePlayerAction(slug, (spinId: number) =>
    api<PlayerView>(`${base(slug)}/spins/${spinId}/acknowledge`, { method: 'POST' }),
  )
}

export function useWatchMovie(slug: string) {
  return usePlayerAction(slug, ({ stepId, ...req }: WatchMovieRequest & { stepId: number }) =>
    api<PlayerView>(`${base(slug)}/steps/${stepId}/watch`, { method: 'POST', json: req }),
  )
}

export function useFinish(slug: string) {
  return usePlayerAction(slug, async ({ stepId, playthroughId, ...req }: FinishRequest & { stepId: number; playthroughId: number }) => {
    const view = await api<PlayerView>(`${base(slug)}/steps/${stepId}/finish`, { method: 'POST', json: req })
    if (!view.history.some((entry) => entry.id === playthroughId && entry.confirmed)) {
      rememberSubmittedReview(finishKey(slug, playthroughId), req.review.trim())
    }
    return view
  })
}

export function useUseItem(slug: string) {
  return usePlayerAction(slug, (itemId: number) => api<PlayerView>(`${base(slug)}/items/${itemId}/use`, { method: 'POST' }))
}

/** Actions without a body in the answer; they refresh the event. */
function useEventAction<V>(slug: string, fn: (v: V) => Promise<void>) {
  const refresh = useRefreshEvent(slug)
  return useMutation({ mutationFn: fn, onSuccess: () => refresh() })
}

export function useItemInput(slug: string, asJudge: boolean) {
  return useEventAction(slug, ({ itemId, values }: { itemId: number; values: Record<string, unknown> }) =>
    api<void>(`${base(slug)}/items/${itemId}/input`, { method: asJudge ? 'PATCH' : 'POST', json: { values } }),
  )
}

export function useConfirmGame(slug: string) {
  const refresh = useRefreshEvent(slug)
  return useMutation({
    mutationFn: ({ id, ...req }: ConfirmPlaythroughRequest & { id: number }) =>
      api<void>(`${base(slug)}/playthroughs/${id}/confirm`, { method: 'POST', json: req }),
    onSuccess: () => refresh(),
    onError: (err) => { if (err instanceof ApiError && err.status === 409) void refresh() },
  })
}

export function useGrantItem(slug: string) {
  const refresh = useRefreshEvent(slug)
  return useMutation({
    mutationFn: (req: GrantItemRequest) => api<GrantItemResponse>(`${base(slug)}/grants`, { method: 'POST', json: req }),
    onSuccess: () => { void refresh() },
  })
}

export function useGrantPoints(slug: string) {
  return useEventAction(slug, (req: GrantPointsRequest) =>
    api<void>(`${base(slug)}/point-grants`, { method: 'POST', json: req }),
  )
}

export function useConfirmItem(slug: string) {
  return useEventAction(slug, ({ id, ...req }: ConfirmRequest & { id: number }) =>
    api<void>(`${base(slug)}/items/${id}/confirm`, { method: 'POST', json: req }),
  )
}

/**
 * The live stream's state: `reconnecting` once it has been down for a while,
 * `closed` when reopening it keeps failing (a page reload may help then).
 */
export type StreamStatus = 'live' | 'reconnecting' | 'closed'

export type EventStream = {
  status: StreamStatus
  /**
   * How many times the page refetched after the stream came back, counted once
   * the refetched data is in: a page that sees it change holds fresh data.
   */
  resyncs: number
}

/**
 * How long the stream may be down before the page says so. The server tells
 * the browser to retry after 3 s (`retry: 3000`), so a normal reconnect takes
 * a bit longer than that and must not flash the notice.
 */
export const STREAM_DOWN_NOTICE_MS = 8000

/** Reopening a stream the browser gave up on: the first wait, the longest wait, and after how many failures to ask for a reload. */
export const STREAM_REOPEN_FIRST_MS = 3000
const STREAM_REOPEN_MAX_MS = 60_000
export const STREAM_REOPEN_NOTICE_AFTER = 5

/**
 * Listens to the event's live stream and refetches whatever is shown. The
 * server does not replay messages sent while the stream was down, so when it
 * opens after any failure, everything is fetched again. Nothing is fetched
 * while it is down: the server is likely unreachable then, and a failed fetch
 * would replace the page with an error.
 */
export function useEventStream(slug: string): EventStream {
  const qc = useQueryClient()
  // Keyed by slug: another event starts from a clean state, not with this one's notice.
  const [state, setState] = useState({ slug, status: 'live' as StreamStatus, resyncs: 0 })
  useEffect(() => {
    if (typeof EventSource === 'undefined') return
    let alive = true
    const update = (patch: { status: StreamStatus }) => setState((s) => ({ ...(s.slug === slug ? s : { slug, status: 'live' as StreamStatus, resyncs: 0 }), ...patch }))
    const refresh = () => qc.invalidateQueries({ queryKey: eventKeys.detail(slug) })

    let es: EventSource
    let missed = false // the stream failed since it was last open: messages may be lost
    let failedReopens = 0
    let notice: ReturnType<typeof setTimeout> | undefined
    let reopen: ReturnType<typeof setTimeout> | undefined

    const onOpen = () => {
      clearTimeout(notice)
      notice = undefined
      failedReopens = 0
      if (!missed) return update({ status: 'live' })
      missed = false
      update({ status: 'live' })
      void refresh().then(() => alive && setState((s) => (s.slug === slug ? { ...s, resyncs: s.resyncs + 1 } : s)))
    }
    const onError = () => {
      missed = true
      notice ??= setTimeout(() => update({ status: 'reconnecting' }), STREAM_DOWN_NOTICE_MS)
      if (es.readyState !== EventSource.CLOSED) return // the browser retries by itself
      // The browser gave up, e.g. a proxy answered 502 during a deploy. Open a
      // new stream, waiting longer each time; the OBS overlay depends on it.
      failedReopens++
      if (failedReopens >= STREAM_REOPEN_NOTICE_AFTER) update({ status: 'closed' })
      reopen = setTimeout(connect, Math.min(STREAM_REOPEN_FIRST_MS * 2 ** (failedReopens - 1), STREAM_REOPEN_MAX_MS))
    }
    const connect = () => {
      es = new EventSource(`${base(slug)}/stream`)
      es.addEventListener('change', () => void refresh())
      es.addEventListener('open', onOpen)
      es.addEventListener('error', onError)
    }

    connect()
    return () => {
      alive = false
      clearTimeout(notice)
      clearTimeout(reopen)
      es.close()
    }
  }, [slug, qc])
  return state.slug === slug ? { status: state.status, resyncs: state.resyncs } : { status: 'live', resyncs: 0 }
}

export function useUndoStep(slug: string) {
  return useEventAction(slug, (playerId: number) => api<void>(`${base(slug)}/players/${playerId}/undo`, { method: 'POST' }))
}

export function useEditPlaythrough(slug: string) {
  return useEventAction(slug, ({ id, ...req }: EditPlaythroughRequest & { id: number }) =>
    api<void>(`${base(slug)}/playthroughs/${id}`, { method: 'PATCH', json: req }),
  )
}

export function useEditReview(slug: string) {
  return useEventAction(slug, ({ id, ...req }: EditReviewRequest & { id: number }) =>
    api<void>(`${base(slug)}/playthroughs/${id}/review`, { method: 'PATCH', json: req }),
  )
}

/** The time the player saved for the game they are playing now. */
export function usePlayTime(slug: string, playerId: number) {
  return useQuery({
    queryKey: playKeys.playTime(slug, playerId),
    queryFn: () => api<PlayTime>(`${base(slug)}/players/${playerId}/playtime`),
  })
}

/** Adds a timer session to the saved time ({ addMs }) or replaces it ({ setMs }). */
export function useUpdatePlayTime(slug: string, playerId: number) {
  const qc = useQueryClient()
  return useMutation({
    mutationKey: playKeys.playTime(slug, playerId),
    mutationFn: (req: Partial<PlayTimeRequest>) =>
      api<PlayTime>(`${base(slug)}/players/${playerId}/playtime`, { method: 'POST', json: { addMs: 0, setMs: null, ...req } }),
    onSuccess: (v) => qc.setQueryData(playKeys.playTime(slug, playerId), v),
  })
}

export function useFinishEvent(slug: string) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: () => api<void>(`${base(slug)}/finish`, { method: 'POST' }),
    onSuccess: () => qc.invalidateQueries({ queryKey: ['events'] }),
  })
}

/** The download link of the event's full export (judges only). */
export const exportUrl = (slug: string) => `${base(slug)}/export`

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api, ApiError } from './client'
import { eventKeys } from './events'
import type { AppConfig, DevLoginRequest, Me, Preferences, PreferencesPatch } from './types.gen'

export const queryKeys = {
  config: ['config'] as const,
  me: ['me'] as const,
  preferences: (id: number) => ['preferences', id] as const,
}

export function usePreferences(id: number | undefined) {
  return useQuery({
    queryKey: queryKeys.preferences(id ?? 0),
    queryFn: () => api<Preferences>('/api/me/preferences'),
    enabled: id !== undefined,
  })
}

export function usePatchPreferences(id: number | undefined) {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (req: PreferencesPatch) => api<Preferences>('/api/me/preferences', { method: 'PATCH', json: req }),
    onSuccess: () => id === undefined ? undefined : qc.invalidateQueries({ queryKey: queryKeys.preferences(id) }),
  })
}

export function useAppConfig() {
  return useQuery({
    queryKey: queryKeys.config,
    queryFn: () => api<AppConfig>('/api/config'),
    staleTime: Infinity,
  })
}

/** How often to ask again who is logged in while the server does not answer. */
export const ME_RETRY_MS = 10_000

/**
 * The logged-in user, or null when nobody is logged in. An error means the
 * server did not answer; it is asked again until it does, so the header
 * recovers without a reload.
 */
export function useMe() {
  return useQuery({
    queryKey: queryKeys.me,
    queryFn: async () => {
      try {
        return await api<Me>('/api/me')
      } catch (err) {
        if (err instanceof ApiError && err.status === 401) return null
        throw err
      }
    },
    refetchInterval: (query) => (query.state.status === 'error' ? ME_RETRY_MS : false),
  })
}

export function useDevLogin() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: (req: DevLoginRequest) => api<Me>('/auth/dev/login', { method: 'POST', json: req }),
    onSuccess: (me) => qc.setQueryData(queryKeys.me, me),
  })
}

export function useLogout() {
  const qc = useQueryClient()
  return useMutation({
    mutationFn: () => api<void>('/auth/logout', { method: 'POST' }),
    onSuccess: async () => {
      await qc.cancelQueries({ queryKey: queryKeys.me, exact: true })
      qc.setQueryData(queryKeys.me, null)
      // Event details, lists and player boards carry viewer-specific permissions.
      void qc.resetQueries({ queryKey: eventKeys.list })
    },
  })
}

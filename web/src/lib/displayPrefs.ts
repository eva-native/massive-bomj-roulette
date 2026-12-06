import { useEffect, useSyncExternalStore } from 'react'
import { useMe, usePatchPreferences, usePreferences } from '@/api/hooks'
import type { Preferences } from '@/api/types.gen'

const changed = 'mbr:guest-preferences'
const fallback = new Map<string, string>()
const themeCache = 'mbr:theme'
const themeSource = 'mbr:theme-source'

function read(key: string) {
  try { return fallback.get(key) ?? localStorage.getItem(key) } catch { return fallback.get(key) }
}

function write(key: string, value: string) {
  try {
    localStorage.setItem(key, value)
    fallback.delete(key)
  } catch { fallback.set(key, value) }
}

function subscribe(notify: () => void) {
  window.addEventListener(changed, notify)
  window.addEventListener('storage', notify)
  return () => {
    window.removeEventListener(changed, notify)
    window.removeEventListener('storage', notify)
  }
}

function usePreference<K extends keyof Preferences>(key: K, initial: Preferences[K], decode: (raw: string) => Preferences[K]) {
  const me = useMe()
  const query = usePreferences(me.data?.id)
  const patch = usePatchPreferences(me.data?.id)
  const localKey = `mbr:guest:${key}`
  const local = useSyncExternalStore(subscribe, () => read(localKey))
  const guest = me.data === null
  const ready = guest || (query.data !== undefined && !patch.isPending)
  const cachedGuestTheme = key === 'theme' && read(themeSource) !== 'account' ? read(themeCache) : null
  const guestValue = local ?? cachedGuestTheme
  const value = guest && guestValue != null ? decode(guestValue) : query.data?.[key] ?? initial
  const set = (next: Preferences[K]) => {
    if (!ready) return
    if (guest) {
      write(localKey, String(next))
      window.dispatchEvent(new Event(changed))
    } else {
      patch.mutate({ [key]: next })
    }
  }
  return [value, set, { ready, guest, resolved: guest || query.data !== undefined, error: patch.error ?? query.error }] as const
}

type Preference = 'compact' | 'judgeBadge' | 'timerHint'
const defaults = { compact: false, judgeBadge: true, timerHint: true }
export function useDisplayPref(key: Preference) {
  return usePreference(key, defaults[key], (raw) => raw === 'true')
}

const parseTheme = (raw: string) => raw === 'light' ? 'light' : 'dark'
export function useTheme() {
  const firstFrame = useSyncExternalStore(subscribe, () => read(themeCache))
  const [value, set, state] = usePreference('theme', 'dark', parseTheme)
  const theme = state.resolved ? parseTheme(value) : parseTheme(firstFrame ?? 'dark')
  useEffect(() => {
    document.documentElement.dataset.theme = theme
    if (state.resolved) {
      write(themeSource, state.guest ? 'guest' : 'account')
      write(themeCache, theme)
    }
  }, [theme, state.guest, state.resolved])
  return [theme, (next: 'dark' | 'light') => set(next), state] as const
}

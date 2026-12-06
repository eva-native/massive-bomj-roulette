import { useEffect, useState, useSyncExternalStore } from 'react'

/**
 * The stopwatch of the current play session. It lives in this browser only
 * (localStorage), so a pause survives reloads and closed tabs; finished
 * sessions are saved on the server as play sessions.
 */
type Stored = { elapsedMs: number; startedAt: number | null }

const empty: Stored = { elapsedMs: 0, startedAt: null }
const encodedEmpty = JSON.stringify(empty)
const memory = new Map<string, string>()
const timerChanged = 'mbr:timer-changed'

export function timerKey(slug: string, playthroughId: number) {
  return `mbr:timer:${slug}:${playthroughId}`
}

function rawTimer(key: string) {
  try { return memory.get(key) ?? localStorage.getItem(key) ?? encodedEmpty }
  catch { return memory.get(key) ?? encodedEmpty }
}

function decode(raw: string): Stored {
  try {
    const v = JSON.parse(raw) as Partial<Stored>
    return {
      elapsedMs: typeof v.elapsedMs === 'number' && Number.isFinite(v.elapsedMs) ? Math.max(0, v.elapsedMs) : 0,
      startedAt: typeof v.startedAt === 'number' && Number.isFinite(v.startedAt) ? v.startedAt : null,
    }
  } catch {
    return empty
  }
}

function subscribe(changed: () => void) {
  window.addEventListener(timerChanged, changed)
  window.addEventListener('storage', changed)
  return () => {
    window.removeEventListener(timerChanged, changed)
    window.removeEventListener('storage', changed)
  }
}

/** Read the running flag without starting a second stopwatch or writing its state. */
export function useTimerRunning(key: string | undefined): boolean {
  return useSyncExternalStore(
    subscribe,
    () => Boolean(key && decode(rawTimer(key)).startedAt !== null),
    () => false,
  )
}

function store(key: string, v: Stored) {
  const raw = JSON.stringify(v)
  try {
    if (raw === encodedEmpty) localStorage.removeItem(key)
    else localStorage.setItem(key, raw)
    memory.delete(key)
  } catch {
    // Storage may be blocked (private mode); the timer still works until reload.
    memory.set(key, raw)
  }
  window.dispatchEvent(new Event(timerChanged))
}

export type LocalTimer = {
  ms: number
  running: boolean
  persistent: boolean
  start: () => void
  pause: () => number
  readElapsed: () => number
  /** Clear only the paused session that was successfully saved by the API. */
  clearSaved: (ms: number) => void
  /** Sets the time of the current session, keeping it running if it was. */
  set: (ms: number) => void
  reset: () => void
}

export function useLocalTimer(key: string): LocalTimer {
  const state = decode(useSyncExternalStore(subscribe, () => rawTimer(key), () => encodedEmpty))
  const [now, setNow] = useState(() => Date.now())
  const persistent = useSyncExternalStore(subscribe, () => !memory.has(key), () => true)

  // Probe writes on mount, including private mode where reads can still work.
  useEffect(() => store(key, decode(rawTimer(key))), [key])
  useEffect(() => {
    if (state.startedAt === null) return
    const id = setInterval(() => setNow(Date.now()), 1000)
    return () => clearInterval(id)
  }, [state.startedAt])

  const elapsed = (s: Stored, at: number) => s.elapsedMs + (s.startedAt === null ? 0 : Math.max(0, at - s.startedAt))
  return {
    ms: elapsed(state, now),
    running: state.startedAt !== null,
    persistent,
    start: () => {
      const current = decode(rawTimer(key))
      if (current.startedAt !== null) return
      const at = Date.now()
      setNow(at)
      store(key, { ...current, startedAt: at })
    },
    pause: () => {
      const at = Date.now()
      const ms = elapsed(decode(rawTimer(key)), at)
      setNow(at)
      store(key, { elapsedMs: ms, startedAt: null })
      return ms
    },
    readElapsed: () => elapsed(decode(rawTimer(key)), Date.now()),
    clearSaved: (ms) => {
      const current = decode(rawTimer(key))
      if (current.startedAt === null && current.elapsedMs === ms) store(key, empty)
    },
    set: (ms) => {
      const at = Date.now()
      const current = decode(rawTimer(key))
      setNow(at)
      store(key, { elapsedMs: Math.max(0, ms), startedAt: current.startedAt === null ? null : at })
    },
    reset: () => store(key, empty),
  }
}

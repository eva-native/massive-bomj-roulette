import { useUiMock } from '@/mocks/mbrUiMocks'

type Preference = 'compact' | 'judgeBadge' | 'timerHint'
const defaults = { compact: false, judgeBadge: true, timerHint: true }
export function useDisplayPref(key: Preference) {
  let initial = defaults[key]
  try {
    const saved = localStorage.getItem(`mbr:display:${key}`)
    if (saved !== null) initial = saved === 'true'
  } catch { /* Storage is optional. */ }
  const [enabled, setEnabled] = useUiMock(`display:${key}`, initial)
  return [enabled, (value: boolean) => setEnabled(() => value)] as const
}

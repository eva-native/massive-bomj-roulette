import { useTheme } from '@/lib/displayPrefs'

export function ThemeToggle() {
  const [theme, setTheme, state] = useTheme()
  const dark = theme === 'dark'
  return <button type="button" className="theme-toggle flex shrink-0 items-center gap-1.5" disabled={!state.ready} onClick={() => setTheme(dark ? 'light' : 'dark')} aria-label="Переключить тему" title={state.error?.message ?? 'Переключить тему'}>
    <span>{dark ? '☀' : '☾'}</span><span className="hidden xl:inline">{dark ? 'Светлая' : 'Тёмная'}</span>
  </button>
}

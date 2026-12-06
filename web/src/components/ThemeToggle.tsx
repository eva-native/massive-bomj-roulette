import { useTheme } from '@/mocks/mbrUiMocks'

export function ThemeToggle() {
  const [theme, setTheme] = useTheme()
  const dark = theme === 'dark'
  return <button type="button" className="theme-toggle flex shrink-0 items-center gap-1.5" onClick={() => setTheme(dark ? 'light' : 'dark')} aria-label="Переключить тему" title="Переключить тему">
    <span>{dark ? '☀' : '☾'}</span><span className="hidden xl:inline">{dark ? 'Светлая' : 'Тёмная'}</span>
  </button>
}

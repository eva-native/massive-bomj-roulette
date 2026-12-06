import { useLayoutEffect, useRef, useState, type ReactNode } from 'react'
import { Link } from 'react-router'

type Tab = { to: string; label: string; accessibleLabel?: string; mark?: 'action' | 'timer'; count?: number; unavailable?: boolean; action?: () => void }
const paths: Record<string, string> = {
  '': 'M3 21h18M6 17v-6m6 6V3m6 14V8',
  play: 'M12 4a8 8 0 1 0 0 16 8 8 0 0 0 0-16Zm0 4v5l3 2',
  judge: 'M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18Zm-4 9 3 3 5-6',
  games: 'M5 6h14a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2Zm1 6h5m-2.5-2.5v5M16 11h1',
  menu: 'M4 6h16M4 12h16M4 18h16',
}
function MobileIcon({ tab, alwaysVisible = false }: { tab: string; alwaysVisible?: boolean }) {
  if (!paths[tab]) return null
  return <svg aria-hidden className={alwaysVisible ? 'size-5' : 'size-5 md:hidden'} viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8" strokeLinecap="round" strokeLinejoin="round"><path d={paths[tab]} /></svg>
}

/** Scroll only the tab row; bringing the active tab into view must not move the page. */
export function EventTabs({ base, tabs, active, profile, chip, accountAction }: {
  base: string; tabs: Tab[]; active: string; profile?: ReactNode; chip?: ReactNode; accountAction?: ReactNode
}) {
  const ref = useRef<HTMLElement>(null)
  const drawer = useRef<HTMLDialogElement>(null)
  const [open, setOpen] = useState(false)
  const openMenu = () => {
    drawer.current?.showModal()
    setOpen(true)
  }
  const labels = tabs.map((t) => t.label).join('|')
  useLayoutEffect(() => {
    const el = ref.current
    if (!el) return
    const reveal = () => {
      const selected = el.querySelector<HTMLElement>('[aria-current="page"]')
      if (selected) {
        const row = el.getBoundingClientRect()
        const tab = selected.getBoundingClientRect()
        if (tab.right > row.right - 16) el.scrollLeft += tab.right - row.right + 16
        else if (tab.left < row.left + 16) el.scrollLeft -= row.left - tab.left + 16
      }
    }
    const scrollTabs = (event: WheelEvent) => {
      if (window.innerWidth < 768 || Math.abs(event.deltaY) <= Math.abs(event.deltaX)) return
      const before = el.scrollLeft
      el.scrollLeft += event.deltaY * (event.deltaMode === 1 ? 16 : 1)
      if (before !== el.scrollLeft) event.preventDefault()
    }
    reveal()
    el.addEventListener('wheel', scrollTabs, { passive: false })
    window.addEventListener('resize', reveal)
    const desktop = window.matchMedia?.('(min-width: 768px)')
    const closeOnBreakpoint = () => {
      if (drawer.current?.open) drawer.current.close()
    }
    desktop?.addEventListener('change', closeOnBreakpoint)
    const ro = typeof ResizeObserver === 'undefined' ? undefined : new ResizeObserver(reveal)
    ro?.observe(el)
    return () => {
      window.removeEventListener('resize', reveal)
      desktop?.removeEventListener('change', closeOnBreakpoint)
      el.removeEventListener('wheel', scrollTabs)
      ro?.disconnect()
    }
  }, [active, base, labels])

  return (
    <>
    {chip && <button type="button" className="theme-toggle flex min-w-0 items-center gap-1 md:hidden" onClick={openMenu}>{chip}</button>}
    <button type="button" className="theme-toggle grid size-11 shrink-0 place-items-center md:order-last md:size-9 md:p-0"
      aria-label="Открыть меню" aria-haspopup="dialog" aria-expanded={open} onClick={openMenu}>
      <MobileIcon tab="menu" alwaysVisible />
    </button>
    <div className="event-tabs relative h-full min-w-0 max-md:h-auto md:flex-1">
      <nav ref={ref} aria-label="Разделы ивента" className="no-scrollbar flex h-full gap-1 overflow-x-auto overflow-y-hidden xl:justify-center-safe">
        {tabs.map((t) => t.unavailable ? (
          <button key={t.to} type="button" data-tab={t.to} disabled={!t.action} onClick={t.action}
            className="flex items-center gap-1.5 border-b-2 border-transparent px-2.5 text-xs whitespace-nowrap text-sub disabled:text-dim lg:px-3 lg:text-sm">
            <MobileIcon tab={t.to} />{t.label}
          </button>
        ) : (
          <Link key={t.to} data-tab={t.to} to={`${base}${t.to ? `/${t.to}` : ''}`} aria-current={active === t.to ? 'page' : undefined} aria-label={t.accessibleLabel ?? (t.count ? `${t.label} (${t.count})` : undefined)}
            className="flex items-center gap-1.5 border-b-2 border-transparent px-2.5 text-xs whitespace-nowrap lg:px-3 lg:text-sm">
            <MobileIcon tab={t.to} />{t.label}
            {!!t.count && <span aria-hidden className="judge-count accent-tag rounded px-1.5 py-0.5 font-mono text-[10px] font-bold">{t.count}</span>}
            {t.mark === 'action' && <span aria-hidden className="size-2 rounded-full bg-amber-500 max-md:absolute max-md:top-1 max-md:right-[12%]" />}
            {t.mark === 'timer' && <span aria-hidden className="max-md:absolute max-md:top-1 max-md:right-[12%]">⏱</span>}
          </Link>
        ))}
        <button type="button" className="mobile-menu" onClick={openMenu}><MobileIcon tab="menu" />Меню</button>
      </nav>
      <dialog ref={drawer} className="nav-drawer" aria-label="Меню ивента" onClose={() => setOpen(false)} onClick={(e) => { if (e.target === drawer.current) drawer.current.close() }}>
        <div className="flex min-h-full flex-col">
          <div className="flex items-start justify-between gap-2 border-b border-base p-4">
            {open && profile}
            <form method="dialog"><button className="theme-toggle grid size-11 place-items-center" aria-label="Закрыть">✕</button></form>
          </div>
          <div className="flex flex-col gap-1 p-3 text-sm">
            {[...tabs].sort((a, b) => Number(b.to === 'play') - Number(a.to === 'play')).map((tab) => tab.unavailable ? (
              <button key={tab.to} type="button" className="drawer-link min-h-11 text-left disabled:text-dim" disabled={!tab.action}
                onClick={() => { drawer.current?.close(); tab.action?.() }}>{tab.label}</button>
            ) : <Link key={tab.to} className="drawer-link flex min-h-11 items-center justify-between" aria-current={active === tab.to ? 'page' : undefined}
              to={`${base}${tab.to ? `/${tab.to}` : ''}`} onClick={() => drawer.current?.close()}>{tab.label}{!!tab.count && <span className="accent-tag rounded px-1.5 font-mono">{tab.count}</span>}</Link>)}
            <Link to="/" className="drawer-link flex min-h-11 items-center" onClick={() => drawer.current?.close()}>К списку ивентов</Link>
            {open && accountAction}
          </div>
        </div>
      </dialog>
    </div>
    </>
  )
}

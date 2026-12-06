import { useEffect, useState } from 'react'
import { noticeEvent, type Notice } from '@/lib/notice'

export function ActionToast() {
  const [notice, setNotice] = useState<Notice>()
  useEffect(() => {
    let timer: number | undefined
    const show = (event: Event) => {
      const { detail } = event as CustomEvent<Notice>
      clearTimeout(timer)
      setNotice(detail)
      timer = window.setTimeout(() => setNotice(undefined), 3000)
    }
    window.addEventListener(noticeEvent, show)
    return () => {
      window.removeEventListener(noticeEvent, show)
      clearTimeout(timer)
    }
  }, [])
  const color = notice?.tone === 'danger' ? 'var(--accent-danger)' : notice?.tone === 'success' ? 'var(--accent-success)' : 'var(--accent-primary)'
  return <div aria-live="polite" className="action-toast pointer-events-none fixed right-3 z-50 max-w-[calc(100vw-1.5rem)] md:right-4">
    {notice && <p className="surface rounded-md px-4 py-2.5 text-xs font-medium" style={{ borderLeft: `3px solid ${color}` }}>{notice.text}</p>}
  </div>
}

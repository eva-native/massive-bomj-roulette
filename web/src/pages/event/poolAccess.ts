import { useEffect, useState } from 'react'
import type { EventDetail, Game } from '@/api/types.gen'

export function poolAccess(event: EventDetail, userId: number | undefined) {
  const isJudge = Boolean(event.me?.isJudge)
  const judgeOnly = Boolean(event.settings.judgeGameSubmissions)
  const canWrite = event.status === 'active' && (isJudge || (Boolean(event.me?.isParticipant) && !judgeOnly))
  const canManage = (entry: { addedBy: number }) => canWrite && (isJudge || entry.addedBy === userId)
  return { isJudge, judgeOnly, canWrite, canManage }
}

export function useGameSubmissionAccess(event: EventDetail, userId: number | undefined, games: Game[] | undefined) {
  const access = poolAccess(event, userId)
  const { gameSubmissionDeadline: deadline, maxGamesPerMember: limit } = event.settings
  const [now, setNow] = useState(() => Date.now())
  // The deadline is inclusive through midnight UTC+2, just as on the server.
  const closesAt = deadline ? Date.parse(`${deadline}T00:00:00+02:00`) + 86400000 : 0
  useEffect(() => {
    if (!closesAt) return
    let timer: number
    const schedule = () => {
      const current = Date.now()
      const remaining = closesAt - current
      if (remaining <= 0) setNow(current)
      else timer = window.setTimeout(schedule, Math.min(remaining, 2147483647))
    }
    schedule()
    return () => window.clearTimeout(timer)
  }, [closesAt])
  const closed = closesAt > 0 && now >= closesAt
  const mine = games?.filter((game) => game.addedBy === userId && !game.specialKey).length ?? 0
  const atLimit = !access.isJudge && limit > 0 && mine >= limit
  return { ...access, deadline, closed, limit, mine, atLimit }
}

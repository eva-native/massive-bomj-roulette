import type { EventDetail } from '@/api/types.gen'

export function poolAccess(event: EventDetail, userId: number | undefined) {
  const isJudge = Boolean(event.me?.isJudge)
  const judgeOnly = Boolean(event.settings.judgeGameSubmissions)
  const canWrite = event.status === 'active' && (isJudge || (Boolean(event.me?.isParticipant) && !judgeOnly))
  const canManage = (entry: { addedBy: number }) => canWrite && (isJudge || entry.addedBy === userId)
  return { isJudge, judgeOnly, canWrite, canManage }
}

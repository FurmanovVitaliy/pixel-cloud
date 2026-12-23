import { useQuery } from '@tanstack/react-query'
import { gamesApi } from '@/shared/api/games'
import { AHEAD_MS } from '@/shared/api/cache'

export const useStats = () => useQuery({ queryKey: ['stats'], queryFn: gamesApi.stats, staleTime: AHEAD_MS })

export function playDuration(ms: number, precise = false) {
  const minutes = Math.floor(ms / 60_000)
  if (minutes < 60) return minutes + ' min'
  return Math.floor(minutes / 60) + ' h' + (precise && minutes % 60 ? ' ' + (minutes % 60) + ' min' : '')
}

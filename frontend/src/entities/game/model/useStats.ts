import { useQuery } from '@tanstack/react-query'
import { gamesApi } from '@/shared/api/games'
import { AHEAD_MS } from '@/shared/api/cache'

export const useStats = () => useQuery({ queryKey: ['stats'], queryFn: gamesApi.stats, staleTime: AHEAD_MS })

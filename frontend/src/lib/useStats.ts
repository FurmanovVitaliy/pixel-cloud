import { useQuery } from '@tanstack/react-query'
import { gamesApi } from '../api/games'
import { AHEAD_MS } from '../nav/prefetch'

export const useStats = () => useQuery({ queryKey: ['stats'], queryFn: gamesApi.stats, staleTime: AHEAD_MS })

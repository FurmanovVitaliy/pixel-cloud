import { useQuery } from '@tanstack/react-query'
import { gamesApi } from '../api/games'

export const useStats = () => useQuery({ queryKey: ['stats'], queryFn: gamesApi.stats })

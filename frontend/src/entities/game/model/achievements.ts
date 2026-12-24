import { queryOptions, useQuery, useQueryClient } from '@tanstack/react-query'
import { useMe } from '@/entities/viewer'
import { gamesApi } from '@/shared/api/games'
import type { SteamAchievement, SteamAchievements } from '@/shared/api/types'

const achievementsQuery = (gameId: string, steamId?: string) =>
  queryOptions({
    queryKey: ['achievements', gameId, steamId],
    queryFn: ({ signal }) => gamesApi.achievements(gameId, signal),
    staleTime: 300000,
    retry: false,
  })

// The player's Steam achievements of a game; null when Steam or the server does not tell them.
export function useAchievements(gameId: string, enabled: boolean) {
  const { user } = useMe()
  return useQuery({ ...achievementsQuery(gameId, user?.steamId), enabled })
}

// Asks for them ahead of the press that will show them.
export function useAchievementsAhead() {
  const { user } = useMe()
  const client = useQueryClient()
  return (gameId: string) => void client.prefetchQuery(achievementsQuery(gameId, user?.steamId))
}

export function rarityOf(share: number) {
  if (share < 5) return 'Very rare'
  if (share < 15) return 'Rare'
  return share < 50 ? 'Uncommon' : 'Common'
}

export const percentOf = ({ total, unlocked = 0 }: SteamAchievements) => Math.floor((100 * unlocked) / total) + '%'

export const isRare = (a: SteamAchievement) => a.rarity !== undefined && a.rarity < 15

// Unlocked first, the newest on top. Locked ones follow, the most common first: they are the
// likeliest to come next.
const byRecent = (a: SteamAchievement, b: SteamAchievement) =>
  Number(!!b.unlocked) - Number(!!a.unlocked) ||
  (a.unlocked ? (b.unlockedAt ?? 0) - (a.unlockedAt ?? 0) : (b.rarity ?? -1) - (a.rarity ?? -1))

const byRarity = (a: SteamAchievement, b: SteamAchievement) => (a.rarity ?? 101) - (b.rarity ?? 101)

export type AchievementShow = 'All' | 'Unlocked' | 'Locked'
export type AchievementOrder = 'Recent first' | 'Rarest first'

export function listAchievements(
  items: SteamAchievement[],
  show: AchievementShow = 'All',
  order: AchievementOrder = 'Recent first',
  search = '',
) {
  const words = search.trim().toLowerCase()
  return items
    .filter((a) => show === 'All' || !!a.unlocked === (show === 'Unlocked'))
    .filter((a) => !words || (a.name + '\n' + (a.description ?? '')).toLowerCase().includes(words))
    .sort(order === 'Recent first' ? byRecent : byRarity)
}

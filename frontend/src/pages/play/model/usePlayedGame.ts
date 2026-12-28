import { useQuery } from '@tanstack/react-query'
import { gamePictures, largeShot, useBanner, useGameAccess } from '@/entities/game'
import { absoluteUrl } from '@/shared/api/games'
import { demoCatalogQuery } from '@/shared/api/queries'
import type { Game } from '@/shared/api/types'

// usePlayedGame is the game of the session with the picture behind its screens. Nothing waits for it: a
// session starts and plays without its game being known.
export function usePlayedGame(id: string, demo: boolean) {
  const own = useGameAccess(id, !demo)
  const shown = useQuery({ ...demoCatalogQuery, enabled: demo, staleTime: Infinity })
  const game: Game | undefined = demo ? shown.data?.games.find((item) => item.id === id) : own.data?.game

  const banner = useBanner(game?.steamAppId)
  if (!game || banner === undefined) return { game }
  const { back } = gamePictures(game.screenshots)
  const instead = back ? largeShot(back) : game.posterUrl ? absoluteUrl(game.posterUrl) : undefined
  return { game, picture: banner ?? (instead ? { url: instead, focus: undefined } : undefined) }
}

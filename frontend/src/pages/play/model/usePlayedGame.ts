import { useQuery } from '@tanstack/react-query'
import { gamePictures, largeShot, useBanner, useGameAccess, usePictureAccent } from '@/entities/game'
import { demoApi } from '@/shared/api/demo'
import { absoluteUrl, sized } from '@/shared/api/games'
import type { Game } from '@/shared/api/types'

// usePlayedGame is the game of the session with the picture behind its screens, and gives the page the
// game's colour. Nothing waits for it: a session starts and plays without its game being known.
export function usePlayedGame(id: string, demo: boolean) {
  const own = useGameAccess(id, !demo)
  const shown = useQuery({ queryKey: ['demo-catalog'], queryFn: demoApi.list, enabled: demo, staleTime: Infinity })
  const game: Game | undefined = demo ? shown.data?.games.find((item) => item.id === id) : own.data?.game

  const banner = useBanner(game?.steamAppId)
  const known = game && banner !== undefined
  usePictureAccent(
    !known ? undefined : (banner?.url ?? (game.posterUrl ? sized(game.posterUrl, 'cover_small') : undefined)),
  )
  if (!known) return { game }
  const { back } = gamePictures(game.screenshots)
  const instead = back ? largeShot(back) : game.posterUrl ? absoluteUrl(game.posterUrl) : undefined
  return { game, picture: banner ?? (instead ? { url: instead, focus: undefined } : undefined) }
}

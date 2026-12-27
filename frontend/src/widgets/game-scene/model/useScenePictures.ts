import { useState } from 'react'
import { gamePictures, largeShot, useBanner } from '@/entities/game'
import { absoluteUrl } from '@/shared/api/games'
import type { Game } from '@/shared/api/types'

// The pictures of a game's page: the still one behind it, those of the carousel, and the one whose light
// falls on the page, which is the shown one.
export function useScenePictures(game: Game) {
  const [shown, setShown] = useState(0)
  const { back, shots } = gamePictures(game.screenshots)
  // Shown only by a game with no picture of its own.
  const banner = useBanner(back ? undefined : game.steamAppId)
  const instead = banner?.url ?? (banner === null && game.posterUrl ? absoluteUrl(game.posterUrl) : undefined)
  const pictures = shots.length ? shots.map(largeShot) : instead ? [instead] : []
  return { still: back ? largeShot(back) : instead, pictures, light: shots[shown] ?? pictures[0], shown, setShown }
}

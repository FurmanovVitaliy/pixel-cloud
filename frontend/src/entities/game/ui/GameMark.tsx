import { useEffect, type CSSProperties } from 'react'
import type { Game } from '@/shared/api/types'
import { Swap } from '@/shared/ui/Swap'
import { loadLogo, useLogo } from '../model/logo'
import type { TrimmedLogo } from '../model/logoTrim'
import './gameMark.css'

type Face = { key: string; name: string; logo: TrimmedLogo | null }

// What stands for the game: its logo, or its name when there is none. undefined while that is unknown.
function useFace({ name, logoUrl, steamAppId }: Game): Face | undefined {
  const logo = useLogo({ logoUrl, steamAppId })
  useEffect(() => void loadLogo({ logoUrl, steamAppId }), [logoUrl, steamAppId])
  return logo === undefined ? undefined : { key: `${name}|${logoUrl ?? ''}|${steamAppId ?? ''}`, name, logo }
}

function Mark({ face: { logo, name } }: { face: Face }) {
  if (logo)
    return (
      <img
        src={logo.src}
        width={logo.width}
        height={logo.height}
        alt=""
        className="game-mark-img"
        style={{ '--ratio': logo.width / logo.height } as CSSProperties}
        draggable={false}
      />
    )
  return (
    <span className="game-mark-name" data-long={name.length > 28 || undefined}>
      {name}
      <i aria-hidden />
    </span>
  )
}

// The game by its logo; its name is the heading either way.
export function GameMark({ game }: { game: Game }) {
  const face = useFace(game)
  return (
    <h1 className="game-mark" aria-label={game.name}>
      <Swap as="span" className="game-mark-face" id={face?.key}>
        {face && <Mark face={face} />}
      </Swap>
    </h1>
  )
}

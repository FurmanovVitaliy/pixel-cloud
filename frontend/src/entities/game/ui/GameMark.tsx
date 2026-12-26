import { useEffect, useRef, type CSSProperties, type RefObject } from 'react'
import type { Game } from '@/shared/api/types'
import { Swap } from '@/shared/ui/Swap'
import { loadLogo, useLogo } from '../model/logo'
import type { TrimmedLogo } from '../model/logoTrim'
import './gameMark.css'

type Face = { key: string; name: string; logo: TrimmedLogo | null }

// What stands for the game: its logo, or its name when there is none. undefined while that is unknown.
function useFace({ name, logoUrl, steamAppId }: Game, mark: RefObject<HTMLElement | null>): Face | undefined {
  const logo = useLogo({ logoUrl, steamAppId })
  useEffect(() => {
    let live = true
    const drawn = () => mark.current?.querySelector<HTMLElement>('.game-mark-face:not([data-leaving]) > img')
    void loadLogo({ logoUrl, steamAppId }, () => (live && drawn()?.offsetWidth) || 0)
    return () => {
      live = false
    }
  }, [logoUrl, steamAppId, mark])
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
  const mark = useRef<HTMLHeadingElement>(null)
  const face = useFace(game, mark)
  return (
    <h1 ref={mark} className="game-mark" aria-label={game.name}>
      <Swap as="span" className="game-mark-face" id={face?.key}>
        {face && <Mark face={face} />}
      </Swap>
    </h1>
  )
}

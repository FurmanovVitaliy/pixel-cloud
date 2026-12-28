import { Star } from 'lucide-react'
import { useRef, type ReactNode, type Ref } from 'react'
import { ageTag, GameMark } from '@/entities/game'
import type { Game } from '@/shared/api/types'
import { hasBlocks, type StageLayout } from '@/shared/lib/stageLayout'
import { GamepadStatus } from '@/shared/pad/GamepadStatus'
import { AboutGame } from './AboutGame'
import { Backdrop } from './Backdrop'
import '@/shared/ui/stage.css'
import './scene.css'

function Facts({ game, genres }: { game: Game; genres: number }) {
  // The genres come last, so a narrow line cuts them and never the year or the store.
  const kinds = game.genres?.slice(0, genres).join(', ')
  const facts = [game.releaseDate, ageTag(game), game.steamAppId ? 'Steam' : game.platform, kinds]
  return (
    <p className="scene-facts">
      {game.rating > 0 && (
        <b className="tabular">
          <Star aria-hidden />
          {(game.rating / 10).toFixed(1)}
          <span className="sr-only"> out of 10</span>
        </b>
      )}
      <span>{facts.filter(Boolean).join(' · ')}</span>
    </p>
  )
}

function Credits({ game: { developer, publisher } }: { game: Game }) {
  const same = developer === publisher
  const credits = [
    [same ? 'Developer & publisher' : 'Developer', developer],
    ['Publisher', !same && publisher],
  ].filter(([, name]) => name)
  if (!credits.length) return null
  return (
    <dl className="scene-credits">
      {credits.map(([role, name]) => (
        <div key={String(role)}>
          <dt>{role}</dt>
          <dd>{name}</dd>
        </div>
      ))}
    </dl>
  )
}

// A game's page, the player's and the guests' alike: the words and the one thing to do beside the carousel,
// both in the middle of the screen, and a frame (.scene-log) at the foot. On a screen held upright the
// carousel stands at the foot, under them all.
export function GameScene({
  game,
  stage,
  layout,
  still,
  light,
  way,
  progress,
  actions,
  playable,
  carousel,
  children,
}: {
  game: Game
  // Both of useStageLayout.
  stage: Ref<HTMLElement>
  layout: StageLayout
  // The picture behind the page, and the one whose light falls on it.
  still?: string
  light?: string
  // The way back.
  way?: ReactNode
  // Told with the whole text where the page itself does not show it.
  progress?: { hours: readonly number[]; playedMs: number }
  actions: ReactNode
  // The game can be started from here, so a gamepad is of use.
  playable: boolean
  carousel: ReactNode
  // The frame.
  children?: ReactNode
}) {
  const shots = useRef<HTMLDivElement>(null)
  const blocks = hasBlocks(layout)
  return (
    <article
      ref={stage}
      className="scene stage"
      data-layout={layout}
      data-framed={!!children || undefined}
      aria-label={game.name}
    >
      <Backdrop picture={still} light={light} shots={shots} />

      {way}
      <div className="scene-words">
        <div className="scene-lead">
          <GameMark game={game} />
          <Facts game={game} genres={layout === 'columns' ? 3 : layout === 'side' ? 1 : 2} />
          <AboutGame game={game} progress={progress} />
        </div>
        <div className="scene-rest">
          {actions}
          {/* A phone on its side and a short one have no height for it. */}
          {playable && (blocks || layout === 'phone') && (
            <div className="scene-pad">
              <GamepadStatus line />
            </div>
          )}
          {blocks && <Credits game={game} />}
        </div>
      </div>

      <div ref={shots} className="scene-shots">
        <div>{carousel}</div>
      </div>

      {children}
    </article>
  )
}

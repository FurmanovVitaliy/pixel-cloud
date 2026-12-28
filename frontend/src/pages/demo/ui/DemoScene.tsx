import { ArrowUpRight, Save, Timer, UserRound, Users } from 'lucide-react'
import { Link } from 'react-router'
import { PLAY_ASK } from '@/features/play'
import type { Game } from '@/shared/api/types'
import { hasBlocks, useStageLayout } from '@/shared/lib/stageLayout'
import { GameScene, useScenePictures } from '@/widgets/game-scene'
import { ScreenshotCarousel } from '@/widgets/screenshot-carousel'
import freedoomLogo from './freedoom-logo.svg'
import './demo.css'

// The engine the game runs on.
const CHOCOLATE_DOOM_URL = 'https://www.chocolate-doom.org/Chocolate_Doom.html'

// The guests' page of the demo game: the player's page of a game, with the terms of the demo in the frame
// where a player has their progress.
export function DemoScene({ game, minutes }: { game: Game; minutes: number }) {
  const { stage, layout } = useStageLayout()
  const { still, pictures, light, shown, setShown } = useScenePictures(game)
  const blocks = hasBlocks(layout)
  const time = minutes === 1 ? '1 minute' : `${minutes} minutes`
  const terms = [
    { Icon: Timer, what: time, note: 'per session' },
    { Icon: Users, what: 'One guest', note: 'at a time' },
    { Icon: UserRound, what: 'No account', note: 'just press play' },
    { Icon: Save, what: 'No saves', note: 'a fresh start' },
  ]
  return (
    <GameScene
      game={{ ...game, logoUrl: game.logoUrl || freedoomLogo }}
      stage={stage}
      layout={layout}
      still={still}
      light={light}
      actions={
        <div className="scene-actions" data-pad-zone>
          <Link to={`/demo/session/${game.id}`} state={PLAY_ASK} data-pad-landing className="stage-play">
            Play demo
          </Link>
          <a href={CHOCOLATE_DOOM_URL} target="_blank" rel="noopener noreferrer" data-pad-landing className="stage-btn">
            <span>Chocolate Doom</span>
            <ArrowUpRight aria-hidden />
          </a>
          {/* The frame has no place here: the terms in a line. */}
          {!blocks && <p className="scene-note">{time}, no account, no saves</p>}
        </div>
      }
      playable
      carousel={<ScreenshotCarousel images={pictures} title={game.name} start={shown} onChange={setShown} />}
    >
      {blocks && (
        <section className="scene-log demo-terms" aria-label="About the demo">
          <header>
            <h2>Live demo</h2>
            <p>Streamed from the cloud</p>
          </header>
          <ul>
            {terms.map(({ Icon, what, note }) => (
              <li key={note}>
                <Icon aria-hidden />
                <b>{what}</b>
                <span>{note}</span>
              </li>
            ))}
          </ul>
        </section>
      )}
    </GameScene>
  )
}

import { ageTag, ProgressScale } from '@/entities/game'
import type { Game } from '@/shared/api/types'
import { Panel } from '@/shared/ui/Panel'
import { PixelArrow } from '@/shared/ui/PixelArrow'
import './aboutGame.css'

// What the game is, as many lines as the screen has room for; the whole text and every fact are one
// press away. progress is given where the page itself does not show it.
export function AboutGame({
  game,
  progress,
}: {
  game: Game
  progress?: { hours: readonly number[]; playedMs: number }
}) {
  const facts = [
    ['Developer', game.developer],
    ['Publisher', game.publisher],
    ['Released', game.releaseDate],
    ['Genres', game.genres?.join(', ')],
    ['Age rating', ageTag(game)],
    ['Platform', game.steamAppId ? 'Steam' : game.platform],
  ].filter(([, value]) => value)
  return (
    <div className="scene-about">
      {game.summary && <p>{game.summary}</p>}
      <Panel
        title={game.name}
        className="scene-more"
        trigger={
          <>
            About the game <PixelArrow compact />
          </>
        }
      >
        <div className="scene-details">
          {game.summary && <p>{game.summary}</p>}
          {progress && <ProgressScale gameName={game.name} progress={progress} />}
          <dl>
            {facts.map(([name, value]) => (
              <div key={name}>
                <dt>{name}</dt>
                <dd>{value}</dd>
              </div>
            ))}
          </dl>
        </div>
      </Panel>
    </div>
  )
}

import { screenshotsOf, splitShot } from '@/entities/game'
import { sized } from '@/shared/api/games'
import type { Game } from '@/shared/api/types'
import { FadeImage } from '@/shared/ui/FadeImage'
import { Panel } from '@/shared/ui/Panel'
import { ScreenshotCarousel } from '@/widgets/screenshot-carousel'

const MOST = 4

// The gallery takes the height the rows around it leave, and details.css picks the arrangement of
// three or four shots that cuts them least there. The frames stay when the game changes; the pictures
// fade over in them.
export function Gallery({ game }: { game: Game }) {
  const shots = screenshotsOf(game.screenshots).map((s) => sized(s, 'screenshot_huge'))
  if (!shots.length) return null
  // What the last shot says of the ones not shown: the third where three stand, or the fourth.
  const more = (i: number) => (i >= MOST - 2 && shots.length > i + 1 ? '+' + (shots.length - i - 1) : '')
  return (
    <section aria-label="Screenshots" className="lib-shots">
      <div data-count={Math.min(MOST, shots.length)}>
        {shots.slice(0, MOST).map((src, i) => (
          <Panel
            key={i}
            className="lib-shot"
            label={'Open screenshot ' + (i + 1)}
            title={game.name}
            trigger={
              <>
                <FadeImage src={i ? sized(src, 'screenshot_med') : splitShot(src)} />
                {more(i) && <span className="tabular">{more(i)}</span>}
              </>
            }
          >
            <ScreenshotCarousel images={[...shots.slice(i), ...shots.slice(0, i)]} title={game.name} />
          </Panel>
        ))}
      </div>
    </section>
  )
}

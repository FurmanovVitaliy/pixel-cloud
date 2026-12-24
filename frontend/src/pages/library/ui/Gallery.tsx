import { screenshotsOf } from '@/entities/game'
import { sized } from '@/shared/api/games'
import type { Game } from '@/shared/api/types'
import { FadeImage } from '@/shared/ui/FadeImage'
import { Panel } from '@/shared/ui/Panel'
import { ScreenshotCarousel } from '@/widgets/screenshot-carousel'

// One large shot and the rest beside it, each whole at 16:9 and with nothing laid over it. The
// counts here are the ones that close into a full rectangle: 1, 2, 3 and 5. The frames stay when the
// game changes; the pictures fade over in them.
export function Gallery({ game }: { game: Game }) {
  const shots = screenshotsOf(game.screenshots).map((s) => sized(s, 'screenshot_huge'))
  if (!shots.length) return null
  const count = shots.length >= 5 ? 5 : Math.min(3, shots.length)
  const more = shots.length - count
  return (
    <section aria-label="Screenshots" className="lib-shots" data-count={count}>
      {shots.slice(0, count).map((src, i) => (
        <Panel
          key={i}
          className="lib-shot"
          label={'Open screenshot ' + (i + 1)}
          title={game.name}
          trigger={
            <>
              <FadeImage src={i ? sized(src, 'screenshot_med') : src} />
              {more > 0 && i === count - 1 && <span className="tabular">+{more}</span>}
            </>
          }
        >
          <ScreenshotCarousel images={[...shots.slice(i), ...shots.slice(0, i)]} title={game.name} />
        </Panel>
      ))}
    </section>
  )
}

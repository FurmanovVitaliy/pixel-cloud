import { ChevronLeft } from 'lucide-react'
import { useRef, useState } from 'react'
import { Link, useLocation, useNavigate } from 'react-router'
import {
  activityFor,
  canPlay,
  completionHours,
  formatPlaytime,
  formatRelativeDate,
  playState,
  ProgressScale,
  useAchievements,
  useCurrentPlay,
  useStats,
} from '@/entities/game'
import { useMe } from '@/entities/viewer'
import { sized } from '@/shared/api/games'
import type { GameAccess } from '@/shared/api/types'
import { coverName } from '@/shared/lib/pageMotion'
import { hasBlocks, useStageLayout } from '@/shared/lib/stageLayout'
import { usePad } from '@/shared/pad/bindings'
import { Journal, Openers } from '@/widgets/game-log'
import { GameScene, useScenePictures } from '@/widgets/game-scene'
import { ScreenshotCarousel } from '@/widgets/screenshot-carousel'
import { SceneActions } from './SceneActions'

// YouTube watch URLs from IGDB → privacy-enhanced embeds.
const embedUrl = (url: string) => {
  const id = /[?&]v=([\w-]{6,})/.exec(url)?.[1]
  return id ? `https://www.youtube-nocookie.com/embed/${id}?autoplay=1` : null
}

// The player's page of a game: the scene with what they can do now and, in its frame, their progress.
export function Scene({ game, mode, steam }: GameAccess) {
  const { user } = useMe()
  const { stage, layout } = useStageLayout()
  const stats = useStats().data
  const play = useCurrentPlay()
  const [playing, setPlaying] = useState(false)
  const navigate = useNavigate()
  const location = useLocation()
  const way = useRef<HTMLAnchorElement>(null)
  // The library as the player left it: its search and filters are in the address.
  const library = '/library' + ((location.state as { library?: string } | null)?.library ?? '')
  usePad(
    way,
    {
      b: () => {
        if (playing) return setPlaying(false)
        // The link itself and not a step back in history: React draws that one at once, and the page would
        // vanish instead of sliding away. It takes the game's place, so a step back does not open it again.
        way.current?.setAttribute('data-pressed', '')
        void navigate(library, { replace: true })
      },
    },
    { hints: { b: playing ? 'Close trailer' : 'Back' } },
  )

  const live = play?.gameId === game.id ? play : null
  const state = playState(game, mode, steam)
  const yours = !!live || canPlay(state)
  const told = state === 'owned' && !!game.steamAppId && !!steam?.achievementsSupported
  const achievements = useAchievements(game.id, told)
  const { playedMs, lastPlayedAt } = activityFor(game, stats, steam)
  const hours = completionHours(game)
  const progress = hours && { hours, playedMs }

  const { still, pictures, light, shown, setShown } = useScenePictures(game)
  const trailer = (game.trailers ?? []).map(embedUrl).find((url) => url !== null)

  const blocks = hasBlocks(layout)
  return (
    <GameScene
      game={game}
      stage={stage}
      layout={layout}
      still={still}
      light={light}
      way={
        <Link data-pad-skip ref={way} to={library} className="scene-back press">
          <ChevronLeft aria-hidden />
          Library
        </Link>
      }
      progress={(!(yours && blocks) && progress) || undefined}
      actions={
        <SceneActions
          game={game}
          state={state}
          live={live}
          trailer={trailer ? { on: playing, toggle: () => setPlaying(!playing) } : undefined}
        />
      }
      playable={canPlay(state)}
      carousel={
        playing && trailer ? (
          <iframe
            src={trailer}
            title={game.name + ' trailer'}
            // YouTube refuses an embed that names no site (error 153); the site's own policy is
            // no-referrer, so the frame alone sends the origin, never the path.
            referrerPolicy="strict-origin-when-cross-origin"
            allow="autoplay; encrypted-media; picture-in-picture; fullscreen"
            className="scene-video"
          />
        ) : (
          <ScreenshotCarousel
            images={pictures}
            title={game.name}
            start={shown}
            onChange={setShown}
            transitionName={coverName(game.id)}
            cover={game.posterUrl ? sized(game.posterUrl, 'cover_big_2x') : undefined}
          />
        )
      }
    >
      {yours && user && (
        <section className="scene-log" aria-label="Your progress">
          {blocks && (
            <header>
              <h2>Your progress</h2>
              <p className="tabular">
                {[
                  playedMs > 0 && formatPlaytime(playedMs) + ' played',
                  lastPlayedAt && formatRelativeDate(lastPlayedAt),
                ]
                  .filter(Boolean)
                  .join(' · ') || 'Not played yet'}
              </p>
            </header>
          )}
          {blocks && progress && <ProgressScale gameName={game.name} progress={progress} />}
          <Openers
            look={blocks ? 'rows' : layout === 'side' ? 'words' : 'tiles'}
            gameId={game.id}
            gameName={game.name}
            username={user.username}
            achievements={achievements}
            none={told ? (achievements.isError ? 'Steam did not tell them' : 'None on Steam') : undefined}
            journal={<Journal gameId={game.id} username={user.username} playedMs={playedMs} />}
          />
        </section>
      )}
    </GameScene>
  )
}

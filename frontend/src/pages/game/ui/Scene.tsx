import { ChevronLeft, Star } from 'lucide-react'
import { useRef, useState } from 'react'
import { Link } from 'react-router'
import {
  activityFor,
  ageTag,
  canPlay,
  completionHours,
  formatPlaytime,
  formatRelativeDate,
  gamePictures,
  GameMark,
  largeShot,
  playState,
  ProgressScale,
  useAchievements,
  useBanner,
  useCurrentPlay,
  usePictureAccent,
  useStats,
} from '@/entities/game'
import { useMe } from '@/entities/viewer'
import { absoluteUrl, sized } from '@/shared/api/games'
import type { Game, GameAccess } from '@/shared/api/types'
import { coverName } from '@/shared/lib/pageMotion'
import { hasBlocks, useStageLayout } from '@/shared/lib/stageLayout'
import { GamepadStatus } from '@/shared/pad/GamepadStatus'
import { PadHint } from '@/shared/pad/PadHint'
import { Journal, Openers } from '@/widgets/game-log'
import { ScreenshotCarousel } from '@/widgets/screenshot-carousel'
import { AboutGame } from './AboutGame'
import { Backdrop } from './Backdrop'
import { SceneActions } from './SceneActions'
import '@/shared/ui/stage.css'
import './scene.css'

// YouTube watch URLs from IGDB → privacy-enhanced embeds.
const embedUrl = (url: string) => {
  const id = /[?&]v=([\w-]{6,})/.exec(url)?.[1]
  return id ? `https://www.youtube-nocookie.com/embed/${id}?autoplay=1` : null
}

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

// The game's page: the words and the one thing to do beside the carousel, both in the middle of the
// screen, and the player's progress at the foot. On a screen held upright the carousel stands on top.
export function Scene({ game, mode, steam }: GameAccess) {
  const { user } = useMe()
  const { stage, layout } = useStageLayout()
  const stats = useStats().data
  const play = useCurrentPlay()
  const [shown, setShown] = useState(0)
  const [playing, setPlaying] = useState(false)
  const carousel = useRef<HTMLDivElement>(null)

  const live = play?.gameId === game.id ? play : null
  const state = playState(game, mode, steam)
  const yours = !!live || canPlay(state)
  const told = state === 'owned' && !!game.steamAppId && !!steam?.achievementsSupported
  const achievements = useAchievements(game.id, told)
  const { playedMs, lastPlayedAt } = activityFor(game, stats, steam)
  const hours = completionHours(game)
  const progress = hours && { hours, playedMs }

  const { back, shots } = gamePictures(game.screenshots)
  // Shown only by a game with no picture of its own.
  const banner = useBanner(game.steamAppId, !back)
  // The colour is the one the game has on Home. A game without a banner gives its cover's.
  usePictureAccent(banner === null && game.posterUrl ? sized(game.posterUrl, 'cover_small') : banner?.url)
  const instead = banner?.url ?? (banner === null && game.posterUrl ? absoluteUrl(game.posterUrl) : undefined)
  const pictures = shots.length ? shots.map(largeShot) : instead ? [instead] : []

  const trailer = (game.trailers ?? []).map(embedUrl).find((url) => url !== null)

  const blocks = hasBlocks(layout)
  return (
    <article
      ref={stage}
      className="scene stage"
      data-layout={layout}
      data-yours={yours || undefined}
      aria-label={game.name}
    >
      <Backdrop picture={back ? largeShot(back) : instead} light={shots[shown] ?? pictures[0]} shots={carousel} />

      <Link to="/library" data-pad-back className="scene-back">
        <ChevronLeft aria-hidden />
        Library
        <PadHint label="B" />
      </Link>
      <div className="scene-words">
        <div className="scene-lead">
          <GameMark game={game} />
          <Facts game={game} genres={layout === 'columns' ? 3 : layout === 'side' ? 1 : 2} />
          <AboutGame game={game} progress={yours && blocks ? undefined : progress} />
        </div>
        <div className="scene-rest">
          <SceneActions
            game={game}
            state={state}
            live={live}
            trailer={trailer ? { on: playing, toggle: () => setPlaying(!playing) } : undefined}
          />
          {/* A phone on its side and a short one have no height for it. */}
          {canPlay(state) && (blocks || layout === 'phone') && (
            <div className="scene-pad">
              <GamepadStatus line />
            </div>
          )}
          {blocks && <Credits game={game} />}
        </div>
      </div>

      <div ref={carousel} className="scene-shots">
        <div>
          {playing && trailer ? (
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
            />
          )}
        </div>
      </div>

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
    </article>
  )
}

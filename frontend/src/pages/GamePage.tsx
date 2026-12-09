import { PixelField } from '../components/PixelField'
import { useQuery } from '@tanstack/react-query'
import { Clapperboard, ExternalLink, Gamepad2, Link2, Lock, Play, Star, X } from 'lucide-react'
import { useRef, useState, type CSSProperties } from 'react'
import { useParams } from 'react-router'
import { isUnauthenticated } from '../api/client'
import { absoluteUrl, gamesApi, steamStoreUrl } from '../api/games'
import { useMe } from '../auth/useMe'
import { GamepadStatus } from '../components/GamepadStatus'
import { ScreenshotCarousel } from '../components/ScreenshotCarousel'
import { Spinner } from '../components/Spinner'
import { StateScreen } from '../components/StateScreen'
import { STEAM_PRIVACY_URL } from '../components/SteamBar'
import { useSteamLink } from '../lib/useSteamLink'
import { Button, ButtonLink } from '../components/ui'
import { ageTag, releaseYear } from '../lib/library'
import { canPlay, playState } from '../lib/steam'
import { useCurrentPlay } from '../play/currentPlay'
import { PLAY_ASK } from '../play/resume'

// YouTube watch URLs from IGDB → privacy-enhanced embeds.
const embedUrl = (url: string) => {
  const id = /[?&]v=([\w-]{6,})/.exec(url)?.[1]
  return id ? `https://www.youtube-nocookie.com/embed/${id}?autoplay=1` : null
}

// IGDB image URLs name their size; t_screenshot_huge is 1280×720.
const sized = (url: string, size: string) => absoluteUrl(url).replace(/\/t_[a-z0-9_]+\//, `/t_${size}/`)

export function GamePage() {
  const { id = '' } = useParams()
  const { user } = useMe()
  const game = useQuery({ queryKey: ['game', id], queryFn: () => gamesApi.get(id) })
  const [shown, setShown] = useState(0)
  const [trailer, setTrailer] = useState(false)
  const [more, setMore] = useState(false)
  const play = useCurrentPlay()
  const link = useSteamLink()
  // With the gamepad in hand the page opens on its main button (Play now and the like), once a game.
  const focusedFor = useRef('')
  const takeFocus = (actions: HTMLDivElement | null) => {
    if (!actions || focusedFor.current === id || document.documentElement.dataset.input !== 'gamepad') return
    focusedFor.current = id
    actions.querySelector<HTMLElement>('a[href], button:not(:disabled)')?.focus({ preventScroll: true })
  }

  if (game.isPending) return <Spinner label="Loading the game" />
  if (game.isError) {
    return isUnauthenticated(game.error) ? (
      <StateScreen
        kind="error"
        title="Log in first"
        text="Log in to see this game."
        action={<ButtonLink to={`/login?next=/game/${id}`}>Log in</ButtonLink>}
      />
    ) : (
      <StateScreen
        kind="error"
        title="Error!"
        text="This game is not in the library any more."
        action={<ButtonLink to="/library">Back to the library</ButtonLink>}
      />
    )
  }

  const g = game.data.game
  const mine = play !== null && play.gameId === g.id
  const state = playState(g, game.data.mode, game.data.steam)
  const year = releaseYear(g)
  const age = ageTag(g)
  const shots = (g.screenshots ?? []).slice(0, 10).map((s) => sized(s, 'screenshot_huge'))
  const slides = shots.length > 0 ? shots : g.posterUrl ? [absoluteUrl(g.posterUrl)] : []
  const shotsAll = g.screenshots ?? []
  const banner = shotsAll.length > 1 ? shotsAll[Math.min(shotsAll.length, 10) - 1] : (shotsAll[0] ?? g.posterUrl)
  const trailerUrl = (g.trailers ?? []).map(embedUrl).find((u): u is string => !!u) ?? null
  const facts = [...(g.genres ?? []).slice(0, 3), age, year].filter((f): f is string | number => !!f).map(String)
  const credits = [
    ['Developer', g.developer],
    ['Publisher', g.publisher],
    ['Released', year],
  ].filter(([, v]) => v) as [string, string | number][]

  return (
    // The page fits the screen. From lg the words stand beside the screenshots; below lg they
    // stand above them and the screenshots take the height that is left, at 16:9. Only a screen
    // too short even for that (a phone on its side) scrolls.
    <article className="relative flex h-full flex-col max-lg:overflow-x-hidden max-lg:overflow-y-auto">
      {/* Ambient: the shown screenshot, blurred, behind the whole page. */}
      {/* Every slide's light is there at once: the shown one fades in over a second as the last fades out. */}
      {slides[shown] && (
        <div aria-hidden className="pointer-events-none fixed inset-0 -z-10 overflow-hidden">
          {slides.map((src, i) => (
            <img
              key={src}
              src={sized(g.screenshots?.[i] ?? g.posterUrl, 'screenshot_med')}
              alt=""
              className={`absolute inset-0 size-full scale-125 object-cover blur-[70px] saturate-150 transition-opacity duration-1000 ease-in-out ${
                i === shown ? 'opacity-35' : 'opacity-0'
              }`}
            />
          ))}
          <div className="absolute inset-0 bg-[radial-gradient(ellipse_at_center,transparent_0%,var(--color-ground)_85%)]" />
        </div>
      )}

      {/* The pixel field over the ambient light, under the banner. */}
      <PixelField at="50% 70%" />

      {/* Banner: the game's last screenshot (the carousel opens on the first, so the page
          never shows one picture twice), sharp across the top of the page and still
          while the carousel moves; faded in at the top, solid to half its height; faded in over the first 12% of
          its width, solid to 30%, fully faded out at the bottom and from 90% of the width on. Above the
          ambient light, under the content. */}
      {banner && (
        <div
          aria-hidden
          className="pointer-events-none absolute inset-x-0 top-4 -z-[5] h-[min(78%,520px)] overflow-hidden lg:h-[78%] rounded-t-[18px] [mask-composite:intersect] [mask-image:linear-gradient(to_bottom,transparent_0%,#000_14%,#000_50%,rgba(0,0,0,0.55)_68%,rgba(0,0,0,0.15)_84%,transparent_96%),linear-gradient(to_right,transparent_0%,#000_12%,#000_30%,transparent_90%)]"
        >
          <img src={sized(banner, '1080p')} alt="" className="absolute inset-0 size-full object-cover" />
          {/* Legibility for the words on the left. */}
          <div className="absolute inset-0 bg-[linear-gradient(90deg,rgba(22,22,22,0.9)_0%,rgba(22,22,22,0.55)_40%,rgba(22,22,22,0.25)_100%)]" />
        </div>
      )}

      <div className="flex min-h-0 flex-1 flex-col gap-5 px-1 pt-3 pb-5 sm:gap-7 sm:px-8 sm:pt-5 lg:grid lg:items-center lg:pb-6 lg:grid-cols-[minmax(0,6fr)_minmax(0,5fr)] lg:gap-10 2xl:grid-cols-[minmax(0,5fr)_minmax(0,7fr)] 2xl:gap-14 lg:py-6">
        <div className="rise min-w-0 shrink-0">
          {/* The name leads; what it is comes after it, in one quiet line. */}
          <h1 className="text-[clamp(2rem,3.6vw,3.75rem)] leading-[1.02] font-bold tracking-[-0.03em] text-balance [overflow-wrap:anywhere]">
            {g.name}
          </h1>
          {facts.length > 0 && (
            <p className="tabular mt-3 flex flex-wrap items-center gap-x-2 gap-y-1 font-sans text-[14px] font-medium text-muted sm:mt-4 sm:text-[15px]">
              {g.rating > 0 && (
                <span className="inline-flex items-center gap-1.5 font-semibold text-ink">
                  <Star className="size-4 fill-ember text-ember" aria-hidden />
                  {(g.rating / 10).toFixed(1)}
                  <span className="sr-only"> out of 10</span>
                </span>
              )}
              {facts.map((f, i) => (
                <span key={f} className="inline-flex items-center gap-2">
                  {(i > 0 || g.rating > 0) && (
                    <span aria-hidden className="text-faint">
                      ·
                    </span>
                  )}
                  {f}
                </span>
              ))}
            </p>
          )}
          {g.summary && (
            <>
              <p
                id="game-summary"
                className={`mt-4 max-w-[60ch] text-[16px] leading-relaxed text-ink/85 sm:mt-5 sm:text-[17px] ${more ? '' : 'line-clamp-3 sm:line-clamp-4'}`}
              >
                {g.summary}
              </p>
              {/* A phone cuts the text short; it can be opened in place. */}
              <button
                type="button"
                aria-expanded={more}
                aria-controls="game-summary"
                onClick={() => setMore((v) => !v)}
                className="relative mt-1 text-[14px] font-semibold text-ink underline underline-offset-4 sm:hidden"
              >
                {more ? 'Less' : 'More'}
              </button>
            </>
          )}

          <div
            ref={takeFocus}
            className="mt-5 flex flex-wrap items-center gap-3 sm:mt-6 lg:mt-8 max-sm:[&>*:first-child]:flex-1"
          >
            {!user ? (
              <ButtonLink to={`/login?next=/game/${g.id}`}>Log in to play</ButtonLink>
            ) : mine ? (
              // The player's own session of this game: back to it from any device.
              <ButtonLink to={`/session/${g.id}`} state={PLAY_ASK}>
                <Gamepad2 className="size-4" aria-hidden /> Back to your game
              </ButtonLink>
            ) : canPlay(state) ? (
              <ButtonLink to={`/session/${g.id}`} state={PLAY_ASK}>
                <Play className="size-4 fill-current" aria-hidden /> Play now
              </ButtonLink>
            ) : state === 'unlinked' ? (
              <Button variant="outline" disabled={link.isPending} onClick={() => link.mutate()}>
                <Link2 className="size-4" aria-hidden /> Link Steam to play
              </Button>
            ) : (
              <Button disabled>
                <Lock className="size-4" aria-hidden />{' '}
                {state === 'hidden' ? 'Your games are hidden' : 'Not owned on Steam'}
              </Button>
            )}
            {state === 'not-owned' && g.steamAppId && (
              <a
                href={steamStoreUrl(g.steamAppId)}
                target="_blank"
                rel="noreferrer"
                className="inline-flex h-12 items-center gap-2 rounded-[8px] px-5 text-[15px] font-semibold tracking-[0.04em] text-ink uppercase hover:bg-white/8"
              >
                Steam store <ExternalLink className="size-4" aria-hidden />
              </a>
            )}
            {state === 'hidden' && (
              <a
                href={STEAM_PRIVACY_URL}
                target="_blank"
                rel="noreferrer"
                className="inline-flex h-12 items-center gap-2 rounded-[8px] px-5 text-[15px] font-semibold tracking-[0.04em] text-ink uppercase hover:bg-white/8"
              >
                Privacy settings <ExternalLink className="size-4" aria-hidden />
              </a>
            )}
            {trailerUrl && (
              <Button variant="ghost" onClick={() => setTrailer((v) => !v)} aria-pressed={trailer}>
                {trailer ? <X className="size-4" aria-hidden /> : <Clapperboard className="size-4" aria-hidden />}
                {trailer ? 'Close trailer' : 'Trailer'}
              </Button>
            )}
          </div>
          {mine && <p className="mt-3 font-sans text-[14px] font-semibold text-muted">{play.label}</p>}
          {user && state === 'hidden' && (
            <p className="mt-4 max-w-[60ch] text-[14px] text-muted">
              Your Steam profile hides your games, so we can't tell whether you own this one. Set “Game details” to
              Public.
            </p>
          )}
          {user && canPlay(state) && (
            <div className="mt-5">
              <GamepadStatus />
            </div>
          )}

          {credits.length > 0 && (
            <dl className="mt-6 flex flex-wrap gap-x-8 gap-y-3 max-sm:hidden lg:mt-8">
              {credits.map(([k, v]) => (
                <div key={k}>
                  <dt className="text-[12px] text-faint">{k}</dt>
                  <dd className="tabular mt-1 font-sans text-[14px] font-semibold">{v}</dd>
                </div>
              ))}
            </dl>
          )}
        </div>

        <div
          style={{ '--i': 2 } as CSSProperties}
          className="rise min-h-[180px] min-w-0 flex-1 [container-type:size] lg:flex lg:h-full lg:max-h-full lg:flex-col lg:justify-center lg:[container-type:normal]"
        >
          {/* The 16:9 frame never grows taller than the screen leaves room for; below lg the
              room is this box, less the 40px of the dots under the frame. */}
          <div className="mx-auto w-[min(100cqw,calc((100cqh-40px)*16/9))] lg:w-full lg:max-w-[calc((100dvh-72px-11rem)*16/9)]">
            {trailer && trailerUrl ? (
              <iframe
                src={trailerUrl}
                title={`${g.name} trailer`}
                // YouTube refuses an embed that names no site (error 153); the site's own
                // policy is no-referrer, so the frame alone sends the origin, never the path.
                referrerPolicy="strict-origin-when-cross-origin"
                allow="autoplay; encrypted-media; picture-in-picture; fullscreen"
                className="aspect-video w-full rounded-[16px] bg-black shadow-[0_30px_70px_-20px_rgba(0,0,0,0.8)]"
              />
            ) : (
              <ScreenshotCarousel images={slides} title={g.name} onChange={setShown} />
            )}
          </div>
        </div>
      </div>
    </article>
  )
}

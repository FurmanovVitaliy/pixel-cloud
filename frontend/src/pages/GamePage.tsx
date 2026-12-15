import { PixelField } from '../components/PixelField'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { ChevronLeft, Clapperboard, ExternalLink, Gamepad2, Link2, Lock, Play, Star, X } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { Link, useParams } from 'react-router'
import { ApiError, isUnauthenticated } from '../api/client'
import { absoluteUrl, gamesApi, sized, steamStoreUrl } from '../api/games'
import type { Catalog } from '../api/types'
import { useMe } from '../auth/useMe'
import { GamepadStatus } from '../components/GamepadStatus'
import { Glow } from '../components/Glow'
import { ScreenshotCarousel } from '../components/ScreenshotCarousel'
import { Spinner } from '../components/ui'
import { StateScreen } from '../components/StateScreen'
import { STEAM_PRIVACY_URL } from '../components/SteamBar'
import { useSteamLink } from '../lib/useSteamLink'
import { Button, ButtonLink, outLinkClass } from '../components/ui'
import { ageTag, releaseYear } from '../lib/library'
import { canPlay, playState } from '../lib/steam'
import { PadHint } from '../nav/PadHint'
import { coverName, usePageSettled } from '../nav/pageMotion'
import { useCurrentPlay } from '../play/currentPlay'
import { AHEAD_MS } from '../nav/prefetch'
import { PLAY_ASK } from '../play/resume'
import { trackScrollTop } from '../lib/scrollFade'

// YouTube watch URLs from IGDB → privacy-enhanced embeds.
const embedUrl = (url: string) => {
  const id = /[?&]v=([\w-]{6,})/.exec(url)?.[1]
  return id ? `https://www.youtube-nocookie.com/embed/${id}?autoplay=1` : null
}

// One fact of the line under the name: its dot stands centred in the 16px before it.
const FACT =
  "relative inline-flex items-center whitespace-nowrap pl-4 before:absolute before:left-0 before:w-4 before:text-center before:text-faint before:content-['·']"

// The light behind the page is a circle about the carousel's centre, whatever the shape of the
// window: the page measures where the frame stands on the backdrop. It is large, so it fills the
// scene, and faint and soft, so it reads as the room's light rather than a glow on the frame.
type Light = { x: number; y: number; r: number }

// The light shows once the page has come in: drawn during the slide, its picture and its mask
// took frames from the move.
function useLight() {
  const settled = usePageSettled()
  const [frame, setFrame] = useState<HTMLElement | null>(null)
  const [backdrop, setBackdrop] = useState<HTMLElement | null>(null)
  const [light, setLight] = useState<Light | null>(null)
  useEffect(() => {
    if (!frame || !backdrop) return
    const measure = () => {
      const f = frame.getBoundingClientRect()
      const b = backdrop.getBoundingClientRect()
      if (!f.width) return
      // The frame is 16:9 at its top; the dots under it do not count.
      const h = (f.width * 9) / 16
      const next = {
        x: Math.round(f.left + f.width / 2 - b.left),
        y: Math.round(f.top + h / 2 - b.top),
        r: Math.round(Math.max(b.width, b.height) * 0.62),
      }
      setLight((prev) => (prev && prev.x === next.x && prev.y === next.y && prev.r === next.r ? prev : next))
    }
    measure()
    const resized = new ResizeObserver(measure)
    resized.observe(frame)
    resized.observe(backdrop)
    // A page that scrolls (a phone on its side) moves the frame over the still backdrop.
    document.addEventListener('scroll', measure, { capture: true, passive: true })
    return () => {
      resized.disconnect()
      document.removeEventListener('scroll', measure, { capture: true })
    }
  }, [frame, backdrop])
  return { light: settled ? light : null, setFrame, setBackdrop }
}

export function GamePage() {
  const { id = '' } = useParams()
  const { user } = useMe()
  const queryClient = useQueryClient()
  // The library already has this game. Paint it on the first frame so the cover can fly here
  // instead of waiting on the detail request and landing on a spinner.
  const game = useQuery({
    queryKey: ['game', id],
    queryFn: () => gamesApi.get(id),
    staleTime: AHEAD_MS,
    placeholderData: () => {
      const catalog = queryClient.getQueryData<Catalog>(['catalog'])
      const listed = catalog?.games.find((item) => item.id === id)
      return listed && catalog ? { game: listed, mode: catalog.mode, steam: catalog.steam } : undefined
    },
  })
  const [shown, setShown] = useState(0)
  const [trailer, setTrailer] = useState(false)
  const [more, setMore] = useState(false)
  const play = useCurrentPlay()
  const link = useSteamLink()
  const { light, setFrame, setBackdrop } = useLight()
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
    ) : game.error instanceof ApiError && game.error.status === 404 ? (
      <StateScreen
        kind="error"
        title="Error!"
        text="This game is not in the library any more."
        action={<ButtonLink to="/library">Back to the library</ButtonLink>}
      />
    ) : (
      // Only the hub's 404 says the game is gone; anything else is the hub or the network.
      <StateScreen
        kind="error"
        title="Error!"
        text="The game did not load. The hub may be down — try again."
        action={<Button onClick={() => game.refetch()}>Try again</Button>}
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
  const genres = (g.genres ?? []).slice(0, 3)
  const genreCount = genres.length
  const facts = [...genres, age, year].filter((f): f is string | number => !!f).map(String)
  const credits = [
    ['Developer', g.developer],
    ['Publisher', g.publisher],
    ['Released', year],
  ].filter(([, v]) => v) as [string, string | number][]

  return (
    // The page fits the screen. On a landscape screen from 1024px and on a phone on its side the
    // words stand beside the screenshots (5 : 7, the picture larger); on a portrait one they stand
    // above them, the two centred in the height with gaps that grow with it. A phone on its side
    // scrolls the words' column alone. The words start on the page's edge, under the logo.
    // The backdrop stays outside the scrolling box: a box that scrolls cuts what it holds to its
    // own width, and the light and the dots ended in straight edges at the column.
    <article className="relative h-full">
      {/* Wider than the column, so the light fades at the screen instead of ending on the
          column's straight edge. The shell clips it to the window. */}
      <div
        ref={setBackdrop}
        aria-hidden
        className="pointer-events-none absolute top-0 left-1/2 -z-10 h-full w-screen -translate-x-1/2"
      >
        {/* The light of the shown screenshot: a circle about the carousel's centre; it fades to the
            next one as the screenshots turn. */}
        {slides[shown] && light && (
          <div
            className="absolute [mask-image:radial-gradient(circle_closest-side,#000_0%,rgba(0,0,0,0.55)_45%,transparent_100%)] [animation:fade-in_var(--dur-3)_var(--ease-out-expo)_both]"
            style={{ left: light.x - light.r, top: light.y - light.r, width: 2 * light.r, height: 2 * light.r }}
          >
            <Glow
              src={sized(g.screenshots?.[shown] ?? g.posterUrl, 'screenshot_med')}
              className="opacity-30"
              width={12}
              saturate={0.9}
            />
          </div>
        )}

        {/* The pixel field over the light, under the banner. */}
        <PixelField at="50% 70%" fixed={false} />

        {/* Banner: the game's last screenshot (the carousel opens on the first, so the page
            never shows one picture twice), sharp across the top of the page and still
            while the carousel moves. It fades in from the screen edges, holds through the
            words, and is gone behind the screenshots. Above the ambient light, under the content. */}
        {banner && (
          <div className="absolute inset-x-[clamp(12px,2.4vw,44px)] top-4 h-[min(78%,520px)] overflow-hidden beside:h-[78%] [mask-composite:intersect] [mask-image:linear-gradient(to_bottom,transparent_0%,#000_14%,#000_50%,rgba(0,0,0,0.55)_68%,rgba(0,0,0,0.15)_84%,transparent_96%),linear-gradient(to_right,transparent_0%,#000_8%,#000_80%,transparent_100%)]">
            <img src={sized(banner, '1080p')} alt="" className="absolute inset-0 size-full object-cover" />
            {/* Legibility for the words on the left. */}
            <div className="absolute inset-0 bg-[linear-gradient(90deg,rgba(22,22,22,0.9)_0%,rgba(22,22,22,0.55)_40%,rgba(22,22,22,0.25)_100%)]" />
          </div>
        )}
      </div>

      {/* An ultrawide screen keeps the words and the screenshots as close as a 16:9 one does: the
          site's column there is as wide as the height allows (Layout, --col-ultra). */}
      <div data-pad-scroll className="flex h-full flex-col [--air:clamp(12px,2.2dvh,30px)] stacked:overflow-y-auto">
        {/* The way back stands right under the bar, apart from the words. */}
        <div className="shrink-0 pt-8 sm:pt-10 short:pt-2">
          <Link
            to="/library"
            data-pad-back
            className="hit-area inline-flex items-center gap-1 py-2 text-[12px] font-semibold tracking-[0.14em] text-muted uppercase transition-colors hover:text-ink"
          >
            <ChevronLeft className="size-4" aria-hidden />
            Leave
            <PadHint label="B" />
          </Link>
        </div>

        <div className="flex min-h-0 flex-1 flex-col gap-5 pt-3 pb-5 sm:gap-7 sm:pt-4 beside:grid beside:grid-cols-[minmax(0,5fr)_minmax(0,7fr)] beside:grid-rows-[minmax(0,1fr)] beside:items-center beside:gap-10 beside:py-6 portrait:justify-center-safe portrait:gap-[calc(var(--air)*2)] short:py-2 2xl:gap-14 ultra:grid-cols-[minmax(0,40rem)_minmax(0,1fr)]! ultra:gap-20!">
          {/* A phone on its side keeps the words in a column of their own that scrolls, its ends
              fading where the screen cuts them (scroll-fade-head). */}
          <div
            data-pad-scroll
            onScroll={trackScrollTop}
            className="min-w-0 shrink-0 short:max-h-full short:self-stretch short:scroll-fade-head short:overflow-y-auto"
          >
            {/* The name leads; what it is comes after it, in one quiet line. */}
            <h1 className="text-[clamp(2rem,3.6vw,3.75rem)] leading-[1.02] portrait:text-[clamp(2rem,min(7vw,5dvh),3.75rem)] short:text-[1.625rem] font-bold tracking-[-0.03em] text-balance [overflow-wrap:anywhere]">
              {g.name}
            </h1>
            {facts.length > 0 && (
              // Each fact carries its dot in the gap before it. The row starts a dot's width left of
              // the box, which cuts it off, so a line that wraps never begins with a dot. A phone
              // keeps two genres, so the line stays one line there.
              <p className="tabular mt-3 overflow-hidden font-sans text-[14px] font-medium text-muted sm:mt-4 sm:text-[15px] portrait:mt-[var(--air)] portrait:text-[clamp(14px,1.3dvh,17px)]">
                <span data-meta className="-ml-4 flex flex-wrap items-center gap-y-1">
                  {g.rating > 0 && (
                    <span className={`${FACT} font-semibold text-ink`}>
                      <Star className="mr-1.5 size-4 fill-ember text-ember" aria-hidden />
                      {(g.rating / 10).toFixed(1)}
                      <span className="sr-only"> out of 10</span>
                    </span>
                  )}
                  {facts.map((f, i) => (
                    <span key={f} className={`${FACT} ${i === 2 && i < genreCount ? 'max-sm:hidden' : ''}`}>
                      {f}
                    </span>
                  ))}
                </span>
              </p>
            )}
            {g.summary && (
              <>
                <p
                  id="game-summary"
                  className={`mt-4 max-w-[60ch] text-[16px] leading-relaxed text-ink/85 sm:mt-5 sm:text-[17px] portrait:mt-[var(--air)] portrait:text-[clamp(16px,1.55dvh,20px)] ${more ? '' : 'line-clamp-3 sm:line-clamp-4 short:line-clamp-2'}`}
                >
                  {g.summary}
                </p>
                {/* A phone cuts the text short; it can be opened in place. */}
                <button
                  type="button"
                  aria-expanded={more}
                  aria-controls="game-summary"
                  onClick={() => setMore((v) => !v)}
                  className="hit-area mt-1 text-[14px] font-semibold text-ink underline underline-offset-4 sm:hidden"
                >
                  {more ? 'Less' : 'More'}
                </button>
              </>
            )}

            <div
              ref={takeFocus}
              className="mt-5 flex flex-wrap items-center gap-3 sm:mt-6 beside:mt-8 portrait:mt-[calc(var(--air)*1.5)] max-sm:justify-center max-sm:[&>*]:whitespace-nowrap max-sm:[&>*:first-child]:basis-full"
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
                  className={`${outLinkClass} h-12 px-5 text-[15px]`}
                >
                  Steam store <ExternalLink className="size-4" aria-hidden />
                </a>
              )}
              {state === 'hidden' && (
                <a
                  href={STEAM_PRIVACY_URL}
                  target="_blank"
                  rel="noreferrer"
                  className={`${outLinkClass} h-12 px-5 text-[15px]`}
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
              <div className="mt-5 portrait:mt-[var(--air)]">
                <GamepadStatus />
              </div>
            )}

            {credits.length > 0 && (
              <dl className="mt-6 flex flex-wrap gap-x-8 gap-y-3 max-sm:hidden short:hidden beside:mt-8 portrait:mt-[calc(var(--air)*1.5)]">
                {credits.map(([k, v]) => (
                  <div key={k}>
                    <dt className="text-[12px] text-faint">{k}</dt>
                    <dd className="tabular mt-1 font-sans text-[14px] font-semibold">{v}</dd>
                  </div>
                ))}
              </dl>
            )}
          </div>

          <div className="min-h-[180px] min-w-0 flex-1 [container-type:size] portrait:flex-none portrait:[container-type:normal] beside:flex beside:h-full beside:max-h-full beside:flex-col beside:justify-center beside:[container-type:normal]">
            {/* The 16:9 frame never grows taller than the screen leaves room for; stacked, the
              room is this box, less the 40px of the dots under the frame. On a portrait screen
              the width is what limits it, and the frame takes the column's. */}
            <div
              ref={setFrame}
              className="mx-auto w-[min(100%,100cqw,calc((100cqh-40px)*16/9))] min-w-0 max-w-full portrait:w-full beside:w-full beside:max-w-[calc((100dvh-var(--nav-h)-11rem)*16/9)] short:max-w-[calc((100dvh-var(--nav-h)-5rem)*16/9)]"
            >
              {trailer && trailerUrl ? (
                <iframe
                  src={trailerUrl}
                  title={`${g.name} trailer`}
                  // YouTube refuses an embed that names no site (error 153); the site's own
                  // policy is no-referrer, so the frame alone sends the origin, never the path.
                  referrerPolicy="strict-origin-when-cross-origin"
                  allow="autoplay; encrypted-media; picture-in-picture; fullscreen"
                  className="aspect-video w-full rounded-[16px] bg-black shadow-[0_30px_70px_-20px_rgba(0,0,0,0.8)]"
                  // The player takes the screenshots' place by fading in, not by a cut.
                  style={{ animation: 'fade-in var(--dur-3) var(--ease-out-expo) both' }}
                />
              ) : (
                <ScreenshotCarousel
                  images={slides}
                  title={g.name}
                  onChange={setShown}
                  transitionName={coverName(g.id)}
                />
              )}
            </div>
          </div>
        </div>
      </div>
    </article>
  )
}

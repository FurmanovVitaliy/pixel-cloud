import { useQuery } from '@tanstack/react-query'
import { ExternalLink, Play, Star } from 'lucide-react'
import { useRef } from 'react'
import { Link, Navigate, useParams } from 'react-router'
import { absoluteUrl } from '@/shared/api/games'
import { demoCatalogQuery } from '@/shared/api/queries'
import { useMe } from '@/entities/viewer'
import { GameCard, ageTag, releaseYear, REFRESH_MS } from '@/entities/game'
import { GamepadStatus } from '@/shared/pad/GamepadStatus'
import { PixelField } from '@/shared/ui/PixelField'
import { ScreenshotCarousel } from '@/widgets/screenshot-carousel'
import { ButtonLink, Spinner } from '@/shared/ui'
import { StateScreen } from '@/shared/ui/StateScreen'
import { coverName } from '@/shared/lib/pageMotion'
import { PLAY_ASK } from '@/features/play'

const CHOCOLATE_DOOM_URL = 'https://www.chocolate-doom.org/Chocolate_Doom.html'
const GRID = 'grid grid-cols-2 gap-3 sm:grid-cols-3 sm:gap-5 md:grid-cols-4 xl:grid-cols-5 2xl:grid-cols-6'

export function DemoPage() {
  const { user } = useMe()
  const catalog = useQuery({
    ...demoCatalogQuery,
    refetchInterval: REFRESH_MS,
    refetchOnWindowFocus: true,
  })

  if (user) return <Navigate to="/library" replace />
  if (catalog.isPending) return <Spinner label="Loading the demo library" />
  if (catalog.isError) {
    return (
      <StateScreen
        kind="error"
        title="Demo unavailable"
        text="The demo showcase could not be loaded right now."
        action={
          <button type="button" className="state-go" onClick={() => void catalog.refetch()}>
            Try again
          </button>
        }
      />
    )
  }

  const games = catalog.data.games
  const minutes = Math.max(1, Math.round(catalog.data.sessionSeconds / 60))

  if (games.length === 0) {
    return (
      <StateScreen
        kind="empty"
        title="Demo server offline"
        text="The demo station is restarting or offline. Try again in a moment."
        action={
          <button type="button" className="state-go" onClick={() => void catalog.refetch()}>
            Check again
          </button>
        }
      />
    )
  }

  return (
    <div className="relative flex h-full min-h-0 flex-col pt-4 pb-6 sm:pt-6">
      <PixelField at="50% 35%" fixed={false} />
      <h1 className="sr-only">Demo</h1>

      <div className="mb-5 flex flex-wrap items-center justify-between gap-3 rounded-[10px] bg-surface px-4 py-3 text-[14px] text-muted">
        <p className="font-sans">
          Live <span className="font-semibold text-ink">{minutes}-minute</span> WebRTC showcase running directly on this
          server — no account or saved games.
        </p>
        <a
          href={CHOCOLATE_DOOM_URL}
          target="_blank"
          rel="noopener noreferrer"
          className="inline-flex h-9 items-center gap-1.5 rounded-[8px] px-2.5 font-sans text-[13px] font-semibold uppercase tracking-[0.04em] text-ink/85 transition-colors hover:bg-white/8 hover:text-ink"
        >
          Chocolate Doom <ExternalLink className="size-3.5" aria-hidden />
        </a>
      </div>

      <div className="scroll-fade min-h-0 flex-1 overflow-y-auto pb-8">
        <div className={GRID} data-pad-grid>
          {games.map((g) => (
            <GameCard key={g.id} game={g} to={`/demo/game/${g.id}`} />
          ))}
        </div>
      </div>
    </div>
  )
}

export function DemoGamePage() {
  const { id = '' } = useParams()
  const { user } = useMe()
  const catalog = useQuery({
    ...demoCatalogQuery,
    refetchInterval: REFRESH_MS,
  })
  const focusedFor = useRef('')

  if (user) return <Navigate to="/library" replace />
  if (catalog.isPending) return <Spinner label="Loading the demo game" />

  const g = catalog.data?.games.find((item) => item.id === id) ?? catalog.data?.games[0]
  if (catalog.isError || !g) {
    return (
      <StateScreen
        kind="error"
        title="Demo unavailable"
        text="This demo game is not available right now."
        action={
          <Link to="/demo" className="state-go">
            Back to the demo
          </Link>
        }
      />
    )
  }

  const takeFocus = (actions: HTMLDivElement | null) => {
    if (!actions || focusedFor.current === g.id || document.documentElement.dataset.input !== 'gamepad') return
    focusedFor.current = g.id
    actions.querySelector<HTMLElement>('a[href], button:not(:disabled)')?.focus({ preventScroll: true })
  }

  const year = releaseYear(g)
  const age = ageTag(g)
  const slides =
    (g.screenshots ?? []).length > 0 ? g.screenshots.map(absoluteUrl) : g.posterUrl ? [absoluteUrl(g.posterUrl)] : []
  const banner = slides.length > 1 ? slides[slides.length - 1] : (slides[0] ?? '')
  const minutes = Math.max(1, Math.round((catalog.data?.sessionSeconds ?? 300) / 60))
  const facts = [...(g.genres ?? []).slice(0, 3), age, year].filter((f): f is string | number => !!f).map(String)
  const credits = [
    ['Developer', g.developer],
    ['Publisher', g.publisher],
    ['Session limit', `${minutes} min (1 guest at a time)`],
  ].filter(([, v]) => v) as [string, string][]

  return (
    <article className="relative flex h-full flex-col max-lg:overflow-x-hidden max-lg:overflow-y-auto">
      <PixelField at="50% 70%" fixed={false} />

      {banner && (
        <div
          aria-hidden
          className="pointer-events-none absolute inset-x-0 top-4 -z-[5] h-[min(78%,520px)] overflow-hidden rounded-t-[18px] lg:h-[78%] [mask-composite:intersect] [mask-image:linear-gradient(to_bottom,transparent_0%,#000_14%,#000_50%,rgba(0,0,0,0.55)_68%,rgba(0,0,0,0.15)_84%,transparent_96%),linear-gradient(to_right,transparent_0%,#000_12%,#000_30%,transparent_90%)]"
        >
          <img src={banner} alt="" className="absolute inset-0 size-full object-cover opacity-50" />
          <div className="absolute inset-0 bg-[linear-gradient(90deg,color-mix(in_srgb,var(--color-ground)_90%,transparent)_0%,color-mix(in_srgb,var(--color-ground)_55%,transparent)_40%,color-mix(in_srgb,var(--color-ground)_25%,transparent)_100%)]" />
        </div>
      )}

      <div className="flex min-h-0 flex-1 flex-col gap-5 px-1 pt-3 pb-5 sm:gap-7 sm:px-8 sm:pt-5 lg:grid lg:grid-cols-[minmax(0,6fr)_minmax(0,5fr)] lg:items-center lg:gap-10 lg:py-6 lg:pb-6 2xl:grid-cols-[minmax(0,5fr)_minmax(0,7fr)] 2xl:gap-14">
        <div className="min-w-0 shrink-0">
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
                  {(i > 0 || g.rating > 0) && <span aria-hidden>·</span>}
                  {f}
                </span>
              ))}
            </p>
          )}

          {g.summary && (
            <p className="mt-4 max-w-[60ch] text-[15px] leading-relaxed text-ink/85 sm:mt-5 sm:text-[16px]">
              {g.summary}
            </p>
          )}

          <div ref={takeFocus} className="mt-6 flex flex-wrap items-center gap-3 sm:mt-8">
            <ButtonLink to={`/demo/session/${g.id}`} state={PLAY_ASK}>
              <Play className="size-4 fill-current" aria-hidden /> Play demo
            </ButtonLink>
            <a
              href={g.url || CHOCOLATE_DOOM_URL}
              target="_blank"
              rel="noopener noreferrer"
              className="inline-flex h-12 items-center gap-2 rounded-[8px] border border-line px-5 font-sans text-[13px] font-semibold uppercase tracking-[0.04em] text-ink transition-colors hover:border-ink/40 hover:bg-white/6"
            >
              Chocolate Doom <ExternalLink className="size-4" aria-hidden />
            </a>
          </div>

          <div className="mt-5">
            <GamepadStatus />
          </div>

          {credits.length > 0 && (
            <dl className="mt-6 grid max-w-[520px] grid-cols-2 gap-x-6 gap-y-3 border-t border-line/60 pt-5 text-[13px] sm:grid-cols-3">
              {credits.map(([label, value]) => (
                <div key={label}>
                  <dt className="font-sans text-[12px] font-semibold uppercase tracking-[0.06em] text-faint">
                    {label}
                  </dt>
                  <dd className="mt-0.5 text-ink/90">{value}</dd>
                </div>
              ))}
            </dl>
          )}
        </div>

        {slides.length > 0 && (
          <div className="min-h-0 min-w-0">
            <ScreenshotCarousel images={slides} title={g.name} transitionName={coverName(g.id)} />
          </div>
        )}
      </div>
    </article>
  )
}

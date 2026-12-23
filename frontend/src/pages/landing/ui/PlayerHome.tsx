import { useQuery } from '@tanstack/react-query'
import { ArrowUpRight, Lock, Pin } from 'lucide-react'
import { useMemo, useRef, useState } from 'react'
import { Link } from 'react-router'
import { canPlay, playState, REFRESH_MS, useCurrentPlay, useGameIntent, useStats } from '@/entities/game'
import { useMe } from '@/entities/viewer'
import { PLAY_ASK } from '@/features/play'
import { AHEAD_MS } from '@/shared/api/cache'
import { gamesApi, steamStoreUrl } from '@/shared/api/games'
import type { Game } from '@/shared/api/types'
import { PixelArrow } from '@/shared/ui/PixelArrow'
import { ReticleGrid } from '@/shared/ui/ReticleGrid'
import { StateScreen } from '@/shared/ui/StateScreen'
import {
  activityFor,
  buildHomeShelf,
  progressFor,
  useHomePins,
  useRecentGames,
  type HomeShelfData,
} from '../model/homeCatalog'
import { GameLogo } from './GameLogo'
import { GameShelf } from './GameShelf'
import { HomeWires } from './HomeWires'
import { ProgressScale } from './ProgressScale'
import './home.css'

const PAGE_SIZE = 4

function HomeActions({
  game,
  resume,
  state,
  pinned,
  onTogglePin,
  onLaunch,
}: {
  game: Game
  resume: boolean
  state: ReturnType<typeof playState>
  pinned: boolean
  onTogglePin: () => void
  onLaunch: () => void
}) {
  const intent = useGameIntent(game)
  const playable = resume || canPlay(state)

  return (
    <div className="home-actions">
      {playable ? (
        <Link to={'/session/' + game.id} state={PLAY_ASK} data-pad-landing onClick={onLaunch} className="home-play">
          <span>{resume ? 'Resume' : 'Play now'}</span>
          <PixelArrow compact />
        </Link>
      ) : state === 'unlinked' ? (
        <Link to="/account?steam=1" data-pad-landing className="home-play">
          <span>Link Steam</span>
          <PixelArrow compact />
        </Link>
      ) : state === 'not-owned' && game.steamAppId ? (
        <a
          href={steamStoreUrl(game.steamAppId)}
          target="_blank"
          rel="noreferrer"
          data-pad-landing
          className="home-secondary"
        >
          <span>Steam store</span>
          <ArrowUpRight size={16} aria-hidden />
        </a>
      ) : (
        <button type="button" className="home-secondary" disabled>
          <Lock size={15} aria-hidden />
          <span>{state === 'hidden' ? 'Hidden in Steam' : 'Not owned'}</span>
        </button>
      )}

      <Link to={'/game/' + game.id} {...intent} className="home-secondary">
        <span>Game details</span>
        <ArrowUpRight size={16} aria-hidden />
      </Link>

      <button
        type="button"
        className="home-pin-btn"
        aria-label={(pinned ? 'Unpin ' : 'Pin ') + game.name}
        title={(pinned ? 'Unpin ' : 'Pin ') + game.name}
        aria-pressed={pinned}
        onClick={onTogglePin}
      >
        <Pin size={18} fill={pinned ? 'currentColor' : 'none'} aria-hidden />
      </button>
    </div>
  )
}

function HomeSkeleton() {
  return (
    <div className="home-grid" aria-busy="true" aria-label="Loading home">
      <div className="home-left">
        <div className="home-hero">
          <div className="home-spotlight">
            <div className="skeleton h-4 w-36 rounded" />
            <div className="skeleton mt-4 h-20 w-72 max-w-full rounded-xl" />
            <div className="skeleton mt-3 h-4 w-52 rounded" />
          </div>
          <div className="skeleton h-14 w-full max-w-[430px] rounded-xl" />
          <div className="flex gap-3">
            <div className="skeleton h-12 w-44 rounded-xl" />
            <div className="skeleton h-12 w-36 rounded-xl" />
            <div className="skeleton h-12 w-12 rounded-xl" />
          </div>
        </div>
        <div className="home-shelf">
          <div className="skeleton mb-3 h-5 w-36 rounded" />
          <div className="home-covers">
            {[0, 1].map((i) => (
              <div key={i} className="home-cover-art skeleton" />
            ))}
          </div>
        </div>
      </div>
      <div className="home-wires" aria-hidden />
      <div className="home-right" aria-hidden />
    </div>
  )
}

function eyebrowFor(
  game: Game,
  shelfData: HomeShelfData,
  pinnedSet: Set<string>,
  activeGameId?: string,
  activeLabel?: string,
  lastGameId?: string,
) {
  if (activeGameId === game.id && activeLabel) return activeLabel
  if (lastGameId === game.id) return 'Continue playing'
  if (pinnedSet.has(game.id)) return 'Pinned game'
  if (shelfData.recentIds.has(game.id)) return 'Recently played'
  return 'Ready to play'
}

export function PlayerHome() {
  const { user } = useMe()
  const catalog = useQuery({
    queryKey: ['catalog'],
    queryFn: gamesApi.list,
    staleTime: AHEAD_MS,
    refetchInterval: REFRESH_MS,
    refetchOnWindowFocus: true,
  })
  const stats = useStats()
  const play = useCurrentPlay()
  const pins = useHomePins(user?.username)
  const recent = useRecentGames(user?.username)

  const [selectedId, setSelectedId] = useState('')
  const [page, setPage] = useState(0)
  const coversRef = useRef<HTMLDivElement>(null)

  const games = useMemo(() => catalog.data?.games ?? [], [catalog.data])
  const mode = catalog.data?.mode ?? 'MODE_CIRCLE'
  const steam = catalog.data?.steam
  const states = useMemo(() => new Map(games.map((g) => [g.id, playState(g, mode, steam)])), [games, mode, steam])

  const shelfData = useMemo(
    () =>
      buildHomeShelf(games, states, {
        activeGameId: play?.gameId,
        stats: stats.data,
        steam,
        pinnedIds: pins.ids,
        recentIds: recent.ids,
      }),
    [games, states, play?.gameId, stats.data, steam, pins.ids, recent.ids],
  )

  const featured = useMemo(() => {
    if (selectedId) {
      const picked = games.find((g) => g.id === selectedId)
      if (picked) return picked
    }
    return shelfData.defaultGame
  }, [games, selectedId, shelfData.defaultGame])

  const activity = useMemo(
    () => (featured ? activityFor(featured, stats.data, steam) : null),
    [featured, stats.data, steam],
  )
  const progress = useMemo(() => (featured && activity ? progressFor(featured, activity) : null), [featured, activity])

  return (
    <div className="home-stage">
      <div className="home-bg" aria-hidden>
        <ReticleGrid className="home-grid-bg" />
      </div>

      <main className="home-shell">
        {catalog.isPending ? (
          <HomeSkeleton />
        ) : catalog.isError ? (
          <div className="grid h-full place-items-center">
            <StateScreen
              kind="error"
              title="Library unavailable"
              text="Could not load your games right now."
              action={
                <button type="button" className="home-play" onClick={() => void catalog.refetch()}>
                  <span>Try again</span>
                  <PixelArrow compact />
                </button>
              }
            />
          </div>
        ) : !featured || !progress || !activity ? (
          <div className="grid h-full place-items-center">
            <StateScreen
              kind="empty"
              title="No games installed yet"
              text="Add games to a station or open the library to inspect availability."
              action={
                <Link to="/library" className="home-play">
                  <span>Open library</span>
                  <PixelArrow compact />
                </Link>
              }
            />
          </div>
        ) : (
          <div className="home-grid">
            <div className="home-left">
              <div className="home-hero">
                <GameLogo
                  game={featured}
                  eyebrow={eyebrowFor(
                    featured,
                    shelfData,
                    pins.set,
                    play?.gameId,
                    play?.label,
                    stats.data?.last?.gameId,
                  )}
                  liveLabel={play?.gameId === featured.id ? play.label : undefined}
                  activity={activity}
                />

                <ProgressScale gameName={featured.name} progress={progress} />

                <HomeActions
                  game={featured}
                  resume={play?.gameId === featured.id}
                  state={states.get(featured.id) ?? 'open'}
                  pinned={pins.set.has(featured.id)}
                  onTogglePin={() => pins.toggle(featured.id)}
                  onLaunch={() => recent.record(featured.id)}
                />
              </div>

              <GameShelf
                games={shelfData.shelf}
                kind={shelfData.kind}
                selectedId={featured.id}
                activeGameId={play?.gameId}
                pinnedIds={pins.set}
                states={states}
                page={page}
                pageSize={PAGE_SIZE}
                onPage={setPage}
                onSelect={setSelectedId}
                coversRef={coversRef}
              />
            </div>

            <HomeWires coversRef={coversRef} pulseKey={`${featured.id}-${page}-${shelfData.shelf.length}`} />

            <div className="home-right" aria-hidden />
          </div>
        )}
      </main>
    </div>
  )
}

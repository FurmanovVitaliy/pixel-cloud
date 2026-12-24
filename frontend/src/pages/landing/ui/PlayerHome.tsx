import { useQuery } from '@tanstack/react-query'
import { useEffect, useMemo, useState } from 'react'
import { Link } from 'react-router'
import {
  loadTrimmedLogo,
  playState,
  ProgressScale,
  REFRESH_MS,
  useAchievements,
  useAchievementsAhead,
  useBanner,
  useCurrentPlay,
  usePictureAccent,
  usePins,
  useRecentGames,
  useStats,
} from '@/entities/game'
import { useMe } from '@/entities/viewer'
import { AHEAD_MS } from '@/shared/api/cache'
import { gamesApi, sized } from '@/shared/api/games'
import type { Game } from '@/shared/api/types'
import { hasBlocks, useStageLayout } from '@/shared/lib/stageLayout'
import { FadeImage } from '@/shared/ui/FadeImage'
import { PixelArrow } from '@/shared/ui/PixelArrow'
import { ReticleGrid } from '@/shared/ui/ReticleGrid'
import { StateScreen } from '@/shared/ui/StateScreen'
import { activityFor, buildHomeShelf, progressFor, type HomeShelfData } from '../model/homeCatalog'
import { shelfSize } from '../model/shelfSize'
import { Journal, Openers } from '@/widgets/game-log'
import { GameLogo } from './GameLogo'
import { GameShelf } from './GameShelf'
import { HomeAchievements } from './HomeAchievements'
import { HomeActions } from './HomeActions'
import { HomeSkeleton } from './HomeSkeleton'
import { HomeWires } from './HomeWires'
import '@/shared/ui/stage.css'
import './home.css'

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
  // The last game and the shelf come from the stats: shown before them, the page would change at once.
  const loading = catalog.isPending || (stats.isPending && !stats.failureCount)
  const play = useCurrentPlay()
  const pins = usePins(user?.username)
  const recent = useRecentGames(user?.username)

  const { stage, layout } = useStageLayout()
  const [selectedId, setSelectedId] = useState('')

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

  // Ready before they are asked for, so the logo changes at the press.
  useEffect(() => {
    for (const { logoUrl, steamAppId } of shelfData.shelf.slice(0, 12)) void loadTrimmedLogo({ logoUrl, steamAppId })
  }, [shelfData.shelf])

  const featured = useMemo(() => {
    if (selectedId) {
      const picked = games.find((g) => g.id === selectedId)
      if (picked) return picked
    }
    return shelfData.defaultGame
  }, [games, selectedId, shelfData.defaultGame])

  // A game unpinned while it is shown keeps its place at the end of the shelf until another is chosen:
  // the page always has a cover it is about, and the pin can be put back.
  const shelf = useMemo(() => {
    const kept = selectedId && featured && !shelfData.shelf.includes(featured)
    return kept ? [...shelfData.shelf, featured] : shelfData.shelf
  }, [selectedId, featured, shelfData.shelf])

  const activity = useMemo(
    () => (featured ? activityFor(featured, stats.data, steam) : null),
    [featured, stats.data, steam],
  )
  const progress = useMemo(() => (featured && activity ? progressFor(featured, activity) : null), [featured, activity])
  const banner = useBanner(featured?.steamAppId)
  // A game without a banner gives its cover's colour.
  usePictureAccent(banner === null && featured?.posterUrl ? sized(featured.posterUrl, 'cover_small') : banner?.url)
  // While the next banner loads, the last one stays.
  const [shown, setShown] = useState(banner)
  if (banner !== undefined && banner !== shown) setShown(banner)
  const ownsIt = (game: Game) => !!game.steamAppId && !!steam?.ownedGameIds?.includes(game.id)
  const owned = !!featured && ownsIt(featured)
  const askAhead = useAchievementsAhead()
  const achievements = useAchievements(featured?.id ?? '', owned && !!steam?.achievementsSupported)
  const journal = featured && user && (
    <Journal gameId={featured.id} username={user.username} playedMs={activity?.playedMs ?? 0} />
  )

  return (
    <div ref={stage} className="home-stage stage" data-layout={layout}>
      <div className="home-bg" aria-hidden>
        <ReticleGrid className="home-grid-bg" />
        {shown && (
          <div className="home-banner">
            <FadeImage cors src={shown.url} focus={shown.focus} />
          </div>
        )}
      </div>

      <main className="home-shell">
        {loading ? (
          <HomeSkeleton layout={layout} />
        ) : catalog.isError ? (
          <div className="grid h-full place-items-center">
            <StateScreen
              kind="error"
              title="Library unavailable"
              text="Could not load your games right now."
              action={
                <button type="button" className="stage-play" onClick={() => void catalog.refetch()}>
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
                <Link to="/library" className="stage-play">
                  <span>Open library</span>
                  <PixelArrow compact />
                </Link>
              }
            />
          </div>
        ) : (
          <div className="home-grid">
            <GameLogo
              game={featured}
              eyebrow={eyebrowFor(featured, shelfData, pins.set, play?.gameId, play?.label, stats.data?.last?.gameId)}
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

            {user && !hasBlocks(layout) && (
              <Openers
                look={layout === 'phone' ? 'tiles' : 'words'}
                gameId={featured.id}
                gameName={featured.name}
                username={user.username}
                achievements={achievements}
                journal={journal}
              />
            )}

            <GameShelf
              games={shelf}
              selectedId={featured.id}
              activeGameId={play?.gameId}
              states={states}
              pageSize={shelfSize(layout)}
              onSelect={setSelectedId}
              onAhead={(game) => ownsIt(game) && steam?.achievementsSupported && askAhead(game.id)}
            />

            {layout === 'columns' && <HomeWires gameId={featured.id} />}
            {hasBlocks(layout) && (
              <div className="home-right">
                <section className="home-block" aria-label="Journal">
                  <h2>Journal</h2>
                  <div className="glass">{journal}</div>
                </section>
                <HomeAchievements game={featured} owned={owned} query={achievements} />
              </div>
            )}
          </div>
        )}
      </main>
    </div>
  )
}

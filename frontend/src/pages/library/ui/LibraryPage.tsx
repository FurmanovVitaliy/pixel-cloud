import { useQuery } from '@tanstack/react-query'
import { ArrowDownUp, Funnel, Search } from 'lucide-react'
import { useEffect, useLayoutEffect, useMemo, useRef, useState, type RefObject } from 'react'
import {
  SORTS,
  STAR_COUNTS,
  filterGames,
  genresOf,
  playState,
  REFRESH_MS,
  starsOf,
  steamTells,
  storedShow,
  storedSwitch,
  storeShow,
  storeSwitch,
  useCurrentPlay,
  yearsOf,
  type Show,
} from '@/entities/game'
import { SteamBar } from '@/features/steam-link'
import { AHEAD_MS } from '@/shared/api/cache'
import { sized } from '@/shared/api/games'
import { catalogQuery } from '@/shared/api/queries'
import { usePageSettled } from '@/shared/lib/pageMotion'
import { PadHint } from '@/shared/pad/PadHint'
import { usePad } from '@/shared/pad/bindings'
import { onTvApp } from '@/shared/lib/tvApp'
import { LibrarySettings, ViewPicker } from '@/features/library-settings'
import { ReticleGrid } from '@/shared/ui/ReticleGrid'
import { Glow } from '@/shared/ui/Glow'
import { useCollection } from '../model/useCollection'
import { Details } from './Details'
import { Reel } from './Reel'
import { LibraryStates } from './LibraryStates'
import { Select } from '@/shared/ui/Select'
import { useLibraryFilters } from '../model/useLibraryFilters'
import { Panel } from '@/shared/ui/Panel'
import { ActiveFilters } from './ActiveFilters'
import { FilterPanel } from './FilterPanel'
import { LibraryGrid } from './LibraryGrid'
import './library.css'
import { overlayOpen } from '@/shared/lib/overlay'

// Measure the existing gap. The hints are absolute so showing them cannot resize the toolbar.
function useHintSpace(bar: RefObject<HTMLDivElement | null>, tabs: boolean) {
  const [gap, setGap] = useState(0)
  useLayoutEffect(() => {
    const row = bar.current!
    const left = row.querySelector<HTMLElement>(tabs ? '.lib-tabs' : '.lib-search')!
    const filter = row.querySelector<HTMLElement>('.lib-filter')!
    const measure = () => {
      const a = left.getBoundingClientRect()
      const b = filter.getBoundingClientRect()
      setGap(Math.abs(a.top - b.top) < 2 ? b.left - a.right : 0)
    }
    const observer = new ResizeObserver(measure)
    for (const item of [row, ...row.children]) observer.observe(item)
    measure()
    return () => observer.disconnect()
  }, [bar, tabs])
  const triggers = tabs && gap >= 84
  return { triggers, filters: gap >= (triggers ? 130 : 48) }
}

export function LibraryPage() {
  const filters = useLibraryFilters()
  const { params, query, picked, pickedStars, from, to, sort, filterCount, set, pickSort } = filters
  const tv = onTvApp()
  const pickShow = (v: Show) => {
    storeShow(v)
    set('show', v)
  }
  // The catalog follows the hub while the page is open: asked again every REFRESH_MS in sight
  // and when the player comes back to the tab.
  const games = useQuery({
    ...catalogQuery,
    staleTime: AHEAD_MS,
    refetchInterval: REFRESH_MS,
    refetchOnWindowFocus: true,
  })
  const play = useCurrentPlay()
  const mode = games.data?.mode ?? 'MODE_CIRCLE'
  const steam = games.data?.steam

  const all = useMemo(() => games.data?.games ?? [], [games.data])
  const states = useMemo(() => new Map(all.map((g) => [g.id, playState(g, mode, steam)])), [all, mode, steam])
  // In the steam mode the player sees their own games first, once Steam told which they are.
  const owned = all.filter((g) => states.get(g.id) === 'owned').length
  // An empty library has nothing to split into the player's games and the rest.
  const canFilter = mode === 'MODE_STEAM' && steamTells(steam) && all.length > 0
  // The next visit's skeleton draws the switch's row only if this one had it.
  const loaded = !games.isPending && !games.isError
  useEffect(() => {
    if (loaded) storeSwitch(!!canFilter)
  }, [loaded, canFilter])
  const mine = canFilter && (params.get('show') ?? storedShow() ?? (owned > 0 ? 'mine' : 'all')) === 'mine'
  const pool = useMemo(() => (mine ? all.filter((g) => states.get(g.id) === 'owned') : all), [all, mine, states])
  const genres = useMemo(() => genresOf(pool), [pool])
  const years = useMemo(() => yearsOf(pool), [pool])
  const starCounts = useMemo(() => STAR_COUNTS.map((n) => pool.filter((g) => starsOf(g) === n).length), [pool])
  const shown = useMemo(
    () => filterGames(pool, { query, genres: picked, from, to, stars: pickedStars }, sort),
    [pool, query, picked, pickedStars, from, to, sort],
  )

  const shelf = useCollection(shown, states, play)
  const { current, view, light } = shelf
  // The light comes up once the page has come in, so it is seen and takes no frames from the move.
  const settled = usePageSettled()
  const search = useRef<HTMLInputElement>(null)
  useEffect(() => {
    const focus = (event: KeyboardEvent) => {
      if (
        event.key !== '/' ||
        event.metaKey ||
        event.ctrlKey ||
        event.altKey ||
        event.target instanceof HTMLInputElement ||
        overlayOpen()
      )
        return
      event.preventDefault()
      search.current?.focus()
    }
    window.addEventListener('keydown', focus)
    return () => window.removeEventListener('keydown', focus)
  }, [])
  const tabs = canFilter || (games.isPending && storedSwitch())
  const switchGames = canFilter ? () => pickShow(mine ? 'all' : 'mine') : undefined
  const bar = useRef<HTMLDivElement>(null)
  const inline = useHintSpace(bar, !!canFilter)
  const openFilters = () => bar.current?.querySelector<HTMLElement>('.lib-filter')?.click()
  usePad(
    bar,
    {
      y: openFilters,
      lt: switchGames,
      rt: switchGames,
      edgeLeft: tv ? openFilters : undefined,
    },
    {
      hints: {
        y: inline.filters ? undefined : 'Filters',
        lt: inline.triggers ? undefined : mine ? 'All games' : 'My games',
      },
    },
  )
  return (
    <div className="library" data-view={view}>
      <div className="account-light isolate absolute inset-0 -z-10 overflow-hidden" aria-hidden>
        {current?.posterUrl && light !== 'Off' && settled && (
          <Glow
            toned
            // The light needs no more than a few pixels.
            src={sized(current.posterUrl, 'cover_small')}
            width={6}
            saturate={1.85}
            fade={900}
            mask="cover"
            dim={view === 'Split' ? 0.48 : 0.7}
            className={light === 'Vivid' ? 'mix-blend-screen opacity-60' : 'mix-blend-screen opacity-30'}
          />
        )}
        <ReticleGrid mask="form" className="-z-1" />
      </div>
      {(!current || view === 'Grid') && <h1 className="sr-only">Library</h1>}
      {loaded && (
        <p className="sr-only" aria-live="polite">
          {shown.length} {shown.length === 1 ? 'game' : 'games'}
        </p>
      )}
      <div ref={bar} className="lib-bar">
        <label className="lib-search" data-ring-edge>
          <Search size={18} aria-hidden />
          <input
            ref={search}
            type="search"
            data-pad-key="search"
            aria-label="Search games"
            value={query}
            onChange={(e) => set('q', e.target.value || null)}
            placeholder="Search"
          />
          {!query && (
            <>
              <span className="shrink-0 text-xs max-xl:hidden">
                {pool.length} {pool.length === 1 ? 'game' : 'games'}
              </span>
              <kbd aria-hidden>/</kbd>
            </>
          )}
        </label>
        {tabs &&
          (games.isPending ? (
            <div data-switch-placeholder aria-hidden className="lib-tabs skeleton" />
          ) : (
            <div data-pad-skip className="lib-tabs library-choice" role="group" aria-label="Show">
              <button type="button" aria-pressed={!!mine} onClick={() => pickShow('mine')}>
                My games <span>{owned}</span>
              </button>
              <button type="button" aria-pressed={!mine} onClick={() => pickShow('all')}>
                All games <span>{all.length}</span>
              </button>
              {inline.triggers && (
                <span className="lib-trigger-hints" aria-hidden>
                  <PadHint label="LT" />
                  <PadHint label="RT" />
                </span>
              )}
            </div>
          ))}
        <Panel
          title={tv ? 'Sort & filter' : 'Filters'}
          className="lib-tool lib-filter"
          label="Filters"
          padSkip
          trigger={
            <>
              {inline.filters && <PadHint label="Y" className="lib-filter-hint" />}
              <Funnel size={17} aria-hidden />
              <span>Filters</span>
              {filterCount > 0 && <b className={tv ? 'text-[10px]' : 'text-ember'}>{filterCount}</b>}
            </>
          }
        >
          {(close) => (
            <FilterPanel
              filters={filters}
              genres={genres}
              years={years}
              starCounts={starCounts}
              shown={shown.length}
              close={close}
              tv={tv}
            />
          )}
        </Panel>
        {!tv && (
          <Select
            label="Sort by"
            value={sort}
            options={SORTS.map(({ key, label }) => ({ value: key, label }))}
            onChange={pickSort}
            icon={<ArrowDownUp size={17} aria-hidden />}
          />
        )}
        <ViewPicker />
        <LibrarySettings />
      </div>
      <div className="lib-notices">
        {mode === 'MODE_STEAM' && loaded && (
          // While all is well the bar tells it; a phone held upright has no bar.
          <div className={steamTells(steam) ? 'hidden dock:block' : 'w-full'}>
            <SteamBar steam={steam} />
          </div>
        )}
        {filterCount > 0 && <ActiveFilters filters={filters} />}
      </div>
      {!current || !loaded ? (
        <LibraryStates
          reel={view === 'Reel'}
          pending={games.isPending}
          error={games.isError}
          empty={!all.length}
          none={!!mine && !pool.length}
          retry={() => void games.refetch()}
          showAll={() => pickShow('all')}
          clear={filters.clearAll}
        />
      ) : view === 'Reel' ? (
        <Reel shelf={shelf} />
      ) : (
        <div className="lib-collection">
          <LibraryGrid shelf={shelf} title={mine ? 'My games' : canFilter ? 'All games' : 'Games'} />
          {view === 'Split' && <Details shelf={shelf} steam={steam} />}
        </div>
      )}
    </div>
  )
}

import { useQuery } from '@tanstack/react-query'
import { ArrowDownUp, Search, SlidersHorizontal } from 'lucide-react'
import { useEffect, useMemo } from 'react'
import {
  SORTS,
  STAR_COUNTS,
  filterGames,
  genresOf,
  playState,
  REFRESH_MS,
  starsOf,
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
import { gamesApi } from '@/shared/api/games'
import { onTvApp } from '@/shared/lib/tvApp'
import { PadHint } from '@/shared/pad/PadHint'
import { Segmented } from '@/shared/ui'
import { PixelField } from '@/shared/ui/PixelField'
import { Select } from '@/shared/ui/Select'
import { useLibraryFilters } from '../model/useLibraryFilters'
import { useTvPanel } from '../model/useTvPanel'
import { ActiveFilters } from './ActiveFilters'
import { FilterPanel } from './FilterPanel'
import { LibraryGrid } from './LibraryGrid'

export function LibraryPage() {
  const filters = useLibraryFilters()
  const { params, query, picked, pickedStars, from, to, sort, filterCount, set, pickSort } = filters
  const { toggleGenre, toggleStars, setYears, clearFilters } = filters
  const tv = onTvApp()
  const { panel, setPanel, closePanel, openPanel } = useTvPanel(tv)
  const pickShow = (v: Show) => {
    storeShow(v)
    set('show', v)
  }
  // The catalog follows the hub while the page is open: asked again every REFRESH_MS in sight
  // and when the player comes back to the tab.
  const games = useQuery({
    queryKey: ['catalog'],
    queryFn: gamesApi.list,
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
  const canFilter = mode === 'MODE_STEAM' && steam?.linked && steam.visible && !steam.unavailable && all.length > 0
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

  return (
    <div className="flex h-full flex-col pt-6 sm:pt-8 short:pt-3">
      <PixelField at="50% 30%" fixed={false} />
      {/* On an ultrawide screen the switch, the search with its buttons and the Steam line
          share one row; the filter chips go under it. */}
      <div className="flex shrink-0 flex-col ultra:grid ultra:grid-cols-[auto_minmax(0,1fr)_auto] ultra:items-center ultra:gap-x-20">
        <div className="shrink-0 ultra:col-start-2 ultra:row-start-1">
          {/* The nav already says where the player is; the title is for screen readers only, and
            the count moves into the search field. */}
          <h1 className="sr-only">Library</h1>
          {/* A screen reader hears what a search or a filter left, as the eye sees the grid change. */}
          {!games.isPending && (
            <p className="sr-only" aria-live="polite">
              {shown.length} {shown.length === 1 ? 'game' : 'games'}
            </p>
          )}
          {/* One row as wide as the filter panel under it; on a phone the search takes a row of
            its own and the two buttons share the next. */}
          <div className="relative z-20 grid grid-cols-2 gap-2 sm:flex sm:items-center sm:gap-3">
            <label className="group tap-44 relative col-span-2 min-w-0 sm:flex-1">
              <span className="sr-only">Search games</span>
              <Search
                className="pointer-events-none absolute top-1/2 left-4 size-[18px] -translate-y-1/2 text-faint transition-colors duration-(--dur-2) group-focus-within:text-ember"
                aria-hidden
              />
              <input
                type="search"
                value={query}
                onChange={(e) => set('q', e.target.value || null)}
                placeholder={
                  all.length > 0 ? `Search ${all.length} ${all.length === 1 ? 'game' : 'games'}` : 'Search games'
                }
                className="h-9 w-full rounded-[8px] border border-line bg-surface pr-4 pl-11 text-[14px] transition-[border-color,background-color,box-shadow] duration-(--dur-2) ease-out-expo placeholder:text-faint hover:border-[#4a4a4a] hover:bg-raised focus:bg-surface focus:outline-none"
              />
            </label>
            {!tv && (
              <button
                type="button"
                aria-expanded={panel}
                aria-controls="library-filters"
                onClick={() => setPanel((v) => !v)}
                className="tap-44 flex h-9 shrink-0 items-center justify-center gap-2 rounded-[8px] border border-line bg-surface px-4 text-[13px] font-semibold transition-[border-color,background-color,box-shadow,transform] duration-(--dur-2) ease-out-expo hover:border-[#4a4a4a] hover:bg-raised active:bg-raised press aria-expanded:border-ember aria-expanded:shadow-[0_0_0_4px_rgba(245,165,36,0.12)]"
              >
                <SlidersHorizontal className="size-[16px] text-muted" aria-hidden />
                <span>Filters</span>
                {filterCount > 0 && (
                  <span className="tabular grid h-5 min-w-5 place-items-center rounded-full bg-ember px-1.5 text-[12px] font-bold text-ground">
                    {filterCount}
                  </span>
                )}
              </button>
            )}
            {!tv && (
              // The filters' window lines up with this button's right edge (FilterPanel).
              <div data-filter-anchor className="min-w-0">
                <Select
                  compact
                  label="Sort by"
                  value={sort}
                  options={SORTS.map((o) => ({ value: o.key, label: o.label }))}
                  onChange={pickSort}
                  icon={<ArrowDownUp className="size-[16px] text-muted" aria-hidden />}
                  onOpen={closePanel}
                />
              </div>
            )}
          </div>
        </div>

        <div className="shrink-0">
          <FilterPanel
            open={panel}
            onClose={closePanel}
            genres={genres}
            years={years}
            picked={picked}
            starCounts={starCounts}
            pickedStars={pickedStars}
            onToggleStars={toggleStars}
            from={from}
            to={to}
            onToggleGenre={toggleGenre}
            onYears={setYears}
            onClear={clearFilters}
            shown={shown.length}
            sort={
              tv
                ? { value: sort, options: SORTS.map((o) => ({ value: o.key, label: o.label })), onChange: pickSort }
                : undefined
            }
          />
          {/* The TV's hint that the panel waits past the left edge: a quiet handle there, the way
            a TV app's collapsed side menu shows its icons (Android TV navigation drawer). The
            focus on it opens the panel. */}
          {tv && !panel && (
            <button
              type="button"
              aria-label="Sort and filter"
              onFocus={(e) => openPanel(e.relatedTarget)}
              onClick={() => openPanel(document.activeElement)}
              className="fixed top-1/2 left-0 z-30 flex -translate-y-1/2 flex-col items-center gap-4 rounded-r-[12px] border border-l-0 border-line bg-surface/70 px-2.5 py-4 text-muted"
            >
              <span className="relative">
                <SlidersHorizontal className="size-[18px]" aria-hidden />
                {filterCount > 0 && (
                  <span className="tabular absolute -top-2 -right-2.5 grid size-4 place-items-center rounded-full bg-ember text-[10px] font-bold text-ground">
                    {filterCount}
                  </span>
                )}
              </span>
              <ArrowDownUp className="size-[18px]" aria-hidden />
            </button>
          )}
        </div>

        {filterCount > 0 && (
          <ActiveFilters
            picked={picked}
            pickedStars={pickedStars}
            from={from}
            to={to}
            onToggleGenre={toggleGenre}
            onToggleStars={toggleStars}
            onYears={setYears}
            onClear={clearFilters}
          />
        )}

        {/* The tabs and the Steam line share one row; a notice too long for it wraps below. */}
        <div className="mt-6 flex shrink-0 flex-wrap items-center gap-x-16 gap-y-4 empty:hidden max-sm:mt-3 short:mt-3 short:gap-y-2 ultra:contents">
          {/* While the catalog loads, the switch and the Steam line keep their places when the
              last visit had them. */}
          {games.isPending && storedSwitch() && (
            <>
              <div
                aria-hidden
                data-switch-placeholder
                className="skeleton h-11 w-64 shrink-0 rounded-[10px] max-sm:w-full ultra:col-start-1 ultra:row-start-1"
              />
              <div
                aria-hidden
                className="ml-auto flex h-9 items-center max-sm:ml-0 max-sm:w-full ultra:col-start-3 ultra:row-start-1"
              >
                <span className="skeleton h-3.5 w-48 rounded-full" />
              </div>
            </>
          )}
          {canFilter && (
            <div className="relative shrink-0 max-sm:w-full ultra:col-start-1 ultra:row-start-1">
              <Segmented
                label="Show"
                className="max-sm:w-full"
                items={[
                  { value: 'mine', label: `My games (${owned})` },
                  { value: 'all', label: `All games (${all.length})` },
                ]}
                value={mine ? 'mine' : 'all'}
                onPick={pickShow}
              />
              <span className="absolute top-1/2 left-full ml-2 flex -translate-y-1/2 gap-1 compact:hidden">
                <PadHint label="LT" />
                <PadHint label="RT" />
              </span>
            </div>
          )}

          {mode === 'MODE_STEAM' && !games.isPending && (
            // Not linked: the link notice takes the whole row, so the call to link stands out.
            // Linked and read: a quiet line pushed to the row's right end, clear of the LT/RT hints. A
            // notice (not linked, a hidden profile, Steam silent) takes the whole row.
            <div
              className={
                steam?.linked && steam.visible && !steam.unavailable
                  ? 'ml-auto min-w-0 max-w-full max-sm:ml-0 max-sm:w-full ultra:col-start-3 ultra:row-start-1'
                  : 'w-full ultra:col-span-3 ultra:row-start-3 ultra:mt-6'
              }
            >
              <SteamBar steam={steam} />
            </div>
          )}
        </div>
      </div>

      <LibraryGrid
        pending={games.isPending}
        error={games.isError}
        onRetry={() => void games.refetch()}
        all={all}
        pool={pool}
        mine={!!mine}
        shown={shown}
        states={states}
        play={play}
        onShowAll={() => pickShow('all')}
        onClearAll={filters.clearAll}
      />
    </div>
  )
}

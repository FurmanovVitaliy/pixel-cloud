import { X } from 'lucide-react'
import { GameCard, type playState, type useCurrentPlay } from '@/entities/game'
import type { Game } from '@/shared/api/types'
import { FlipList } from '@/shared/lib/flip'
import { trackScrollTop } from '@/shared/lib/scrollFade'
import { Button } from '@/shared/ui'
import { StateScreen } from '@/shared/ui/StateScreen'

// An ultrawide screen is low for its width: eight columns keep two rows of covers in sight. A tablet
// held upright keeps three, so a cover is not narrower than on a phone.
const GRID =
  'grid grid-cols-2 gap-3 sm:grid-cols-3 sm:gap-5 md:grid-cols-4 xl:grid-cols-5 2xl:grid-cols-6 ultra:grid-cols-8 tablet-portrait:grid-cols-3'

// LibraryGrid is the only scroll of the page: the covers under the fixed header, or the state that
// stands in for them (loading, an error, nothing to show).
export function LibraryGrid({
  pending,
  error,
  onRetry,
  all,
  pool,
  mine,
  shown,
  states,
  play,
  onShowAll,
  onClearAll,
}: {
  pending: boolean
  error: boolean
  onRetry: () => void
  all: Game[]
  pool: Game[]
  mine: boolean
  shown: Game[]
  states: Map<string, ReturnType<typeof playState>>
  play: ReturnType<typeof useCurrentPlay>
  onShowAll: () => void
  onClearAll: () => void
}) {
  return (
    // The inset keeps the hover lift and the focus corners of the edge cards inside the scroll box.
    // The foot fades where the screen cuts the grid; the head fades the same way once the grid has
    // moved, so a cover never ends on a hard edge under the toolbar.
    <div
      onScroll={trackScrollTop}
      // The gamepad's focus lands here on arrival: the first cover, or an empty state's button.
      data-pad-landing
      data-pad-scroll
      className="scroll-fade-head -mx-5 mt-6 min-h-0 flex-1 overflow-y-auto px-5 pt-5 short:mt-2 short:pt-3"
    >
      {pending ? (
        <div role="status">
          <span className="sr-only">Loading the library</span>
          <ul aria-hidden className={GRID}>
            {/* Enough for full rows at every column count (2, 3, 4, 6, 8; 5 fills four rows): the
                screen cuts them, and no row of one card stands alone in sight. */}
            {Array.from({ length: 24 }, (_, i) => (
              <li key={i}>
                <div className="skeleton aspect-[3/4] rounded-[14px]" />
              </li>
            ))}
          </ul>
        </div>
      ) : error ? (
        <StateScreen
          kind="error"
          title="Error!"
          text={
            navigator.onLine
              ? 'The library did not load. The hub may be down — try again.'
              : 'You are offline. The library loads again by itself once the connection is back.'
          }
          action={<Button onClick={onRetry}>Try again</Button>}
        />
      ) : all.length === 0 ? (
        <StateScreen
          kind="empty"
          title="No games yet"
          text="The library fills in once a server is online and has scanned its games."
        />
      ) : mine && pool.length === 0 ? (
        <StateScreen
          kind="empty"
          title="None of your games yet"
          text="The servers have none of the games your Steam account owns."
          action={
            <Button variant="ghost" onClick={onShowAll}>
              Show all games
            </Button>
          }
        />
      ) : shown.length === 0 ? (
        <StateScreen
          kind="empty"
          title="No results found"
          text="We can't find any game matching your search."
          action={
            <Button variant="ghost" onClick={onClearAll}>
              <X className="size-4" aria-hidden /> Clear filters
            </Button>
          }
        />
      ) : (
        <FlipList flipKey={shown.map((g) => g.id).join()} className={`${GRID} dim-unfocused`}>
          {shown.map((g) => (
            <li key={g.id} data-flip={g.id}>
              <GameCard game={g} state={states.get(g.id)} play={play?.gameId === g.id ? play : undefined} />
            </li>
          ))}
        </FlipList>
      )}
    </div>
  )
}

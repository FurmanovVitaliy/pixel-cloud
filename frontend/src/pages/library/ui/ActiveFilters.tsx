import type { useLibraryFilters } from '../model/useLibraryFilters'
import { PadHint } from '@/shared/pad/PadHint'
import { Chip } from '@/shared/ui'

// ActiveFilters is the row of the filters picked, each with its own remove, and Clear all.
export function ActiveFilters({ filters }: { filters: ReturnType<typeof useLibraryFilters> }) {
  const { picked, pickedStars, from, to, toggleGenre, toggleStars, setYears, clearFilters } = filters
  const yearLabel =
    from !== null && to !== null
      ? from === to
        ? `${from}`
        : `${from}–${to}`
      : from !== null
        ? `From ${from}`
        : `Until ${to}`
  return (
    <div className="mt-2 flex shrink-0 flex-wrap items-center gap-2" aria-label="Active filters">
      {picked.map((g) => (
        <Chip key={g} label={g} onRemove={() => toggleGenre(g)} />
      ))}
      {pickedStars.map((n) => (
        <Chip key={`stars-${n}`} label={`${n} ★`} onRemove={() => toggleStars(n)} />
      ))}
      {(from !== null || to !== null) && <Chip label={yearLabel} onRemove={() => setYears(null, null)} />}
      <button
        type="button"
        onClick={clearFilters}
        className="tap-44 flex h-9 items-center gap-2 px-2 text-[13px] font-semibold text-muted transition-colors hover:text-ink"
      >
        Clear all
        <PadHint label="X" />
      </button>
    </div>
  )
}

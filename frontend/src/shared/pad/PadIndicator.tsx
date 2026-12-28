import { Gamepad2 } from 'lucide-react'
import { useGamepad } from './useGamepad'

// Quiet at rest: renders only while a gamepad is connected, showing a round green LED dot
// and the shortened controller name (or a compact icon on narrower screens).
export function PadIndicator() {
  const pad = useGamepad()
  if (!pad) return null
  // Only the first two words: "8BitDo Ultimate C 2.4G Wireless…" reads "8BitDo Ultimate"; the whole
  // name is in the title.
  const full = pad.id.replace(/\s*\(.*\)\s*$/, '')
  const name = full.split(/\s+/).slice(0, 2).join(' ')
  return (
    <span
      className="site-pad-chip inline-flex min-w-0 items-center gap-2 border border-line bg-surface px-3 text-[13px] font-semibold text-ink"
      title={full}
      aria-live="polite"
    >
      <span aria-hidden className="size-2 shrink-0 rounded-full bg-ok shadow-[0_0_8px_var(--color-ok)] max-md:hidden" />
      <Gamepad2 aria-hidden className="size-[18px] shrink-0 text-ok md:hidden" />
      <span className="truncate whitespace-nowrap max-md:sr-only">{name}</span>
    </span>
  )
}

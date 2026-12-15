import { Gamepad2 } from 'lucide-react'
import { useGamepad } from '../play/useGamepad'

// The gamepad in the navigation bar: its name and a green light while one is connected, a grey
// light and "No gamepad" while none is. A browser shows a pad only after one of its buttons is
// pressed on the page. Where the name does not fit, a gamepad icon in the same colour instead.
export function PadIndicator() {
  const pad = useGamepad()
  // Only the first two words: "8BitDo Ultimate C 2.4G Wireless…" reads "8BitDo Ultimate"; the whole
  // name is in the title.
  const full = pad?.id.replace(/\s*\(.*\)\s*$/, '')
  const name = full?.split(/\s+/).slice(0, 2).join(' ')
  return (
    <span
      className={`flex min-w-0 items-center gap-2 text-[13px] font-semibold ${pad ? 'text-ok' : 'text-faint'}`}
      title={full ?? 'No gamepad'}
      aria-live="polite"
    >
      <span
        aria-hidden
        className={`size-2 shrink-0 rounded-full max-md:hidden ${pad ? 'bg-ok shadow-[0_0_8px_var(--color-ok)]' : 'bg-faint'}`}
      />
      <Gamepad2 aria-hidden className="size-5 shrink-0 md:hidden" />
      <span className="whitespace-nowrap max-md:sr-only">{name ?? 'No gamepad'}</span>
    </span>
  )
}

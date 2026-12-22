import type { ReactNode } from 'react'
import { PixelField } from '@/shared/ui/PixelField'

export function Spinning() {
  return (
    <span className="size-9 animate-spin rounded-full border-[3px] border-white/15 border-t-ember motion-reduce:animate-none" />
  )
}

export function Overlay({ children, note }: { children: ReactNode; note?: ReactNode }) {
  return (
    <div className="absolute inset-0 isolate bg-ground/85">
      <PixelField fixed={false} at="50% 45%" />
      {/* Centred while it fits; taller than the screen (the saves' form in a phone's browser tab,
          a phone on its side) it scrolls from its top instead of losing both ends. */}
      <div data-pad-scroll className="absolute inset-0 overflow-y-auto px-6">
        <div
          className="flex min-h-full flex-col items-center justify-center py-6 text-center"
          role="status"
          aria-live="polite"
        >
          {/* Balanced lines: a heading does not leave its last word alone on a line. A heading may run
            wider than the column, up to the screen's edge, and breaks only where the screen is too
            narrow for it. A text runs as wide as a long heading, not in a narrow column of many lines. */}
          <div className="flex max-w-[460px] flex-col items-center text-balance [&>h1]:w-max [&>h1]:max-w-[calc(100vw-3rem)] [&>p]:w-max [&>p]:max-w-[min(48rem,calc(100vw-3rem))]">
            {children}
          </div>
          {/* The gamepad line is wider than the title column. Outside it, the line stays whole
            until the screen itself is narrower. */}
          {note && <div className="mt-8 w-max max-w-[calc(100vw-3rem)]">{note}</div>}
        </div>
      </div>
    </div>
  )
}

export function IconButton({ label, onClick, children }: { label: string; onClick: () => void; children: ReactNode }) {
  return (
    <button
      type="button"
      aria-label={label}
      title={label}
      onClick={onClick}
      className="press grid size-10 place-items-center rounded-[8px] text-ink/85 transition-[background-color,color,transform] duration-(--dur-2) hover:bg-white/10 hover:text-ink active:bg-white/10"
    >
      {children}
    </button>
  )
}

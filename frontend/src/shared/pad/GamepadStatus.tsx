import { Gamepad2 } from 'lucide-react'
import { useGamepad } from './useGamepad'

// The icon sits inline with the text, so a narrow screen wraps the line under it
// and `centered` keeps both lines centred and balanced. `line` never wraps: it says the same in the
// fullest words that fit the place (the widths are in the size of its own letters).
export function GamepadStatus({ centered = false, line = false }: { centered?: boolean; line?: boolean }) {
  const pad = useGamepad()
  const tone = pad ? 'text-ok' : 'text-muted'
  if (pad) {
    return (
      <p className={`flex items-center gap-2.5 text-[14px] ${tone}`} aria-live="polite">
        <Gamepad2 className="size-[18px] shrink-0" aria-hidden />
        <span className="truncate">Gamepad ready: {pad.id.replace(/\s*\(.*\)\s*$/, '')}</span>
      </p>
    )
  }
  if (line) {
    return (
      <p className={`@container flex items-center gap-2 text-[14px] whitespace-nowrap ${tone}`} aria-live="polite">
        <Gamepad2 className="size-[1.3em] shrink-0" aria-hidden />
        <span className="hidden @min-[36.5em]:inline">
          PixelCloud plays best with a gamepad. Connect one and press any button.
        </span>
        <span className="hidden @min-[28.5em]:inline @min-[36.5em]:hidden">
          Best with a gamepad: connect one and press any button.
        </span>
        <span className="truncate @min-[28.5em]:hidden">Connect a gamepad and press any button.</span>
      </p>
    )
  }
  return (
    <p className={`text-[14px] text-balance ${centered ? 'text-center' : 'text-left'} ${tone}`} aria-live="polite">
      <Gamepad2 className="mr-2 inline-block size-[18px] -translate-y-px align-middle" aria-hidden />
      PixelCloud plays best with a gamepad. Connect one and press any button.
    </p>
  )
}

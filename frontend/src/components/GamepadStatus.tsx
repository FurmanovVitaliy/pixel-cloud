import { Gamepad2 } from 'lucide-react'
import { useGamepad } from '../play/useGamepad'

// The icon sits inline with the text, so a narrow screen wraps the line under it
// and `centered` keeps both lines centred and balanced.
export function GamepadStatus({ centered = false }: { centered?: boolean }) {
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
  return (
    <p className={`text-[14px] text-balance ${centered ? 'text-center' : 'text-left'} ${tone}`} aria-live="polite">
      <Gamepad2 className="mr-2 inline-block size-[18px] -translate-y-px align-middle" aria-hidden />
      PixelCloud plays best with a gamepad. Connect one and press any button.
    </p>
  )
}

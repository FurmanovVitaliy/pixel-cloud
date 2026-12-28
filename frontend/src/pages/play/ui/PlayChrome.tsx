import { Clock, Maximize, Menu, Minimize } from 'lucide-react'
import { formatCountdown } from '../model/clock'

// The last of a demo is told whether the controls show or not.
const LAST_MS = 60_000

// PlayChrome is the one way into the menu for a hand on the mouse or on the screen. It comes with a move
// of theirs and goes again, so the game has the whole picture.
export function PlayChrome({
  shown,
  onMenu,
  fullscreen,
  realPad,
  demoLeftMs,
}: {
  shown: boolean
  onMenu: () => void
  fullscreen?: { on: boolean; toggle: () => void }
  realPad: boolean
  demoLeftMs: number | null
}) {
  return (
    <>
      <div className="play-chrome" data-shown={shown || undefined} inert={!shown}>
        <button type="button" className="stage-btn" onClick={onMenu}>
          <Menu aria-hidden />
          <span>Menu</span>
        </button>
        {fullscreen && (
          <button
            type="button"
            className="stage-pin"
            aria-label={fullscreen.on ? 'Exit full screen' : 'Full screen'}
            title={fullscreen.on ? 'Exit full screen' : 'Full screen'}
            onClick={fullscreen.toggle}
          >
            {fullscreen.on ? <Minimize aria-hidden /> : <Maximize aria-hidden />}
          </button>
        )}
        {realPad && <p>or hold Start</p>}
      </div>
      {demoLeftMs !== null && (
        <p className="play-demo tabular" data-shown={shown || demoLeftMs < LAST_MS || undefined}>
          <Clock aria-hidden />
          {formatCountdown(demoLeftMs)}
          <span>left of the demo</span>
        </p>
      )}
    </>
  )
}

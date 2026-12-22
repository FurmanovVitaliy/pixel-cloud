import { useEffect, useState } from 'react'
import { TOUCH_PAD_ID } from '@/shared/pad/touchPad'

export type TouchGamepadInput = {
  // The TV app has its own remote and pads.
  tv: boolean
  // The pad the pad loop reads: a real one, the on-screen one, or none.
  pad: Gamepad | null
  streaming: boolean
  // The game runs (its saved games are open): before that the overlay would cover the questions.
  running: boolean
  // A panel over the game takes the touches: the text panel, the controls a held Start opened,
  // the layout editor.
  covered: boolean
}

export type TouchGamepadState = {
  // A real pad is connected: it plays, the overlay steps aside.
  realPad: boolean
  // The bar offers the overlay's button.
  offered: boolean
  // Whether the player left it shown.
  shown: boolean
  // The overlay is drawn over the game.
  on: boolean
  toggle: () => void
}

// How the player plays now, as their last input tells: a finger on the screen, or keys and a mouse.
export type LastInput = 'touch' | 'keys'

// inputOf tells what an event says of how the player plays; null when it says nothing. Keys typed
// into a field (the text panel) are not play, nor is a touch's own mouse emulation.
export function inputOf(e: Event): LastInput | null {
  if (e.type === 'keydown') {
    const t = e.target
    if (t instanceof HTMLInputElement || t instanceof HTMLTextAreaElement) return null
    return 'keys'
  }
  if (e.type === 'pointerdown' || e.type === 'pointermove') {
    const kind = (e as PointerEvent).pointerType
    if (kind === 'touch' || kind === 'pen') return e.type === 'pointerdown' ? 'touch' : null
    if (kind === 'mouse') return 'keys'
  }
  return null
}

// touchCapable: the device has a touch screen, as its main pointer or beside a mouse.
function touchCapable(): boolean {
  if (typeof navigator !== 'undefined' && navigator.maxTouchPoints > 0) return true
  return window.matchMedia?.('(any-pointer: coarse)').matches === true
}

// touchFirst: the main pointer is a finger (a phone, a tablet): it starts with the overlay.
function touchFirst(): boolean {
  return window.matchMedia?.('(hover: none), (pointer: coarse)').matches === true
}

// useTouchGamepad decides when the gamepad drawn over the game shows. On a device with a touch
// screen it shows while the player plays by touch: from the start where touch is the main
// pointer, after the first touch on a laptop with a touch screen. Keys or a mouse put it away
// until the next touch, a real pad while it is connected; the player may put it away for good
// (the bar's gamepad button, kept for the next game).
export function useTouchGamepad({ tv, pad, streaming, running, covered }: TouchGamepadInput): TouchGamepadState {
  const [capable] = useState(() => !tv && touchCapable())
  const [last, setLast] = useState<LastInput>(() => (touchFirst() ? 'touch' : 'keys'))
  const [shown, setShown] = useState(storedShown)
  const realPad = !!pad && pad.id !== TOUCH_PAD_ID

  useEffect(() => {
    if (!capable || !streaming) return
    const seen = (e: Event) => {
      const input = inputOf(e)
      if (input) setLast(input)
    }
    // Captured: the overlay's own touches stop on their way up, and they are touch too.
    window.addEventListener('pointerdown', seen, true)
    window.addEventListener('pointermove', seen, true)
    window.addEventListener('keydown', seen, true)
    return () => {
      window.removeEventListener('pointerdown', seen, true)
      window.removeEventListener('pointermove', seen, true)
      window.removeEventListener('keydown', seen, true)
    }
  }, [capable, streaming])

  const offered = capable && !realPad && streaming
  const on = offered && last === 'touch' && shown && running && !covered
  const toggle = () =>
    setShown((v) => {
      storeShown(!v)
      return !v
    })
  return { realPad, offered, shown, on, toggle }
}

// Whether the touch gamepad shows, as the player last left it; on by default.
const SHOWN_KEY = 'pixelcloud.touch-gamepad'

function storedShown(): boolean {
  try {
    return localStorage.getItem(SHOWN_KEY) !== 'off'
  } catch {
    return true
  }
}

function storeShown(on: boolean) {
  try {
    localStorage.setItem(SHOWN_KEY, on ? 'on' : 'off')
  } catch {
    // Without storage it shows again next time.
  }
}

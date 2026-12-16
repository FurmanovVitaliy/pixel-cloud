import { useState } from 'react'
import { TOUCH_PAD_ID } from './pad'

export type TouchGamepadInput = {
  // The TV app has its own remote and pads.
  tv: boolean
  // The pad the pad loop reads: a real one, the on-screen one, or none.
  pad: Gamepad | null
  streaming: boolean
  // The game runs (its saved games are open): before that the overlay would cover the questions.
  running: boolean
  // A panel over the game takes the touches: the text panel, the controls a held Start opened.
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

// useTouchGamepad decides when the gamepad drawn over the game shows. A touch screen without a real
// gamepad plays with it, unless the player put it away (the bar's gamepad button; kept for the next
// game).
export function useTouchGamepad({ tv, pad, streaming, running, covered }: TouchGamepadInput): TouchGamepadState {
  const [touchScreen] = useState(() => !tv && window.matchMedia?.('(hover: none), (pointer: coarse)').matches === true)
  const [shown, setShown] = useState(storedShown)
  const realPad = !!pad && pad.id !== TOUCH_PAD_ID
  const offered = touchScreen && !realPad && streaming
  const on = offered && shown && running && !covered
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

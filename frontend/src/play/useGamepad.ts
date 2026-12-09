import { useEffect, useState } from 'react'
import { findPlayerPad } from './gamepad'

// useGamepad reports the player's pad. Browsers reveal a pad only after one of its buttons
// is pressed on the page, so null may mean "not pressed yet" as much as "not plugged in".
export function useGamepad(): Gamepad | null {
  const [pad, setPad] = useState<Gamepad | null>(() =>
    typeof navigator !== 'undefined' && navigator.getGamepads ? findPlayerPad(navigator.getGamepads()) : null,
  )
  useEffect(() => {
    const update = () => setPad(findPlayerPad(navigator.getGamepads()))
    window.addEventListener('gamepadconnected', update)
    window.addEventListener('gamepaddisconnected', update)
    return () => {
      window.removeEventListener('gamepadconnected', update)
      window.removeEventListener('gamepaddisconnected', update)
    }
  }, [])
  return pad
}

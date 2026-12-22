// The feel of a press: a short tick under the thumb, which a glass screen otherwise lacks.
// Android's browsers vibrate (the Vibration API). Safari on the iPhone has no Vibration API, but
// from iOS 18 it ticks when a switch (<input type="checkbox" switch>) is flipped through its label,
// which a script may do: the tick then comes from the system, as on the switches of Settings.

// A press: long enough to be felt, short enough not to blur two quick presses.
const TICK_MS = 10

let enabled = true
let label: HTMLLabelElement | null = null

export function setHaptics(on: boolean) {
  enabled = on
}

// iosSwitch is the hidden switch whose label a tick clicks, made on the first tick.
function iosSwitch(): HTMLLabelElement | null {
  if (label?.isConnected) return label
  if (typeof document === 'undefined') return null
  const input = document.createElement('input')
  input.type = 'checkbox'
  input.setAttribute('switch', '')
  input.id = 'touch-gamepad-tick'
  input.tabIndex = -1
  input.setAttribute('aria-hidden', 'true')
  label = document.createElement('label')
  label.htmlFor = input.id
  label.setAttribute('aria-hidden', 'true')
  label.style.cssText = 'position:fixed;width:1px;height:1px;overflow:hidden;opacity:0;pointer-events:none;'
  label.append(input)
  document.body.append(label)
  return label
}

export function tick() {
  if (!enabled) return
  if (typeof navigator !== 'undefined' && typeof navigator.vibrate === 'function') {
    navigator.vibrate(TICK_MS)
    return
  }
  iosSwitch()?.click()
}

// rumble plays the game's rumble as the phone's vibration, where it has one: a touch screen
// has no pad to shake. A weak rumble is not worth the buzz of the whole phone.
export function rumble(strength: number, ms: number) {
  if (!enabled || strength < 0.25 || ms <= 0) return
  if (typeof navigator !== 'undefined' && typeof navigator.vibrate === 'function') navigator.vibrate(Math.round(ms))
}

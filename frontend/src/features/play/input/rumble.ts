// The game's rumble from the station: the station sends it on the pad channel as soon
// as the game asks, before the picture of that moment has been encoded and shown, so it is not
// held back. It is late by the way from the station, about half the round trip: that much is
// cut off its length, and a rumble later than RUMBLE_LATE_MOST_MS is not played at all — it
// would come after what it belongs to.
export const RUMBLE_LATE_MOST_MS = 150
// A rest shorter than this is not felt.
const RUMBLE_LEAST_MS = 20

export interface RumbleMessage {
  type: 'rumble'
  strong: number
  weak: number
  // How long to rumble; 0 stops it.
  ms: number
}

export function parseRumble(data: unknown): RumbleMessage | null {
  if (typeof data !== 'string' || !data.includes('"rumble"')) return null
  try {
    const msg = JSON.parse(data) as Partial<RumbleMessage>
    if (msg.type !== 'rumble' || typeof msg.ms !== 'number') return null
    return { type: 'rumble', strong: clamp(msg.strong), weak: clamp(msg.weak), ms: Math.max(0, msg.ms) }
  } catch {
    return null
  }
}

// rumbleLength is how long to play the rumble that is lateMs late; 0 plays nothing.
export function rumbleLength(ms: number, lateMs: number): number {
  if (lateMs > RUMBLE_LATE_MOST_MS) return 0
  const left = ms - lateMs
  return left < RUMBLE_LEAST_MS ? 0 : Math.round(left)
}

type Actuated = Gamepad & { vibrationActuator?: GamepadHapticActuator | null }

// playRumble plays the station's message on the player's pad; rttMs is the connection's
// round trip, undefined before the first stats.
export function playRumble(msg: RumbleMessage, pad: Gamepad | null, rttMs: number | undefined) {
  const actuator = (pad as Actuated | null)?.vibrationActuator
  if (!actuator?.playEffect) return
  if (msg.ms === 0) {
    actuator.reset?.().catch(() => {})
    return
  }
  const duration = rumbleLength(msg.ms, (rttMs ?? 0) / 2)
  if (!duration) return
  actuator
    .playEffect('dual-rumble', { startDelay: 0, duration, strongMagnitude: msg.strong, weakMagnitude: msg.weak })
    .catch(() => {})
}

function clamp(v: unknown): number {
  return typeof v === 'number' && Number.isFinite(v) ? Math.min(1, Math.max(0, v)) : 0
}

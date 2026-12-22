import { describe, expect, it, vi } from 'vitest'
import { parseRumble, playRumble, RUMBLE_LATE_MOST_MS, rumbleLength } from './rumble'

describe('parseRumble', () => {
  it('reads the station message and bounds the magnitudes', () => {
    expect(parseRumble('{"type":"rumble","strong":2,"weak":0.5,"ms":300}')).toEqual({
      type: 'rumble',
      strong: 1,
      weak: 0.5,
      ms: 300,
    })
  })
  it('leaves other messages', () => {
    expect(parseRumble('{"type":"other"}')).toBeNull()
    expect(parseRumble('not json "rumble"')).toBeNull()
  })
})

describe('rumbleLength', () => {
  it('cuts the lateness off the length', () => {
    expect(rumbleLength(300, 40)).toBe(260)
  })
  it('plays nothing too late or too short', () => {
    expect(rumbleLength(1000, RUMBLE_LATE_MOST_MS + 1)).toBe(0)
    expect(rumbleLength(50, 40)).toBe(0)
  })
})

describe('playRumble', () => {
  const padWith = () => {
    const actuator = {
      playEffect: vi.fn(() => Promise.resolve('complete')),
      reset: vi.fn(() => Promise.resolve('complete')),
    }
    return { pad: { vibrationActuator: actuator } as unknown as Gamepad, actuator }
  }

  it('plays the rest of the rumble at half the round trip late', () => {
    const { pad, actuator } = padWith()
    playRumble({ type: 'rumble', strong: 1, weak: 0.2, ms: 500 }, pad, 100)
    expect(actuator.playEffect).toHaveBeenCalledWith('dual-rumble', {
      startDelay: 0,
      duration: 450,
      strongMagnitude: 1,
      weakMagnitude: 0.2,
    })
  })
  it('stops on ms 0', () => {
    const { pad, actuator } = padWith()
    playRumble({ type: 'rumble', strong: 0, weak: 0, ms: 0 }, pad, 100)
    expect(actuator.reset).toHaveBeenCalled()
  })
  it('skips a rumble over the threshold', () => {
    const { pad, actuator } = padWith()
    playRumble({ type: 'rumble', strong: 1, weak: 1, ms: 1000 }, pad, 2 * RUMBLE_LATE_MOST_MS + 50)
    expect(actuator.playEffect).not.toHaveBeenCalled()
  })
})

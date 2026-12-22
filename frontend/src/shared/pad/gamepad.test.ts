import { afterEach, describe, expect, it, vi } from 'vitest'
import { START_HOLD_MS, findPlayerPad, gamepadIds, gamepadState, handoffFilter, startGamepadLoop } from './gamepad'

const button = (pressed: boolean, value = pressed ? 1 : 0) => ({ pressed, value, touched: pressed })

describe('gamepadState', () => {
  it('sends buttons as 0/1, triggers as values and sticks as axes', () => {
    const buttons = Array.from({ length: 17 }, () => button(false))
    buttons[0] = button(true)
    buttons[7] = button(true, 0.5)
    const state = gamepadState({ buttons, axes: [0.1, -0.2, 0.3, -0.4] })
    expect(state.btn0).toBe(1)
    expect(state.btn1).toBe(0)
    expect(state.btn7).toBe(0.5)
    expect(state.axes0).toEqual({ x: 0.1, y: -0.2 })
    expect(state.axes1).toEqual({ x: 0.3, y: -0.4 })
  })

  it('sends Back and Start pressed together as Home', () => {
    const buttons = Array.from({ length: 17 }, () => button(false))
    buttons[8] = button(true)
    buttons[9] = button(true)
    const state = gamepadState({ buttons, axes: [0, 0, 0, 0] })
    expect(state.btn8).toBe(0)
    expect(state.btn9).toBe(0)
    expect(state.btn16).toBe(1)
  })

  it('sends Start alone as Start', () => {
    const buttons = Array.from({ length: 17 }, () => button(false))
    buttons[9] = button(true)
    const state = gamepadState({ buttons, axes: [0, 0, 0, 0] })
    expect(state.btn9).toBe(1)
    expect(state.btn16).toBe(0)
  })
})

describe('gamepadIds', () => {
  it('reads Chrome ids', () => {
    expect(gamepadIds('Xbox 360 Controller (XInput STANDARD GAMEPAD Vendor: 045e Product: 028e)')).toEqual({
      vendor: '045e',
      product: '028e',
    })
  })
  it('reads Firefox ids', () => {
    expect(gamepadIds('45e-28e-Microsoft X-Box 360 pad')).toEqual({ vendor: '045e', product: '028e' })
  })
  it('leaves unknown ids empty', () => {
    expect(gamepadIds('Some pad')).toEqual({ vendor: '', product: '' })
  })
})

describe('findPlayerPad', () => {
  const pad = (id: string) => ({ id, connected: true }) as Gamepad

  it('skips the station virtual pad by name', () => {
    expect(findPlayerPad([pad('virtual-gamepad-user_4'), null, pad('Real pad')])?.id).toBe('Real pad')
  })

  it('skips the station virtual pad by its USB id', () => {
    const virtual = pad('Some name (STANDARD GAMEPAD Vendor: 0045 Product: 03bb)')
    const real = pad('8BitDo Ultimate C 2.4G Wireless Controller (STANDARD GAMEPAD Vendor: 2dc8 Product: 3106)')
    expect(findPlayerPad([virtual, real])?.id).toBe(real.id)
  })

  it('prefers a standard-mapped pad over a TV remote that comes first', () => {
    const remote = {
      id: 'XING WEI 2.4G USB USB Composite Device Consumer Control (Vendor: 1915 Product: 1025)',
      connected: true,
      mapping: '',
    } as Gamepad
    const xbox = {
      id: 'Xbox Wireless Controller (STANDARD GAMEPAD Vendor: 045e Product: 02fd)',
      connected: true,
      mapping: 'standard',
    } as Gamepad
    expect(findPlayerPad([remote, xbox])?.id).toBe(xbox.id)
  })

  it('falls back to the first pad when none is standard-mapped', () => {
    expect(findPlayerPad([null, pad('Odd pad'), pad('Other pad')])?.id).toBe('Odd pad')
  })
})

describe('startGamepadLoop', () => {
  afterEach(() => {
    vi.useRealTimers()
    vi.unstubAllGlobals()
  })

  it('reads the pad every 4 ms, not once a screen frame: a frame of 60 Hz is up to 16 ms of input lag', () => {
    vi.useFakeTimers()
    let x = 0
    const pad = () => ({ id: 'pad', connected: true, buttons: [], axes: [x, 0, 0, 0] }) as unknown as Gamepad
    vi.stubGlobal('navigator', { getGamepads: () => [pad()] })
    const sent: string[] = []
    const loop = startGamepadLoop((data) => {
      sent.push(data)
      return true
    })
    for (let i = 0; i < 4; i++) {
      x += 0.1
      vi.advanceTimersByTime(4)
    }
    loop.stop()
    expect(sent.length).toBeGreaterThanOrEqual(4)
  })
})

describe('handoffFilter', () => {
  it('sends the game every button let go while the page has the pad', () => {
    const filter = handoffFilter()
    const out = filter({ btn0: 1, btn7: 0.6, axes0: { x: 1, y: 0 } }, true)
    expect(out).toEqual({ btn0: 0, btn7: 0, axes0: { x: 0, y: 0 } })
  })

  it('keeps a button held from the page let go for the game until it is released', () => {
    const filter = handoffFilter()
    filter({ btn1: 1, btn0: 0 }, true)
    expect(filter({ btn1: 1, btn0: 0 }, false).btn1).toBe(0)
    expect(filter({ btn1: 0, btn0: 1 }, false)).toEqual({ btn1: 0, btn0: 1 })
    expect(filter({ btn1: 1, btn0: 1 }, false).btn1).toBe(1)
  })
})

describe('startGamepadLoop handoff', () => {
  afterEach(() => {
    vi.useRealTimers()
    vi.unstubAllGlobals()
  })

  const padWith = (pressed: number[]) =>
    ({
      id: 'pad',
      connected: true,
      mapping: 'standard',
      buttons: Array.from({ length: 17 }, (_, i) => button(pressed.includes(i))),
      axes: [0, 0, 0, 0],
    }) as unknown as Gamepad

  it('calls onHold once per hold of Start alone, not for Start with Back', () => {
    vi.useFakeTimers()
    let pressed = [9]
    vi.stubGlobal('navigator', { getGamepads: () => [padWith(pressed)] })
    vi.stubGlobal('performance', { now: () => Date.now() })
    let holds = 0
    const loop = startGamepadLoop(() => true, undefined, { toPage: () => false, onHold: () => holds++ })
    vi.advanceTimersByTime(START_HOLD_MS + 100)
    expect(holds).toBe(1)
    vi.advanceTimersByTime(START_HOLD_MS * 2)
    expect(holds).toBe(1)
    pressed = []
    vi.advanceTimersByTime(20)
    pressed = [8, 9]
    vi.advanceTimersByTime(START_HOLD_MS * 2)
    loop.stop()
    expect(holds).toBe(1)
  })

  it('keeps a held Start from the game and sends a short one when it is let go', () => {
    vi.useFakeTimers()
    let pressed = [9]
    vi.stubGlobal('navigator', { getGamepads: () => [padWith(pressed)] })
    vi.stubGlobal('performance', { now: () => Date.now() })
    const starts: number[] = []
    const loop = startGamepadLoop(
      (data) => {
        starts.push(JSON.parse(data).btn9)
        return true
      },
      undefined,
      { toPage: () => false, onHold: () => {} },
    )
    vi.advanceTimersByTime(200)
    expect(starts.every((b) => b === 0)).toBe(true)
    pressed = []
    vi.advanceTimersByTime(20)
    expect(starts.at(-1)).toBe(1)
    vi.advanceTimersByTime(200)
    loop.stop()
    expect(starts.at(-1)).toBe(0)
  })

  it('sends Start with Back as Home at once', () => {
    vi.useFakeTimers()
    vi.stubGlobal('navigator', { getGamepads: () => [padWith([8, 9])] })
    vi.stubGlobal('performance', { now: () => Date.now() })
    const homes: number[] = []
    const loop = startGamepadLoop(
      (data) => {
        homes.push(JSON.parse(data).btn16)
        return true
      },
      undefined,
      { toPage: () => false, onHold: () => {} },
    )
    vi.advanceTimersByTime(20)
    loop.stop()
    expect(homes.at(-1)).toBe(1)
  })
})

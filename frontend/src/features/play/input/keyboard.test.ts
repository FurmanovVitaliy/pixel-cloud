import { afterEach, describe, expect, it, vi } from 'vitest'
import { EVDEV, Moves, Wheel, startKeyboardMouse } from './keyboard'

describe('keyboard and mouse', () => {
  let stop: (() => void) | undefined
  afterEach(() => stop?.())

  function start(active = true) {
    const sent: unknown[] = []
    const target = document.createElement('video')
    document.body.append(target)
    const km = startKeyboardMouse({ send: (d) => (sent.push(JSON.parse(d)), true), target, active: () => active })
    stop = km.stop
    return { sent, km }
  }

  const key = (type: 'keydown' | 'keyup', code: string, repeat = false) =>
    window.dispatchEvent(new KeyboardEvent(type, { code, repeat, cancelable: true }))

  it('sends a key by its evdev code, once while held', () => {
    const { sent } = start()
    key('keydown', 'KeyW')
    key('keydown', 'KeyW', true)
    key('keyup', 'KeyW')
    expect(sent).toEqual([
      { type: 'key', code: 17, down: true },
      { type: 'key', code: 17, down: false },
    ])
  })

  it('leaves the keys alone while a panel is open, and keys it does not know', () => {
    const { sent } = start(false)
    key('keydown', 'KeyW')
    stop?.()
    const second = start()
    key('keydown', 'LaunchApp2')
    expect(sent).toEqual([])
    expect(second.sent).toEqual([])
  })

  it('lets go of what is held when the window loses focus', () => {
    const { sent } = start()
    key('keydown', 'ShiftLeft')
    window.dispatchEvent(new Event('blur'))
    expect(sent).toEqual([
      { type: 'key', code: EVDEV.ShiftLeft, down: true },
      { type: 'key', code: EVDEV.ShiftLeft, down: false },
    ])
  })

  it('adds moves up between frames and bounds them', () => {
    const m = new Moves()
    expect(m.take()).toBeNull()
    m.add(3, -2)
    m.add(4, 1)
    expect(JSON.parse(m.take()!)).toEqual({ type: 'mouse', dx: 7, dy: -1 })
    m.add(10_000, 0)
    expect(JSON.parse(m.take()!)).toEqual({ type: 'mouse', dx: 4000, dy: 0 })
  })

  it('turns the wheel into steps, up positive', () => {
    const w = new Wheel()
    expect(w.add(50, 0)).toBeNull()
    expect(JSON.parse(w.add(60, 0)!)).toEqual({ type: 'wheel', dy: -1 })
    expect(JSON.parse(w.add(-3, 1)!)).toEqual({ type: 'wheel', dy: 1 })
  })

  it('takes the keys typed into its own unseen field, which keeps extensions out', () => {
    const { sent } = start()
    const sink = document.querySelector<HTMLInputElement>('input[data-game-keys]')
    expect(sink).not.toBeNull()
    sink!.dispatchEvent(new KeyboardEvent('keydown', { code: 'KeyD', bubbles: true, cancelable: true }))
    expect(sent).toEqual([{ type: 'key', code: 32, down: true }])
  })

  describe('and the pointer lock', () => {
    let held: Element | null
    const ask = vi.fn(() => Promise.resolve())
    const lock = (el: Element | null) => {
      held = el
      document.dispatchEvent(new Event('pointerlockchange'))
    }
    function play() {
      held = null
      ask.mockClear()
      Object.defineProperty(document, 'pointerLockElement', { configurable: true, get: () => held })
      document.exitPointerLock = () => lock(null)
      const target = document.createElement('video')
      target.requestPointerLock = ask
      document.body.append(target)
      const game = { active: true }
      const km = startKeyboardMouse({ send: () => true, target, active: () => game.active })
      stop = km.stop
      return { km, target, game }
    }
    afterEach(() => {
      stop?.()
      stop = undefined
      Reflect.deleteProperty(document, 'pointerLockElement')
    })

    // the menu took the mouse and did not give it back, while the keys went to the game again.
    it('gives the mouse back to the game that had it', () => {
      const { km, target, game } = play()
      target.click()
      lock(target)
      lock(null)
      game.active = false
      km.resume()
      expect(ask).toHaveBeenCalledTimes(1)
      game.active = true
      km.resume()
      expect(ask).toHaveBeenCalledTimes(2)
    })

    it('takes no mouse the player never gave', () => {
      play().km.resume()
      expect(ask).not.toHaveBeenCalled()
    })

    it('asks again on the next click after the browser refused', async () => {
      const { target } = play()
      ask.mockImplementationOnce(() => Promise.reject(new DOMException('', 'NotAllowedError')))
      target.click()
      await Promise.resolve()
      target.click()
      expect(ask).toHaveBeenCalledTimes(2)
    })
  })

  // the end of the session lets the pointer go, without waiting for the page to unmount.
  it('releases the pointer lock when the session ends', () => {
    let active = true
    let frame: FrameRequestCallback | undefined
    vi.spyOn(window, 'requestAnimationFrame').mockImplementation((cb) => {
      frame = cb
      return 1
    })
    vi.spyOn(window, 'cancelAnimationFrame').mockImplementation(() => {})
    document.exitPointerLock = () => {}
    const exit = vi.spyOn(document, 'exitPointerLock')
    const target = document.createElement('video')
    document.body.append(target)
    Object.defineProperty(document, 'pointerLockElement', { configurable: true, get: () => target })
    try {
      const km = startKeyboardMouse({ send: () => true, target, active: () => active })
      stop = km.stop
      active = false
      frame?.(0)
      expect(exit).toHaveBeenCalled()
    } finally {
      stop?.()
      stop = undefined
      Reflect.deleteProperty(document, 'pointerLockElement')
      vi.restoreAllMocks()
    }
  })
})

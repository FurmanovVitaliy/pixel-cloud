import { afterEach, expect, it, vi } from 'vitest'
import { cue } from './feedback'
afterEach(() => {
  localStorage.clear()
  vi.unstubAllGlobals()
})

it('can mute navigation without opening an audio device or disabling rumble', () => {
  const context = vi.fn()
  vi.stubGlobal('AudioContext', context)
  const playEffect = vi.fn().mockResolvedValue('complete')
  localStorage.setItem('pixelcloud.ui.sounds', 'Off')
  cue('press', { vibrationActuator: { playEffect } } as unknown as Gamepad)
  expect(playEffect).toHaveBeenCalledOnce()
  expect(context).not.toHaveBeenCalled()
})

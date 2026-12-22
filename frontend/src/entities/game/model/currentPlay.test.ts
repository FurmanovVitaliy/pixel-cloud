import { expect, it } from 'vitest'
import type { AuthSession } from '@/shared/api/types'
import { playLabel } from './currentPlay'

const ipad = { sessionId: 'ipad', device: 'Safari on iPad' } as AuthSession

it('names the state and the device the session was opened from', () => {
  const paused = { gameId: 'g', connected: false, loginSessionId: 'ipad' }
  expect(playLabel(paused, [ipad], 'pc')).toBe('Paused · Safari on iPad')
  expect(playLabel({ ...paused, connected: true }, [ipad], 'pc')).toBe('Playing · Safari on iPad')
  expect(playLabel(paused, [ipad], 'ipad')).toBe('Paused here')
  expect(playLabel(paused, undefined, 'pc')).toBe('Paused')
})

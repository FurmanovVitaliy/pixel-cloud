import { describe, expect, it } from 'vitest'
import type { Game, SteamLibrary } from '@/shared/api/types'
import { ago, canPlay, playState, refreshedAt } from './steam'

const game = { id: 'g1' } as Game
const lib = (s: Partial<SteamLibrary>): SteamLibrary => ({ linked: true, visible: true, unavailable: false, ...s })

describe('playState', () => {
  it('opens every game in the circle mode', () => {
    expect(playState(game, 'MODE_CIRCLE')).toBe('open')
  })

  it('tells why a Steam game is not the player’s', () => {
    expect(playState(game, 'MODE_STEAM')).toBe('unlinked')
    expect(playState(game, 'MODE_STEAM', lib({ linked: false }))).toBe('unlinked')
    expect(playState(game, 'MODE_STEAM', lib({ visible: false }))).toBe('hidden')
    expect(playState(game, 'MODE_STEAM', lib({ ownedGameIds: ['other'] }))).toBe('not-owned')
    expect(playState(game, 'MODE_STEAM', lib({ ownedGameIds: ['g1'] }))).toBe('owned')
  })

  it('leaves the game to Steam when Steam did not answer', () => {
    const state = playState(game, 'MODE_STEAM', lib({ unavailable: true, visible: false }))
    expect(state).toBe('unknown')
    expect(canPlay(state)).toBe(true)
  })

  it('lets the player press Play only on their games', () => {
    expect(canPlay('owned')).toBe(true)
    expect(canPlay('open')).toBe(true)
    expect(canPlay('not-owned')).toBe(false)
    expect(canPlay('unlinked')).toBe(false)
    expect(canPlay('hidden')).toBe(false)
  })
})

describe('refreshedAt', () => {
  it('reads the hub’s Unix seconds', () => {
    expect(refreshedAt(lib({ refreshedAt: '1800000000' }))?.getTime()).toBe(1800000000000)
    expect(refreshedAt(lib({ refreshedAt: '0' }))).toBeNull()
    expect(refreshedAt(undefined)).toBeNull()
  })
})

describe('ago', () => {
  const now = new Date('2026-11-17T12:00:00Z')
  it('says how long ago', () => {
    expect(ago(new Date('2026-11-17T11:59:40Z'), now)).toBe('just now')
    expect(ago(new Date('2026-11-17T11:48:00Z'), now)).toBe('12 min ago')
    expect(ago(new Date('2026-11-17T09:00:00Z'), now)).toBe('3 h ago')
  })
})

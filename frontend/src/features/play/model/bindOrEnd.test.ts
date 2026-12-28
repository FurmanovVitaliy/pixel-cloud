import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ApiError } from '@/shared/api/client'
import { gamesApi } from '@/shared/api/games'
import { bindOrEnd, endGame } from './bind'
import { BusyKept, type BusyQuestion } from './questions'

vi.mock('@/shared/api/games', () => ({
  gamesApi: { current: vi.fn(), get: vi.fn(), endPlay: vi.fn() },
}))

const api = vi.mocked(gamesApi)
const busy = () =>
  new ApiError(400, { message: 'you are already playing another game', service_code: 'API-018' } as never)

// The answer the player gives once the question shows.
function answering(end: boolean) {
  const asked: BusyQuestion[] = []
  const show = (q: BusyQuestion | null) => {
    if (!q) return
    asked.push(q)
    q.answer(end)
  }
  return { show, asked }
}

describe('bindOrEnd', () => {
  beforeEach(() => {
    vi.resetAllMocks()
    api.current.mockResolvedValue({ gameId: 'zomboid', connected: false, loginSessionId: '' })
    api.get.mockResolvedValue({ game: { name: 'Project Zomboid' } } as never)
    api.endPlay.mockResolvedValue({})
  })

  it('binds at once when the player has no other game', async () => {
    const { show, asked } = answering(true)
    await expect(bindOrEnd(async () => 'session-1', show)).resolves.toBe('session-1')
    expect(asked).toHaveLength(0)
  })

  it('ends the other game on yes and binds again', async () => {
    const bind = vi.fn().mockRejectedValueOnce(busy()).mockResolvedValueOnce('session-2')
    const { show, asked } = answering(true)
    await expect(bindOrEnd(bind, show)).resolves.toBe('session-2')
    expect(asked[0]?.current).toEqual({ gameId: 'zomboid', name: 'Project Zomboid' })
    expect(api.endPlay).toHaveBeenCalledWith('zomboid')
    expect(bind).toHaveBeenCalledTimes(2)
  })

  // The end's answer is lost (the connection dropped): the game is bound once the other is gone.
  it('binds once the other game is gone when the end has no answer', async () => {
    vi.useFakeTimers()
    try {
      api.endPlay.mockRejectedValue(new TypeError('Failed to fetch'))
      api.current
        .mockResolvedValueOnce({ gameId: 'zomboid', connected: false, loginSessionId: '' })
        .mockResolvedValueOnce({ gameId: 'zomboid', connected: false, loginSessionId: '' })
        .mockResolvedValue(null)
      const bind = vi.fn().mockRejectedValueOnce(busy()).mockResolvedValueOnce('session-4')
      const { show } = answering(true)
      const bound = bindOrEnd(bind, show)
      await vi.runAllTimersAsync()
      await expect(bound).resolves.toBe('session-4')
      expect(bind).toHaveBeenCalledTimes(2)
    } finally {
      vi.useRealTimers()
    }
  })

  it("gives the end's error when the other game stays", async () => {
    vi.useFakeTimers()
    try {
      const lost = new TypeError('Failed to fetch')
      api.endPlay.mockRejectedValue(lost)
      const bind = vi.fn().mockRejectedValue(busy())
      const { show } = answering(true)
      const bound = bindOrEnd(bind, show).catch((e: unknown) => e)
      await vi.runAllTimersAsync()
      await expect(bound).resolves.toBe(lost)
      expect(bind).toHaveBeenCalledTimes(1)
    } finally {
      vi.useRealTimers()
    }
  })

  it('keeps the other game on no', async () => {
    const bind = vi.fn().mockRejectedValue(busy())
    const { show } = answering(false)
    await expect(bindOrEnd(bind, show)).rejects.toBeInstanceOf(BusyKept)
    expect(api.endPlay).not.toHaveBeenCalled()
  })

  it('binds again without asking when the other game ended meanwhile', async () => {
    api.current.mockResolvedValue(null)
    const bind = vi.fn().mockRejectedValueOnce(busy()).mockResolvedValueOnce('session-3')
    const { show, asked } = answering(true)
    await expect(bindOrEnd(bind, show)).resolves.toBe('session-3')
    expect(asked).toHaveLength(0)
  })

  it('passes any other refusal on', async () => {
    const refusal = new ApiError(503, { message: 'no station', service_code: 'API-017' } as never)
    const { show } = answering(true)
    await expect(bindOrEnd(() => Promise.reject(refusal), show)).rejects.toBe(refusal)
  })

  // API-018 is the other game, not the generic "could not be started".
  it('says the player is still in the other game', async () => {
    const bind = vi.fn().mockRejectedValue(busy())
    const { show, asked } = answering(false)
    const err = await bindOrEnd(bind, show).then(
      () => {
        throw new Error('expected the other game to be kept')
      },
      (e: unknown) => e,
    )
    expect(err).toBeInstanceOf(BusyKept)
    expect(err).toBeInstanceOf(Error)
    expect((err as Error).message).toBe('You are still playing Project Zomboid.')
    expect((err as Error).message).not.toContain('could not be started')
    expect(asked[0]?.current).toEqual({ gameId: 'zomboid', name: 'Project Zomboid' })
  })
})

// The menu ends the player's own game the same way.
describe('endGame', () => {
  beforeEach(() => {
    vi.resetAllMocks()
  })

  it('does not look again when the server answered', async () => {
    api.endPlay.mockResolvedValue({})
    await endGame('g1')
    expect(api.endPlay).toHaveBeenCalledWith('g1')
    expect(api.current).not.toHaveBeenCalled()
  })

  it('takes a game the server no longer has as ended when the answer is lost', async () => {
    api.endPlay.mockRejectedValue(new TypeError('Failed to fetch'))
    api.current.mockResolvedValue(null)
    await expect(endGame('g1')).resolves.toBeUndefined()
  })
})

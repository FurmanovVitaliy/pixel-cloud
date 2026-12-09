import { beforeEach, describe, expect, it, vi } from 'vitest'
import { ApiError } from '../api/client'
import { gamesApi } from '../api/games'
import { BusyKept, bindOrEnd, type BusyQuestion } from './usePlaySession'

vi.mock('../api/games', () => ({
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
})

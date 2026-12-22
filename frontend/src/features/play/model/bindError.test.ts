import { expect, it } from 'vitest'
import { ApiError } from '@/shared/api/client'
import { StartError } from '../session/session'
import { bindError } from './bind'

const refused = (status: number, code = '') => bindError(new ApiError(status, { service_code: code }))

// The demo's refusals are not "something went wrong": each has a heading of its own.
it('heads the demo refusals with what happened', () => {
  for (const [status, code, title] of [
    [409, 'DEMO-002', 'The demo is busy'],
    [429, 'DEMO-004', 'Too many demo sessions'],
    [503, 'DEMO-005', 'Demo unavailable'],
  ] as const) {
    const err = refused(status, code)
    expect(err).toBeInstanceOf(StartError)
    expect((err as StartError).title).toBe(title)
  }
})

it('heads a refusal of the hub with what happened', () => {
  expect((refused(503) as StartError).title).toBe('Every server is busy')
  expect((refused(400, 'API-022') as StartError).title).toBe('Your Steam games are hidden')
})

it('leaves an unknown failure to the general heading', () => {
  expect(refused(500)).not.toBeInstanceOf(StartError)
  expect(bindError(new Error('offline'))).not.toBeInstanceOf(StartError)
})

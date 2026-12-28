import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import { defaultProfile } from '../lib/layout'
import { keepProfile, syncProfile } from './profile'

type Call = { method: string; body?: string }

// A server that keeps one copy; fail makes every call fail as when it is away.
function server(kept: string, fail = false) {
  const calls: Call[] = []
  vi.stubGlobal(
    'fetch',
    vi.fn(async (_path: string, init: RequestInit = {}) => {
      calls.push({ method: init.method ?? 'GET', body: init.body as string | undefined })
      if (fail) return new Response('{}', { status: 503 })
      if (init.method === 'POST') {
        kept = (JSON.parse(init.body as string) as { layouts: string }).layouts
        return new Response('{}')
      }
      return new Response(JSON.stringify(kept ? { layouts: kept } : {}))
    }),
  )
  return { calls, kept: () => kept }
}

beforeEach(() => localStorage.clear())
afterEach(() => vi.unstubAllGlobals())

const mine = () => {
  const p = defaultProfile()
  p.layouts[0]!.name = 'Mine'
  return p
}

it('takes the server copy from another device', async () => {
  const theirs = mine()
  server(JSON.stringify(theirs))
  expect((await syncProfile())?.layouts[0]!.name).toBe('Mine')
  expect(JSON.parse(localStorage.getItem('pixelcloud.touch-layouts')!).layouts[0].name).toBe('Mine')
})

it('sends up what the browser kept before the first login', async () => {
  localStorage.setItem('pixelcloud.touch-layouts', JSON.stringify(mine()))
  const s = server('')
  expect(await syncProfile()).toBeNull()
  expect(JSON.parse(s.kept()).layouts[0].name).toBe('Mine')
})

it('keeps a change the server missed and sends it next time, over the older server copy', async () => {
  server('', true)
  await keepProfile(mine(), true)
  expect(localStorage.getItem('pixelcloud.touch-layouts.pending')).toBe('1')

  const s = server(JSON.stringify(defaultProfile()))
  expect(await syncProfile()).toBeNull()
  expect(s.calls.map((c) => c.method)).toEqual(['POST'])
  expect(JSON.parse(s.kept()).layouts[0].name).toBe('Mine')
  expect(localStorage.getItem('pixelcloud.touch-layouts.pending')).toBeNull()
})

it("keeps a guest's layouts in the browser only", async () => {
  const s = server('')
  await keepProfile(mine(), false)
  expect(s.calls).toEqual([])
  expect(JSON.parse(localStorage.getItem('pixelcloud.touch-layouts')!).layouts[0].name).toBe('Mine')
})

it('changes nothing when neither has layouts', async () => {
  const s = server('')
  expect(await syncProfile()).toBeNull()
  expect(s.calls.map((c) => c.method)).toEqual(['GET'])
})

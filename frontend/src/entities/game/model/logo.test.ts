import { beforeEach, expect, it, vi } from 'vitest'
import type { LogoJob } from './logoWorker'

// The worker is played by a list of what it was asked for; each answer is as wide as the address says.
const jobs: string[] = []
const answers = new Map<string, number | null>()
class FakeWorker extends EventTarget {
  postMessage({ id, url = '' }: LogoJob) {
    jobs.push(url)
    const width = answers.get(url) ?? null
    const logo = width === null ? null : { src: `data:${url}`, width, height: 100 }
    queueMicrotask(() => this.dispatchEvent(new MessageEvent('message', { data: { id, logo } })))
  }
}

const stored = new Map<string, Response>()
const LOGO = { logoUrl: 'https://cdn2.steamgriddb.com/logo/ab12.png', steamAppId: 7 }

beforeEach(() => {
  vi.resetModules()
  jobs.length = 0
  answers.clear()
  stored.clear()
  vi.stubGlobal('Worker', FakeWorker)
  vi.stubGlobal('OffscreenCanvas', class {})
  vi.stubGlobal('caches', {
    open: async () => ({
      match: async (key: string) => stored.get(key)?.clone(),
      put: async (key: string, answer: Response) => void stored.set(key, answer),
    }),
  })
  vi.stubGlobal('requestIdleCallback', (done: () => void) => done())
  vi.stubGlobal('devicePixelRatio', 2)
})

it('shows the small copy at once and takes the original for a place it is too small for', async () => {
  answers.set('/game-logo_thumb/ab12.png', 512).set('/game-logo/ab12.png', 1200)
  const { loadLogo } = await import('./logo')
  await loadLogo(LOGO, () => 420)
  expect(jobs).toEqual(['/game-logo_thumb/ab12.png', '/game-logo/ab12.png'])

  // The next visit takes the finished logo from the store and asks for nothing.
  vi.resetModules()
  jobs.length = 0
  await (await import('./logo')).loadLogo(LOGO, () => 420)
  expect(jobs).toEqual([])
})

it('takes only the small copy of a logo that may be needed next', async () => {
  answers.set('/game-logo_thumb/ab12.png', 512).set('/game-logo/ab12.png', 1200)
  const { loadLogo, loadLogoAhead } = await import('./logo')
  await loadLogoAhead(LOGO)
  expect(jobs).toEqual(['/game-logo_thumb/ab12.png'])
  // The game is chosen: the sharp one follows, and the small one is not asked for again.
  await loadLogo(LOGO, () => 420)
  expect(jobs).toEqual(['/game-logo_thumb/ab12.png', '/game-logo/ab12.png'])
})

it('leaves the heavy original alone where the small copy is large enough', async () => {
  answers.set('/game-logo_thumb/ab12.png', 512).set('/game-logo/ab12.png', 1200)
  const { loadLogo } = await import('./logo')
  // As on an iPad's home page: 302 of its points are 604 pixels.
  await loadLogo(LOGO, () => 302)
  // The game was left before its logo was needed sharper.
  await loadLogo(LOGO, () => 0)
  expect(jobs).toEqual(['/game-logo_thumb/ab12.png'])
  // Another page draws it larger.
  await loadLogo(LOGO, () => 420)
  expect(jobs).toEqual(['/game-logo_thumb/ab12.png', '/game-logo/ab12.png'])
})

it('says there is no logo when the game has none', async () => {
  const { loadLogo } = await import('./logo')
  await loadLogo({}, () => 420)
  expect(jobs).toEqual([])
})

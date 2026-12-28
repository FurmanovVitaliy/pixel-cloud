import { describe, expect, it } from 'vitest'
import { entryOf, siteIsStale } from './siteVersion'

const built = (src: string) =>
  `<!doctype html><html><head><script type="module" crossorigin src="${src}"></script></head></html>`

describe('entryOf', () => {
  it('finds the module script of a built index.html', () => {
    expect(entryOf(built('/assets/index-abc.js'))).toBe('/assets/index-abc.js')
  })

  it('has none in a page without one', () => {
    expect(entryOf('<html><script src="/x.js"></script></html>')).toBeNull()
  })
})

describe('siteIsStale', () => {
  it('is stale when the server names another build', async () => {
    expect(await siteIsStale(async () => built('/assets/index-new.js'), '/assets/index-old.js')).toBe(true)
  })

  it('is current on the same build', async () => {
    expect(await siteIsStale(async () => built('/assets/index-old.js'), '/assets/index-old.js')).toBe(false)
  })

  it('lets the game start when it cannot tell', async () => {
    expect(await siteIsStale(() => Promise.reject(new Error('offline')), '/assets/index-old.js')).toBe(false)
    expect(await siteIsStale(async () => '', '/assets/index-old.js')).toBe(false)
    expect(await siteIsStale(async () => built('/assets/index-new.js'), null)).toBe(false)
  })
})

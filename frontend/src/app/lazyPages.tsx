import { use, type ComponentType } from 'react'
import { wasSignedIn } from '@/entities/viewer'
import { setPagePreloader } from '@/shared/lib/preload'

// The code of each page is its own file, fetched when the page is first needed — or earlier,
// when the player shows the intent to open it (a focus, a hover, a press) or the browser has
// nothing else to do. Each file is asked for once; the promise remembers how it went, so a page
// fetched ahead renders at once, inside the same transition as the move, and the router never
// waits on a loading step of its own.

type Tracked<T> = Promise<T> & { status?: 'pending' | 'fulfilled' | 'rejected'; value?: T }

function once<T>(get: () => Promise<T>): () => Tracked<T> {
  let p: Tracked<T> | null = null
  return () => {
    if (p) return p
    const q: Tracked<T> = get()
    q.status = 'pending'
    q.then(
      (v) => {
        q.status = 'fulfilled'
        q.value = v
      },
      () => {
        q.status = 'rejected'
      },
    )
    p = q
    return q
  }
}

export const pages = {
  library: once(() => import('@/pages/library')),
  game: once(() => import('@/pages/game')),
  play: once(() => import('@/pages/play')),
  account: once(() => import('@/pages/account')),
  info: once(() => import('@/pages/info')),
  demo: once(() => import('@/pages/demo')),
  register: once(() => import('@/pages/register')),
  forgot: once(() => import('@/pages/forgot-password')),
  verify: once(() => import('@/pages/verify-email')),
  tv: once(() => import('@/pages/tv-login')),
}

// A new release replaces the files: a tab opened before it asks for one that is gone. Opening a
// page then reloads once onto the new release instead of showing an error. Fetching ahead never
// reloads: it only fails quietly.
const RELOADED = 'pixelcloud.reloaded-for-code'

function reloadOnce() {
  try {
    if (sessionStorage.getItem(RELOADED) !== null) return
    sessionStorage.setItem(RELOADED, '1')
  } catch {
    return
  }
  window.location.reload()
}

// lazyPage is a page drawn from its own file. Until the file is here the page suspends: on a
// move React keeps the old page in place, on the first load the shell shows the ground.
export function lazyPage<M>(load: () => Tracked<M>, pick: (m: M) => ComponentType) {
  return function LazyPage() {
    const p = load()
    if (p.status === 'rejected') reloadOnce()
    const Page = pick(use(p as Promise<M>))
    try {
      sessionStorage.removeItem(RELOADED)
    } catch {
      // Without storage the next failure reloads again, which is still right.
    }
    return <Page />
  }
}

// The page behind a path of the bar or of a card, to fetch ahead.
function pageOf(path: string): (() => Promise<unknown>) | null {
  if (path.startsWith('/library')) return pages.library
  if (path.startsWith('/game/')) return pages.game
  if (path.startsWith('/session/') || path.startsWith('/demo/session/')) return pages.play
  if (path.startsWith('/account')) return pages.account
  if (path.startsWith('/details')) return pages.info
  if (path.startsWith('/demo')) return pages.demo
  if (path.startsWith('/register')) return pages.register
  if (path.startsWith('/forgot-password')) return pages.forgot
  if (path.startsWith('/verify-email')) return pages.verify
  if (path === '/tv') return pages.tv
  return null
}

// The file of the page the site opens on, before the first render: drawn from a file that is
// already here, the page does not suspend, and React does not hold it back to reveal it later.
export function firstPage(): Promise<unknown> {
  return pageOf(firstPath(window.location.pathname))?.().catch(() => {}) ?? Promise.resolve()
}

// The address the site opens on: the guests' first page sends a player on to the library, so what the
// library needs is asked for at once when the last visit was logged in.
export const firstPath = (path: string) => (path === '/' && wasSignedIn() ? '/library' : path)

// The parts of the site that fetch a page ahead (a card, a link of the bar) name its path; this is
// where the path finds its file.
setPagePreloader((path) => void pageOf(path)?.().catch(() => {}))

// Once the first page is up and the browser is idle, the pages a player goes to next.
export function preloadLikelyPages() {
  const idle = (fn: () => void) =>
    typeof window.requestIdleCallback === 'function'
      ? window.requestIdleCallback(fn, { timeout: 4000 })
      : window.setTimeout(fn, 2000)
  idle(() => {
    for (const page of [pages.library, pages.game, pages.info, pages.account]) void page().catch(() => {})
  })
}

// Page motion is spatial, like a phone app: a pushed screen slides in from the right and the
// one under it steps back, sections of the bar slide as a pager, and play rises as a sheet. The
// guests' first page is a threshold: the demo is reached by falling through its frame (dive) and left
// by rising back out of it (surface). The sign-in screens do not slide: one form gives way to the
// next in place, the mark standing still over them (swap).
// The kind is decided from the two paths before React paints, so the view-transition
// keyframes can read it from the document element.

import { useEffect, useState } from 'react'

export type NavKind =
  'none' | 'push' | 'pop' | 'tab-forward' | 'tab-back' | 'present' | 'dismiss' | 'swap' | 'morph' | 'dive' | 'surface'

// What the document element carries: a kind, or `cut` for a move that does not animate.
export type NavMotion = NavKind | 'cut'

// Moves closer together than this are a player paging through: the input never waits for an
// animation, so the next ones cut, until the pad is quiet again. A cut also ends the transition
// under way: its keyframes are chosen by data-nav, and under `cut` they last no time, so it
// finishes at once and React starts the next one instead of queuing it.
export const RAPID_MS = 400

// A move that comes while the last one is still drawing cuts too, however long ago that one
// started: a slow screen stretches a move past RAPID_MS, and React would hold the next one
// until it ends.
export function motionFor(kind: NavKind, sinceLast: number, drawing = false): NavMotion {
  if (kind === 'none') return 'none'
  return drawing || sinceLast < RAPID_MS ? 'cut' : kind
}

export type NavPath = { pathname: string; search: string; hash: string }

// The screens of one stage (widgets/auth-scene): between them the stage stays and only what differs
// changes, in place (morph).
const AUTH = new Set(['/login', '/tv', '/register', '/forgot-password', '/verify-email'])

// The bar, left to right. The first page is the mark at the leading edge; the account sits at the end.
function sectionIndex(path: string): number | null {
  if (path === '/') return 0
  if (path === '/library' || path === '/demo') return 1
  if (path === '/details' || path === '/info' || path === '/faq' || path === '/about' || path === '/legal') return 2
  if (path === '/account' || path === '/downloads') return 3
  return null
}

const isPlay = (path: string) => path.startsWith('/session/') || path.startsWith('/demo/session/')
const isGame = (path: string) => path.startsWith('/game/')

export function coverName(id: string) {
  return `cover-${id}`
}

export function classifyNav(from: NavPath, to: NavPath): NavKind {
  if (from.pathname === to.pathname) return 'none'
  const a = from.pathname
  const b = to.pathname
  if (isPlay(b) && !isPlay(a)) return 'present'
  if (isPlay(a) && !isPlay(b)) return 'dismiss'
  if (isGame(b) && !isGame(a)) return 'push'
  if (isGame(a) && !isGame(b)) {
    const dest = sectionIndex(b)
    // Back to the list or the mark. A section further along the bar slides the other way.
    if (dest === null || dest <= 1) return 'pop'
    return 'tab-forward'
  }
  if (AUTH.has(a) && AUTH.has(b)) return 'morph'
  // A sign-in screen on either side: the form changes in place.
  if (AUTH.has(a) || AUTH.has(b)) return 'swap'
  // The first page sends a player on before it has shown anything.
  if (a === '/' && b === '/library') return 'none'
  // Into the demo through the first page's frame, and back out of it.
  if (a === '/' && b === '/demo') return 'dive'
  if (b === '/' && a === '/demo') return 'surface'
  const sa = sectionIndex(a)
  const sb = sectionIndex(b)
  if (sa !== null && sb !== null && sa !== sb) return sb > sa ? 'tab-forward' : 'tab-back'
  return 'push'
}

// A move animates the transition that draws the new page, and no other. React also starts
// transitions that draw nothing new (the router noting that a move is under way, a lazily
// fetched page rendering again); with the move's kind on the document those would slide the
// old page out and back in. The shell marks the page it draws (data-page): a transition whose
// update leaves the mark as it was runs as `none`, and the one that changes it plays the move.
const pageMark = (doc: Document) => doc.querySelector('[data-page]')?.getAttribute('data-page') ?? null

type Update = ViewTransitionUpdateCallback | StartViewTransitionOptions | undefined

// While a move animates, a new page holds back the work it would start on its own (the light of
// a picture, the screenshots after the shown one, a timer): on a tablet that work landed in the
// frames of the slide and made it stutter. It starts once the move has drawn, or after
// MOTION_MOST_MS when no transition draws it (a browser without view transitions).
export const MOTION_MOST_MS = 700
let moving = false
let waiters: (() => void)[] = []
let fallback = 0

function settle() {
  moving = false
  window.clearTimeout(fallback)
  const ready = waiters
  waiters = []
  for (const fn of ready) fn()
}

// pageMoving is true while a move that brings a page in still animates.
export const pageMoving = (): boolean => moving

// afterPageMotion runs fn once the move under way has drawn, or at once when none is; the
// returned function cancels it.
export function afterPageMotion(fn: () => void): () => void {
  if (!moving) {
    fn()
    return () => {}
  }
  let live = true
  waiters.push(() => live && fn())
  return () => {
    live = false
  }
}

// usePageSettled is false while the move that brought the page in still animates.
export function usePageSettled(): boolean {
  const [settled, setSettled] = useState(() => !moving)
  useEffect(() => afterPageMotion(() => setSettled(true)), [])
  return settled
}

// The kind of the last move, until a transition has drawn it.
let pending: NavMotion = 'none'
// Transitions that draw a new page and have not finished.
let drawing = 0

function watchTransitions(doc: Document) {
  if (!doc.startViewTransition) return
  const start = doc.startViewTransition.bind(doc)
  doc.startViewTransition = (arg?: Update) => {
    const run = typeof arg === 'function' ? arg : arg?.update
    const before = pageMark(doc)
    doc.documentElement.dataset.nav = pending
    let drew = false
    const update = async () => {
      await run?.()
      if (pageMark(doc) === before) doc.documentElement.dataset.nav = 'none'
      else {
        pending = 'none'
        drew = true
        drawing++
        // Its end settles the move, however long it runs.
        window.clearTimeout(fallback)
      }
    }
    const t = start(typeof arg === 'object' && arg ? { ...arg, update } : update)
    // A skipped transition rejects these; it is not an error of the page.
    t.ready.catch(() => {})
    t.updateCallbackDone.catch(() => {})
    const end = () => {
      if (!drew) return
      drawing--
      if (drawing === 0) settle()
    }
    t.finished.then(end, end)
    return t
  }
}

type MotionRouter = {
  state: { location: NavPath }
  subscribe: (fn: (state: { location: NavPath }) => void) => () => void
}

// One subscription for the life of the page. A same-path move (search, hash) is `none`, so a
// filter does not slide the library; an update that does not move at all changes nothing.
export function startPageMotion(router: MotionRouter) {
  watchTransitions(document)
  let prev: NavPath = {
    pathname: router.state.location.pathname,
    search: router.state.location.search,
    hash: router.state.location.hash,
  }
  let movedAt = -Infinity
  return router.subscribe((state) => {
    const next = state.location
    if (next.pathname === prev.pathname && next.search === prev.search && next.hash === prev.hash) return
    const kind = classifyNav(prev, next)
    if (kind !== 'none') {
      const now = performance.now()
      pending = motionFor(kind, now - movedAt, drawing > 0)
      movedAt = now
      // A cut does not animate: nothing waits for it.
      if (pending === 'cut') settle()
      else {
        moving = true
        window.clearTimeout(fallback)
        fallback = window.setTimeout(settle, MOTION_MOST_MS)
      }
      document.documentElement.classList.add('nav-moved')
    } else {
      pending = 'none'
    }
    document.documentElement.dataset.nav = pending
    prev = { pathname: next.pathname, search: next.search, hash: next.hash }
  })
}

import { Suspense, ViewTransition } from 'react'
import { Outlet, useLocation } from 'react-router'
import { Nav } from './Nav'

const BARE = new Set(['/login', '/register', '/forgot-password', '/verify-email', '/tv'])

const isPlay = (path: string) => path.startsWith('/session/') || path.startsWith('/demo/session/')

// The bar stays mounted over the pages that share it, so a transition slides only the stage
// under it. Auth and play take the whole screen: the bar is not part of those screens.
export function AppShell() {
  const { pathname } = useLocation()
  const nav = !BARE.has(pathname) && !isPlay(pathname)
  return (
    <div className="relative h-dvh overflow-hidden bg-ground">
      <ViewTransition name="page" default="none" update="auto">
        {/* isolate stays after the view-transition name is cleared. Without it, a backdrop
            with a negative z-index paints behind this ground once the name is gone. */}
        {/* data-page names the page drawn here: a transition animates only when it changes
            (shared/lib/pageMotion.ts). */}
        <div data-page={pathname} className="absolute inset-0 isolate overflow-hidden bg-ground">
          {/* A page whose file is still on its way: on the first load the ground shows until
              it arrives; on a move React keeps the old page instead. */}
          <Suspense fallback={null}>
            <Outlet />
          </Suspense>
        </div>
      </ViewTransition>
      {nav && (
        <div className="absolute inset-x-0 top-0 z-30">
          <Nav />
        </div>
      )}
    </div>
  )
}

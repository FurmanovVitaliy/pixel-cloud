import { Gamepad2, House, Info, LayoutGrid, LogIn, UserRound } from 'lucide-react'
import type { RefObject } from 'react'
import { NavLink, useLocation } from 'react-router'
import type { User } from '@/shared/api/types'
import { usePageIntent } from '@/shared/lib/pageIntent'
import { PadHint } from '@/shared/pad/PadHint'
import { scrollActivePaneToTop, type ResumeTarget } from '../model/useShellNav'
import { ResumePill } from './ResumePill'

// Portrait phone navigation: equal-width tabs anchored in thumb reach with safe-area padding,
// plus a floating Resume pill directly above when a session is active or paused.
export function DockNav({
  bar,
  user,
  showDemo,
  resume,
}: {
  bar: RefObject<HTMLElement | null>
  user: User | null | undefined
  showDemo: boolean
  resume: ResumeTarget | null
}) {
  const { pathname } = useLocation()
  const pageIntent = usePageIntent()

  const onTabClick = (target: string) => () => {
    if (pathname === target) scrollActivePaneToTop()
  }

  return (
    <div className="pointer-events-none absolute inset-0 z-30">
      {resume && (
        <div className="pointer-events-auto">
          <ResumePill target={resume} variant="float" />
        </div>
      )}
      <nav
        ref={bar}
        aria-label="Main"
        // LB and RB turn the tabs; the d-pad stays in the page.
        data-pad-skip
        className="site-dock pointer-events-auto absolute inset-x-0 bottom-0"
        style={{ viewTransitionName: 'site-nav' }}
      >
        <PadHint label="LB" />
        <div className="grid min-h-0 flex-1 grid-flow-col auto-cols-fr">
          {/* The bar has the mark for the guests' first page; here there is no place for it. */}
          {user === null && (
            <NavLink to="/" end className="site-dock-tab" onClick={onTabClick('/')}>
              <House size={20} strokeWidth={1.85} aria-hidden />
              <span>Home</span>
            </NavLink>
          )}
          {user ? (
            <NavLink
              to="/library"
              className="site-dock-tab"
              onClick={onTabClick('/library')}
              {...pageIntent('/library')}
            >
              <LayoutGrid size={20} strokeWidth={1.85} aria-hidden />
              <span>Library</span>
            </NavLink>
          ) : (
            showDemo && (
              <NavLink to="/demo" className="site-dock-tab" onClick={onTabClick('/demo')} {...pageIntent('/demo')}>
                <Gamepad2 size={20} strokeWidth={1.85} aria-hidden />
                <span>Demo</span>
              </NavLink>
            )
          )}
          <NavLink to="/details" className="site-dock-tab" onClick={onTabClick('/details')} {...pageIntent('/details')}>
            <Info size={20} strokeWidth={1.85} aria-hidden />
            <span>About</span>
          </NavLink>
          {user ? (
            <NavLink
              to="/account"
              className="site-dock-tab"
              onClick={onTabClick('/account')}
              {...pageIntent('/account')}
            >
              <UserRound size={20} strokeWidth={1.85} aria-hidden />
              <span>Account</span>
            </NavLink>
          ) : (
            user === null && (
              <NavLink to="/login" className="site-dock-tab site-dock-login">
                <LogIn size={20} strokeWidth={1.9} aria-hidden />
                <span>Log in</span>
              </NavLink>
            )
          )}
        </div>
        <PadHint label="RB" />
      </nav>
    </div>
  )
}

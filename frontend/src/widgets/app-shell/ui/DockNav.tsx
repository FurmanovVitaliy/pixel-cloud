import { Gamepad2, House, Info, LayoutGrid, LogIn, UserRound } from 'lucide-react'
import { NavLink, useLocation } from 'react-router'
import type { User } from '@/shared/api/types'
import { usePageIntent } from '@/shared/lib/pageIntent'
import { scrollActivePaneToTop, type ResumeTarget } from '../model/useShellNav'
import { ResumePill } from './ResumePill'

// Portrait phone navigation: equal-width tabs anchored in thumb reach with safe-area padding,
// plus a floating Resume pill directly above when a session is active or paused.
export function DockNav({
  user,
  showDemo,
  resume,
}: {
  user: User | null | undefined
  showDemo: boolean
  resume: ResumeTarget | null
}) {
  const { pathname } = useLocation()
  const pageIntent = usePageIntent()
  // The home page already offers a local Resume CTA for this tab's stored session.
  const showResume = !!resume && !(pathname === '/' && resume.local)

  const onTabClick = (target: string) => () => {
    if (pathname === target) scrollActivePaneToTop()
  }

  return (
    <div className="pointer-events-none absolute inset-0 z-30">
      {showResume && (
        <div className="pointer-events-auto">
          <ResumePill target={resume} variant={pathname === '/' ? 'float-top' : 'float'} />
        </div>
      )}
      <nav
        aria-label="Main"
        data-pad-sections
        data-pad-skip
        data-pad-keep-focus
        className="site-dock pointer-events-auto absolute inset-x-0 bottom-0"
        style={{ viewTransitionName: 'site-nav' }}
      >
        <div className="grid min-h-0 flex-1 grid-flow-col auto-cols-fr">
          <NavLink to="/" end data-pad-item className="site-dock-tab" onClick={onTabClick('/')}>
            <House size={20} strokeWidth={1.85} aria-hidden />
            <span>Home</span>
          </NavLink>
          {user ? (
            <NavLink
              to="/library"
              data-pad-item
              className="site-dock-tab"
              onClick={onTabClick('/library')}
              {...pageIntent('/library')}
            >
              <LayoutGrid size={20} strokeWidth={1.85} aria-hidden />
              <span>Library</span>
            </NavLink>
          ) : (
            showDemo && (
              <NavLink
                to="/demo"
                data-pad-item
                className="site-dock-tab"
                onClick={onTabClick('/demo')}
                {...pageIntent('/demo')}
              >
                <Gamepad2 size={20} strokeWidth={1.85} aria-hidden />
                <span>Demo</span>
              </NavLink>
            )
          )}
          <NavLink
            to="/details"
            data-pad-item
            className="site-dock-tab"
            onClick={onTabClick('/details')}
            {...pageIntent('/details')}
          >
            <Info size={20} strokeWidth={1.85} aria-hidden />
            <span>Details</span>
          </NavLink>
          {user ? (
            <NavLink
              to="/account"
              data-pad-item
              className="site-dock-tab"
              onClick={onTabClick('/account')}
              {...pageIntent('/account')}
            >
              <UserRound size={20} strokeWidth={1.85} aria-hidden />
              <span>Account</span>
            </NavLink>
          ) : (
            user === null && (
              <NavLink to="/login" data-pad-item className="site-dock-tab site-dock-login">
                <LogIn size={20} strokeWidth={1.9} aria-hidden />
                <span>Log in</span>
              </NavLink>
            )
          )}
        </div>
      </nav>
    </div>
  )
}

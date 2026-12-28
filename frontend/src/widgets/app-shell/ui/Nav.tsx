import { useRef } from 'react'
import { NavLink, useLocation } from 'react-router'
import { useMe } from '@/entities/viewer'
import { usePageIntent } from '@/shared/lib/pageIntent'
import { PadHint } from '@/shared/pad/PadHint'
import { PadIndicator } from '@/shared/pad/PadIndicator'
import { Logo } from '@/shared/ui/Logo'
import {
  scrollActivePaneToTop,
  useDockMode,
  useResumeTarget,
  useSectionButtons,
  useShowDemo,
} from '../model/useShellNav'
import { DockNav } from './DockNav'
import { ResumePill } from './ResumePill'
import { SteamChip } from './SteamChip'
import './appShell.css'

// Navigation bar for desktop, tablet and landscape phones; delegates to the bottom DockNav on
// portrait phones. Aligns to the shared site column (--col-ultra / 1600px, Layout).
export function Nav() {
  const { user } = useMe()
  const dock = useDockMode()
  const showDemo = useShowDemo(user)
  const resume = useResumeTarget(user)
  const pageIntent = usePageIntent()
  const { pathname } = useLocation()
  const onHome = pathname === '/'

  const bar = useRef<HTMLElement>(null)
  const sections = user
    ? ['/library', '/details', '/account']
    : [...(dock ? ['/'] : []), ...(showDemo ? ['/demo'] : []), '/details', ...(dock ? ['/login'] : [])]
  const elsewhere = useSectionButtons(bar, sections)

  if (dock) return <DockNav bar={bar} user={user} showDemo={showDemo} resume={resume} />

  const onSectionClick = (target: string) => () => {
    if (pathname === target) scrollActivePaneToTop()
  }

  return (
    <header className="site-bar absolute inset-x-0 top-0 z-30" style={{ viewTransitionName: 'site-nav' }}>
      <nav
        ref={bar}
        aria-label="Main"
        className="mx-auto flex h-(--nav-h) max-w-[1600px] items-center gap-5 px-5 sm:gap-7 sm:px-10 lg:px-20 ultra:max-w-(--col-ultra)"
      >
        <Logo compact to={user ? '/library' : '/'} className="site-logo tap-44" />
        <div className="site-sections" data-pad-skip>
          {elsewhere && <PadHint label="LB" />}
          {user ? (
            <NavLink
              to="/library"
              className="site-tab tap-44"
              onClick={onSectionClick('/library')}
              {...pageIntent('/library')}
            >
              Library
            </NavLink>
          ) : (
            showDemo && (
              <NavLink
                to="/demo"
                className="site-tab tap-44"
                onClick={onSectionClick('/demo')}
                {...pageIntent('/demo')}
              >
                Demo
              </NavLink>
            )
          )}
          <NavLink
            to="/details"
            className="site-tab tap-44"
            onClick={onSectionClick('/details')}
            {...pageIntent('/details')}
          >
            About
          </NavLink>
          {user && (
            <span
              aria-hidden
              className="site-tab site-account-marker"
              data-current={pathname === '/account' || undefined}
            >
              Account
            </span>
          )}
          {elsewhere && <PadHint label="RB" />}
        </div>
        <div className="ml-auto flex min-w-0 items-center gap-2.5 sm:gap-3.5">
          {resume && <ResumePill target={resume} variant="bar" />}
          {user && <SteamChip />}
          <PadIndicator />
          {user ? (
            <NavLink
              data-pad-skip
              to="/account"
              aria-label={`Account (${user.username})`}
              {...pageIntent('/account')}
              className="site-account tap-44"
            >
              <span className="site-avatar" aria-hidden>
                {user.avatarUrl ? (
                  <img src={user.avatarUrl} alt="" className="size-full object-cover" />
                ) : (
                  user.username[0]
                )}
              </span>
              <span className="max-w-[12ch] truncate max-sm:hidden short:max-md:hidden">{user.username}</span>
            </NavLink>
          ) : (
            user === null &&
            !onHome && (
              <NavLink to="/login" className="site-action tap-44">
                Log in
              </NavLink>
            )
          )}
        </div>
      </nav>
    </header>
  )
}

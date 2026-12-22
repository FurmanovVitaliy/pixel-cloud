import { useQuery } from '@tanstack/react-query'
import { User } from 'lucide-react'
import { NavLink, useLocation } from 'react-router'
import { demoApi } from '@/shared/api/demo'
import { useMe } from '@/entities/viewer'
import { PadHint } from '@/shared/pad/PadHint'
import { usePageIntent } from '@/shared/lib/pageIntent'
import { Logo } from '@/shared/ui/Logo'
import { PadIndicator } from '@/shared/pad/PadIndicator'

const linkClass = ({ isActive }: { isActive: boolean }) =>
  `relative text-[15px] font-semibold uppercase tracking-[0.04em] transition-colors duration-(--dur-2) ${
    isActive ? 'text-ink' : 'text-ink/75 hover:text-ink'
  }`

// The sections of the site: the open one is marked by an ember bar on the bar's lower edge, as thick
// as the bar of the Details list. It grows out of a point under the new section as the old one's
// shrinks, on an even curve both ways, so the growing is seen as well (InfoPage); with a gamepad
// the focus ring marks the section, and the bar is not drawn.
const sectionClass = (s: { isActive: boolean }) =>
  `${linkClass(s)} tap-44 -mx-2 flex h-10 items-center px-2 after:absolute after:inset-x-2 after:bottom-[calc((2.5rem-var(--nav-h))/2)] after:h-[3px] after:rounded-full after:bg-ember after:transition-transform after:duration-(--dur-move) after:ease-move motion-reduce:after:transition-none [[data-input=gamepad]_&]:after:hidden ${
    s.isActive ? 'after:scale-100 after:delay-[90ms]' : 'after:scale-0'
  }`

// The pages besides the library. Every page is in the bar at every width: on a phone the logo
// keeps only its mark to make room.
const PAGES = [{ to: '/details', label: 'Details' }]

// Positioned so it stays above the absolutely placed backdrops of the home page. On an ultrawide
// screen the bar is as wide as the site's column (--col-ultra, Layout), not the screen.
export function Nav() {
  const { user } = useMe()
  const pageIntent = usePageIntent()
  // The guest showcase is a service of its own, on only where the operator runs it: the tab
  // shows while it answers with a game.
  const demo = useQuery({
    queryKey: ['demo-catalog'],
    queryFn: demoApi.list,
    enabled: user === null,
    retry: false,
    staleTime: 60_000,
  })
  const showDemo = user === null && (demo.data?.games.length ?? 0) > 0
  // The home page offers its own "Log in" as the one action of the stage.
  const onHome = useLocation().pathname === '/'

  return (
    <header className="relative z-20 border-b border-line/60 bg-ground" style={{ viewTransitionName: 'site-nav' }}>
      <nav
        aria-label="Main"
        data-pad-sections
        className="mx-auto flex h-(--nav-h) max-w-[1600px] items-center ultra:max-w-(--col-ultra) gap-5 px-5 sm:gap-7 sm:px-10 lg:px-20"
      >
        <Logo compact />
        {user ? (
          <NavLink to="/library" data-pad-item className={sectionClass} {...pageIntent('/library')}>
            Library
          </NavLink>
        ) : (
          showDemo && (
            <NavLink to="/demo" data-pad-item className={sectionClass} {...pageIntent('/demo')}>
              Demo
            </NavLink>
          )
        )}
        {PAGES.map((p) => (
          <NavLink key={p.to} to={p.to} data-pad-item className={sectionClass} {...pageIntent(p.to)}>
            {p.label}
          </NavLink>
        ))}
        {/* The bumpers step through the sections: their names stand after the last one. */}
        <span className="-ml-2 flex gap-1 sm:-ml-4">
          <PadHint label="LB" />
          <PadHint label="RB" />
        </span>
        <div className="ml-auto flex min-w-0 items-center gap-3 sm:gap-5">
          <PadIndicator />
          {user ? (
            <NavLink
              to="/account"
              data-pad-item
              {...pageIntent('/account')}
              className={(s) =>
                `${linkClass(s)} tap-44 flex h-10 items-center gap-2 px-2 max-sm:grid max-sm:size-11 max-sm:place-items-center max-sm:px-0`
              }
            >
              <span className="max-w-[12ch] truncate normal-case tracking-normal max-sm:hidden">{user.username}</span>
              <User className="size-[18px]" strokeWidth={2.2} aria-hidden />
            </NavLink>
          ) : (
            user === null &&
            !onHome && (
              <NavLink to="/login" className={(s) => `${linkClass(s)} flex items-center gap-2 px-2 whitespace-nowrap`}>
                Log in <User className="size-[18px] max-sm:hidden" strokeWidth={2.2} aria-hidden />
              </NavLink>
            )
          )}
        </div>
      </nav>
    </header>
  )
}

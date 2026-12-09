import { User } from 'lucide-react'
import { NavLink, useLocation } from 'react-router'
import { useMe } from '../auth/useMe'
import { PadHint } from '../nav/PadHint'
import { Logo } from './Logo'
import { PadIndicator } from './PadIndicator'

const linkClass = ({ isActive }: { isActive: boolean }) =>
  `relative text-[15px] font-semibold uppercase tracking-[0.04em] transition-colors duration-150 ${
    isActive ? 'text-ink' : 'text-ink/75 hover:text-ink'
  }`

// The sections of the site: the open one is marked by an ember bar on the bar's lower edge;
// with a gamepad the focus ring marks it, and the bar is not drawn.
const sectionClass = (s: { isActive: boolean }) =>
  `${linkClass(s)} -mx-2 flex h-10 items-center px-2 after:absolute after:inset-x-2 after:-bottom-4 after:h-[2px] after:rounded-full after:bg-ember after:transition-transform after:duration-300 after:ease-out-expo [[data-input=gamepad]_&]:after:hidden ${
    s.isActive ? 'after:scale-x-100' : 'after:scale-x-0'
  }`

// The pages besides the library. Every page is in the bar at every width: on a phone the logo
// keeps only its mark to make room.
const PAGES = [{ to: '/details', label: 'Details' }]

// Positioned so it stays above the absolutely placed backdrops of the home page.
export function Nav() {
  const { user } = useMe()
  // The home page offers its own "Log in" as the one action of the stage.
  const onHome = useLocation().pathname === '/'

  return (
    <header className="relative z-20 border-b border-line/60 bg-ground">
      <nav
        aria-label="Main"
        data-pad-sections
        className="mx-auto flex h-[72px] max-w-[1600px] items-center ultra:max-w-[2400px] gap-5 px-5 sm:gap-7 sm:px-10 lg:px-20"
      >
        <Logo compact />
        {user && (
          <NavLink to="/library" data-pad-item className={sectionClass}>
            Library
          </NavLink>
        )}
        {PAGES.map((p) => (
          <NavLink key={p.to} to={p.to} data-pad-item className={sectionClass}>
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
              className={(s) =>
                `${linkClass(s)} flex items-center gap-2 px-2 max-sm:grid max-sm:size-10 max-sm:place-items-center max-sm:px-0`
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

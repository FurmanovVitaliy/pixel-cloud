import type { ReactNode } from 'react'
import { Link, useLocation } from 'react-router'

// The switch is the head of the form: the login and the registration are two sides of one door,
// set large as the title itself, the side shown bright and the other dimmed. Going from one to the
// other replaces no words: the two stay where they are and only trade their light, while the amber
// pixel of the mark glides from one to the other (morph, authMotion.css). A screen off the
// door (the password's recovery) stands in the second place, the login still first.
//
// The pair is centred on the gap between the words, not on their sum: the login holds to the gap
// from the left and the other word from the right, so the login stands in one place on every one
// of these screens whatever the length of the word beside it.
export function AuthSwitch({ here }: { here?: string }) {
  const { pathname } = useLocation()
  return (
    <nav aria-label="Account" className="grid grid-cols-2 gap-x-8 text-h1 font-bold tracking-[-0.025em]">
      <Side to="/login" on={!here && pathname === '/login'} replace={!here} className="justify-self-end">
        Log in
      </Side>
      {here ? (
        <span aria-current="page" className="relative justify-self-start text-ink">
          <Pixel on />
          {here}
        </span>
      ) : (
        <Side to="/register" on={pathname === '/register'} replace className="justify-self-start">
          Sign up
        </Side>
      )}
    </nav>
  )
}

function Side({
  to,
  on,
  replace,
  className,
  children,
}: {
  to: string
  on: boolean
  replace: boolean
  className: string
  children: ReactNode
}) {
  return (
    <Link
      to={to}
      replace={replace}
      aria-current={on ? 'page' : undefined}
      className={`relative ${className} transition-colors duration-(--dur-3) ease-out-expo ${on ? 'text-ink' : 'text-faint/80 hover:text-muted active:text-muted'}`}
    >
      <Pixel on={on} />
      {children}
    </Link>
  )
}

// The lit pixel carries one name across the pages, so it glides from one word to the other while
// the forms change.
function Pixel({ on }: { on: boolean }) {
  return (
    <span
      aria-hidden
      style={on ? { viewTransitionName: 'auth-dot' } : undefined}
      className={`absolute top-1/2 -left-4 size-2 -translate-y-1/2 bg-ember transition-[opacity,scale] duration-(--dur-2) ease-out-expo ${on ? '' : 'scale-0 opacity-0'}`}
    />
  )
}

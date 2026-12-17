import { useMe } from '../auth/useMe'
import { ButtonLink } from '../components/ui'

// The way back depends on who is lost: the library is only for logged-in players. A phone on its
// side has little height: the number is smaller and the gaps shrink, so the button stays in sight.
export function NotFoundPage() {
  const { user } = useMe()
  return (
    <div className="grid h-full place-items-center pb-[8vh] text-center short:pb-0">
      <div className="flex max-w-[48rem] flex-col items-center">
        <p
          aria-hidden
          className="tabular font-sans text-[clamp(6rem,18vw,11rem)] leading-none font-bold tracking-[-0.04em] text-raised short:text-[5rem]"
        >
          4<span className="text-ember">0</span>4
        </p>
        <h1 className="mt-6 text-[clamp(1.6rem,3vw,2.1rem)] font-bold tracking-[-0.02em] short:mt-2">
          This page does not exist
        </h1>
        <p className="mt-3 text-[15px] text-muted">
          The link may be old. {user ? 'The library is the way back.' : 'The home page is the way back.'}
        </p>
        <ButtonLink to={user ? '/library' : '/'} className="mt-8 short:mt-4">
          {user ? 'Open the library' : 'Go to the home page'}
        </ButtonLink>
      </div>
    </div>
  )
}

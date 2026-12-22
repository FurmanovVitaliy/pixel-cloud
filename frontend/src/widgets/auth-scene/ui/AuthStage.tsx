import type { ReactNode } from 'react'
import { Logo } from '@/shared/ui/Logo'
import { ReticleGrid } from '@/shared/ui/ReticleGrid'
import './authScene.css'
import './authMotion.css'

// AuthStage: the scene the login, the registration and the password's recovery share: the field of
// crosses, the cold light from above, the mark and the line at the foot, the whole screen and never
// more. It is one for the three: the router holds it over their pages (app/router.tsx), so going
// from one to another changes only the form (AuthScene) while the scene stays, the crosses still
// parting round the pointer, instead of being built anew with each page.
export function AuthStage({ children }: { children: ReactNode }) {
  return (
    <div className="auth-scene relative isolate h-dvh overflow-hidden">
      <ReticleGrid className="auth-grid absolute inset-0 -z-10 size-full" />
      <div aria-hidden className="auth-beam absolute inset-0 -z-10" />
      <div className="flex h-full flex-col px-5 roomy:px-10 short:px-6">
        <header className="flex h-16 shrink-0 items-center short:absolute short:top-4 short:left-6 short:h-auto">
          <div className="w-max" style={{ viewTransitionName: 'auth-logo' }}>
            <Logo />
          </div>
        </header>
        {children}
        <footer className="hidden h-14 shrink-0 items-center justify-center gap-2 text-[12px] font-semibold tracking-[0.14em] text-faint uppercase roomy:flex">
          <span aria-hidden className="size-1.5 bg-ember" />
          Your games, streamed from the cloud
        </footer>
      </div>
    </div>
  )
}

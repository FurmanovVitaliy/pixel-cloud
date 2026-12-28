import type { ReactNode } from 'react'
import { useVisualViewport } from '@/shared/lib/useVisualViewport'
import { Logo } from '@/shared/ui/Logo'
import { ReticleGrid } from '@/shared/ui/ReticleGrid'
import './authScene.css'
import './authFields.css'
import './authLayout.css'
import './authMotion.css'

export function AuthStage({ children }: { children: ReactNode }) {
  const stage = useVisualViewport()
  return (
    <div className="auth-scene" ref={stage}>
      <ReticleGrid mask="form" className="-z-1" />
      <header className="auth-brand" style={{ viewTransitionName: 'auth-logo' }}>
        <Logo />
      </header>
      {children}
    </div>
  )
}

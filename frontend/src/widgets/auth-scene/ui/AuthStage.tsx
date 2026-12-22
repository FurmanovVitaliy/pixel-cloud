import { useLayoutEffect, useRef, type ReactNode } from 'react'
import { Logo } from '@/shared/ui/Logo'
import { ReticleGrid } from '@/shared/ui/ReticleGrid'
import '@fontsource-variable/manrope'
import './authScene.css'
import './authFields.css'
import './authLayout.css'
import './authMotion.css'

export function AuthStage({ children }: { children: ReactNode }) {
  const stage = useRef<HTMLDivElement>(null)
  // iOS pans the visual viewport instead of resizing the layout viewport for the keyboard.
  // Leave native pinch zoom alone.
  useLayoutEffect(() => {
    const view = window.visualViewport
    if (!view) return
    const style = stage.current!.style
    const fit = () => {
      if (view.scale !== 1) return
      style.height = `${view.height}px`
      style.top = `${view.offsetTop}px`
    }
    fit()
    view.addEventListener('resize', fit)
    view.addEventListener('scroll', fit)
    return () => {
      view.removeEventListener('resize', fit)
      view.removeEventListener('scroll', fit)
    }
  }, [])

  return (
    <div className="auth-scene" ref={stage}>
      <ReticleGrid className="auth-grid" />
      <header className="auth-brand" style={{ viewTransitionName: 'auth-logo' }}>
        <Logo />
      </header>
      {children}
    </div>
  )
}

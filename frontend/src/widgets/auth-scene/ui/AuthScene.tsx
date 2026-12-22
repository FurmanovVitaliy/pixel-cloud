import { useEffect, useRef, type ReactNode } from 'react'
import { shake } from '@/shared/lib/shake'
import { FieldPager } from './FieldPager'
import { AuthTitle } from './AuthTitle'

type SceneProps = {
  attempt?: number
  nav?: ReactNode
  title: string
  status?: ReactNode
  alert?: string | null
  alertKey?: number
  rejected?: string
  actions?: ReactNode
  children: ReactNode
}

export function AuthScene({ attempt, nav, title, status, alert, alertKey, rejected, actions, children }: SceneProps) {
  const body = useRef<HTMLDivElement>(null)
  useEffect(() => {
    if (!attempt) return
    const invalid = body.current?.querySelector<HTMLInputElement>('input[aria-invalid="true"]')
    if (!invalid) return
    invalid.focus({ preventScroll: true })
    shake(invalid.closest('.auth-input'), 6)
  }, [attempt])
  useEffect(() => {
    if (rejected) {
      const field = body.current?.querySelector<HTMLElement>(`input[name="${rejected}"], [data-field="${rejected}"]`)
      if (field instanceof HTMLInputElement) {
        field.focus({ preventScroll: true })
        field.select()
      }
      shake(field?.closest('.auth-input') ?? field, 6)
    } else if (alert) shake(body.current)
  }, [alert, alertKey, rejected])

  return (
    <main className="auth-main" key={title}>
      <section className="auth-content" aria-labelledby="auth-title">
        <header className="auth-heading">
          <AuthTitle title={title} />
          {status && <p>{status}</p>}
        </header>
        <div ref={body} className={actions ? 'auth-fields' : 'auth-result'}>
          {children}
        </div>
        {alert && (
          <p key={alertKey} className="auth-alert" role="alert">
            {alert}
          </p>
        )}
        {actions && (
          <div className="auth-actions">
            <FieldPager body={body} />
            {actions}
          </div>
        )}
        {nav}
      </section>
    </main>
  )
}

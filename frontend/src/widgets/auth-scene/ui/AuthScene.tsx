import { useEffect, useRef, type CSSProperties, type ReactNode } from 'react'
import { shake } from '@/shared/lib/shake'

// AuthScene: the form of the login, the registration or the password's recovery, on the stage
// they share (AuthStage). Nothing on it scrolls, so every form is laid out to fit, down to a phone
// on its side.
//
// - Under the title, a line of two rows is always kept: a calm word about the screen, or the
//   error of the last try in its place. An error never pushes the form down or off the screen.
// - The switch, the title and the line under it stand in one place on all of these screens,
//   whatever the length of the form: one width for every form, and a top that depends on the
//   screen alone. A longer form grows downwards only.
// - Where there is room (roomy) the form sits in a glass card, its action under the fields. On a
//   phone it stands straight on the scene and its action waits at the foot of the screen, under the
//   thumb, rising with the keyboard. On a phone on its side the title goes left, held to the top,
//   and the form right, since the height holds no column of fields.
// - On load the parts rise into place one after another, once (rise). Between these screens the
//   stage stays and only what differs changes (morph, authMotion.css): the switch's pixel
//   glides, the card grows or shrinks, the title and the form give way to the next.
export function AuthScene({
  nav,
  title,
  status,
  alert,
  alertKey,
  actions,
  children,
}: {
  // The switch over the title (AuthSwitch).
  nav?: ReactNode
  title: string
  // The calm line under the title.
  status?: ReactNode
  // The error of the last try: takes the calm line's place.
  alert?: string | null
  // Changes with every failed try (the mutation's submittedAt): the same error again still comes
  // in anew and shakes the form, so a second wrong password is not met by silence.
  alertKey?: number
  // The form's action (a submit button tied to the form by its id) and what goes with it.
  actions?: ReactNode
  children: ReactNode
}) {
  const body = useRef<HTMLDivElement>(null)
  // Shakes when the answer of a new try comes back an error: the try's key is new and the error is
  // there. The key alone changes when the request leaves, before any answer; the error alone stays
  // while the player types.
  const shook = useRef(alertKey)
  useEffect(() => {
    if (!alert || alertKey === shook.current) return
    shook.current = alertKey
    shake(body.current)
  }, [alert, alertKey])
  const step = (i: number) => ({ '--i': i }) as CSSProperties

  return (
    <main className="flex min-h-0 flex-1 flex-col items-center pt-[max(0px,calc((100dvh-680px)/2))] roomy:pt-[max(1.5rem,calc(50dvh-330px))] short:pt-0">
      <section className="auth-card rise relative isolate flex min-h-0 w-full max-w-[560px] flex-1 flex-col pb-[max(1.25rem,env(safe-area-inset-bottom))] roomy:flex-none short:grid short:max-w-[880px] short:grid-cols-[minmax(0,5fr)_minmax(0,7fr)] short:gap-10 short:py-4">
        <Glass />
        <div className="short:self-start short:pt-10">
          {nav ? (
            <>
              {/* The switch is the head here; the title stays for a screen reader. */}
              <h1 className="sr-only">{title}</h1>
              <div className="rise" style={{ ...step(1), viewTransitionName: 'auth-switch' }}>
                {nav}
              </div>
            </>
          ) : (
            <h1 className="rise text-h1 font-bold tracking-[-0.025em]" style={step(1)}>
              {title}
            </h1>
          )}
          {/* A row is always kept here for the error of a try, so it never pushes the form: two
              rows with the word about the screen, where there is one, or a small one alone. */}
          <div
            aria-live="polite"
            className={`rise mt-2 ${status ? 'h-10 text-[14px] leading-5 short:min-h-10' : 'h-8 text-center text-[13px] leading-4 short:min-h-8'} short:h-auto`}
            style={{ ...step(2), viewTransitionName: 'auth-status' }}
          >
            {alert ? (
              <p
                key={alertKey}
                role="alert"
                title={alert}
                className="line-clamp-2 animate-[alert-in_var(--dur-3)_var(--ease-out-expo)] text-danger short:line-clamp-none"
              >
                {alert}
              </p>
            ) : (
              <div className="line-clamp-2 text-muted short:line-clamp-none">{status}</div>
            )}
          </div>
        </div>
        <div className="rise flex min-h-0 flex-1 flex-col short:h-full" style={step(3)}>
          <div
            ref={body}
            className={`auth-fields ${status ? 'mt-4' : 'mt-2'} short:mt-0`}
            style={{ viewTransitionName: 'auth-fields' }}
          >
            {children}
          </div>
          {actions && (
            <div className="mt-auto pt-4 roomy:mt-5 roomy:pt-0" style={{ viewTransitionName: 'auth-action' }}>
              {actions}
            </div>
          )}
        </div>
      </section>
    </main>
  )
}

// The glass card, drawn behind the card's content. Between two forms of different length the
// transition draws it as one box that grows or shrinks (morph, authMotion.css): never
// stretched as a picture, so its rounded corners keep their shape. Only where the card is drawn
// (roomy).
function Glass() {
  return <span aria-hidden className="auth-glass hidden roomy:block" style={{ viewTransitionName: 'auth-glass' }} />
}

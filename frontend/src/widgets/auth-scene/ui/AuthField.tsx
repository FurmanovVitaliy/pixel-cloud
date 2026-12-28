import { useState, type InputHTMLAttributes, type ReactNode, type Ref } from 'react'
import { Eye, EyeOff, KeyRound, LockKeyhole, Mail, Ticket, Tv, UserRound } from 'lucide-react'

const icons: Record<string, typeof Mail> = { email: Mail, invite: Ticket, username: UserRound, 'tv-code': Tv }

type Props = InputHTMLAttributes<HTMLInputElement> & {
  name: string
  label: string
  error?: string
  hint?: string
  aside?: ReactNode
  ref?: Ref<HTMLInputElement>
  paired?: boolean
}

export function AuthField({ label, error, hint, aside, type, paired, autoFocus, ...input }: Props) {
  const [shown, setShown] = useState(false)
  const [caps, setCaps] = useState(false)
  const secret = type === 'password'
  const id = input.name
  const Icon = secret ? LockKeyhole : (icons[id] ?? KeyRound)
  const note = error || (caps ? 'Caps Lock is on' : hint)
  const noteId = id + '-note'
  return (
    <div data-pad-field className="auth-field" data-invalid={!!error || undefined}>
      <div className="auth-label">
        <label htmlFor={id}>{label}</label>
      </div>
      <div className="auth-input" data-ring-edge>
        <Icon size={18} strokeWidth={1.7} aria-hidden />
        <input
          data-pad-landing
          id={id}
          type={secret && shown ? 'text' : type}
          autoCapitalize="none"
          autoCorrect="off"
          spellCheck={false}
          required
          autoFocus={autoFocus && !window.matchMedia?.('(pointer: coarse)').matches}
          aria-invalid={!!error}
          aria-describedby={note && !paired ? noteId : undefined}
          onKeyUp={secret && !paired ? (e) => setCaps(e.getModifierState('CapsLock')) : undefined}
          onBlur={() => setCaps(false)}
          {...input}
        />
        {secret && (
          <button
            type="button"
            data-pad-action={shown ? 'Hide password' : 'Show password'}
            aria-label={shown ? 'Hide password' : 'Show password'}
            aria-pressed={shown}
            aria-controls={id}
            onMouseDown={(e) => e.preventDefault()}
            onClick={() => setShown((v) => !v)}
          >
            {shown ? <EyeOff size={19} aria-hidden /> : <Eye size={19} aria-hidden />}
          </button>
        )}
      </div>
      {aside && (
        <div data-pad-aside className="auth-aside">
          {aside}
        </div>
      )}
      {!paired && (
        <div id={noteId} className="auth-note" aria-live="polite">
          {note}
        </div>
      )}
    </div>
  )
}

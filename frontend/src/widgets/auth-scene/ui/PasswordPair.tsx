import { AuthField } from './AuthField'

// A new password and its repeat side by side, under one note: the rules while they are unbroken,
// the first error once one is. Two rows of fields became one, and the registration fits a phone.
export function PasswordPair({
  password,
  repeat,
  onPassword,
  onRepeat,
  passwordError,
  repeatError,
  hint,
  labels = ['Password', 'Repeat password'],
  names = ['password', 'repeat-password'],
}: {
  password: string
  repeat: string
  onPassword: (v: string) => void
  onRepeat: (v: string) => void
  passwordError?: string
  repeatError?: string
  hint: string
  labels?: [string, string]
  names?: [string, string]
}) {
  const noteId = `${names[0]}-note`
  return (
    <div className="auth-passwords">
      <div>
        <AuthField
          paired
          label={labels[0]}
          name={names[0]}
          type="password"
          autoComplete="new-password"
          value={password}
          onChange={(e) => onPassword(e.target.value)}
          error={passwordError}
          aria-describedby={noteId}
        />
        <AuthField
          paired
          label={labels[1]}
          name={names[1]}
          type="password"
          autoComplete="new-password"
          value={repeat}
          onChange={(e) => onRepeat(e.target.value)}
          error={repeatError}
          aria-describedby={noteId}
        />
      </div>
      <div
        id={noteId}
        className="auth-note"
        aria-live="polite"
        style={passwordError || repeatError ? { color: 'var(--color-danger)' } : undefined}
      >
        {passwordError ?? repeatError ?? hint}
      </div>
    </div>
  )
}

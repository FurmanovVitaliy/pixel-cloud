import { useState, type ButtonHTMLAttributes, type InputHTMLAttributes, type ReactNode, type Ref } from 'react'
import { Link, type LinkProps } from 'react-router'
import { AlertTriangle, CheckCircle2, Eye, EyeOff } from 'lucide-react'

type Variant = 'primary' | 'outline' | 'ghost' | 'quiet'

const base =
  'relative inline-flex items-center justify-center gap-2 font-semibold uppercase tracking-[0.04em] transition-[background-color,color,transform,opacity,box-shadow] duration-200 ease-out-expo active:scale-[0.97] disabled:pointer-events-none disabled:opacity-45'

const variants: Record<Variant, string> = {
  // The white pill of the reference design: the one action that matters on the screen.
  primary:
    'h-12 rounded-[8px] bg-ink px-5 text-[15px] text-ground shadow-[0_8px_24px_-10px_rgba(243,241,236,0.3)] hover:bg-white hover:shadow-[0_10px_30px_-8px_rgba(243,241,236,0.45)] disabled:bg-raised disabled:text-muted disabled:opacity-100 disabled:shadow-none',
  // Framed buttons stand on the ground colour, so the pixel field does not show through.
  // Every secondary action beside a field or under a text: the field's height, the quiet
  // button's lettering, so all the framed buttons read as one family.
  outline: 'h-12 rounded-[8px] border border-line bg-ground px-5 text-[13px] text-ink hover:bg-surface',
  ghost: 'h-12 rounded-[8px] px-5 text-[15px] text-ink hover:bg-white/8',
  quiet: 'h-9 rounded-[8px] border border-line bg-ground px-5 text-[13px] text-muted hover:bg-surface hover:text-ink',
}

export function Button({
  variant = 'primary',
  className = '',
  ...props
}: ButtonHTMLAttributes<HTMLButtonElement> & { variant?: Variant; ref?: Ref<HTMLButtonElement> }) {
  return <button className={`${base} ${variants[variant]} ${className}`} {...props} />
}

export function ButtonLink({
  variant = 'primary',
  className = '',
  ...props
}: LinkProps & { variant?: Variant; ref?: Ref<HTMLAnchorElement> }) {
  return <Link className={`${base} ${variants[variant]} ${className}`} {...props} />
}

export function Field({
  label,
  error,
  hint,
  compact,
  ...props
}: InputHTMLAttributes<HTMLInputElement> & { label: string; error?: string; hint?: string; compact?: boolean }) {
  const id = props.id ?? props.name
  // A password can be shown to check what was typed; it hides again on a new field.
  const [shown, setShown] = useState(false)
  const secret = props.type === 'password'
  // A phone would capitalise or "correct" an email address.
  const emailInput = props.type === 'email' ? { autoCapitalize: 'none', autoCorrect: 'off', spellCheck: false } : {}
  return (
    <label htmlFor={id} className="block">
      <span className="mb-1.5 block text-[13px] font-medium text-muted">{label}</span>
      <span className="relative block">
        <input
          id={id}
          aria-invalid={!!error}
          aria-describedby={error || hint ? `${id}-note` : undefined}
          // Compact: the quiet button's height, for a page of small forms (the account page).
          className={`${compact ? 'h-9 px-3 text-[14px]' : 'h-12 px-4 text-[15px]'} ${secret ? (compact ? 'pr-10' : 'pr-12') : ''} w-full rounded-[8px] border border-line bg-surface text-ink placeholder:text-faint transition-colors duration-150 hover:border-[#4a4a4a] focus:outline-none aria-[invalid=true]:border-danger`}
          {...emailInput}
          {...props}
          type={secret && shown ? 'text' : props.type}
          {...(secret && shown ? { autoCapitalize: 'none', autoCorrect: 'off', spellCheck: false } : {})}
        />
        {secret && (
          <button
            type="button"
            aria-label={shown ? 'Hide password' : 'Show password'}
            aria-pressed={shown}
            aria-controls={id}
            onClick={() => setShown((v) => !v)}
            className={`absolute top-0 right-0 flex items-center justify-center rounded-r-[8px] text-muted transition-colors duration-150 hover:text-ink ${compact ? 'h-9 w-9' : 'h-12 w-12'}`}
          >
            {shown ? (
              <EyeOff aria-hidden className="size-[18px]" strokeWidth={2} />
            ) : (
              <Eye aria-hidden className="size-[18px]" strokeWidth={2} />
            )}
          </button>
        )}
      </span>
      {/* One line is always kept for the hint or the error, so an error never moves the
          fields below; the messages are written to fit it. */}
      <span
        id={`${id}-note`}
        title={error || hint}
        className={`mt-1.5 block h-[18px] truncate text-[13px] leading-[18px] ${error ? 'text-danger' : 'text-muted'}`}
      >
        {error || hint}
      </span>
    </label>
  )
}

export function Alert({ kind, children }: { kind: 'error' | 'success'; children: ReactNode }) {
  const Icon = kind === 'error' ? AlertTriangle : CheckCircle2
  return (
    <div
      role={kind === 'error' ? 'alert' : 'status'}
      className={`flex items-start gap-3 rounded-xl px-4 py-3 text-[14px] leading-snug ${
        kind === 'error' ? 'bg-danger/12 text-[#ffc9c3]' : 'bg-ok/12 text-[#c6f1d7]'
      }`}
    >
      <Icon aria-hidden className="mt-px size-[18px] shrink-0" strokeWidth={2} />
      <div>{children}</div>
    </div>
  )
}

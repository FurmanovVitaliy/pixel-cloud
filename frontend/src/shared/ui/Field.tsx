import { useState, type InputHTMLAttributes } from 'react'
import { Eye, EyeOff } from 'lucide-react'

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
          // Compact: the quiet button's height, for a page of small forms (the account page). The
          // full field types at 16px: under that, Safari on a phone zooms the page into it. The
          // field in use takes a warm edge, the one sign of focus a finger or a mouse gets.
          className={`${compact ? 'h-9 px-3 text-[14px]' : 'h-12 px-4 text-[16px]'} ${secret ? 'pr-12' : ''} w-full rounded-[8px] border border-line bg-surface text-ink placeholder:text-faint transition-colors duration-(--dur-2) hover:border-line-hover focus:border-ember/70 focus:outline-none aria-[invalid=true]:border-danger`}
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
            // Ringed on its own edge: it sits inside the field, against its border.
            data-ring-flush
            onClick={() => setShown((v) => !v)}
            className={`absolute top-0 right-0 grid place-items-center rounded-r-[8px] text-muted transition-colors duration-(--dur-2) hover:text-ink active:text-ink ${compact ? 'h-9 w-11 before:absolute before:inset-x-0 before:-inset-y-1' : 'h-12 w-12'}`}
          >
            {/* The two eyes cross-fade, the leaving one shrinking: the change is seen, not just swapped. */}
            <Eye
              aria-hidden
              strokeWidth={2}
              className={`col-start-1 row-start-1 size-[18px] transition-[opacity,scale] duration-(--dur-2) ease-out-expo motion-reduce:transition-none ${shown ? 'scale-75 opacity-0' : 'opacity-100'}`}
            />
            <EyeOff
              aria-hidden
              strokeWidth={2}
              className={`col-start-1 row-start-1 size-[18px] transition-[opacity,scale] duration-(--dur-2) ease-out-expo motion-reduce:transition-none ${shown ? 'opacity-100' : 'scale-75 opacity-0'}`}
            />
          </button>
        )}
      </span>
      {/* One line is always kept for the hint or the error, so an error never moves the
          fields below; the messages are written to fit it. */}
      <span
        id={`${id}-note`}
        title={error || hint}
        className={`mt-1.5 block h-[18px] truncate text-[13px] leading-[18px] transition-colors duration-(--dur-2) ${error ? 'text-danger' : 'text-muted'}`}
      >
        {error || hint}
      </span>
    </label>
  )
}

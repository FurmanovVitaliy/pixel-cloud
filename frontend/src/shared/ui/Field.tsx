import {
  useEffect,
  useRef,
  useState,
  type InputHTMLAttributes,
  type KeyboardEvent,
  type ReactNode,
  type Ref,
  type RefObject,
} from 'react'
import { Eye, EyeOff } from 'lucide-react'
import { shake } from '@/shared/lib/shake'

type FieldProps = InputHTMLAttributes<HTMLInputElement> & {
  label: string
  error?: string
  hint?: string
  compact?: boolean
  // The label inside the box, over what is typed (the sign-in screens): a field is one box and
  // a line of note, so a long form fits the screen.
  inset?: boolean
  // Beside the note, on its right, while there is no error (the login's "Forgot password?").
  aside?: ReactNode
  // Without its own note: a pair of fields shares one.
  bare?: boolean
  // A new failed try (a count of submits): the field in error gives a short shake.
  attempt?: number
  ref?: Ref<HTMLInputElement>
}

export function Field({ label, error, hint, compact, inset, aside, bare, attempt = 0, ...props }: FieldProps) {
  const id = props.id ?? props.name
  // A password can be shown to check what was typed; it hides again on a new field.
  const [shown, setShown] = useState(false)
  // Caps Lock on while a password is typed: said under the field before the try fails on it.
  const [caps, setCaps] = useState(false)
  const box = useRef<HTMLSpanElement>(null)
  useShake(box, attempt, !!error)
  const secret = props.type === 'password'
  // A phone would capitalise or "correct" an email address.
  const noFix = { autoCapitalize: 'none', autoCorrect: 'off', spellCheck: false }
  const size = inset
    ? 'h-[52px] rounded-[12px] px-4 pt-[21px] pb-[5px] text-[16px] leading-6 hover:border-ice/25 focus:border-ice short:h-12 short:pt-[19px] short:pb-[3px]'
    : `${compact ? 'h-9 px-3 text-[14px]' : 'h-12 px-4 text-[16px]'} rounded-[8px] placeholder:text-faint hover:border-[#4a4a4a] focus:border-ember/70`
  const caption = (
    <span
      className={
        inset
          ? 'pointer-events-none absolute top-[7px] left-4 text-[12px] leading-4 font-semibold text-muted transition-colors duration-(--dur-2) peer-focus:text-ice short:top-[5px]'
          : 'mb-1.5 block text-[13px] font-medium text-muted'
      }
    >
      {label}
    </span>
  )
  return (
    <label htmlFor={id} className="block">
      {!inset && caption}
      <span ref={box} className="relative block">
        <input
          id={id}
          aria-invalid={!!error}
          aria-describedby={!bare && (error || hint) ? `${id}-note` : undefined}
          // Compact: the quiet button's height, for a page of small forms (the account page). The
          // full field types at 16px: under that, Safari on a phone zooms the page into it. The
          // field in use takes a warm edge, the one sign of focus a finger or a mouse gets.
          className={`${size} ${secret ? 'pr-12' : ''} peer w-full border border-line bg-surface text-ink transition-colors duration-(--dur-2) focus:outline-none aria-[invalid=true]:border-danger`}
          {...(props.type === 'email' ? noFix : {})}
          {...props}
          type={secret && shown ? 'text' : props.type}
          {...(secret && shown ? noFix : {})}
          {...(inset && secret
            ? {
                onKeyUp: (e: KeyboardEvent<HTMLInputElement>) => setCaps(e.getModifierState('CapsLock')),
                onBlur: () => setCaps(false),
              }
            : {})}
        />
        {inset && <>{caption}</>}
        {secret && (
          <button
            type="button"
            aria-label={shown ? 'Hide password' : 'Show password'}
            aria-pressed={shown}
            aria-controls={id}
            // Ringed on its own edge: it sits inside the field, against its border.
            data-ring-flush
            onClick={() => setShown((v) => !v)}
            className={`absolute top-0 right-0 grid place-items-center text-muted transition-colors duration-(--dur-2) hover:text-ink active:text-ink ${inset ? 'h-full w-12 rounded-r-[12px]' : compact ? 'h-9 w-11 rounded-r-[8px] before:absolute before:inset-x-0 before:-inset-y-1' : 'h-12 w-12 rounded-r-[8px]'}`}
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
      {!bare &&
        (inset ? (
          <FieldNote id={`${id}-note`} error={error} hint={caps ? 'Caps Lock is on' : hint} aside={aside} />
        ) : (
          <span
            id={`${id}-note`}
            title={error || hint}
            className={`mt-1.5 block h-[18px] truncate text-[13px] leading-[18px] transition-colors duration-(--dur-2) ${error ? 'text-danger' : 'text-muted'}`}
          >
            {error || hint}
          </span>
        ))}
    </label>
  )
}

// The inset field's note: one line under a field or a pair of fields, the error or else the hint,
// and the aside on the right, kept beside an error too: a wrong password is when "Forgot
// password?" is wanted most.
export function FieldNote({
  id,
  error,
  hint,
  aside,
}: {
  id?: string
  error?: string
  hint?: string
  aside?: ReactNode
}) {
  return (
    <span className="mt-1 flex h-4 items-center gap-3 text-[12px] leading-4">
      <span id={id} title={error || hint} className={`min-w-0 flex-1 truncate ${error ? 'text-danger' : 'text-muted'}`}>
        {error || hint}
      </span>
      {aside}
    </span>
  )
}

// A shake of the box when a try fails on it: one glance tells which field. Only a new try shakes
// (attempt grows on a submit), not an error that comes or goes while typing.
function useShake(box: RefObject<HTMLElement | null>, attempt: number, failed: boolean) {
  const seen = useRef(0)
  useEffect(() => {
    if (attempt === seen.current) return
    seen.current = attempt
    if (failed) shake(box.current)
  }, [attempt, failed, box])
}

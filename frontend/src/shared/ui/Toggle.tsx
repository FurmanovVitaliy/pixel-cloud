import { Check } from 'lucide-react'
import type { ReactNode } from 'react'
import { chipClass } from './classes'

// Toggle: a chip for one filter. The whole chip is the target.
export function Toggle({
  on,
  onToggle,
  disabled,
  label,
  children,
}: {
  on: boolean
  onToggle: () => void
  disabled?: boolean
  label?: string
  children: ReactNode
}) {
  return (
    <button
      type="button"
      role="checkbox"
      aria-checked={on}
      aria-label={label}
      disabled={disabled}
      onClick={onToggle}
      className={chipClass(on)}
    >
      {children}
    </button>
  )
}

// CheckRow: a row with a square box ahead of its label, the whole row is the target; a radio row
// has a round one. The mark pops in as it is picked.
export function CheckRow({
  on,
  onToggle,
  disabled,
  radio,
  children,
}: {
  on: boolean
  onToggle: () => void
  disabled?: boolean
  radio?: boolean
  children: ReactNode
}) {
  return (
    <button
      type="button"
      role={radio ? 'radio' : 'checkbox'}
      aria-checked={on}
      disabled={disabled}
      onClick={onToggle}
      className="relative flex min-h-9 sheet:min-h-11 w-full items-center gap-2.5 rounded-[8px] text-left font-sans text-[14px] text-ink/90 transition-colors duration-(--dur-2) hover:text-ink disabled:opacity-40"
    >
      <span
        aria-hidden
        className={`grid size-4 shrink-0 place-items-center ${radio ? 'rounded-full' : 'rounded-[4px]'} border transition-colors duration-(--dur-2) ${on ? 'border-ember bg-ember text-ground' : 'border-line bg-raised'}`}
      >
        <span
          className={`grid place-items-center transition-[opacity,scale] duration-(--dur-2) ease-out-expo motion-reduce:transition-none ${on ? 'scale-100 opacity-100' : 'scale-50 opacity-0'}`}
        >
          {radio ? <span className="size-1.5 rounded-full bg-ground" /> : <Check className="size-3" strokeWidth={3} />}
        </span>
      </span>
      <span className="flex min-w-0 items-center gap-1">{children}</span>
    </button>
  )
}

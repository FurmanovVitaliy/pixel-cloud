import { Check, ChevronDown } from 'lucide-react'
import { useEffect, useId, useRef, useState, type ReactNode } from 'react'
import { usePresence } from '@/shared/lib/usePresence'
import { usePad } from '@/shared/pad/bindings'

// The list's way out (menu-out).
const LIST_OUT_MS = 120

export interface Option<T extends string> {
  value: T
  label: string
}

// Select is a listbox in the portal's own shape: the native popup of <select> draws square
// browser chrome that no stylesheet reaches.
export function Select<T extends string>({
  value,
  options,
  onChange,
  label,
  icon,
}: {
  value: T
  options: Option<T>[]
  onChange: (value: T) => void
  label: string
  icon?: ReactNode
}) {
  const [open, setOpen] = useState(false)
  const { mounted, leaving } = usePresence(open, LIST_OUT_MS)
  const [active, setActive] = useState(0)
  const root = useRef<HTMLDivElement>(null)
  const list = useRef<HTMLUListElement>(null)
  const button = useRef<HTMLButtonElement>(null)
  const id = useId()
  const current = options.find((o) => o.value === value) ?? options[0]

  useEffect(() => {
    if (!open) return
    const close = (e: PointerEvent) => {
      if (!root.current?.contains(e.target as Node)) setOpen(false)
    }
    document.addEventListener('pointerdown', close)
    list.current?.focus({ preventScroll: true })
    return () => document.removeEventListener('pointerdown', close)
  }, [open])

  const show = () => {
    setActive(current ? Math.max(0, options.indexOf(current)) : 0)
    setOpen(true)
  }
  // The focus goes back to the button: the list it stood on is gone.
  const close = () => {
    setOpen(false)
    button.current?.focus({ preventScroll: true })
  }
  const pick = (o: Option<T>) => {
    onChange(o.value)
    close()
  }

  const step = (by: 1 | -1) => setActive((i) => Math.max(0, Math.min(options.length - 1, i + by)))
  const pickActive = () => {
    const picked = options[active]
    if (picked) pick(picked)
  }
  // The open list has the gamepad to itself.
  usePad(root, open ? { up: () => step(-1), down: () => step(1), a: pickActive, b: close } : null, {
    hold: true,
    alone: true,
    hints: { a: 'Choose', b: 'Cancel' },
  })

  const onListKey = (e: React.KeyboardEvent) => {
    if (e.key === 'ArrowDown') step(1)
    else if (e.key === 'ArrowUp') step(-1)
    else if (e.key === 'Home') setActive(0)
    else if (e.key === 'End') setActive(options.length - 1)
    else if (e.key === 'Enter' || e.key === ' ') pickActive()
    else if (e.key === 'Escape') close()
    else if (e.key === 'Tab') setOpen(false)
    else return
    e.preventDefault()
  }

  return (
    <div ref={root} className="relative">
      <button
        ref={button}
        type="button"
        aria-haspopup="listbox"
        aria-expanded={open}
        aria-controls={`${id}-list`}
        aria-label={`${label}: ${current?.label ?? ''}`}
        onClick={() => (open ? setOpen(false) : show())}
        onKeyDown={(e) => {
          if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
            e.preventDefault()
            show()
          }
        }}
        className="lib-tool"
      >
        {icon}
        {/* Keep the width of the longest label when the selection changes. The line is as low as the type:
            the padding keeps the tails of g and y out of the cut. */}
        <span aria-hidden className="-my-1 grid overflow-hidden py-1 text-left">
          {options.map((o) => (
            <span key={o.value} className={'col-start-1 row-start-1 ' + (o === current ? '' : 'invisible')}>
              {o.label}
            </span>
          ))}
        </span>
        <ChevronDown aria-hidden size={16} />
      </button>
      {mounted && (
        // On its way out the list is only a picture: no role, no focus, no clicks.
        <ul
          ref={list}
          id={`${id}-list`}
          role={leaving ? undefined : 'listbox'}
          aria-hidden={leaving || undefined}
          inert={leaving}
          tabIndex={-1}
          aria-label={label}
          aria-activedescendant={`${id}-${active}`}
          onKeyDown={onListKey}
          style={{ animation: leaving ? 'menu-out 120ms both' : 'menu-in 160ms' }}
          className="absolute right-0 z-30 mt-2 min-w-36 origin-top-right rounded-2xl border border-line bg-surface p-1.5 shadow-xl"
        >
          {options.map((o, i) => (
            <li
              key={o.value}
              id={`${id}-${i}`}
              role="option"
              aria-selected={o.value === value}
              onPointerEnter={() => setActive(i)}
              onClick={() => pick(o)}
              className={`flex min-h-9 touch:min-h-11 cursor-pointer items-center justify-between gap-3 rounded-xl px-3 text-[14px] font-semibold transition-colors duration-(--dur-1) active:bg-white/12 ${
                i === active ? 'bg-raised text-ink' : 'text-muted'
              }`}
            >
              {o.label}
              {o.value === value && <Check aria-hidden className="size-4 text-ember" />}
            </li>
          ))}
        </ul>
      )}
    </div>
  )
}

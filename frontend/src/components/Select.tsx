import { Check, ChevronDown } from 'lucide-react'
import { useEffect, useId, useRef, useState, type ReactNode } from 'react'

const OPEN_EVENT = 'pixelcloud:select-open'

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
  prefix,
  up = false,
  compact = false,
  className = '',
  onOpen,
}: {
  value: T
  options: Option<T>[]
  onChange: (value: T) => void
  label: string
  icon?: ReactNode
  // A word before the value inside the button ("From 2015"), when the label is not shown.
  prefix?: string
  // Opens the list above the button, where there is no room below it.
  up?: boolean
  // The height of the library's tabs (36 px) instead of a form field's.
  compact?: boolean
  className?: string
  // Called as the list opens, so the page can close what would lie under it.
  onOpen?: () => void
}) {
  const [open, setOpen] = useState(false)
  const [active, setActive] = useState(0)
  const root = useRef<HTMLDivElement>(null)
  const list = useRef<HTMLUListElement>(null)
  const id = useId()
  const current = options.find((o) => o.value === value) ?? options[0]

  // One list open at a time: opening any Select closes the others, keyboard included.
  useEffect(() => {
    const other = (e: Event) => (e as CustomEvent<string>).detail !== id && setOpen(false)
    window.addEventListener(OPEN_EVENT, other)
    return () => window.removeEventListener(OPEN_EVENT, other)
  }, [id])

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
    onOpen?.()
    window.dispatchEvent(new CustomEvent(OPEN_EVENT, { detail: id }))
  }
  const pick = (o: Option<T>) => {
    onChange(o.value)
    setOpen(false)
  }

  const onListKey = (e: React.KeyboardEvent) => {
    if (e.key === 'ArrowDown') setActive((i) => Math.min(options.length - 1, i + 1))
    else if (e.key === 'ArrowUp') setActive((i) => Math.max(0, i - 1))
    else if (e.key === 'Home') setActive(0)
    else if (e.key === 'End') setActive(options.length - 1)
    else if (e.key === 'Enter' || e.key === ' ') {
      const picked = options[active]
      if (picked) pick(picked)
    } else if (e.key === 'Escape' || e.key === 'Tab') setOpen(false)
    else return
    e.preventDefault()
  }

  return (
    <div ref={root} className={`relative ${className}`}>
      <button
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
        className={`flex ${compact ? 'h-9 text-[13px]' : 'h-12 text-[14px]'} w-full items-center gap-2 rounded-[8px] border border-line bg-surface px-4 font-semibold transition-[border-color,background-color,box-shadow] duration-200 ease-out-expo hover:border-[#4a4a4a] hover:bg-raised active:scale-[0.98] aria-expanded:border-ember aria-expanded:shadow-[0_0_0_4px_rgba(245,165,36,0.12)]`}
      >
        {icon}
        {prefix && <span className="font-medium text-faint">{prefix}</span>}
        {/* As wide as the picked label: the search beside it takes the rest. */}
        <span aria-hidden className="text-left">
          {current?.label ?? ''}
        </span>
        <ChevronDown
          aria-hidden
          className={`ml-auto size-4 text-muted transition-transform duration-200 ease-out-expo ${open ? 'rotate-180' : ''}`}
        />
      </button>
      {open && (
        <ul
          ref={list}
          id={`${id}-list`}
          role="listbox"
          tabIndex={-1}
          aria-label={label}
          aria-activedescendant={`${id}-${active}`}
          onKeyDown={onListKey}
          className={`absolute z-30 max-h-[min(320px,50dvh)] inset-x-0 overflow-y-auto ${up ? 'bottom-full mb-2 origin-bottom' : 'mt-2 origin-top'} animate-[menu-in_160ms_var(--ease-out-expo)] rounded-[10px] border border-line bg-raised p-1.5 shadow-[0_18px_40px_-12px_rgba(0,0,0,0.7)] focus:outline-none`}
        >
          {options.map((o, i) => (
            <li
              key={o.value}
              id={`${id}-${i}`}
              role="option"
              aria-selected={o.value === value}
              onPointerEnter={() => setActive(i)}
              onClick={() => pick(o)}
              className={`flex cursor-pointer items-center justify-between gap-3 rounded-[6px] px-3 py-2.5 text-[14px] font-semibold ${
                i === active ? 'bg-white/8 text-ink' : 'text-ink/80'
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

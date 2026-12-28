import { useEffect, useRef, useState } from 'react'
import { ArrowBigUp, ArrowBigUpDash, CornerDownLeft, Delete } from 'lucide-react'
import { PadHint } from './PadHint'
import { usePad } from './bindings'
import { typable, type Field } from './keyboard'

// The on-screen keyboard: A on a text
// field opens it, the d-pad walks the keys, A types. The other buttons follow Steam's keyboard:
// X erases, Y is the space, LT is Shift (held, or pressed once for the next letter), the left
// stick's click is Caps Lock, RT is Enter, B closes; RB turns to the symbols.

const LETTERS = [
  ['1', '2', '3', '4', '5', '6', '7', '8', '9', '0'],
  ['q', 'w', 'e', 'r', 't', 'y', 'u', 'i', 'o', 'p'],
  ['a', 's', 'd', 'f', 'g', 'h', 'j', 'k', 'l', '@'],
  ['z', 'x', 'c', 'v', 'b', 'n', 'm', '-', '_', '.'],
]
const SYMBOLS = [
  ['1', '2', '3', '4', '5', '6', '7', '8', '9', '0'],
  ['!', '#', '$', '%', '&', '*', '(', ')', '[', ']'],
  ['+', '=', '/', '\\', '?', ':', ';', '"', "'", '~'],
  [',', '<', '>', '{', '}', '|', '^', '`', '@', '.'],
]

// React keeps its own copy of a field's value; the native setter and an input event tell it.
function write(field: Field, value: string) {
  const proto = field instanceof HTMLTextAreaElement ? HTMLTextAreaElement.prototype : HTMLInputElement.prototype
  Object.getOwnPropertyDescriptor(proto, 'value')?.set?.call(field, value)
  field.dispatchEvent(new Event('input', { bubbles: true }))
}

// The field's name as its label, aria-label or placeholder gives it.
function nameOf(field: Field) {
  const label = field.labels?.[0]?.textContent?.trim()
  return label || field.getAttribute('aria-label') || field.placeholder || 'Text'
}

export function PadKeyboard() {
  const [field, setField] = useState<Field | null>(null)
  const [value, setValue] = useState('')
  const [shift, setShift] = useState(false)
  const [caps, setCaps] = useState(false)
  // Something was typed while LT was held: its release lets go of Shift.
  const heldTyped = useRef(false)
  const [symbols, setSymbols] = useState(false)
  const sheet = useRef<HTMLDivElement>(null)

  useEffect(() => {
    const onOpen = (e: Event) => {
      const f = (e as CustomEvent<Field>).detail
      setField(f)
      setValue(f.value)
      setShift(false)
      setCaps(false)
      setSymbols(false)
    }
    window.addEventListener('pad:keyboard', onOpen)
    return () => window.removeEventListener('pad:keyboard', onOpen)
  }, [])

  // The pad starts on the first letter.
  useEffect(() => {
    if (field)
      sheet.current?.querySelector<HTMLElement>('[data-key="q"], [data-key="!"]')?.focus({ preventScroll: true })
  }, [field])

  const set = (next: string) => {
    if (!field) return
    const limit = field.maxLength > 0 ? field.maxLength : Infinity
    const v = next.slice(0, limit)
    setValue(v)
    write(field, v)
  }
  const upper = shift !== caps
  const type = (ch: string) => {
    set(value + (upper ? ch.toUpperCase() : ch))
    heldTyped.current = true
    setShift(false)
  }
  const erase = () => set(value.slice(0, -1))
  const close = () => {
    field?.focus({ preventScroll: true })
    setField(null)
  }
  // Keep the keyboard open when the form has another field. The short-screen pager
  // follows focus and exposes the next row even when it started out of view.
  const inputs = field?.form ? Array.from(field.form.elements).filter(typable) : []
  const next = field && inputs.includes(field) ? inputs[inputs.indexOf(field) + 1] : undefined
  const done = () => {
    if (next) {
      next.focus({ preventScroll: true })
      setField(next)
      setValue(next.value)
      setSymbols(false)
      setShift(false)
      setCaps(false)
      return
    }
    const form = field?.form
    close()
    form?.requestSubmit()
  }

  usePad(
    sheet,
    field && {
      x: erase,
      y: () => type(' '),
      lt: () => {
        heldTyped.current = false
        setShift(true)
      },
      ltUp: () => {
        if (heldTyped.current) setShift(false)
      },
      l3: () => setCaps((v) => !v),
      rb: () => setSymbols((v) => !v),
      rt: done,
      start: done,
      b: close,
    },
  )

  if (!field) return null

  const secret = field instanceof HTMLInputElement && field.type === 'password'
  const rows = symbols ? SYMBOLS : LETTERS
  const key =
    'relative grid h-12 min-w-0 flex-1 place-items-center rounded-[8px] bg-raised text-[18px] font-semibold text-ink transition-[background-color,transform] duration-(--dur-2) hover:bg-line active:bg-line press'
  const special = `${key} flex! items-center justify-center gap-2 overflow-hidden text-[13px] tracking-[0.04em] uppercase text-ink/85 max-sm:text-[11px] max-sm:tracking-normal max-sm:flex-col max-sm:gap-0.5`

  return (
    <div className="pad-keyboard fixed inset-0 z-[60] flex flex-col justify-end bg-black/50 [animation:fade-in_0.15s_ease-out]">
      <div
        ref={sheet}
        role="dialog"
        aria-modal="true"
        data-pad-keyboard
        aria-label={`Keyboard for ${nameOf(field)}`}
        className="border-t border-line bg-surface [animation:sheet-up_0.25s_var(--ease-out-expo)] motion-reduce:[animation:none]"
      >
        <div className="mx-auto w-full max-w-[960px] px-4 pt-4 pb-5 sm:px-6">
          <div className="flex items-end justify-between gap-4">
            <div className="min-w-0 flex-1">
              <p className="text-[13px] text-muted">{nameOf(field)}</p>
              <p className="mt-1 flex h-11 items-center overflow-hidden rounded-[8px] border border-line bg-ground px-4 text-[17px] whitespace-pre text-ink">
                <span className="truncate">{secret ? '•'.repeat(value.length) : value}</span>
                <span aria-hidden className="ml-px h-5 w-[2px] shrink-0 animate-pulse bg-ember" />
              </p>
            </div>
            <button
              type="button"
              data-pad-skip
              onClick={close}
              className="transition-colors duration-(--dur-2) ease-out-expo flex h-11 shrink-0 items-center gap-2 rounded-[8px] px-3 text-[13px] font-semibold tracking-[0.04em] text-muted uppercase hover:text-ink"
            >
              <PadHint label="B" /> Close
            </button>
          </div>

          <div className="mt-4 flex flex-col gap-1.5">
            {rows.map((row, r) => (
              <div key={r} className="flex gap-1.5">
                {row.map((ch, column) => (
                  <button key={column} type="button" data-key={ch} className={key} onClick={() => type(ch)}>
                    {upper ? ch.toUpperCase() : ch}
                  </button>
                ))}
              </div>
            ))}
            {/* Shortcuts stay in the same row on every screen. */}
            <div
              data-pad-skip
              className="grid grid-cols-[1fr_1fr_1fr_3fr_1fr_1.25fr] gap-1.5 max-sm:grid-cols-[1fr_1fr_1fr_1.6fr_1fr_1.25fr]"
            >
              <button
                type="button"
                aria-pressed={caps}
                aria-label="Caps Lock"
                className={`${special} ${caps ? 'bg-ink! text-ground!' : ''}`}
                onClick={() => setCaps((v) => !v)}
              >
                <ArrowBigUpDash className="size-5 shrink-0 sm:hidden" aria-hidden />
                <span className="max-sm:hidden">Caps</span>
                <PadHint label="L3" />
              </button>
              <button
                type="button"
                aria-pressed={shift}
                aria-label="Shift"
                className={`${special} ${shift ? 'bg-ink! text-ground!' : ''}`}
                onClick={() => setShift((v) => !v)}
              >
                <ArrowBigUp className="size-5 shrink-0" aria-hidden />
                <PadHint label="LT" />
              </button>
              <button type="button" className={special} onClick={() => setSymbols((v) => !v)}>
                {symbols ? 'abc' : '&123'}
                <PadHint label="RB" />
              </button>
              <button type="button" className={special} onClick={() => type(' ')}>
                Space
                <PadHint label="Y" />
              </button>
              <button type="button" aria-label="Backspace" className={special} onClick={erase}>
                <Delete className="size-5 shrink-0" aria-hidden />
                <PadHint label="X" />
              </button>
              <button
                type="button"
                aria-label={next ? 'Next field' : 'Enter'}
                className={`${special} bg-ink! text-ground!`}
                onClick={done}
              >
                <CornerDownLeft className="size-5 shrink-0 sm:hidden" aria-hidden />
                <span className="max-sm:hidden">{next ? 'Next' : 'Enter'}</span>
                <PadHint label="RT" />
              </button>
            </div>
          </div>
        </div>
      </div>
    </div>
  )
}

import { useEffect, useRef, useState } from 'react'
import { ArrowBigUp, Delete } from 'lucide-react'
import { PadHint } from '../nav/PadHint'
import { type Field } from '../nav/padKeyboard'

// The on-screen keyboard: A on a text
// field opens it, the d-pad walks the keys, A types. The gamepad's other buttons arrive as
// 'pad:button' events from the pad navigation.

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
  const [symbols, setSymbols] = useState(false)
  const sheet = useRef<HTMLDivElement>(null)

  useEffect(() => {
    const onOpen = (e: Event) => {
      const f = (e as CustomEvent<Field>).detail
      setField(f)
      setValue(f.value)
      setShift(false)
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
  const type = (ch: string) => {
    set(value + (shift ? ch.toUpperCase() : ch))
    setShift(false)
  }
  const erase = () => set(value.slice(0, -1))
  const close = () => {
    field?.focus({ preventScroll: true })
    setField(null)
  }
  const done = () => {
    const form = field?.form
    close()
    form?.requestSubmit()
  }

  useEffect(() => {
    if (!field) return
    const onButton = (e: Event) => {
      const b = (e as CustomEvent<string>).detail
      if (b === 'x') erase()
      else if (b === 'y') type(' ')
      else if (b === 'lt') setShift((v) => !v)
      else if (b === 'rt') setSymbols((v) => !v)
      else if (b === 'start') done()
    }
    window.addEventListener('pad:button', onButton)
    return () => window.removeEventListener('pad:button', onButton)
  })

  if (!field) return null

  const secret = field instanceof HTMLInputElement && field.type === 'password'
  const rows = symbols ? SYMBOLS : LETTERS
  const key =
    'relative grid h-12 min-w-0 flex-1 place-items-center rounded-[8px] bg-raised text-[18px] font-semibold text-ink transition-colors hover:bg-[#333] active:scale-[0.97]'
  const special = `${key} flex! items-center justify-center gap-2 text-[13px] tracking-[0.04em] uppercase text-ink/85`

  return (
    <div className="fixed inset-0 z-[60] flex flex-col justify-end bg-black/50 [animation:fade-in_0.15s_ease-out]">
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
              data-pad-close
              onClick={close}
              className="flex h-11 shrink-0 items-center gap-2 rounded-[8px] px-3 text-[13px] font-semibold tracking-[0.04em] text-muted uppercase hover:text-ink"
            >
              <PadHint label="B" /> Close
            </button>
          </div>

          <div className="mt-4 flex flex-col gap-1.5">
            {rows.map((row, r) => (
              <div key={r} className="flex gap-1.5">
                {row.map((ch) => (
                  <button key={ch} type="button" data-key={ch} className={key} onClick={() => type(ch)}>
                    {shift ? ch.toUpperCase() : ch}
                  </button>
                ))}
              </div>
            ))}
            <div className="flex gap-1.5">
              <button
                type="button"
                aria-pressed={shift}
                className={`${special} max-w-[18%] ${shift ? 'bg-ink! text-ground!' : ''}`}
                onClick={() => setShift((v) => !v)}
              >
                <ArrowBigUp className="size-5" aria-label="Shift" />
                <PadHint label="LT" />
              </button>
              <button type="button" className={`${special} max-w-[18%]`} onClick={() => setSymbols((v) => !v)}>
                {symbols ? 'abc' : '&123'}
                <PadHint label="RT" />
              </button>
              <button type="button" className={`${special} flex-[3]`} onClick={() => type(' ')}>
                Space
                <PadHint label="Y" />
              </button>
              <button type="button" className={`${special} max-w-[18%]`} onClick={erase}>
                <Delete className="size-5" aria-label="Delete" />
                <PadHint label="X" />
              </button>
              <button type="button" className={`${special} max-w-[22%] bg-ink! text-ground!`} onClick={done}>
                Done
                <PadHint label="☰" className="border-ground/30! text-ground/70!" />
              </button>
            </div>
          </div>
        </div>
      </div>
    </div>
  )
}

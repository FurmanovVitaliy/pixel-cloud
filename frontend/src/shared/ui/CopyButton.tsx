import { Check, Copy } from 'lucide-react'
import { useEffect, useState } from 'react'

// How long the button says the text was copied.
const COPIED_MS = 1600

// CopyButton puts a text on the clipboard and says so: the icon turns into a tick for a moment,
// and a screen reader hears "Copied". Where the clipboard is refused, it says that instead.
export function CopyButton({ text, label = 'Copy' }: { text: string; label?: string }) {
  const [state, setState] = useState<'idle' | 'copied' | 'failed'>('idle')
  useEffect(() => {
    if (state === 'idle') return
    const timer = window.setTimeout(() => setState('idle'), COPIED_MS)
    return () => window.clearTimeout(timer)
  }, [state])
  const copy = () =>
    navigator.clipboard?.writeText(text).then(
      () => setState('copied'),
      () => setState('failed'),
    ) ?? setState('failed')
  return (
    <button
      type="button"
      onClick={() => void copy()}
      aria-label={label}
      className="press relative grid size-9 shrink-0 place-items-center rounded-[8px] text-current/80 transition-[background-color,color,transform] duration-(--dur-2) hover:bg-white/10 hover:text-current active:bg-white/10 before:absolute before:-inset-1"
    >
      <Copy
        aria-hidden
        className={`col-start-1 row-start-1 size-4 transition-[opacity,scale] duration-(--dur-2) ease-out-expo motion-reduce:transition-none ${state === 'copied' ? 'scale-50 opacity-0' : 'opacity-100'}`}
      />
      <Check
        aria-hidden
        strokeWidth={3}
        className={`col-start-1 row-start-1 size-4 transition-[opacity,scale] duration-(--dur-2) ease-out-expo motion-reduce:transition-none ${state === 'copied' ? 'opacity-100' : 'scale-50 opacity-0'}`}
      />
      <span className="sr-only" aria-live="polite">
        {state === 'copied' ? 'Copied' : state === 'failed' ? 'Could not copy; select the text instead' : ''}
      </span>
    </button>
  )
}

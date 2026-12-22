import { useLayoutEffect, useState, type RefObject } from 'react'
import { PixelArrow } from '@/shared/ui/PixelArrow'

// If the keyboard leaves room for just one row, keep the same form and the browser's
// tab order. Following focus also covers autofill, keyboard Next and validation errors.
export function FieldPager({ body }: { body: RefObject<HTMLDivElement | null> }) {
  const [position, setPosition] = useState({ index: 0, count: 1 })
  const { index, count } = position
  useLayoutEffect(() => {
    const form = body.current!.querySelector('form')!
    function follow() {
      const rows = [...form.children]
      const current =
        rows.find((row) => row.contains(document.activeElement)) ?? form.querySelector('[data-current]') ?? rows[0]
      for (const row of rows) row.toggleAttribute('data-current', row === current)
      if (current) setPosition({ index: rows.indexOf(current), count: rows.length })
    }
    follow()
    // The soft keyboard may send Enter instead of moving focus to the next input.
    function advance(e: KeyboardEvent) {
      if (e.key !== 'Enter' || e.isComposing || !(e.target instanceof HTMLInputElement)) return
      const next = form.querySelector('[data-current]')?.nextElementSibling
      if (!next || getComputedStyle(form).getPropertyValue('--pager').trim() !== 'flex') return
      e.preventDefault()
      next.querySelector('input')?.focus({ preventScroll: true })
    }
    form.addEventListener('keydown', advance)
    form.addEventListener('focusin', follow)
    const observer = new MutationObserver(follow)
    observer.observe(form, { childList: true })
    return () => {
      form.removeEventListener('focusin', follow)
      form.removeEventListener('keydown', advance)
      observer.disconnect()
    }
  }, [body])

  function go(i: number) {
    const row = body.current?.querySelector('form')?.children[i]
    row?.querySelector<HTMLElement>('input, button')?.focus({ preventScroll: true })
  }

  if (count < 2) return null
  return (
    <div className="auth-pager">
      <button
        type="button"
        aria-label="Previous field"
        disabled={!index}
        onMouseDown={(e) => e.preventDefault()}
        onClick={() => go(index - 1)}
      >
        <PixelArrow back />
      </button>
      <span>
        {index + 1}/{count}
      </span>
      {index < count - 1 && (
        <button
          type="button"
          className="auth-submit"
          onMouseDown={(e) => e.preventDefault()}
          onClick={() => go(index + 1)}
        >
          Next <PixelArrow />
        </button>
      )}
    </div>
  )
}

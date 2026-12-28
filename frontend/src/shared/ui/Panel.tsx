import { X } from 'lucide-react'
import { useLayoutEffect, useRef, useState, type ReactNode } from 'react'
import { createPortal } from 'react-dom'
import { useModalFocus } from '@/shared/lib/useModalFocus'
import { usePresence } from '@/shared/lib/usePresence'
import { useVisualViewport } from '@/shared/lib/useVisualViewport'
import { enter } from '@/shared/pad/page'
import './panel.css'

export type PanelProps = {
  title: string
  trigger: ReactNode
  children: ReactNode | ((close: () => void) => ReactNode)
  className?: string
  // The press that opens it does something too.
  onOpen?: () => void
  initial?: boolean
  label?: string
  padSkip?: boolean
  padKey?: string
  padAction?: string
  onDismiss?: () => void
  keep?: boolean
  // For a long list: as wide as a tablet.
  wide?: boolean
}

// Use one focus scope for keyboard and controller. A portal leaves the app's focus ring and
// on-screen pad keyboard above the panel. Keep one-time downloads alive if a panel is put away.
export function Panel({
  title,
  trigger,
  children,
  className = 'account-row',
  onOpen,
  initial,
  onDismiss,
  keep,
  label,
  padSkip,
  padKey,
  padAction,
  wide,
}: PanelProps) {
  const [open, setOpen] = useState(initial ?? false)
  const { mounted, leaving } = usePresence(open, 160)
  const shade = useVisualViewport(mounted)
  const opener = useRef<HTMLButtonElement>(null)
  const drag = useRef(0)
  const close = useRef<HTMLButtonElement>(null)
  const dismiss = () => {
    setOpen(false)
    onDismiss?.()
  }
  // Opening from a shortcut returns to the cover or field, not the toolbar button it bypassed.
  const source = useRef<HTMLElement | null>(null)
  useModalFocus(mounted, close, padSkip ? source : opener)
  const body = useRef<HTMLDivElement>(null)
  useLayoutEffect(() => {
    if (mounted) enter(body.current)
  }, [mounted])

  return (
    <>
      <button
        ref={opener}
        aria-label={label}
        data-pad-skip={padSkip || undefined}
        data-pad-key={padKey}
        data-pad-action={padAction}
        type="button"
        className={className}
        aria-haspopup="dialog"
        onClick={() => {
          if (padSkip) source.current = document.activeElement as HTMLElement | null
          setOpen(true)
          onOpen?.()
        }}
      >
        {trigger}
      </button>
      {(mounted || keep) &&
        createPortal(
          <div
            ref={shade}
            hidden={!mounted}
            className="account-shade"
            data-leaving={leaving || undefined}
            onClick={(event) => {
              if (event.target === event.currentTarget) dismiss()
            }}
            onKeyDown={(event) => {
              if (event.key === 'Escape') dismiss()
            }}
          >
            <section
              role="dialog"
              aria-modal={mounted || undefined}
              aria-label={title}
              className="account-panel auth-content"
              data-wide={wide || undefined}
              inert={!open}
            >
              <div
                className="flex touch-none items-center justify-between gap-2"
                onPointerDown={(event) => {
                  if (event.pointerType !== 'touch' || (event.target as Element).closest('button')) return
                  drag.current = event.clientY
                  event.currentTarget.setPointerCapture(event.pointerId)
                }}
                onPointerMove={(event) => {
                  if (event.currentTarget.hasPointerCapture(event.pointerId))
                    event.currentTarget.parentElement!.style.translate =
                      '0 ' + Math.max(0, event.clientY - drag.current) + 'px'
                }}
                onPointerCancel={(e) => e.currentTarget.parentElement!.style.removeProperty('translate')}
                onPointerUp={(event) => {
                  const box = event.currentTarget.parentElement!
                  if (event.clientY - drag.current > 70 && box.style.translate) dismiss()
                  box.style.removeProperty('translate')
                }}
              >
                <h2>{title}</h2>
                <button
                  ref={close}
                  data-pad-skip
                  type="button"
                  aria-label="Close"
                  className="press tap-44 -mr-1 grid size-(--btn) shrink-0 place-items-center rounded-(--btn-corner) text-muted hover:bg-raised hover:text-ink"
                  onClick={dismiss}
                >
                  <X size={21} aria-hidden />
                </button>
              </div>
              <div ref={body} data-pad-scroll className="account-body min-h-0 overflow-y-auto overscroll-contain">
                {typeof children === 'function' ? children(dismiss) : children}
              </div>
            </section>
          </div>,
          document.body,
        )}
    </>
  )
}

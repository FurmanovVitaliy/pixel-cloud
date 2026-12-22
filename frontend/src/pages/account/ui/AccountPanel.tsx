import { X, type LucideIcon } from 'lucide-react'
import { useLayoutEffect, useRef, useState, type ReactNode } from 'react'
import { createPortal } from 'react-dom'
import { Link } from 'react-router'
import { usePresence } from '@/shared/lib/usePresence'
import { useVisualViewport } from '@/shared/lib/useVisualViewport'
import { PixelArrow } from '@/shared/ui/PixelArrow'

type RowProps = {
  icon: LucideIcon
  label: string
  value?: ReactNode
}

function Row({ icon: Icon, label, value }: RowProps) {
  return (
    <>
      <Icon aria-hidden size={19} strokeWidth={1.7} className="shrink-0 text-muted" />
      <span className="min-w-0 flex-1">{label}</span>
      {value && <span className="text-[13px] font-medium text-muted">{value}</span>}
      <span aria-hidden className="rotate-180 text-faint">
        <PixelArrow back />
      </span>
    </>
  )
}

export function AccountLink({ to, ...row }: RowProps & { to: string }) {
  return (
    <Link to={to} className="account-row">
      <Row {...row} />
    </Link>
  )
}

type PanelProps = {
  title: string
  trigger: ReactNode
  children: ReactNode
  className?: string
  initial?: boolean
  onDismiss?: () => void
  keep?: boolean
}

export function AccountRow({ icon, label, value, ...panel }: RowProps & Omit<PanelProps, 'trigger' | 'title'>) {
  return <AccountPanel {...panel} title={label} trigger={<Row icon={icon} label={label} value={value} />} />
}

// Use one focus scope for keyboard and controller. A portal leaves the app's focus ring and
// on-screen pad keyboard above the panel. Keep one-time downloads alive if a panel is put away.
export function AccountPanel({
  title,
  trigger,
  children,
  className = 'account-row',
  initial,
  onDismiss,
  keep,
}: PanelProps) {
  const [open, setOpen] = useState(initial ?? false)
  const { mounted, leaving } = usePresence(open, 160)
  const shade = useVisualViewport(mounted)
  const opener = useRef<HTMLButtonElement>(null)
  const close = useRef<HTMLButtonElement>(null)
  const dismiss = () => {
    setOpen(false)
    onDismiss?.()
  }
  useLayoutEffect(() => {
    if (!mounted) return
    const source = opener.current
    const shell = source?.closest('.app-canvas')?.parentElement
    if (shell) shell.inert = true
    close.current?.focus({ preventScroll: true })
    return () => {
      if (shell) shell.inert = false
      source?.focus({ preventScroll: true })
    }
  }, [mounted])

  return (
    <>
      <button ref={opener} type="button" className={className} aria-haspopup="dialog" onClick={() => setOpen(true)}>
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
              inert={!open}
            >
              <div className="flex items-center justify-between gap-2">
                <h2>{title}</h2>
                <button
                  ref={close}
                  data-pad-close
                  type="button"
                  aria-label="Close"
                  className="press -mr-2 grid size-11 shrink-0 place-items-center rounded-xl text-muted hover:bg-raised hover:text-ink"
                  onClick={dismiss}
                >
                  <X size={21} aria-hidden />
                </button>
              </div>
              <div className="account-body min-h-0 overflow-y-auto overscroll-contain">{children}</div>
            </section>
          </div>,
          document.body,
        )}
    </>
  )
}

import type { ReactNode } from 'react'
import { AlertTriangle, CheckCircle2 } from 'lucide-react'

export function Alert({ kind, children }: { kind: 'error' | 'success'; children: ReactNode }) {
  const Icon = kind === 'error' ? AlertTriangle : CheckCircle2
  return (
    <div
      role={kind === 'error' ? 'alert' : 'status'}
      // It comes in where it is shown, so a message after a press is seen to arrive.
      className={`flex animate-[alert-in_var(--dur-3)_var(--ease-out-expo)] items-start gap-3 rounded-xl px-4 py-3 text-[14px] leading-snug motion-reduce:animate-none ${
        kind === 'error'
          ? 'bg-danger/12 text-[color-mix(in_oklab,var(--color-danger)_45%,var(--color-ink))]'
          : 'bg-ok/12 text-[color-mix(in_oklab,var(--color-ok)_45%,var(--color-ink))]'
      }`}
    >
      <Icon aria-hidden className="mt-px size-[18px] shrink-0" strokeWidth={2} />
      <div>{children}</div>
    </div>
  )
}

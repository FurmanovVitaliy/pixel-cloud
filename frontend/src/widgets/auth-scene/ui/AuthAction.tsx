import { PixelArrow } from '@/shared/ui/PixelArrow'
import { PixelDots } from '@/shared/ui/PixelDots'

type ActionProps = {
  form: string
  busy: boolean
  label: string
  busyLabel: string
}

export function AuthAction({ form, busy, label, busyLabel }: ActionProps) {
  return (
    <button form={form} type="submit" className="auth-submit" disabled={busy} aria-busy={busy}>
      <span key={String(busy)}>{busy ? busyLabel : label}</span>
      {busy ? <PixelDots /> : <PixelArrow />}
    </button>
  )
}

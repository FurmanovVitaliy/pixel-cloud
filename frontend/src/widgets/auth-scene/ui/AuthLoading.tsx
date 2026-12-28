import { PixelDots } from '@/shared/ui/PixelDots'

// Keeps the auth stage steady while the session is checked, avoiding a flash of another ground.
export function AuthLoading({ label }: { label: string }) {
  return (
    <main className="auth-main auth-loading" role="status" aria-busy="true">
      <PixelDots />
      <span className="sr-only">{label}</span>
    </main>
  )
}

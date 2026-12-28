import { useQueryClient } from '@tanstack/react-query'
import { Navigate, useNavigate } from 'react-router'
import { useLogout } from '@/features/auth'
import { useMe } from '@/entities/viewer'
import { AuthLoading, ConfirmEmail } from '@/widgets/auth-scene'

// An account that logs in before confirming its email lands here. Its saves open at the
// next login with the password, as on any browser without a key.
export function VerifyEmailPage() {
  const { user } = useMe()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const logout = useLogout()

  if (user === undefined) return <AuthLoading label="Checking your login" />
  if (user === null) return <Navigate to="/login" replace />
  if (user.emailVerified === true) return <Navigate to="/library" replace />

  return (
    <ConfirmEmail
      email={user.email}
      busy={logout.isPending}
      onVerified={async () => {
        await queryClient.invalidateQueries({ queryKey: ['me'] })
        navigate('/library', { replace: true })
      }}
      nav={
        <nav className="auth-switch" aria-label="Account">
          Wrong account?
          <button
            type="button"
            disabled={logout.isPending}
            onClick={() => logout.mutate(undefined, { onSettled: () => navigate('/login', { replace: true }) })}
          >
            {logout.isPending ? 'Logging out…' : 'Log out'}
          </button>
        </nav>
      }
    />
  )
}

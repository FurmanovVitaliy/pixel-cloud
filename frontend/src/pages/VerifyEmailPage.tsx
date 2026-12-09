import { useQueryClient } from '@tanstack/react-query'
import { Navigate, useNavigate } from 'react-router'
import { useLogout, useMe } from '../auth/useMe'
import { AuthFrame } from '../components/AuthFrame'
import { EmailCodeForm } from '../components/EmailCodeForm'
import { Spinner } from '../components/Spinner'
import { Button } from '../components/ui'

// An account that logs in before confirming its email lands here. Its saves open at the
// next login with the password, as on any browser without a key.
export function VerifyEmailPage() {
  const { user } = useMe()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const logout = useLogout()

  if (user === undefined) return <Spinner label="Checking your login" />
  if (user === null) return <Navigate to="/login" replace />
  if (user.emailVerified === true) return <Navigate to="/library" replace />

  return (
    <AuthFrame title="Confirm your email">
      <EmailCodeForm
        email={user.email}
        onVerified={async () => {
          await queryClient.invalidateQueries({ queryKey: ['me'] })
          navigate('/library', { replace: true })
        }}
      />
      <Button
        type="button"
        variant="ghost"
        className="mt-4 w-full"
        onClick={() => logout.mutate(undefined, { onSettled: () => navigate('/login') })}
      >
        Log out
      </Button>
    </AuthFrame>
  )
}

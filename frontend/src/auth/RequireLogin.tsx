import type { ReactNode } from 'react'
import { Navigate, useLocation } from 'react-router'
import { Spinner } from '../components/Spinner'
import { useMe } from './useMe'

export function RequireLogin({ children }: { children: ReactNode }) {
  const { user } = useMe()
  const location = useLocation()
  if (user === undefined) return <Spinner label="Checking your login" />
  if (user === null) return <Navigate to={`/login?next=${encodeURIComponent(location.pathname)}`} replace />
  // An account must confirm its email before anything else.
  if (user.emailVerified !== true) return <Navigate to="/verify-email" replace />
  return children
}

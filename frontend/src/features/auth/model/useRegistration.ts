import { useQuery } from '@tanstack/react-query'
import { authApi } from '@/shared/api/auth'

// useRegistration tells whether a new account needs an invite, as auth decides it. Until it is
// known, and when auth cannot be asked, the site asks for one: the server refuses a missing
// invite either way, and an open registration takes one it does not need.
export function useRegistration(): { inviteRequired: boolean } {
  const registration = useQuery({ queryKey: ['registration'], queryFn: authApi.registration, staleTime: Infinity })
  return { inviteRequired: registration.data ?? true }
}

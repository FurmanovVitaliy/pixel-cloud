import { authApi } from '@/shared/api/auth'
import type { LoginResponse } from '@/shared/api/types'
import { loginValue } from '@/entities/keys'

// passwordLogin logs in with the value the browser derives from the password, never the password.
export async function passwordLogin(email: string, password: string): Promise<LoginResponse> {
  const value = await loginValue(email, password)
  return authApi.login(email, value)
}

import { APP_ID } from '@/shared/config'
import { request } from './client'
import type { AuthSession, LoginResponse, OkResponse, User } from './types'

export const authApi = {
  me: () => request<{ user: User }>('/auth/me').then((r) => r.user),

  login: (email: string, password: string) =>
    request<LoginResponse>('/auth/login', { method: 'POST', body: { email, password, appId: APP_ID } }),

  // Whether a new account needs an invite: auth's registration.open decides.
  registration: () =>
    request<{ inviteRequired?: boolean }>('/auth/registration').then((r) => r.inviteRequired === true),
  register: (email: string, username: string, password: string, inviteCode: string) =>
    request<OkResponse>('/auth/register', { method: 'POST', body: { email, username, password, inviteCode } }),

  logout: () => request<OkResponse>('/auth/logout', { method: 'POST', body: {} }),

  sessions: () =>
    request<{ sessions?: AuthSession[] }>(`/auth/sessions?app_id=${APP_ID}`).then((r) => r.sessions ?? []),

  revokeSession: (sessionId: string) =>
    request<OkResponse>('/auth/revoke-session', { method: 'POST', body: { sessionId, appId: APP_ID } }),

  revokeAllSessions: () =>
    request<OkResponse>('/auth/revoke-all-sessions', { method: 'POST', body: { appId: APP_ID } }),

  blockUser: (email: string) =>
    request<OkResponse>('/auth/admin/block-user', { method: 'POST', body: { email, appId: APP_ID } }),

  // ADMIN only: the code is in this response and never again.
  createInvite: () =>
    request<{ id: string; code: string; expiresAt: string }>('/auth/admin/invites', {
      method: 'POST',
      body: { appId: APP_ID },
    }),

  // Steam's sign-in page; Steam sends the browser back to the gateway, which links the
  // account and goes on to /account?steam=<outcome>.
  steamLink: () =>
    request<{ authUrl: string }>('/auth/steam/link', { method: 'POST', body: {} }).then((r) => r.authUrl),

  steamUnlink: () => request<OkResponse>('/auth/steam/unlink', { method: 'POST', body: {} }),

  // The password calls take the values the browser derives from the password and the recovery
  // file, never the password itself.
  changePassword: (oldPassword: string, newPassword: string) =>
    request<OkResponse>('/auth/change-password', { method: 'POST', body: { oldPassword, newPassword } }),

  // The emailed codes. requestPasswordReset answers the same whether or not the
  // account exists; resetPasswordByCode takes the value derived from the new password.
  verifyEmail: (code: string) => request<OkResponse>('/auth/verify-email', { method: 'POST', body: { code } }),
  resendVerification: () => request<OkResponse>('/auth/verify-email/resend', { method: 'POST', body: {} }),
  requestPasswordReset: (email: string) =>
    request<OkResponse>('/auth/forgot-password', { method: 'POST', body: { email } }),
  resetPasswordByCode: (email: string, code: string, newPassword: string) =>
    request<OkResponse>('/auth/reset-password/code', { method: 'POST', body: { email, code, newPassword } }),

  // Deletes an invite nobody has used yet.
  revokeInvite: (id: string) =>
    request<OkResponse>('/auth/admin/invites/revoke', { method: 'POST', body: { id, appId: APP_ID } }),

  // The TV app's sign-in. The code is the one on the screen; claiming opens the TV's
  // session, finishing hands it the tokens once this phone has added the TV's key.
  tvLogin: (code: string) =>
    request<{ userCode: string; publicKey: string; status: string }>(`/auth/tv-login?code=${encodeURIComponent(code)}`),
  claimTv: (code: string) =>
    request<{ sessionId: string; publicKey: string }>('/auth/tv-login/claim', { method: 'POST', body: { code } }),
  finishTv: (code: string, deviceId: string) =>
    request<OkResponse>('/auth/tv-login/finish', { method: 'POST', body: { code, deviceId } }),
}

// Client-side checks with the rules of sso.proto, so that the form answers before the server.
export const credentialRules = {
  username: /^[a-zA-Z0-9_]{3,50}$/,
  email: /^[^\s@]+@[^\s@]+\.[^\s@]+$/,
}

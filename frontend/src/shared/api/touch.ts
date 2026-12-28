import { request } from './client'

// The player's touch gamepad layouts, kept by the hub beside their saves: a JSON object the hub
// reads nothing in (features/touch-gamepad/lib/layout.ts). Empty when the player has kept none.
export const touchApi = {
  get: () => request<{ layouts?: string }>('/play/touch-layouts').then((r) => r.layouts ?? ''),
  set: (layouts: string) => request<object>('/play/touch-layouts', { method: 'POST', body: { layouts } }),
}

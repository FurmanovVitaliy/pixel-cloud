// The id of this browser's server session, kept from the login response: the cookie that
// holds it is HttpOnly. Used only to mark "this device" in the session list.
const KEY = 'pixelcloud.sessionId'

export const thisDevice = {
  get: (): string | null => {
    try {
      return localStorage.getItem(KEY)
    } catch {
      return null
    }
  },
  set: (id: string) => {
    try {
      localStorage.setItem(KEY, id)
    } catch {
      // The list just shows no marker.
    }
  },
}

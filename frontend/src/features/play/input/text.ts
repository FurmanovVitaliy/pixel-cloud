// Text the player types without a keyboard (a character's name): the station types it into
// the game. The station takes printable ASCII only, up to 64 characters.
export const MAX_TEXT = 64

export function textProblem(text: string): string | null {
  if (text.length === 0) return 'Type something first.'
  if (text.length > MAX_TEXT) return `At most ${MAX_TEXT} characters.`
  if (!/^[\x20-\x7e]+$/.test(text)) return 'Latin letters, digits and symbols only.'
  return null
}

export function textMessage(text: string): string {
  return JSON.stringify({ type: 'text', text })
}

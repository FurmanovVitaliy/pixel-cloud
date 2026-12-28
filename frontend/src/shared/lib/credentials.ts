// Checks of the registration form with the rules of RegisterRequest in sso.proto, written
// so that a player learns which characters are wrong rather than just the rule. The strength of a
// new password is checked here only: the server sees a value derived from it.

// Any printable ASCII character and a space within: the server sees only a value derived from the
// password, so no character reaches it. Letters beyond ASCII stay out: one letter can come as
// different bytes from different devices, and the password would not match there.
const PASSWORD_CHAR = /[ -~]/
const USERNAME_CHAR = /[A-Za-z0-9_]/

// invalidChars lists, once each and in order, the characters the rule does not allow.
export function invalidChars(value: string, allowed: RegExp): string[] {
  const seen = new Set<string>()
  for (const ch of value) if (!allowed.test(ch)) seen.add(ch)
  return [...seen]
}

// Up to three characters, so the message stays on one line under the field.
const shown = (chars: string[]) =>
  chars
    .slice(0, 3)
    .map((c) => (c === ' ' ? 'space' : `“${c}”`))
    .join(', ') + (chars.length > 3 ? '…' : '')

// MIN_PASSWORD: a new password's length; a few words reach it easily.
const MIN_PASSWORD = 10

// The passwords tried first by anyone guessing; lowercase. A short list: the length and the other
// checks stop most of the rest.
const COMMON = new Set([
  'password',
  'password1',
  'password12',
  'password123',
  'passw0rd',
  'qwerty',
  'qwertyuiop',
  'qwerty123',
  'qwerty1234',
  '1q2w3e4r5t',
  '1qaz2wsx3edc',
  'iloveyou',
  'iloveyou1',
  'letmein',
  'letmein123',
  'welcome',
  'welcome1',
  'welcome123',
  'admin',
  'admin123',
  'administrator',
  'abc123',
  'abcdefghij',
  'football',
  'baseball',
  'princess',
  'sunshine',
  'superman',
  'batman',
  'starwars',
  'pokemon',
  'minecraft',
  'dragon',
  'monkey',
  'shadow',
  'master',
  'trustno1',
  'whatever',
  'zaq12wsx',
  'asdfghjkl',
  'asdfghjkl1',
  'zxcvbnm',
  'zxcvbnm123',
  'pixelcloud',
  'pixelcloud1',
  'steam',
  'steampassword',
  'gamer',
  'gaming',
])

// trivial: one character over and over, or a run up or down the alphabet or the digits.
function trivial(password: string): boolean {
  const s = password.toLowerCase()
  if (/^(.)\1+$/.test(s)) return true
  for (const step of [1, -1]) {
    let run = true
    for (let i = 1; i < s.length && run; i++) run = s.charCodeAt(i) - s.charCodeAt(i - 1) === step
    if (run) return true
  }
  return false
}

// passwordError checks a new password; email, when known, must not be part of it.
export function passwordError(password: string, email = ''): string | undefined {
  if (!password) return 'Enter a password.'
  const bad = invalidChars(password, PASSWORD_CHAR)
  if (bad.length) return `Not allowed: ${shown(bad)}`
  if (password !== password.trim()) return 'No space at the start or the end.'
  if (password.length < MIN_PASSWORD) return `${MIN_PASSWORD}+ characters, now ${password.length}`
  if (password.length > 100) return 'At most 100 characters.'
  const lower = password.toLowerCase()
  const name = email.trim().toLowerCase().split('@')[0] ?? ''
  if (name.length >= 3 && lower.includes(name)) return 'Do not put your email in it.'
  if (COMMON.has(lower) || COMMON.has(lower.replace(/[\d!@#$%^&*]+$/, '')) || trivial(password)) {
    return 'Too easy to guess. Add a word or two.'
  }
  return undefined
}

// PASSWORD_HINT is what a new password's field says before anything is typed. A field keeps one
// line for it: on a 375px phone the line is 327px, and the hint is 291px there.
export const PASSWORD_HINT = `${MIN_PASSWORD}+ characters: Latin, digits, symbols, spaces`

export function repeatError(password: string, repeat: string): string | undefined {
  if (!repeat) return 'Enter the password again.'
  return repeat === password ? undefined : 'The passwords do not match.'
}

export function usernameError(username: string): string | undefined {
  if (!username) return 'Enter a username.'
  const bad = invalidChars(username, USERNAME_CHAR)
  if (bad.length) return `Not allowed: ${shown(bad)}`
  if (username.length < 3) return 'At least 3 characters.'
  if (username.length > 50) return 'At most 50 characters.'
  return undefined
}

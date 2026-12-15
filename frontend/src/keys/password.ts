// The player's password and recovery file stay in the browser. What goes to the
// server is a value derived from them, which it keeps a hash of to log the player in; the key to
// the player's saves comes from them by another derivation, which the server never gets, so it
// cannot open the saves with what it sees.

import { newRecoveryCode, recoverySecret } from './recovery'

const encoder = new TextEncoder()

const hex = (bytes: ArrayBuffer) => [...new Uint8Array(bytes)].map((b) => b.toString(16).padStart(2, '0')).join('')

// LOGIN_ITERATIONS makes a guess at a password from the server's hash slow, as the key to the
// saves does (crypto.ts — sealWithPassword).
const LOGIN_ITERATIONS = 600_000

// loginValue is what the browser logs in with instead of the password: PBKDF2-SHA256 of the
// password, salted with the account's email, as 64 hex digits.
export async function loginValue(email: string, password: string): Promise<string> {
  const base = await crypto.subtle.importKey('raw', encoder.encode(password), 'PBKDF2', false, ['deriveBits'])
  const salt = encoder.encode(`pixel-cloud login v1\0${email.trim().toLowerCase()}`)
  return hex(
    await crypto.subtle.deriveBits({ name: 'PBKDF2', hash: 'SHA-256', salt, iterations: LOGIN_ITERATIONS }, base, 256),
  )
}

export { newRecoveryCode }

const KEY_LINE = 'Recovery key:'

// recoveryFile is the text of the file the player downloads once, at registration.
export function recoveryFile(email: string, code: string, made = new Date()): string {
  return [
    'PixelCloud — recovery file',
    '',
    `Account: ${email}`,
    `Made: ${made.toISOString().slice(0, 10)}`,
    '',
    'What this file is for',
    '',
    'PixelCloud keeps your game saves and your Steam login on its server locked with your password.',
    'Nobody else can open them: not the owner of the site, not the servers you play on. This also',
    'means that if your password is lost, the site cannot open them for you.',
    '',
    'This file is the only way back to the saves PixelCloud keeps for you if your password is lost',
    'and you cannot log in anywhere any more. It matters for the games that do not keep their saves',
    'in Steam Cloud: those saves exist only here.',
    '',
    'To use it: on the login page choose "Forgot your password?", give your email and this file, and',
    'choose a new password. Your saves open again.',
    '',
    'Keep the file somewhere safe and private. Anyone with this file and your email can set a new',
    'password for your account and read your saves.',
    '',
    `${KEY_LINE} ${code}`,
    '',
  ].join('\n')
}

// recoveryCodeOf reads the recovery key back from the file's text.
export function recoveryCodeOf(text: string): string {
  const line = text.split(/\r?\n/).find((l) => l.startsWith(KEY_LINE))
  if (!line) throw new Error('This is not a PixelCloud recovery file.')
  const code = line.slice(KEY_LINE.length).trim()
  recoverySecret(code) // throws on a damaged key
  return code
}

// downloadRecoveryFile hands the player the file to save.
export function downloadRecoveryFile(email: string, code: string): void {
  const url = URL.createObjectURL(new Blob([recoveryFile(email, code)], { type: 'text/plain;charset=utf-8' }))
  const a = document.createElement('a')
  a.href = url
  a.download = `pixelcloud-recovery-${email.replace(/[^A-Za-z0-9._-]/g, '_')}.txt`
  document.body.append(a)
  a.click()
  a.remove()
  // Some browsers drop a download whose address is freed at once.
  setTimeout(() => URL.revokeObjectURL(url), 60_000)
}

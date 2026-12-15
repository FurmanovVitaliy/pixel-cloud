import { describe, expect, it } from 'vitest'
import { invalidChars, PASSWORD_HINT, passwordError, repeatError, usernameError } from './credentials'

describe('registration checks', () => {
  it('names each wrong character once', () => {
    expect(invalidChars('pa-ss word-ł', /[A-Za-z]/)).toEqual(['-', ' ', 'ł'])
  })

  it('checks the password', () => {
    expect(passwordError('')).toBe('Enter a password.')
    expect(passwordError('pass-wörd ł1')).toBe('Not allowed: “ö”, “ł”')
    expect(passwordError(' Secret#2026')).toBe('No space at the start or the end.')
    expect(passwordError('Secret#2026 ')).toBe('No space at the start or the end.')
    expect(passwordError('[my ~pass] <2026>')).toBeUndefined()
    expect(passwordError('Abc1!')).toBe('10+ characters, now 5')
    expect(passwordError('a'.repeat(101))).toBe('At most 100 characters.')
    expect(passwordError('Secret#2026')).toBeUndefined()
  })

  it('refuses a new password easy to guess', () => {
    expect(passwordError('password123')).toBe('Too easy to guess. Add a word or two.')
    expect(passwordError('Qwerty1234!')).toBe('Too easy to guess. Add a word or two.')
    expect(passwordError('aaaaaaaaaaaa')).toBe('Too easy to guess. Add a word or two.')
    expect(passwordError('0123456789')).toBe('Too easy to guess. Add a word or two.')
    expect(passwordError('jihgfedcba')).toBe('Too easy to guess. Add a word or two.')
    expect(passwordError('alice2026!!', 'Alice@example.com')).toBe('Do not put your email in it.')
    expect(passwordError('green tea'.replace(' ', 'Lamp') + '7')).toBeUndefined()
  })

  it('checks the repeated password', () => {
    expect(repeatError('Secret#2026', '')).toBe('Enter the password again.')
    expect(repeatError('Secret#2026', 'Secret#2025')).toBe('The passwords do not match.')
    expect(repeatError('Secret#2026', 'Secret#2026')).toBeUndefined()
  })

  it('checks the username', () => {
    expect(usernameError('jan.kowalski')).toBe('Not allowed: “.”')
    expect(usernameError('jk')).toBe('At least 3 characters.')
    expect(usernameError('jan_kowalski')).toBeUndefined()
  })
})

// A field keeps one line for its hint and cuts what does not fit with "…". On a 375px phone the line
// is 327px: the hint "10+ characters: Latin letters, digits, symbols, spaces" (54 characters, 334px)
// lost its end. At 13px the text face averages 6.3px a character; 46 characters keep a margin.
it('keeps the password hint to one line of a phone field', () => {
  expect(PASSWORD_HINT.length).toBeLessThanOrEqual(46)
  expect(PASSWORD_HINT).toContain('Latin')
})

import { describe, expect, it } from 'vitest'
import { loginValue, newRecoveryCode, recoveryCodeOf, recoveryFile } from './password'

describe('the values the server gets', () => {
  it('logs in with a value of the password, not the password', async () => {
    const value = await loginValue('Alice@Example.com ', 'hunter22')
    expect(value).toMatch(/^[0-9a-f]{64}$/)
    expect(value).not.toContain('hunter22')
    expect(await loginValue('alice@example.com', 'hunter22')).toBe(value)
    expect(await loginValue('bob@example.com', 'hunter22')).not.toBe(value)
  })
})

describe('the recovery file', () => {
  it('says what it is for and gives its key back', () => {
    const code = newRecoveryCode()
    const text = recoveryFile('alice@example.com', code)
    expect(text).toContain('Steam Cloud')
    expect(text).toContain('password is lost')
    expect(recoveryCodeOf(text)).toBe(code)
    expect(() => recoveryCodeOf('a shopping list')).toThrow('not a PixelCloud recovery file')
  })
})

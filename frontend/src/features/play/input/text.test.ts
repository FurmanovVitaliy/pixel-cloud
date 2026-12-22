import { describe, expect, it } from 'vitest'
import { textMessage, textProblem } from './text'

describe('text input', () => {
  it('takes printable ASCII up to 64 characters', () => {
    expect(textProblem('Tarnished 1!')).toBeNull()
    expect(textProblem('')).not.toBeNull()
    expect(textProblem('a'.repeat(65))).not.toBeNull()
    expect(textProblem('Тарниш')).not.toBeNull()
    expect(textProblem('a\nb')).not.toBeNull()
  })

  it('is a typed message of the input channel', () => {
    expect(JSON.parse(textMessage('Tarnished'))).toEqual({ type: 'text', text: 'Tarnished' })
  })
})

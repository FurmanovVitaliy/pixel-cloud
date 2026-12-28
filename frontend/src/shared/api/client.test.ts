import { describe, expect, it } from 'vitest'
import { ApiError, shouldRetryQuery } from './client'

describe('shouldRetryQuery', () => {
  it('does not retry 401 or 404 responses', () => {
    for (const status of [401, 404]) {
      const err = new ApiError(status, {})
      expect(shouldRetryQuery(0, err)).toBe(false)
      expect(shouldRetryQuery(1, err)).toBe(false)
    }
  })

  it('retries 503 responses and generic errors up to the retry limit', () => {
    for (const err of [new ApiError(503, {}), new Error('network error')]) {
      expect(shouldRetryQuery(0, err)).toBe(true)
      expect(shouldRetryQuery(1, err)).toBe(true)
      expect(shouldRetryQuery(2, err)).toBe(false)
    }
  })
})

import { describe, expect, it } from 'vitest'
import { closeAction, parseIncoming } from './signaling'

describe('closeAction', () => {
  it.each([
    [4404, 'restart'],
    [4503, 'restart'],
    [4409, 'retry'],
    [4401, 'login'],
    [4403, 'blocked'],
    [4400, 'invalid'],
    [1011, 'reconnect'],
    [1006, 'reconnect'],
    [1000, 'reconnect'],
  ])('%i → %s', (code, action) => expect(closeAction(code)).toBe(action))
})

describe('parseIncoming', () => {
  it('reads the long type names of the server', () => {
    expect(
      parseIncoming(
        JSON.stringify({ message_type: 'MESSAGE_TYPE_OFFER', session_description: { sdp: 'x', type: 'offer' } }),
      ),
    ).toEqual({ kind: 'offer', sdp: 'x', stationCert: '' })
  })
})

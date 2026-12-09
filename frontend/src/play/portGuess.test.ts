import { describe, expect, it } from 'vitest'
import { parseCandidate, portGuesser } from './portGuess'

const host = {
  candidate: 'candidate:1 1 udp 2122260223 172.16.0.20 54000 typ host generation 0',
  sdpMid: '0',
  sdpMLineIndex: 0,
}
const srflx = (port: number) => ({
  candidate: `candidate:842 1 udp 1686052607 203.0.113.18 ${port} typ srflx raddr 172.16.0.20 rport 54000 generation 0`,
  sdpMid: '0',
  sdpMLineIndex: 0,
})
const relay = (port: number, raddr = '203.0.113.18') => ({
  candidate: `candidate:99 1 udp 41885439 198.51.100.2 49210 typ relay raddr ${raddr} rport ${port} generation 0`,
  sdpMid: '0',
  sdpMLineIndex: 0,
})

describe('portGuesser', () => {
  it('announces the ports past the two neighbours STUN and the relay saw', () => {
    const guess = portGuesser(3)
    expect(guess(host)).toEqual([])
    expect(guess(srflx(35216))).toEqual([])
    expect(guess(relay(35217)).map((c) => c.candidate)).toEqual([
      'candidate:guess1842 1 udp 1686052606 203.0.113.18 35218 typ srflx raddr 172.16.0.20 rport 54000',
      'candidate:guess2842 1 udp 1686052605 203.0.113.18 35219 typ srflx raddr 172.16.0.20 rport 54000',
      'candidate:guess3842 1 udp 1686052604 203.0.113.18 35220 typ srflx raddr 172.16.0.20 rport 54000',
    ])
  })

  it('works in either order and only once', () => {
    const guess = portGuesser(2)
    expect(guess(relay(38207))).toEqual([])
    expect(guess(srflx(38206))).toHaveLength(2)
    expect(guess(srflx(38206))).toEqual([])
  })

  it('guesses nothing when the port is one for every destination', () => {
    const guess = portGuesser()
    guess(srflx(14312))
    expect(guess(relay(14312))).toEqual([])
  })

  it('guesses nothing when the ports are far apart or the address differs', () => {
    const far = portGuesser()
    far(srflx(14300))
    expect(far(relay(17434))).toEqual([])
    const other = portGuesser()
    other(srflx(35216))
    expect(other(relay(35217, '203.0.113.34'))).toEqual([])
  })

  it('stops at the last port', () => {
    const guess = portGuesser(5)
    guess(srflx(65533))
    expect(guess(relay(65534))).toHaveLength(1)
  })
})

describe('parseCandidate', () => {
  it('skips what is not a UDP candidate', () => {
    expect(parseCandidate('candidate:1 1 tcp 1 192.0.2.4 9 typ host tcptype active')).toBeUndefined()
    expect(parseCandidate('')).toBeUndefined()
  })
})

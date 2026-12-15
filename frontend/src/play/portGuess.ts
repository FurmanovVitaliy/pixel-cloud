// The player's side of port guessing. A NAT that gives every new destination the
// next port shows it in the page's own candidates: STUN and the VPS's relay see one socket
// under two neighbouring ports. Then the port the station must reach is a little further on,
// and the page announces those ports to the station, as the station does for itself.

// How many ports past the last seen one are announced. The browser's own checks to the
// station's candidates (its host addresses and its 32 guessed ports) each take a port first.
const PORT_GUESSES = 48
// Ports further apart than this between two destinations are not taken as handed out in order.
const MAX_PORT_STEP = 8

interface Parsed {
  foundation: string
  component: string
  priority: number
  address: string
  port: number
  type: string
  relAddress?: string
  relPort?: number
}

// parseCandidate reads the fields of a UDP candidate line that guessing needs.
export function parseCandidate(line: string): Parsed | undefined {
  const f = line.replace(/^a=/, '').split(' ')
  const [foundation, component, proto, prio, address, port, typ, type] = f
  if (
    !foundation?.startsWith('candidate:') ||
    !component ||
    !prio ||
    !address ||
    !port ||
    !type ||
    proto?.toLowerCase() !== 'udp' ||
    typ !== 'typ'
  ) {
    return undefined
  }
  const at = (key: string) => {
    const i = f.indexOf(key, 8)
    return i > 0 ? f[i + 1] : undefined
  }
  const relPort = Number(at('rport'))
  return {
    foundation: foundation.slice('candidate:'.length),
    component,
    priority: Number(prio),
    address,
    port: Number(port),
    type,
    relAddress: at('raddr'),
    relPort: Number.isFinite(relPort) ? relPort : undefined,
  }
}

// portGuesser takes the page's candidates one by one. Once it has seen the outside port of the
// socket from both STUN (srflx) and the relay (raddr of the relay candidate) and they are
// different neighbours, it returns the guessed candidates once; otherwise nothing.
export function portGuesser(n = PORT_GUESSES) {
  let srflx: Parsed | undefined
  let mapped: { address: string; port: number } | undefined
  let done = false
  return (init: RTCIceCandidateInit): RTCIceCandidateInit[] => {
    if (done || !init.candidate) return []
    const c = parseCandidate(init.candidate)
    if (!c) return []
    if (c.type === 'srflx' && !srflx) srflx = c
    if (c.type === 'relay' && c.relAddress && c.relPort && !mapped) mapped = { address: c.relAddress, port: c.relPort }
    if (!srflx || !mapped) return []
    done = true
    const step = Math.abs(mapped.port - srflx.port)
    // One port for every destination needs no guess; a far one cannot be guessed.
    if (mapped.address !== srflx.address || step === 0 || step > MAX_PORT_STEP) return []
    const from = Math.max(mapped.port, srflx.port)
    const s = srflx
    const out: RTCIceCandidateInit[] = []
    for (let i = 1; i <= n && from + i <= 65535 && i < s.priority; i++) {
      const raddr = s.relAddress !== undefined ? ` raddr ${s.relAddress} rport ${s.relPort ?? 0}` : ''
      out.push({
        candidate: `candidate:guess${i}${s.foundation} ${s.component} udp ${s.priority - i} ${s.address} ${from + i} typ srflx${raddr}`,
        sdpMid: init.sdpMid,
        sdpMLineIndex: init.sdpMLineIndex,
      })
    }
    return out
  }
}

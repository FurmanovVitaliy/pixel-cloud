// Wire format of the gateway's signaling WebSocket GET /play.
// Unlike the REST bodies, its keys are snake_case. The server writes types in the long form.
export interface WireMessage {
  session_id?: string
  message_type: string
  session_description?: { sdp: string; type: 'offer' | 'answer' }
  ice_candidate?: { candidate: string; sdp_mid: string; sdp_mline_index: number }
  error?: string
  // On the station's offer: the owner's StationCert of the station, from the hub.
  station_cert?: string
}

export const handshake = (sessionId: string): WireMessage => ({ session_id: sessionId, message_type: 'answer' })

export const answerMessage = (sdp: string): WireMessage => ({
  message_type: 'answer',
  session_description: { sdp, type: 'answer' },
})

export const candidateMessage = (c: RTCIceCandidateInit): WireMessage => ({
  message_type: 'candidate',
  ice_candidate: { candidate: c.candidate ?? '', sdp_mid: c.sdpMid ?? '', sdp_mline_index: c.sdpMLineIndex ?? 0 },
})

export type Incoming =
  | { kind: 'offer'; sdp: string; stationCert: string }
  | { kind: 'candidate'; candidate: RTCIceCandidateInit }
  | { kind: 'other' }

export function parseIncoming(raw: string): Incoming {
  const msg = JSON.parse(raw) as WireMessage
  const type = msg.message_type.replace(/^MESSAGE_TYPE_/, '').toLowerCase()
  if (type === 'offer' && msg.session_description) {
    return { kind: 'offer', sdp: msg.session_description.sdp, stationCert: msg.station_cert ?? '' }
  }
  if (type === 'candidate' && msg.ice_candidate) {
    return {
      kind: 'candidate',
      candidate: {
        candidate: msg.ice_candidate.candidate,
        sdpMid: msg.ice_candidate.sdp_mid,
        sdpMLineIndex: msg.ice_candidate.sdp_mline_index,
      },
    }
  }
  return { kind: 'other' }
}

// What the client does when the signaling WebSocket closes with a code (ws_close.go).
export type CloseAction =
  | 'restart' // the session is gone: start a new one with POST /play
  | 'retry' // another connection is still attached: try again shortly
  | 'login' // not logged in or the session was revoked
  | 'blocked' // the account is blocked
  | 'invalid' // the client sent something the gateway could not read
  | 'reconnect' // the connection broke: reconnect with the same session

export function closeAction(code: number): CloseAction {
  switch (code) {
    case 4404:
    case 4503:
      return 'restart'
    case 4409:
      return 'retry'
    case 4401:
      return 'login'
    case 4403:
      return 'blocked'
    case 4400:
      return 'invalid'
    default:
      // 1000 from the server, 1006 (no close frame) and 1011 (internal error) alike: the
      // session may still be there for 5 minutes.
      return 'reconnect'
  }
}

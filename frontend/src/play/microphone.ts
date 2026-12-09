// The player's microphone in the game: the answer takes the audio both ways
// (session.ts — sendAudio), and the microphone's track goes on the audio's sender when the player
// turns it on; nothing goes before. The station hands it to the game's default microphone.
import { useCallback, useEffect, useRef, useState } from 'react'

// micAsked: the microphone is offered while it is tried out, by ?mic=1; the stream of everyone else
// stays as it was until it has been measured.
export function micAsked(search: string): boolean {
  return new URLSearchParams(search).get('mic') === '1'
}

// audioSender is the sender of the connection's audio, once the answer took it both ways.
export function audioSender(peer: RTCPeerConnection): RTCRtpSender | undefined {
  return peer
    .getTransceivers()
    .find((t) => t.receiver.track.kind === 'audio' && (t.direction === 'sendrecv' || t.direction === 'sendonly'))
    ?.sender
}

export type MicState = 'off' | 'on' | 'asking' | 'denied'

// useMicrophone gives the microphone's state and its switch; a new connection gets the track again.
export function useMicrophone(peer: RTCPeerConnection | null) {
  const [state, setState] = useState<MicState>('off')
  const track = useRef<MediaStreamTrack | null>(null)
  // alive: the page still shows; asking: the browser's question is open. A microphone the browser
  // gives after the page has gone is stopped at once, never left live.
  const alive = useRef(true)
  const asking = useRef(false)

  useEffect(() => {
    if (!peer || !track.current) return
    void audioSender(peer)?.replaceTrack(track.current)
  }, [peer])

  useEffect(() => {
    alive.current = true
    return () => {
      alive.current = false
      track.current?.stop()
      track.current = null
    }
  }, [])

  const toggle = useCallback(async () => {
    if (asking.current) return
    if (track.current) {
      track.current.stop()
      track.current = null
      if (peer) void audioSender(peer)?.replaceTrack(null)
      setState('off')
      return
    }
    setState('asking')
    asking.current = true
    try {
      const stream = await navigator.mediaDevices.getUserMedia({
        audio: { echoCancellation: true, noiseSuppression: true, autoGainControl: true },
      })
      if (!alive.current) {
        for (const t of stream.getTracks()) t.stop()
        return
      }
      const t = stream.getAudioTracks()[0] ?? null
      track.current = t
      if (peer) await audioSender(peer)?.replaceTrack(t)
      setState('on')
    } catch {
      if (alive.current) setState('denied')
    } finally {
      asking.current = false
    }
  }, [peer])

  return { state, toggle }
}

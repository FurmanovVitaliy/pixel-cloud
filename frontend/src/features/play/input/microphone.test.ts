import { describe, expect, it, vi } from 'vitest'
import { audioSender, micAsked } from './microphone'

describe('microphone', () => {
  it('is offered only by ?mic=1 while it is tried out', () => {
    expect(micAsked('?mic=1')).toBe(true)
    expect(micAsked('?codec=av1&mic=1')).toBe(true)
    expect(micAsked('')).toBe(false)
    expect(micAsked('?mic=0')).toBe(false)
  })

  it('goes on the audio sender the answer took both ways', () => {
    const sender = {} as RTCRtpSender
    const transceiver = (kind: string, direction: RTCRtpTransceiverDirection) =>
      ({ receiver: { track: { kind } }, direction, sender }) as unknown as RTCRtpTransceiver
    const peer = (...t: RTCRtpTransceiver[]) => ({ getTransceivers: () => t }) as unknown as RTCPeerConnection

    expect(audioSender(peer(transceiver('video', 'sendrecv'), transceiver('audio', 'sendrecv')))).toBe(sender)
    expect(audioSender(peer(transceiver('audio', 'recvonly')))).toBeUndefined()
  })
})

describe('useMicrophone', () => {
  it('stops a microphone the browser gives after the page has gone', async () => {
    const { renderHook, act } = await import('@testing-library/react')
    const { useMicrophone } = await import('./microphone')
    let give!: (s: MediaStream) => void
    const stop = vi.fn()
    Object.defineProperty(navigator, 'mediaDevices', {
      configurable: true,
      value: { getUserMedia: () => new Promise<MediaStream>((done) => (give = done)) },
    })
    const { result, unmount } = renderHook(() => useMicrophone(null))
    let pending!: Promise<void>
    act(() => {
      pending = result.current.toggle()
    })
    unmount()
    give({ getTracks: () => [{ stop }], getAudioTracks: () => [{ stop }] } as unknown as MediaStream)
    await pending
    expect(stop).toHaveBeenCalled()
  })
})

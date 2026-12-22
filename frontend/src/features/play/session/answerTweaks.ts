import { preferFirst } from './codec'
import type { PeerLike } from './sessionTypes'

// sendAudioBack makes the answer's audio sendrecv: nothing goes until a track is put on its sender.
export function sendAudioBack(peer: PeerLike): void {
  const audio = peer.getTransceivers?.().find((t) => t.receiver.track.kind === 'audio')
  if (audio) audio.direction = 'sendrecv'
}

// preferCodec puts the codec first in the answer to come: the station takes AV1 only from an
// answer that puts it first. A browser that cannot reorder answers in the offer's order.
export function preferCodec(peer: PeerLike, mime: string): void {
  try {
    const video = peer.getTransceivers?.().find((t) => t.receiver.track.kind === 'video')
    const codecs = RTCRtpReceiver.getCapabilities?.('video')?.codecs
    if (!video || !codecs?.some((c) => c.mimeType.toLowerCase() === mime.toLowerCase())) return
    video.setCodecPreferences(preferFirst(codecs, mime))
  } catch {
    // The station's order stands.
  }
}

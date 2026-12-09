import { describe, expect, it, vi } from 'vitest'
import { replaceTrack } from './usePlaySession'

class FakeStream {
  tracks: MediaStreamTrack[] = []
  getTracks = () => [...this.tracks]
  addTrack = (t: MediaStreamTrack) => this.tracks.push(t)
  removeTrack = (t: MediaStreamTrack) => (this.tracks = this.tracks.filter((x) => x !== t))
}

const track = (kind: string) => ({ kind, stop: vi.fn() }) as unknown as MediaStreamTrack

describe('replaceTrack', () => {
  // A new connection's video replaces the ended one; the video element would show the old one.
  it('keeps one track of each kind, the newest', () => {
    const stream = new FakeStream()
    const oldVideo = track('video')
    const audio = track('audio')
    replaceTrack(stream as unknown as MediaStream, oldVideo)
    replaceTrack(stream as unknown as MediaStream, audio)

    const newVideo = track('video')
    replaceTrack(stream as unknown as MediaStream, newVideo)

    expect(stream.getTracks()).toEqual([audio, newVideo])
    expect(oldVideo.stop).toHaveBeenCalled()
    expect(audio.stop).not.toHaveBeenCalled()
  })
})

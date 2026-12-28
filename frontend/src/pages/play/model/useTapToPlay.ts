import { useEffect, useState, type RefObject } from 'react'

// iOS starts a video with sound by itself only soon after a tap, and the steps before the
// stream (the keys, the check of the home PC) outlast it: the page shows black and stays
// silent. A refused start waits for the player's tap.
export function useTapToPlay(video: RefObject<HTMLVideoElement | null>, phase: string, stream: MediaStream) {
  const [tapToPlay, setTapToPlay] = useState(false)
  useEffect(() => {
    const v = video.current
    if (!v || phase !== 'streaming') return
    v.play().then(
      () => setTapToPlay(false),
      (e: unknown) => setTapToPlay(e instanceof DOMException && e.name === 'NotAllowedError'),
    )
  }, [phase, stream, video])
  const playByTap = () => {
    setTapToPlay(false)
    void video.current?.play().catch(() => setTapToPlay(true))
  }
  return { tapToPlay, playByTap }
}

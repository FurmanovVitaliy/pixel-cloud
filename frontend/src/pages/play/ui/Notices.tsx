import { ShieldAlert } from 'lucide-react'
import { useEffect, useState } from 'react'
import { GamepadStatus } from '@/shared/pad/GamepadStatus'

// How long a failed check of the server stays over the game before it waits for the controls.
const TRUST_WARNING_MS = 10_000

// The server did not pass the owner's check: the game goes on, the player is told, first for a while and
// then with the controls.
export function TrustNotice({ reason, controls }: { reason: string; controls: boolean }) {
  const [fresh, setFresh] = useState(true)
  useEffect(() => {
    const timer = window.setTimeout(() => setFresh(false), TRUST_WARNING_MS)
    return () => window.clearTimeout(timer)
  }, [])
  if (!fresh && !controls) return null
  return (
    <div role="alert" className="play-notice glass">
      <ShieldAlert aria-hidden />
      <p>
        <b>This server could not be verified</b>
        {reason.charAt(0).toUpperCase() + reason.slice(1)}. Your saved games stay off it and this game starts afresh. Do
        not enter passwords in it.
      </p>
    </div>
  )
}

export const PadNotice = () => (
  <div className="play-nopad glass">
    <GamepadStatus line />
  </div>
)

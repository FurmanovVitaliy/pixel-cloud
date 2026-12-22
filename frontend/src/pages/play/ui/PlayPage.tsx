import { Navigate, useParams } from 'react-router'
import { keysActions, usePlayerKeys } from '@/entities/keys'
import { useMe } from '@/entities/viewer'
import { OpenSaves } from '@/features/saves'
import { ButtonLink } from '@/shared/ui'
import { Overlay, Spinning } from './Overlay'
import { PlayScreen } from './PlayScreen'

// PlayPage starts the game once the player's saved games are open in this tab: the
// station gets their keys from here, and without them there is nothing it could open or seal.
export function PlayPage() {
  const { gameId = '' } = useParams()
  const { user } = useMe()
  const keys = usePlayerKeys(user?.email ?? '')

  // Locked keys the player chose to play without: a clean profile.
  if (keys.status === 'open' || (keys.status === 'locked' && keys.withoutSaves)) return <PlayScreen gameId={gameId} />

  return (
    <div className="absolute inset-0 bg-black">
      <Overlay>
        {keys.status === 'loading' ? (
          <>
            <Spinning />
            <h1 className="mt-7 text-[24px] font-bold tracking-[-0.01em]">Opening your saved games</h1>
          </>
        ) : keys.status === 'locked' ? (
          <div className="w-full">
            <OpenSaves account={user?.email ?? ''} onWithoutSaves={keysActions.playWithoutSaves} />
            <div className="mt-3 flex justify-center">
              <ButtonLink to={`/game/${gameId}`} variant="ghost">
                Back
              </ButtonLink>
            </div>
          </div>
        ) : (
          <>
            <h1 className="text-[28px] font-bold tracking-[-0.02em]">
              {keys.status === 'none' ? 'Your saved games are not set up' : 'Your saved games did not open'}
            </h1>
            <p className="mt-3 text-[15px] leading-relaxed text-muted">
              {keys.status === 'none'
                ? 'Log out and log in again with your password: that sets them up. Then come back to play.'
                : keys.error}
            </p>
            <div className="mt-8 flex flex-wrap justify-center gap-3">
              <ButtonLink to="/account">Account</ButtonLink>
              <ButtonLink to="/library" variant="ghost">
                Library
              </ButtonLink>
            </div>
          </>
        )}
      </Overlay>
    </div>
  )
}

// DemoPlayPage starts an anonymous, clean-profile showcase stream without login or saved-game keys.
export function DemoPlayPage() {
  const { gameId = '' } = useParams()
  const { user } = useMe()
  if (user) return <Navigate to="/library" replace />
  return <PlayScreen gameId={gameId} demo />
}
